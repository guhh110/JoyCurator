package organizer

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"joycurator/internal/infra/subtitles"
	"joycurator/internal/model"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const subtitleMemoryLimit = 256 << 20
const subtitlePackageLimit = 64 << 20

type SubtitlePoolResource struct {
	DetailState string              `json:"detailState"`
	DetailError string              `json:"detailError"`
	ID          string              `json:"id"`
	Candidate   subtitles.Candidate `json:"candidate"`
	State       string              `json:"state"`
	Container   string              `json:"container"`
	Error       string              `json:"error"`
	Files       []subtitles.File    `json:"files"`
	Progress    *subtitles.Progress `json:"progress"`
}
type SubtitleSearchProvider struct {
	Provider string `json:"provider"`
	State    string `json:"state"`
	Count    int    `json:"count"`
	Error    string `json:"error"`
}
type SubtitleKeywordSearch struct {
	ID        string                   `json:"id"`
	Keyword   string                   `json:"keyword"`
	Providers []string                 `json:"providers"`
	State     string                   `json:"state"`
	Resources []string                 `json:"resources"`
	Results   []SubtitleSearchProvider `json:"results"`
	Updated   string                   `json:"updated"`
}
type SubtitleSearchInput struct {
	Keyword   string   `json:"keyword"`
	Providers []string `json:"providers"`
	Refresh   bool     `json:"refresh"`
}
type subtitleSearchJob struct {
	view        SubtitleKeywordSearch
	sources     []model.SubtitleSource
	proxy       string
	credentials []string
}
type SubtitlePoolUsage struct {
	File      string `json:"file"`
	Task      string `json:"task"`
	Path      string `json:"path"`
	Submitted bool   `json:"submitted"`
}
type SubtitlePool struct {
	Searches  []SubtitleKeywordSearch `json:"searches"`
	Resources []SubtitlePoolResource  `json:"resources"`
	UsedBytes int                     `json:"usedBytes"`
	Limit     int                     `json:"limit"`
	Usage     []SubtitlePoolUsage     `json:"usage"`
}
type subtitlePoolEntry struct {
	view   SubtitlePoolResource
	source model.SubtitleSource
	key    string
}
type subtitleDownload struct {
	progress subtitles.Progress
	done     chan struct{}
	files    []subtitles.File
	err      error
}
type subtitleMemory struct {
	mu           sync.Mutex
	searches     map[string]*subtitleSearchJob
	resources    map[string]*subtitlePoolEntry
	resourceKeys map[string]string
	downloads    map[string]*subtitleDownload
	tasks        map[string]*subtitleFolder
	bytes        int
	reserved     int
}

func newSubtitleMemory() *subtitleMemory {
	return &subtitleMemory{searches: map[string]*subtitleSearchJob{}, resources: map[string]*subtitlePoolEntry{}, resourceKeys: map[string]string{}, downloads: map[string]*subtitleDownload{}, tasks: map[string]*subtitleFolder{}}
}
func subtitleCredentialKey(source model.SubtitleSource) string {
	data, _ := json.Marshal([]string{source.Provider, source.Key, source.Username, source.Password})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
func subtitleResourceKey(source model.SubtitleSource, candidate subtitles.Candidate) string {
	return fmt.Sprintf("%s:%s:%d", subtitleCredentialKey(source), candidate.Resource, candidate.FileID)
}
func (a *Service) subtitleTask(id string, run func(context.Context)) error {
	c := a.coordinator
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("服务正在关闭")
	}
	ctx, cancel := context.WithCancel(context.Background())
	taskID := id + ":" + model.Key()
	c.subtitleCancels[taskID] = cancel
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer cancel()
		run(ctx)
		c.mu.Lock()
		delete(c.subtitleCancels, taskID)
		c.mu.Unlock()
	}()
	return nil
}
func (m *subtitleMemory) poolFile(id string) (SubtitlePoolResource, subtitles.File, bool) {
	for _, entry := range m.resources {
		for _, file := range entry.view.Files {
			if file.ID == id {
				return entry.view, file, true
			}
		}
	}
	return SubtitlePoolResource{}, subtitles.File{}, false
}
func (a *Service) SubtitlePoolRead() SubtitlePool {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	out := SubtitlePool{Searches: []SubtitleKeywordSearch{}, Resources: []SubtitlePoolResource{}, Usage: []SubtitlePoolUsage{}, UsedBytes: m.bytes, Limit: subtitleMemoryLimit}
	for _, job := range m.searches {
		v := job.view
		v.Results = slices.Clone(v.Results)
		v.Resources = slices.Clone(v.Resources)
		out.Searches = append(out.Searches, v)
	}
	sort.Slice(out.Searches, func(i, j int) bool { return out.Searches[i].Updated > out.Searches[j].Updated })
	for _, entry := range m.resources {
		v := entry.view
		v.Files = slices.Clone(v.Files)
		if v.Progress != nil {
			progress := *v.Progress
			progress.Timings = slices.Clone(progress.Timings)
			v.Progress = &progress
		}
		out.Resources = append(out.Resources, v)
	}
	sort.Slice(out.Resources, func(i, j int) bool { return out.Resources[i].Candidate.Name < out.Resources[j].Candidate.Name })
	for _, task := range m.tasks {
		for _, video := range task.view.Videos {
			for _, file := range video.Files {
				out.Usage = append(out.Usage, SubtitlePoolUsage{file, task.view.ID, video.Path, video.Submitted})
			}
		}
	}
	return out
}
func (a *Service) SubtitleKeywordSearch(input SubtitleSearchInput) (SubtitleKeywordSearch, error) {
	input.Keyword = strings.TrimSpace(input.Keyword)
	if input.Keyword == "" || len([]rune(input.Keyword)) > 200 || len(input.Providers) == 0 || len(input.Providers) > 3 {
		return SubtitleKeywordSearch{}, errors.New("请输入 1–200 字关键词并选择字幕源")
	}
	settings, err := a.settings.Load()
	if err != nil {
		return SubtitleKeywordSearch{}, err
	}
	sources := []model.SubtitleSource{}
	seen := map[string]bool{}
	for _, provider := range input.Providers {
		if seen[provider] {
			return SubtitleKeywordSearch{}, errors.New("字幕源重复")
		}
		seen[provider] = true
		index := slices.IndexFunc(settings.SubtitleSources, func(source model.SubtitleSource) bool { return source.Provider == provider && source.Enabled })
		if index < 0 {
			return SubtitleKeywordSearch{}, errors.New("字幕源未启用：" + provider)
		}
		sources = append(sources, settings.SubtitleSources[index])
	}
	m := a.subtitles
	m.mu.Lock()
	var cached *subtitleSearchJob
	for _, job := range m.searches {
		if job.view.Keyword != input.Keyword || len(job.credentials) != len(sources) {
			continue
		}
		same := true
		for _, source := range sources {
			if !slices.Contains(job.credentials, subtitleCredentialKey(source)) {
				same = false
			}
		}
		if same && (job.view.State == "searching" || !input.Refresh) && (cached == nil || job.view.Updated > cached.view.Updated) {
			cached = job
		}
	}
	if cached != nil {
		out := cached.view
		out.Results = slices.Clone(out.Results)
		out.Resources = slices.Clone(out.Resources)
		m.mu.Unlock()
		return out, nil
	}
	if len(m.searches) >= 64 {
		m.mu.Unlock()
		return SubtitleKeywordSearch{}, errors.New("搜索记录已达 64 条，请先清理记录")
	}
	job := &subtitleSearchJob{sources: sources, proxy: settings.ProxyURL, view: SubtitleKeywordSearch{ID: model.Key(), Keyword: input.Keyword, Providers: slices.Clone(input.Providers), State: "searching", Resources: []string{}, Results: []SubtitleSearchProvider{}, Updated: time.Now().Format(time.RFC3339Nano)}}
	for _, source := range sources {
		job.credentials = append(job.credentials, subtitleCredentialKey(source))
	}
	if err = a.store.SaveSubtitleSearch(SavedSubtitleSearch{job.view, job.credentials}, nil); err != nil {
		m.mu.Unlock()
		return SubtitleKeywordSearch{}, err
	}
	m.searches[job.view.ID] = job
	m.mu.Unlock()
	err = a.subtitleTask(job.view.ID, func(ctx context.Context) {
		for _, source := range job.sources {
			client, clientErr := a.subtitleFactory(source, job.proxy)
			items := []subtitles.Candidate{}
			if clientErr == nil {
				items, clientErr = client.Source.Search(ctx, subtitles.Query{Keyword: job.view.Keyword})
				client.Source.Close()
			}
			result := SubtitleSearchProvider{Provider: source.Provider, State: "completed", Count: len(items)}
			if clientErr != nil {
				result.State = "failed"
				result.Error = clientErr.Error()
			}
			if clientErr == nil && len(items) == 0 {
				result.State = "empty"
			}
			m.mu.Lock()
			previous := job.view
			previous.Resources = slices.Clone(previous.Resources)
			previous.Results = slices.Clone(previous.Results)
			newResources := []SavedSubtitleResource{}
			for _, candidate := range items {
				key := subtitleResourceKey(source, candidate)
				id := m.resourceKeys[key]
				if id == "" {
					id = model.Key()
					candidate.ID = id
					m.resources[id] = &subtitlePoolEntry{source: source, key: key, view: SubtitlePoolResource{ID: id, Candidate: candidate, State: "pending", Container: "unknown", Files: []subtitles.File{}}}
					m.resourceKeys[key] = id
				}
				if old := m.resources[id].view.Candidate.Metadata.Assrt; old != nil && old.Detailed {
					candidate.Metadata.Assrt = old
				}
				m.resources[id].view.Candidate.Metadata = candidate.Metadata
				if candidate.SourceFileCount != nil {
					m.resources[id].view.Candidate.SourceFileCount = candidate.SourceFileCount
				}
				newResources = append(newResources, savedResource(m.resources[id]))
				if !slices.Contains(job.view.Resources, id) {
					job.view.Resources = append(job.view.Resources, id)
				}
			}
			job.view.Results = append(job.view.Results, result)
			job.view.Updated = time.Now().Format(time.RFC3339Nano)
			if err := a.store.SaveSubtitleSearch(SavedSubtitleSearch{job.view, job.credentials}, newResources); err != nil {
				job.view = previous
				job.view.Results = append(job.view.Results, SubtitleSearchProvider{Provider: source.Provider, State: "failed", Error: "保存搜索结果失败：" + err.Error()})
				job.view.State = "failed"
				m.mu.Unlock()
				return
			}
			m.mu.Unlock()
			if ctx.Err() != nil {
				break
			}
		}
		m.mu.Lock()
		job.view.State = "ready"
		if ctx.Err() != nil {
			job.view.State = "interrupted"
		}
		if err := a.store.SaveSubtitleSearch(SavedSubtitleSearch{job.view, job.credentials}, nil); err != nil {
			job.view.State = "failed"
			job.view.Results = append(job.view.Results, SubtitleSearchProvider{Provider: "storage", State: "failed", Error: "保存搜索状态失败：" + err.Error()})
		}
		m.mu.Unlock()
	})
	if err != nil {
		m.mu.Lock()
		job.view.State = "failed"
		a.store.SaveSubtitleSearch(SavedSubtitleSearch{job.view, job.credentials}, nil)
		m.mu.Unlock()
		return SubtitleKeywordSearch{}, err
	}
	m.mu.Lock()
	out := job.view
	out.Results = slices.Clone(out.Results)
	out.Resources = slices.Clone(out.Resources)
	m.mu.Unlock()
	return out, nil
}
func (a *Service) SubtitleSearchDelete(id string) error {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	job := m.searches[id]
	if job == nil {
		return errors.New("搜索记录不存在")
	}
	if job.view.State == "searching" {
		return errors.New("搜索进行中")
	}
	if err := a.store.DeleteSubtitleSearch(id); err != nil {
		return err
	}
	delete(m.searches, id)
	return nil
}
func (a *Service) subtitleDownload(ctx context.Context, source model.SubtitleSource, proxy string, candidate subtitles.Candidate) ([]subtitles.File, error) {
	m := a.subtitles
	key := subtitleResourceKey(source, candidate)
	m.mu.Lock()
	if d := m.downloads[key]; d != nil {
		if entry := m.resources[m.resourceKeys[key]]; entry != nil {
			entry.view.Progress = &d.progress
		}
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-d.done:
			return d.files, d.err
		}
	}
	if m.bytes+m.reserved+subtitlePackageLimit > subtitleMemoryLimit {
		m.mu.Unlock()
		return nil, errors.New("字幕池空间不足，请先清理未使用资源")
	}
	d := &subtitleDownload{done: make(chan struct{})}
	m.downloads[key] = d
	m.reserved += subtitlePackageLimit
	m.mu.Unlock()
	client, err := a.subtitleFactory(source, proxy)
	if err == nil {
		var progressErr error
		downloadCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		progress := subtitles.NewProgress(func(progress subtitles.Progress) {
			m.mu.Lock()
			d.progress = progress
			if entry := m.resources[m.resourceKeys[key]]; entry != nil {
				entry.view.Progress = &d.progress
				if progressErr == nil {
					progressErr = a.persistSubtitleResource(entry)
					if progressErr != nil {
						cancel()
					}
				}
			}
			m.mu.Unlock()
		})
		d.files, d.err = client.Prepare(downloadCtx, candidate, progress, func(metadata subtitles.Metadata) error {
			m.mu.Lock()
			defer m.mu.Unlock()
			entry := m.resources[m.resourceKeys[key]]
			if entry == nil || metadata.Assrt == nil {
				return nil
			}
			entry.view.Candidate.Metadata = metadata
			entry.view.DetailState = "ready"
			entry.view.DetailError = ""
			if metadata.Assrt.Files != nil {
				n := len(metadata.Assrt.Files)
				entry.view.Candidate.SourceFileCount = &n
			}
			return a.persistSubtitleResource(entry)
		})
		if progressErr != nil {
			d.err = progressErr
		}
		client.Source.Close()
	}
	if err != nil {
		d.err = err
	}
	total := 0
	for _, file := range d.files {
		total += len(file.Content)
	}
	if total > subtitlePackageLimit {
		d.files = nil
		d.err = errors.New("单个字幕包超过 64 MiB")
	}
	if d.err == nil {
		for i := range d.files {
			d.files[i].ID = model.Key()
			if d.files[i].Language == "und" {
				d.files[i].Language = candidate.Language
			}
		}
	}
	m.mu.Lock()

	if d.err == nil {
		if entry := m.resources[m.resourceKeys[key]]; entry != nil {
			entry.view.Files = d.files
			entry.view.Container = d.files[0].Container
			if len(d.files) > 1 && entry.view.Container == "single" {
				entry.view.Container = "multiple"
			}
			entry.view.State = "ready"
			d.progress.Stage = "ready"
			d.progress.SpeedBps = 0
			entry.view.Progress = &d.progress
			if err := a.persistSubtitleResource(entry); err != nil {
				d.err = err
				d.files = nil
				entry.view.Files = []subtitles.File{}
			}
		}
	}
	m.reserved -= subtitlePackageLimit
	if d.err != nil {
		delete(m.downloads, key)
	}
	if d.err == nil {
		m.bytes += total
	}
	close(d.done)
	m.mu.Unlock()
	return d.files, d.err
}
func (a *Service) SubtitlePoolDownload(ids []string) error {
	if len(ids) == 0 || len(ids) > 1000 {
		return errors.New("请选择需要下载的资源")
	}
	settings, err := a.settings.Load()
	if err != nil {
		return err
	}
	m := a.subtitles
	m.mu.Lock()
	entries := []*subtitlePoolEntry{}
	seen := map[string]bool{}
	for _, id := range ids {
		entry := m.resources[id]
		if entry == nil {
			m.mu.Unlock()
			return errors.New("字幕资源不存在")
		}
		if seen[id] || entry.view.State == "ready" || entry.view.State == "downloading" {
			continue
		}
		seen[id] = true
		if !slices.ContainsFunc(settings.SubtitleSources, func(source model.SubtitleSource) bool {
			return source.Enabled && subtitleResourceKey(source, entry.view.Candidate) == entry.key
		}) {
			m.mu.Unlock()
			return errors.New("字幕源凭据已变化，请重新搜索")
		}
		for _, source := range settings.SubtitleSources {
			if subtitleResourceKey(source, entry.view.Candidate) == entry.key {
				entry.source = source
			}
		}
		entries = append(entries, entry)
	}
	for _, entry := range entries {
		entry.view.State = "downloading"
		entry.view.Error = ""
		entry.view.Progress = &subtitles.Progress{Stage: "queued", Timings: []subtitles.StageTiming{}}
		if err := a.persistSubtitleResource(entry); err != nil {
			for _, queued := range entries {
				if queued.view.State == "downloading" {
					queued.view.State = "failed"
					queued.view.Error = "下载任务未启动，请重试"
				}
			}
			m.mu.Unlock()
			return err
		}
	}
	m.mu.Unlock()
	if len(entries) == 0 {
		return nil
	}
	err = a.subtitleTask("pool", func(ctx context.Context) {
		total := 0
		for _, entry := range entries {
			if total >= subtitlePackageLimit {
				m.mu.Lock()
				entry.view.State = "failed"
				entry.view.Error = "本次已准备 64 MiB，请分批下载"
				a.persistSubtitleResource(entry)
				m.mu.Unlock()
				continue
			}
			files, downloadErr := a.subtitleDownload(ctx, entry.source, settings.ProxyURL, entry.view.Candidate)
			for _, file := range files {
				total += len(file.Content)
			}
			if total > subtitlePackageLimit {
				downloadErr = errors.New("本次下载解析超过 64 MiB，请分批下载")
			}
			m.mu.Lock()
			if downloadErr != nil {
				entry.view.State = "failed"
				entry.view.Error = downloadErr.Error()
				entry.view.Progress.SpeedBps = 0
				if ctx.Err() != nil {
					entry.view.State = "interrupted"
					entry.view.Error = "服务中断，请重试下载"
				}
			}
			if downloadErr == nil {
				entry.view.State = "ready"
				entry.view.Files = files
				entry.view.Progress.Stage = "ready"
				entry.view.Progress.SpeedBps = 0
				entry.view.Container = files[0].Container
				if len(files) > 1 && entry.view.Container == "single" {
					entry.view.Container = "multiple"
				}
			}
			a.persistSubtitleResource(entry)
			m.mu.Unlock()
		}
	})
	if err != nil {
		m.mu.Lock()
		for _, entry := range entries {
			entry.view.State = "failed"
			entry.view.Error = err.Error()
			a.persistSubtitleResource(entry)
		}
		m.mu.Unlock()
	}
	return err
}
func (a *Service) SubtitlePoolRemove(id string) error {
	m := a.subtitles
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.resources[id]
	if entry == nil {
		return errors.New("字幕资源不存在")
	}
	if entry.view.State == "downloading" || entry.view.DetailState == "loading" {
		return errors.New("资源正在下载或获取详情")
	}
	for _, task := range m.tasks {
		for _, video := range task.view.Videos {
			if video.Submitted {
				continue
			}
			for _, file := range entry.view.Files {
				if slices.Contains(video.Files, file.ID) {
					return errors.New("字幕已被草稿引用，请先解除分配")
				}
			}
		}
	}
	if err := a.store.DeleteSubtitleResource(id); err != nil {
		return err
	}
	if cached := m.downloads[entry.key]; cached != nil {
		for _, file := range cached.files {
			m.bytes -= len(file.Content)
		}
	}
	delete(m.downloads, entry.key)
	delete(m.resourceKeys, entry.key)
	delete(m.resources, id)
	for _, job := range m.searches {
		job.view.Resources = slices.DeleteFunc(slices.Clone(job.view.Resources), func(value string) bool { return value == id })
	}
	return nil
}
