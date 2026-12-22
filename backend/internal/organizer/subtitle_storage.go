package organizer

import (
	"errors"
	"joycurator/internal/model"
	"slices"
)

type SavedSubtitleSearch struct {
	View        SubtitleKeywordSearch
	Credentials []string
}
type SavedSubtitleResource struct {
	View   SubtitlePoolResource
	Key    string
	URL    string
	FileID int
}

func (a *Service) restoreSubtitlePool() error {
	searches, resources, err := a.store.LoadSubtitlePool()
	if err != nil {
		return err
	}
	m := a.subtitles
	for _, saved := range resources {
		saved.View.Candidate.URL = saved.URL
		saved.View.Candidate.FileID = saved.FileID
		if saved.View.DetailState == "loading" {
			saved.View.DetailState = "interrupted"
			saved.View.DetailError = "详情获取中断，请重试"
			if err = a.store.SaveSubtitleResource(saved); err != nil {
				return err
			}
		}
		if saved.View.State == "downloading" {
			saved.View.State = "interrupted"
			saved.View.Error = "服务中断，请重试下载"
			if saved.View.Progress != nil {
				saved.View.Progress.SpeedBps = 0
			}
			if err = a.store.SaveSubtitleResource(saved); err != nil {
				return err
			}
		}
		entry := &subtitlePoolEntry{key: saved.Key, source: model.SubtitleSource{Provider: saved.View.Candidate.Provider}, view: saved.View}
		m.resources[saved.View.ID] = entry
		m.resourceKeys[saved.Key] = saved.View.ID
		if len(saved.View.Files) == 0 {
			continue
		}
		d := &subtitleDownload{done: make(chan struct{}), files: saved.View.Files}
		if saved.View.Progress != nil {
			d.progress = *saved.View.Progress
		}
		close(d.done)
		m.downloads[saved.Key] = d
		for _, file := range saved.View.Files {
			m.bytes += len(file.Content)
		}
	}
	for _, saved := range searches {
		if saved.View.State == "searching" {
			saved.View.State = "interrupted"
			for _, provider := range saved.View.Providers {
				if !slices.ContainsFunc(saved.View.Results, func(v SubtitleSearchProvider) bool { return v.Provider == provider }) {
					saved.View.Results = append(saved.View.Results, SubtitleSearchProvider{Provider: provider, State: "interrupted", Error: "服务中断，请重新搜索"})
				}
			}
			if err = a.store.SaveSubtitleSearch(saved, nil); err != nil {
				return err
			}
		}
		m.searches[saved.View.ID] = &subtitleSearchJob{view: saved.View, credentials: saved.Credentials}
	}
	return nil
}
func savedResource(entry *subtitlePoolEntry) SavedSubtitleResource {
	return SavedSubtitleResource{View: entry.view, Key: entry.key, URL: entry.view.Candidate.URL, FileID: entry.view.Candidate.FileID}
}
func (a *Service) persistSubtitleResource(entry *subtitlePoolEntry) error {
	if err := a.store.SaveSubtitleResource(savedResource(entry)); err != nil {
		entry.view.State = "failed"
		entry.view.Error = "保存字幕资源失败：" + err.Error()
		return errors.New(entry.view.Error)
	}
	return nil
}
