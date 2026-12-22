package subtitles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"joycurator/internal/model"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type subdlClient struct {
	transport
	source model.SubtitleSource
}

func (c *subdlClient) request(ctx context.Context, method, path string, query url.Values, body []byte) ([]byte, error) {
	if query == nil {
		query = url.Values{}
	}
	query.Set("api_key", c.source.Key)
	return c.transport.request(ctx, method, path, query, body, http.Header{})
}
func (c *subdlClient) Test(ctx context.Context) error {
	_, err := c.Search(ctx, Query{Keyword: "Inception", Type: "movie"})
	return err
}
func (c *subdlClient) ResolveDownload(ctx context.Context, candidate Candidate) (Download, error) {
	link, err := url.Parse(candidate.URL)
	if err != nil {
		return Download{}, errors.New("SubDL 下载地址无效")
	}
	link = (&url.URL{Scheme: "https", Host: "dl.subdl.com"}).ResolveReference(link)
	headers := http.Header{}
	if link.Hostname() == "dl.subdl.com" {
		headers.Set("Api-Key", c.source.Key)
	}
	return Download{Name: candidate.Name, URL: link.String(), Headers: headers}, nil
}
func (c *subdlClient) Search(ctx context.Context, q Query) ([]Candidate, error) {
	if q.Type != "" {
		return c.subdl(ctx, q)
	}
	out := []Candidate{}
	for _, kind := range []string{"movie", "tv"} {
		items, err := c.subdl(ctx, Query{Keyword: q.Keyword, Type: kind})
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			found := false
			for _, old := range out {
				if old.Resource == item.Resource {
					found = true
					break
				}
			}
			if !found {
				out = append(out, item)
			}
		}
	}
	return out, nil
}
func (c *subdlClient) subdl(ctx context.Context, q Query) ([]Candidate, error) {
	params := url.Values{"film_name": {q.Keyword}, "type": {q.Type}, "languages": {"ZH,ZH_BG"}, "subs_per_page": {"30"}, "releases": {"1"}}
	var result struct {
		Status     bool   `json:"status"`
		Error      string `json:"error"`
		Message    string `json:"message"`
		TotalPages int    `json:"totalPages"`
		Subtitles  []struct {
			Name            string   `json:"name"`
			Language        string   `json:"language"`
			URL             string   `json:"url"`
			Page            string   `json:"subtitlePage"`
			Releases        []string `json:"releases"`
			Season          *int     `json:"season"`
			Episode         *int     `json:"episode"`
			Author          string   `json:"author"`
			EpisodeFrom     *int     `json:"episode_from"`
			EpisodeEnd      *int     `json:"episode_end"`
			FullSeason      *bool    `json:"full_season"`
			HI              *bool    `json:"hi"`
			HearingImpaired *bool    `json:"hearing_impaired"`
			Forced          *bool    `json:"forced"`
			AITranslated    *bool    `json:"ai_translated"`
		} `json:"subtitles"`
	}
	out := []Candidate{}
	for page := 1; page <= 3; page++ {
		params.Set("page", strconv.Itoa(page))
		data, err := c.request(ctx, "GET", "subtitles", params, nil)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &result); err != nil {
			return nil, fmt.Errorf("%s 搜索响应无效", c.source.Provider)
		}
		if !result.Status {
			if strings.EqualFold(strings.TrimSpace(result.Error), "can't find movie or tv") {
				return out, nil
			}
			message := strings.TrimSpace(strings.Join([]string{result.Error, result.Message}, " "))
			for _, secret := range []string{c.source.Key, c.source.Username, c.source.Password} {
				if secret != "" {
					message = strings.ReplaceAll(message, secret, "[已隐藏]")
				}
			}
			if message == "" {
				return nil, errors.New("SubDL 搜索失败，来源未返回原因")
			}
			return nil, fmt.Errorf("SubDL 搜索失败：%s", message)
		}
		for _, item := range result.Subtitles {
			hi := item.HearingImpaired
			if hi == nil {
				hi = item.HI
			}
			candidate := Candidate{Metadata: Metadata{SubDL: &SubDLMetadata{Name: item.Name, Author: item.Author, Language: item.Language, Season: item.Season, Episode: item.Episode, EpisodeFrom: item.EpisodeFrom, EpisodeEnd: item.EpisodeEnd, FullSeason: item.FullSeason, HearingImpaired: hi, Forced: item.Forced, AITranslated: item.AITranslated, Releases: item.Releases}}, Provider: "subdl", Resource: item.URL, Name: item.Name, Language: Language(item.Language + " " + item.Name), Release: strings.Join(item.Releases, " · "), URL: item.URL}
			if page, err := url.Parse(item.Page); err == nil {
				candidate.Page = publicURL((&url.URL{Scheme: "https", Host: "subdl.com"}).ResolveReference(page).String())
			}
			if item.Season != nil {
				candidate.Season = *item.Season
			}
			if item.Episode != nil {
				candidate.Episode = *item.Episode
			}
			out = append(out, candidate)
		}
		if page >= result.TotalPages {
			break
		}
	}
	return out, nil
}
