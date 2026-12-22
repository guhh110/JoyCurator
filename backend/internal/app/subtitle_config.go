package app

import (
	"context"
	"errors"
	"joycurator/internal/infra/subtitles"
	"joycurator/internal/model"
	"strings"
)

type SubtitleSourceUpdate struct {
	Provider string  `json:"provider"`
	Enabled  bool    `json:"enabled"`
	Key      *string `json:"key"`
	Username string  `json:"username"`
	Password *string `json:"password"`
}
type SubtitleSourceView struct {
	Provider    string `json:"provider"`
	Enabled     bool   `json:"enabled"`
	Username    string `json:"username"`
	HasKey      bool   `json:"hasKey"`
	HasPassword bool   `json:"hasPassword"`
}

func subtitleSourceViews(sources []model.SubtitleSource) []SubtitleSourceView {
	result := []SubtitleSourceView{}
	for _, source := range sources {
		result = append(result, SubtitleSourceView{source.Provider, source.Enabled, source.Username, source.Key != "", source.Password != ""})
	}
	return result
}
func mergeSubtitleSources(previous []model.SubtitleSource, updates []SubtitleSourceUpdate) ([]model.SubtitleSource, error) {
	result := append([]model.SubtitleSource{}, previous...)
	seen := map[string]bool{}
	for _, update := range updates {
		if seen[update.Provider] {
			return nil, errors.New("字幕源重复")
		}
		seen[update.Provider] = true
		index := -1
		for i := range result {
			if result[i].Provider == update.Provider {
				index = i
				break
			}
		}
		if index < 0 {
			return nil, errors.New("字幕源无效")
		}
		source := &result[index]
		source.Enabled, source.Username = update.Enabled, strings.TrimSpace(update.Username)
		if update.Key != nil {
			source.Key = strings.TrimSpace(*update.Key)
		}
		if update.Password != nil {
			source.Password = *update.Password
		}
		if source.Enabled && source.Key == "" {
			return nil, errors.New("请填写字幕源 API 凭据")
		}
		if (source.Username == "") != (source.Password == "") {
			return nil, errors.New("OpenSubtitles 用户名和密码需同时填写或清除")
		}
		if source.Provider != "opensubtitles" && source.Username != "" {
			return nil, errors.New("此字幕源不使用账号密码")
		}
	}
	return result, nil
}
func (a *ConfigService) TestSubtitleSource(ctx context.Context, provider, proxy string, input SubtitleSourceUpdate) error {
	settings, err := a.Load()
	if err != nil {
		return err
	}
	input.Provider, input.Enabled = provider, true
	sources, err := mergeSubtitleSources(settings.SubtitleSources, []SubtitleSourceUpdate{input})
	if err != nil {
		return err
	}
	for _, source := range sources {
		if source.Provider != provider {
			continue
		}
		client, err := subtitles.Connect(source, proxy)
		if err != nil {
			return err
		}
		defer client.Source.Close()
		return client.Source.Test(ctx)
	}
	return errors.New("字幕源无效")
}
