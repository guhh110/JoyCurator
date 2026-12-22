package organizer

import (
	"context"
	"errors"
	"joycurator/internal/infra/subtitles"
	"joycurator/internal/model"
)

type SubtitleDetailTask struct {
	State string `json:"state"`
	Error string `json:"error"`
}

func (a *Service) SubtitleResourceDetails(id string) (SubtitleDetailTask, error) {
	settings, err := a.settings.Load()
	if err != nil {
		return SubtitleDetailTask{}, err
	}
	m := a.subtitles
	m.mu.Lock()
	entry := m.resources[id]
	if entry == nil {
		m.mu.Unlock()
		return SubtitleDetailTask{}, errors.New("字幕资源不存在")
	}
	if entry.view.Candidate.Provider != "assrt" {
		m.mu.Unlock()
		return SubtitleDetailTask{}, errors.New("此来源的信息已包含在搜索结果中")
	}
	if entry.view.DetailState == "loading" || entry.view.Candidate.Metadata.Assrt != nil && entry.view.Candidate.Metadata.Assrt.Detailed && entry.view.DetailState == "ready" {
		out := SubtitleDetailTask{State: entry.view.DetailState, Error: entry.view.DetailError}
		m.mu.Unlock()
		return out, nil
	}
	var source model.SubtitleSource
	for _, item := range settings.SubtitleSources {
		if item.Enabled && subtitleResourceKey(item, entry.view.Candidate) == entry.key {
			source = item
			break
		}
	}
	if source.Provider == "" {
		m.mu.Unlock()
		return SubtitleDetailTask{}, errors.New("字幕源未启用或凭据已变化，请重新搜索")
	}
	candidate := entry.view.Candidate
	entry.view.DetailState = "loading"
	entry.view.DetailError = ""
	if err = a.store.SaveSubtitleResource(savedResource(entry)); err != nil {
		entry.view.DetailState = "failed"
		entry.view.DetailError = "保存详情任务失败"
		m.mu.Unlock()
		return SubtitleDetailTask{}, err
	}
	m.mu.Unlock()
	err = a.subtitleTask("details:"+id, func(ctx context.Context) {
		session, e := a.subtitleFactory(source, settings.ProxyURL)
		metadata := subtitles.Metadata{}
		if e == nil {
			metadata, e = session.Source.(subtitles.DetailProvider).Details(ctx, candidate)
			session.Source.Close()
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if e != nil {
			entry.view.DetailState = "failed"
			entry.view.DetailError = e.Error()
			if ctx.Err() != nil {
				entry.view.DetailState = "interrupted"
				entry.view.DetailError = "详情获取中断，请重试"
			}
		}
		previous := entry.view.Candidate.Metadata
		if e == nil {
			entry.view.Candidate.Metadata = metadata
			entry.view.DetailState = "ready"
			entry.view.DetailError = ""
			if metadata.Assrt.Files != nil {
				n := len(metadata.Assrt.Files)
				entry.view.Candidate.SourceFileCount = &n
			}
		}
		if e = a.store.SaveSubtitleResource(savedResource(entry)); e != nil {
			entry.view.Candidate.Metadata = previous
			entry.view.DetailState = "failed"
			entry.view.DetailError = "保存来源详情失败：" + e.Error()
		}
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	if err != nil {
		entry.view.DetailState = "failed"
		entry.view.DetailError = err.Error()
		a.store.SaveSubtitleResource(savedResource(entry))
		return SubtitleDetailTask{}, err
	}
	return SubtitleDetailTask{State: entry.view.DetailState, Error: entry.view.DetailError}, nil
}
