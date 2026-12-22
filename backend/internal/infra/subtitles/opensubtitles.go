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
)

type openSubtitlesClient struct {
	transport
	source model.SubtitleSource
	token  string
}

func (c *openSubtitlesClient) request(ctx context.Context, method, path string, query url.Values, body []byte) ([]byte, error) {
	headers := http.Header{"Api-Key": {c.source.Key}}
	if c.token != "" {
		headers.Set("Authorization", "Bearer "+c.token)
	}
	return c.transport.request(ctx, method, path, query, body, headers)
}
func (c *openSubtitlesClient) login(ctx context.Context) error {
	if c.source.Username == "" || c.token != "" {
		return nil
	}
	var result struct {
		Token string `json:"token"`
	}
	payload, err := json.Marshal(struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{c.source.Username, c.source.Password})
	if err != nil {
		return err
	}
	data, err := c.request(ctx, "POST", "login", nil, payload)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &result); err != nil {
		return errors.New("OpenSubtitles 登录响应无效")
	}
	if result.Token == "" {
		return errors.New("OpenSubtitles 登录失败")
	}
	c.token = result.Token
	return nil
}

func (c *openSubtitlesClient) Test(ctx context.Context) error {
	if err := c.login(ctx); err != nil {
		return err
	}
	path := "infos/languages"
	if c.token != "" {
		path = "infos/user"
	}
	data, err := c.request(ctx, "GET", path, nil, nil)
	if err != nil {
		return err
	}
	if !json.Valid(data) {
		return errors.New("OpenSubtitles 响应无效")
	}
	return nil
}
func (c *openSubtitlesClient) Search(ctx context.Context, q Query) ([]Candidate, error) {
	params := url.Values{"languages": {"zh-cn,zh-tw,ze"}, "type": {"all"}, "query": {q.Keyword}, "page": {"1"}, "machine_translated": {"exclude"}, "foreign_parts_only": {"exclude"}}
	var result struct {
		TotalPages int `json:"total_pages"`
		Data       []struct {
			ID         string         `json:"id"`
			Attributes openAttributes `json:"attributes"`
		} `json:"data"`
	}
	out := []Candidate{}
	for page := 1; page <= 3; page++ {
		params.Set("page", strconv.Itoa(page))
		data, err := c.request(ctx, "GET", "subtitles", params, nil)
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &result); err != nil {
			return nil, fmt.Errorf("%s 搜索响应无效", "opensubtitles")
		}
		for _, item := range result.Data {
			for _, file := range item.Attributes.Files {
				m := item.Attributes.metadata()
				candidate := Candidate{Metadata: Metadata{OpenSubtitles: m}, Provider: "opensubtitles", Resource: item.ID, Name: file.Name, Language: Language(item.Attributes.Language + " " + file.Name), Release: item.Attributes.Release, Page: publicURL(item.Attributes.URL), FileID: file.ID}
				if m.Downloads != nil {
					candidate.Downloads = *m.Downloads
				}
				if m.Rating != nil {
					candidate.Rating = *m.Rating
				}
				if m.Feature.Season != nil {
					candidate.Season = *m.Feature.Season
				}
				if m.Feature.Episode != nil {
					candidate.Episode = *m.Feature.Episode
				}
				out = append(out, candidate)
			}
		}
		if page >= result.TotalPages {
			break
		}
	}
	return out, nil
}

func (c *openSubtitlesClient) ResolveDownload(ctx context.Context, candidate Candidate) (Download, error) {
	if err := c.login(ctx); err != nil {
		return Download{}, err
	}
	var result struct {
		Link string `json:"link"`
		Name string `json:"file_name"`
	}
	payload, err := json.Marshal(struct {
		FileID int `json:"file_id"`
	}{candidate.FileID})
	if err != nil {
		return Download{}, err
	}
	data, err := c.request(ctx, "POST", "download", nil, payload)
	if err != nil {
		return Download{}, err
	}
	if err = json.Unmarshal(data, &result); err != nil {
		return Download{}, errors.New("OpenSubtitles 下载响应无效")
	}
	return Download{Name: result.Name, URL: result.Link, Headers: http.Header{}}, nil
}

type openAttributes struct {
	Language          string   `json:"language"`
	Release           string   `json:"release"`
	URL               string   `json:"url"`
	SubtitleID        string   `json:"subtitle_id"`
	LegacyID          *int     `json:"legacy_subtitle_id"`
	Uploaded          string   `json:"upload_date"`
	Downloads         *int     `json:"download_count"`
	NewDownloads      *int     `json:"new_download_count"`
	Rating            *float64 `json:"ratings"`
	Votes             *int     `json:"votes"`
	FPS               *float64 `json:"fps"`
	HD                *bool    `json:"hd"`
	HearingImpaired   *bool    `json:"hearing_impaired"`
	ForeignPartsOnly  *bool    `json:"foreign_parts_only"`
	Trusted           *bool    `json:"from_trusted"`
	AITranslated      *bool    `json:"ai_translated"`
	MachineTranslated *bool    `json:"machine_translated"`
	Comments          string   `json:"comments"`
	Uploader          struct {
		ID   *int   `json:"uploader_id"`
		Name string `json:"name"`
		Rank string `json:"rank"`
	} `json:"uploader"`
	Feature struct {
		ID           *int   `json:"feature_id"`
		Type         string `json:"feature_type"`
		Year         *int   `json:"year"`
		Title        string `json:"title"`
		MovieName    string `json:"movie_name"`
		IMDBID       *int   `json:"imdb_id"`
		TMDBID       *int   `json:"tmdb_id"`
		Season       *int   `json:"season_number"`
		Episode      *int   `json:"episode_number"`
		ParentIMDBID *int   `json:"parent_imdb_id"`
		ParentTMDBID *int   `json:"parent_tmdb_id"`
		ParentID     *int   `json:"parent_feature_id"`
		ParentTitle  string `json:"parent_title"`
	} `json:"feature_details"`
	Files []struct {
		ID   int    `json:"file_id"`
		Name string `json:"file_name"`
	} `json:"files"`
	Links []struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	} `json:"related_links"`
}

func (v openAttributes) metadata() *OpenSubtitlesMetadata {
	m := &OpenSubtitlesMetadata{SubtitleID: v.SubtitleID, LegacyID: v.LegacyID, Language: v.Language, Release: v.Release, Uploaded: v.Uploaded, Downloads: v.Downloads, NewDownloads: v.NewDownloads, Rating: v.Rating, Votes: v.Votes, FPS: v.FPS, HD: v.HD, HearingImpaired: v.HearingImpaired, ForeignPartsOnly: v.ForeignPartsOnly, Trusted: v.Trusted, AITranslated: v.AITranslated, MachineTranslated: v.MachineTranslated, Comments: v.Comments, UploaderID: v.Uploader.ID, Uploader: v.Uploader.Name, UploaderRank: v.Uploader.Rank, Feature: Feature{ID: v.Feature.ID, Type: v.Feature.Type, Year: v.Feature.Year, Title: v.Feature.Title, MovieName: v.Feature.MovieName, IMDBID: v.Feature.IMDBID, TMDBID: v.Feature.TMDBID, Season: v.Feature.Season, Episode: v.Feature.Episode, ParentIMDBID: v.Feature.ParentIMDBID, ParentTMDBID: v.Feature.ParentTMDBID, ParentID: v.Feature.ParentID, ParentTitle: v.Feature.ParentTitle}, Files: []SourceFile{}, Links: []SourceLink{}}
	for _, f := range v.Files {
		id := f.ID
		m.Files = append(m.Files, SourceFile{Name: f.Name, ID: &id})
	}
	for _, link := range v.Links {
		if address := publicURL(link.URL); address != "" {
			m.Links = append(m.Links, SourceLink{Label: link.Label, URL: address})
		}
	}
	return m
}
