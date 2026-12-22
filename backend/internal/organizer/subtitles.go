package organizer

import (
	"context"
	"errors"
	"fmt"
	"joycurator/internal/infra/fsops"
	"joycurator/internal/infra/subtitles"
	"joycurator/internal/model"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

type SubtitlePreviewRow struct {
	Source   string `json:"source"`
	File     string `json:"file"`
	Resource string `json:"resource"`
	Target   string `json:"target"`
	Action   string `json:"action"`
}
type SubtitlePreview struct {
	ID       string               `json:"id"`
	Rows     []SubtitlePreviewRow `json:"rows"`
	Issues   []string             `json:"issues"`
	Required int64                `json:"required"`
}

func (a *Service) SubtitleRecord(id string) (Run, error) {
	r, err := a.store.Run(id)
	if err == nil && r.Purpose != "subtitle" {
		return Run{}, errors.New("字幕记录不存在")
	}
	return r, err
}
func (a *Service) SubtitleRecords(page int, filter RunFilter) (RunPage, error) {
	return a.store.RunsByPurpose(page, "subtitle", filter)
}
func (a *Service) SubtitleAction(id, action string) (Run, error) {
	if _, err := a.SubtitleRecord(id); err != nil {
		return Run{}, err
	}
	if action == "cancel" {
		return Run{}, a.Cancel(id)
	}
	return a.Resume(id, action == "undo")
}
func (a *Service) validateSubtitleRun(run Run, settings model.Settings) error {
	if !run.Undo && run.Version != settings.Version {
		return errors.New("设置已变化，请重新预览")
	}
	for _, op := range run.Ops {
		if !withinMedia(settings.TargetRoot, op.Target) {
			return errors.New("字幕目标超出 Target 目录")
		}
		if err := a.access.NoSymlinks(filepath.Dir(op.Target)); err != nil {
			return err
		}
	}
	if run.Undo {
		return a.validateUndoSpace(run.Ops)
	}
	for _, video := range run.SubtitleVideos {
		if err := a.access.NoSymlinks(video.Path); err != nil {
			return err
		}
		info, err := a.access.Stat(video.Path)
		if err != nil || !withinMedia(settings.TargetRoot, video.Path) || !info.Mode().IsRegular() || fsops.Identity(info) != video.Identity || info.Size() != video.Size || info.ModTime().UnixNano() != video.MTime {
			return errors.New("视频已变化，请重新扫描：" + video.Path)
		}
	}
	pending := []Work{}
	for _, op := range run.Ops {
		if op.Status == "pending" {
			pending = append(pending, op)
		}
		if op.Status == "completed" {
			if err := (&Engine{FS: a.access}).Check(context.Background(), op.Target, op.Identity, op.Hash); err != nil {
				return err
			}
		}
	}
	return a.validateOps(pending)
}
func (a *Service) subtitlePoolPreview(task *subtitleFolder) (SubtitlePreview, error) {
	result := SubtitlePreview{Rows: []SubtitlePreviewRow{}, Issues: []string{}}
	settings, err := a.settings.Load()
	if err != nil {
		return result, err
	}
	plan := &Plan{ID: model.Key(), Purpose: "subtitle", Title: filepath.Base(task.view.Directory), Version: settings.Version, Expires: time.Now().Add(previewTTL)}
	sequence := map[string]int{}
	targets := map[string]bool{}
	for _, video := range task.view.Videos {
		if video.Submitted || len(video.Files) == 0 {
			continue
		}
		if video.Changed {
			return result, errors.New("视频已变化，请重新保存分配：" + video.Path)
		}
		snapshot := task.snapshots[video.ID]
		plan.SubtitleVideos = append(plan.SubtitleVideos, snapshot)
		for _, id := range video.Files {
			resource, file, found := a.subtitles.poolFile(id)
			if !found {
				return result, errors.New("字幕池文件已移除")
			}
			base := strings.TrimSuffix(video.Path, filepath.Ext(video.Path)) + "." + file.Language
			key := pathKey(base + subtitles.Extension(file.Name))
			sequence[key]++
			suffix := ""
			if sequence[key] > 1 {
				suffix = fmt.Sprintf(".%d", sequence[key])
			}
			target := base + suffix + subtitles.Extension(file.Name)
			if targets[pathKey(target)] {
				return result, errors.New("字幕写入路径重复：" + target)
			}
			targets[pathKey(target)] = true
			op := Operation{ID: int64(len(plan.Ops) + 1), Kind: "subtitle_download", Mode: "copy", Target: target, Content: file.Content, Status: "pending", Subtitle: &SubtitleSnapshot{Provider: resource.Candidate.Provider, Resource: resource.Candidate.Resource, Filename: file.Name, Language: file.Language}}
			action := "create"
			info, statErr := a.access.Stat(target)
			if statErr == nil {
				if !info.Mode().IsRegular() {
					return result, errors.New("目标不是普通文件：" + target)
				}
				op.Replace = true
				op.ReplaceIdentity = fsops.Identity(info)
				op.ReplaceSize = info.Size()
				op.ReplaceMTime = info.ModTime().UnixNano()
				action = "overwrite"
			}
			if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
				return result, statErr
			}
			plan.Ops = append(plan.Ops, Work{Owner: video.Path, Operation: op})
			plan.Required += int64(len(file.Content))
			result.Rows = append(result.Rows, SubtitlePreviewRow{Source: video.Path, File: file.Name, Resource: resource.Candidate.Name, Target: target, Action: action})
		}
	}
	if len(plan.Ops) == 0 {
		return result, errors.New("请先保存至少一个视频的字幕分配")
	}
	if err = a.validateSubtitleRun(Run{Version: plan.Version, Ops: plan.Ops, SubtitleVideos: plan.SubtitleVideos}, settings); err != nil {
		result.Issues = append(result.Issues, err.Error())
	}
	plan.Issues = result.Issues
	result.ID = plan.ID
	result.Required = plan.Required
	a.previews.put(plan)
	return result, nil
}
func (a *Service) SubtitleExecute(id string) (Batch, error) {
	if runtime.GOOS == "windows" {
		return Batch{}, errors.New("Windows 暂不支持执行字幕刮削")
	}
	a.coordinator.mu.Lock()
	defer a.coordinator.mu.Unlock()
	plan := a.previews.get(id)
	if plan == nil || plan.Purpose != "subtitle" || len(plan.Ops) == 0 || len(plan.Issues) > 0 {
		return Batch{}, errors.New("字幕预览已失效，请重新生成")
	}
	settings, err := a.settings.Load()
	if err != nil {
		return Batch{}, err
	}
	if err = a.validateSubtitleRun(Run{Version: plan.Version, Ops: plan.Ops, SubtitleVideos: plan.SubtitleVideos}, settings); err != nil {
		return Batch{}, err
	}
	batch := Batch{ID: model.Key(), Runs: []Run{}, Active: true, State: "queued"}
	run := Run{ID: model.Key(), Title: plan.Title, Mode: "subtitle", Purpose: "subtitle", State: "queued", Created: time.Now().Format(time.RFC3339), Version: plan.Version, BatchID: batch.ID, Ops: plan.Ops, SubtitleVideos: slices.Clone(plan.SubtitleVideos), Total: len(plan.Ops)}
	if err = a.enqueueLocked([]Run{run}); err != nil {
		return Batch{}, err
	}
	a.previews.remove(id)
	batch.Runs = append(batch.Runs, summary(run))
	return batch, nil
}
