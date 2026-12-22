package organizer

import (
	"context"
	"errors"
	"io/fs"
	"joycurator/internal/infra/fsops"
	"joycurator/internal/infra/scanner"
	"joycurator/internal/infra/subtitles"
	"joycurator/internal/model"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type SubtitleFolderVideo struct {
	ID        string   `json:"id"`
	Path      string   `json:"path"`
	Files     []string `json:"files"`
	Existing  []string `json:"existing"`
	Skipped   bool     `json:"skipped"`
	Submitted bool     `json:"submitted"`
	Changed   bool     `json:"changed"`
	Available bool     `json:"available"`
}
type SubtitleFolderTask struct {
	ID            string                `json:"id"`
	Directory     string                `json:"directory"`
	State         string                `json:"state"`
	Error         string                `json:"error"`
	Updated       string                `json:"updated"`
	Revision      int                   `json:"revision"`
	Current       string                `json:"current"`
	Videos        []SubtitleFolderVideo `json:"videos"`
	Preview       *SubtitlePreview      `json:"preview"`
	LastSubmitted int                   `json:"lastSubmitted"`
}
type subtitleFolder struct {
	view      SubtitleFolderTask
	snapshots map[string]SubtitleVideoSnapshot
}
type SubtitleFolderInput struct {
	Directory string `json:"directory"`
}
type SubtitleVideoSave struct {
	Revision int      `json:"revision"`
	Files    []string `json:"files"`
	Skip     bool     `json:"skip"`
}
type SubtitleFolderEdit struct {
	Revision int    `json:"revision"`
	Current  string `json:"current"`
}

func (m *subtitleMemory) folderSnapshot(task *subtitleFolder) SubtitleFolderTask {
	v := task.view
	v.Videos = slices.Clone(v.Videos)
	for i := range v.Videos {
		v.Videos[i].Files = slices.Clone(v.Videos[i].Files)
		v.Videos[i].Existing = slices.Clone(v.Videos[i].Existing)
	}
	return v
}
func (a *Service) SubtitleFolderRead(id string) (SubtitleFolderTask, error) {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.tasks[id]
	if task == nil {
		return SubtitleFolderTask{}, errors.New("文件夹任务不存在或服务已重启")
	}
	return m.folderSnapshot(task), nil
}
func (a *Service) SubtitleFolders() []SubtitleFolderTask {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []SubtitleFolderTask{}
	for _, task := range m.tasks {
		v := m.folderSnapshot(task)
		v.Videos = nil
		v.Preview = nil
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	return out
}
func (a *Service) SubtitleFolderCreate(input SubtitleFolderInput) (SubtitleFolderTask, error) {
	settings, err := a.settings.Load()
	if err != nil {
		return SubtitleFolderTask{}, err
	}
	directory := a.access.Canonical(input.Directory)
	if input.Directory == "" || !withinMedia(settings.TargetRoot, directory) {
		return SubtitleFolderTask{}, errors.New("请选择 Target 中的文件夹")
	}
	if err = a.access.NoSymlinks(directory); err != nil {
		return SubtitleFolderTask{}, err
	}
	info, err := a.access.Stat(directory)
	if err != nil || !info.IsDir() {
		return SubtitleFolderTask{}, errors.New("文件夹不存在")
	}
	m := a.subtitles
	m.mu.Lock()
	if len(m.tasks) >= 32 {
		m.mu.Unlock()
		return SubtitleFolderTask{}, errors.New("已达 32 个目录任务，请先清理")
	}
	task := &subtitleFolder{view: SubtitleFolderTask{ID: model.Key(), Directory: directory, State: "scanning", Updated: time.Now().Format(time.RFC3339Nano), Videos: []SubtitleFolderVideo{}}, snapshots: map[string]SubtitleVideoSnapshot{}}
	m.tasks[task.view.ID] = task
	m.mu.Unlock()
	if err = a.scanSubtitleFolder(task); err != nil {
		m.mu.Lock()
		delete(m.tasks, task.view.ID)
		m.mu.Unlock()
		return SubtitleFolderTask{}, err
	}
	return a.SubtitleFolderRead(task.view.ID)
}
func (a *Service) SubtitleFolderRescan(id string, revision int) (SubtitleFolderTask, error) {
	m := a.subtitles
	m.mu.Lock()
	task := m.tasks[id]
	if task == nil {
		m.mu.Unlock()
		return SubtitleFolderTask{}, errors.New("目录任务不存在")
	}
	if task.view.State == "scanning" || task.view.Revision != revision {
		m.mu.Unlock()
		return SubtitleFolderTask{}, errors.New("目录任务已变化或正在扫描")
	}
	task.view.State = "scanning"
	task.view.Error = ""
	if task.view.Preview != nil {
		a.previews.remove(task.view.Preview.ID)
	}
	task.view.Preview = nil
	m.mu.Unlock()
	if err := a.scanSubtitleFolder(task); err != nil {
		m.mu.Lock()
		task.view.State = "failed"
		task.view.Error = err.Error()
		m.mu.Unlock()
		return SubtitleFolderTask{}, err
	}
	return a.SubtitleFolderRead(id)
}
func (a *Service) scanSubtitleFolder(task *subtitleFolder) error {
	return a.subtitleTask(task.view.ID, func(ctx context.Context) {
		settings, err := a.settings.Load()
		videos := []SubtitleFolderVideo{}
		snapshots := map[string]SubtitleVideoSnapshot{}
		if err == nil && !withinMedia(settings.TargetRoot, task.view.Directory) {
			err = errors.New("目录已超出 Target 范围")
		}
		if err == nil {
			err = scanner.Walk(ctx, a.access, []string{task.view.Directory}, nil, func(path string, info fs.FileInfo) error {
				if len(videos) >= 1000 {
					return errors.New("目录最多支持 1000 个视频，请缩小范围")
				}
				existing, readErr := a.subtitleExternalFiles(path)
				if readErr != nil {
					return readErr
				}
				id := model.Key()
				videos = append(videos, SubtitleFolderVideo{ID: id, Path: path, Files: []string{}, Existing: existing, Available: true})
				snapshots[id] = SubtitleVideoSnapshot{path, fsops.Identity(info), info.Size(), info.ModTime().UnixNano()}
				return nil
			})
		}
		sort.Slice(videos, func(i, j int) bool { return subtitleNaturalLess(videos[i].Path, videos[j].Path) })
		m := a.subtitles
		m.mu.Lock()
		defer m.mu.Unlock()
		task.view.State = "ready"
		task.view.Error = ""
		task.view.Updated = time.Now().Format(time.RFC3339Nano)
		task.view.Revision++
		if err != nil {
			task.view.State = "failed"
			task.view.Error = err.Error()
			return
		}
		previous := map[string]SubtitleFolderVideo{}
		for _, video := range task.view.Videos {
			previous[video.Path] = video
		}
		for i, video := range videos {
			old, found := previous[video.Path]
			if !found {
				continue
			}
			snapshot := snapshots[video.ID]
			delete(snapshots, video.ID)
			video.ID = old.ID
			video.Submitted = old.Submitted
			if old.Submitted {
				video.Files = slices.Clone(old.Files)
				snapshots[video.ID] = task.snapshots[old.ID]
				videos[i] = video
				delete(previous, video.Path)
				continue
			}
			if task.snapshots[old.ID] == snapshot {
				video.Files = slices.Clone(old.Files)
				video.Skipped = old.Skipped
				video.Changed = old.Changed
			} else {
				video.Changed = true
			}
			snapshots[video.ID] = snapshot
			videos[i] = video
			delete(previous, video.Path)
		}
		for _, old := range previous {
			old.Available = false
			old.Changed = true
			if !old.Submitted {
				old.Files = []string{}
			}
			old.Skipped = false
			videos = append(videos, old)
			snapshots[old.ID] = task.snapshots[old.ID]
		}
		task.view.Videos = videos
		task.snapshots = snapshots
		if !slices.ContainsFunc(videos, func(video SubtitleFolderVideo) bool {
			return video.ID == task.view.Current && video.Available && !video.Submitted
		}) {
			task.view.Current = nextSubtitleVideo(videos, "")
		}
		if task.view.Current == "" && len(videos) > 0 {
			task.view.Current = videos[0].ID
		}
	})
}
func (a *Service) subtitleExternalFiles(video string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Dir(video))
	if err != nil {
		return nil, err
	}
	stem := strings.ToLower(strings.TrimSuffix(filepath.Base(video), filepath.Ext(video)))
	out := []string{}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 || subtitles.Extension(entry.Name()) == "" {
			continue
		}
		base := strings.ToLower(strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())))
		if base == stem || strings.HasPrefix(base, stem+".") {
			out = append(out, filepath.Join(filepath.Dir(video), entry.Name()))
		}
	}
	return out, nil
}

var naturalParts = regexp.MustCompile(`[0-9]+|[^0-9]+`)

func subtitleNaturalLess(a, b string) bool {
	x, y := naturalParts.FindAllString(strings.ToLower(a), -1), naturalParts.FindAllString(strings.ToLower(b), -1)
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] == y[i] {
			continue
		}
		xn, xe := strconv.ParseUint(x[i], 10, 64)
		yn, ye := strconv.ParseUint(y[i], 10, 64)
		if xe == nil && ye == nil && xn != yn {
			return xn < yn
		}
		return x[i] < y[i]
	}
	if len(x) != len(y) {
		return len(x) < len(y)
	}
	return a < b
}
func nextSubtitleVideo(videos []SubtitleFolderVideo, current string) string {
	start := slices.IndexFunc(videos, func(video SubtitleFolderVideo) bool { return video.ID == current }) + 1
	for i := 0; i < len(videos); i++ {
		v := videos[(start+i)%len(videos)]
		if !v.Submitted && !v.Skipped && v.Available && len(v.Files) == 0 {
			return v.ID
		}
	}
	return ""
}
func (a *Service) SubtitleFolderSave(id, videoID string, input SubtitleVideoSave) (SubtitleFolderTask, error) {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.tasks[id]
	if task == nil {
		return SubtitleFolderTask{}, errors.New("目录任务不存在")
	}
	if task.view.State == "scanning" || task.view.Revision != input.Revision {
		return SubtitleFolderTask{}, errors.New("任务已变化，请重新读取")
	}
	index := slices.IndexFunc(task.view.Videos, func(video SubtitleFolderVideo) bool { return video.ID == videoID })
	if index < 0 {
		return SubtitleFolderTask{}, errors.New("视频不存在")
	}
	video := task.view.Videos[index]
	if video.Submitted || !video.Available {
		return SubtitleFolderTask{}, errors.New("视频已提交或不可用")
	}
	if input.Skip && len(input.Files) > 0 {
		return SubtitleFolderTask{}, errors.New("跳过的视频不能同时保存字幕")
	}
	if len(input.Files) > 100 {
		return SubtitleFolderTask{}, errors.New("每个视频最多分配 100 个字幕")
	}
	seen := map[string]bool{}
	for _, file := range input.Files {
		if seen[file] {
			return SubtitleFolderTask{}, errors.New("同一字幕不能重复分配")
		}
		seen[file] = true
		if _, _, found := m.poolFile(file); !found {
			return SubtitleFolderTask{}, errors.New("字幕池文件不存在")
		}
	}
	snapshot := task.snapshots[videoID]
	settings, err := a.settings.Load()
	if err != nil {
		return SubtitleFolderTask{}, err
	}
	if err = a.validateSubtitleRun(Run{Version: settings.Version, SubtitleVideos: []SubtitleVideoSnapshot{snapshot}}, settings); err != nil {
		return SubtitleFolderTask{}, err
	}
	video.Files = slices.Clone(input.Files)
	if video.Files == nil {
		video.Files = []string{}
	}
	video.Skipped = input.Skip
	video.Changed = false
	task.view.Videos[index] = video
	task.view.Current = nextSubtitleVideo(task.view.Videos, videoID)
	if task.view.Current == "" {
		task.view.Current = videoID
	}
	task.view.State = "ready"
	task.view.Revision++
	task.view.Updated = time.Now().Format(time.RFC3339Nano)
	if task.view.Preview != nil {
		a.previews.remove(task.view.Preview.ID)
	}
	task.view.Preview = nil
	return m.folderSnapshot(task), nil
}
func (a *Service) SubtitleFolderNavigate(id string, input SubtitleFolderEdit) (SubtitleFolderTask, error) {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.tasks[id]
	if task == nil || task.view.State == "scanning" || task.view.Revision != input.Revision {
		return SubtitleFolderTask{}, errors.New("目录任务已变化")
	}
	if !slices.ContainsFunc(task.view.Videos, func(video SubtitleFolderVideo) bool { return video.ID == input.Current }) {
		return SubtitleFolderTask{}, errors.New("视频不存在")
	}
	task.view.Current = input.Current
	task.view.Revision++
	task.view.Updated = time.Now().Format(time.RFC3339Nano)
	return m.folderSnapshot(task), nil
}
func (a *Service) SubtitleFolderDelete(id string) error {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.tasks[id]
	if task == nil {
		return errors.New("目录任务不存在")
	}
	if task.view.State == "scanning" {
		return errors.New("请等待扫描完成")
	}
	if task.view.Preview != nil {
		a.previews.remove(task.view.Preview.ID)
	}
	delete(m.tasks, id)
	return nil
}
func (a *Service) SubtitleFolderPreview(id string, revision int) (SubtitleFolderTask, error) {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.tasks[id]
	if task == nil || task.view.State == "scanning" || task.view.Revision != revision {
		return SubtitleFolderTask{}, errors.New("目录任务已变化")
	}
	result, err := a.subtitlePoolPreview(task)
	if err != nil {
		return SubtitleFolderTask{}, err
	}
	if task.view.Preview != nil {
		a.previews.remove(task.view.Preview.ID)
	}
	task.view.Preview = &result
	task.view.Revision++
	task.view.State = "preview"
	return m.folderSnapshot(task), nil
}
func (a *Service) SubtitleFolderExecute(id string, revision int) (Batch, error) {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.tasks[id]
	if task == nil || task.view.Preview == nil || task.view.Revision != revision {
		return Batch{}, errors.New("请重新生成字幕预览")
	}
	batch, err := a.SubtitleExecute(task.view.Preview.ID)
	if err != nil {
		return Batch{}, err
	}
	submitted := map[string]bool{}
	for _, row := range task.view.Preview.Rows {
		submitted[row.Source] = true
	}
	for i := range task.view.Videos {
		if submitted[task.view.Videos[i].Path] {
			task.view.Videos[i].Submitted = true
		}
	}
	task.view.LastSubmitted = len(submitted)
	task.view.State = "submitted"
	task.view.Preview = nil
	task.view.Revision++
	task.view.Updated = time.Now().Format(time.RFC3339Nano)
	task.view.Current = nextSubtitleVideo(task.view.Videos, "")
	return batch, nil
}
func (a *Service) SubtitleFolderBack(id string, revision int) (SubtitleFolderTask, error) {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.tasks[id]
	if task == nil || task.view.State == "scanning" || task.view.Revision != revision {
		return SubtitleFolderTask{}, errors.New("目录任务已变化")
	}
	if task.view.Preview != nil {
		a.previews.remove(task.view.Preview.ID)
	}
	task.view.Preview = nil
	task.view.State = "ready"
	task.view.Revision++
	return m.folderSnapshot(task), nil
}
