package subtitles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type assrtClient struct {
	transport
	key string
}

var assrtRate = struct {
	sync.Mutex
	next time.Time
}{}

func (c *assrtClient) request(ctx context.Context, method, path string, query url.Values, body []byte) ([]byte, error) {
	assrtRate.Lock()
	start := time.Now()
	if assrtRate.next.After(start) {
		start = assrtRate.next
	}
	assrtRate.next = start.Add(3100 * time.Millisecond)
	assrtRate.Unlock()
	timer := time.NewTimer(time.Until(start))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	return c.transport.request(ctx, method, path, query, body, http.Header{"Authorization": {"Bearer " + c.key}})
}
func (c *assrtClient) Test(ctx context.Context) error {
	var result struct{ Status *int }
	data, err := c.request(ctx, "GET", "user/quota", nil, nil)
	if err != nil {
		return err
	}
	if json.Unmarshal(data, &result) != nil {
		return errors.New("Assrt 响应无效")
	}
	if result.Status == nil || *result.Status != 0 {
		return errors.New("Assrt 凭据无效或额度不足")
	}
	return nil
}

type assrtFileSize int64

func (s *assrtFileSize) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return errors.New("Assrt 包内文件大小必须是带单位的文本")
	}
	for _, unit := range []struct {
		suffix     string
		multiplier float64
	}{{"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"B", 1}} {
		if !strings.HasSuffix(text, unit.suffix) {
			continue
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(text, unit.suffix)), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value >= float64(math.MaxInt64)/unit.multiplier {
			return errors.New("Assrt 包内文件大小格式无效")
		}
		*s = assrtFileSize(value * unit.multiplier)
		return nil
	}
	return errors.New("Assrt 包内文件大小单位无效")
}

type assrtItem struct {
	ID          int      `json:"id"`
	Name        string   `json:"native_name"`
	Video       string   `json:"videoname"`
	Format      string   `json:"subtype"`
	ReleaseSite string   `json:"release_site"`
	Uploaded    string   `json:"upload_time"`
	Revision    *int     `json:"revision"`
	Rating      *float64 `json:"vote_score"`
	MachineVote *int     `json:"vote_machine_translate"`
	Title       string   `json:"title"`
	Filename    string   `json:"filename"`
	Size        *int64   `json:"size"`
	Views       *int     `json:"view_count"`
	Downloads   *int     `json:"down_count"`
	URL         string   `json:"url"`
	Lang        struct {
		Desc string          `json:"desc"`
		List map[string]bool `json:"langlist"`
	} `json:"lang"`
	Producer struct {
		Uploader string `json:"uploader"`
		Producer string `json:"producer"`
		Verifier string `json:"verifier"`
		Source   string `json:"source"`
	} `json:"producer"`
	Files []struct {
		Name string         `json:"f"`
		Size *assrtFileSize `json:"s"`
	} `json:"filelist"`
}

func (v assrtItem) metadata(detailed bool) *AssrtMetadata {
	m := &AssrtMetadata{NativeName: v.Name, VideoName: v.Video, Format: v.Format, ReleaseSite: v.ReleaseSite, Uploaded: v.Uploaded, Revision: v.Revision, Score: v.Rating, MachineVote: v.MachineVote, Language: v.Lang.Desc, Title: v.Title, PackageName: v.Filename, PackageSize: v.Size, Views: v.Views, Downloads: v.Downloads, Uploader: v.Producer.Uploader, Producer: v.Producer.Producer, Verifier: v.Producer.Verifier, Source: v.Producer.Source, Detailed: detailed, Files: []SourceFile{}, Languages: []string{}}
	for lang, enabled := range v.Lang.List {
		if enabled {
			m.Languages = append(m.Languages, lang)
		}
	}
	sort.Strings(m.Languages)
	if v.Files == nil {
		m.Files = nil
	}
	for _, f := range v.Files {
		var size *int64
		if f.Size != nil {
			value := int64(*f.Size)
			size = &value
		}
		m.Files = append(m.Files, SourceFile{Name: f.Name, Size: size})
	}
	return m
}
func (c *assrtClient) Search(ctx context.Context, q Query) ([]Candidate, error) {
	out := []Candidate{}
	for page := 0; page < 3; page++ {
		var result struct {
			Status *int `json:"status"`
			Sub    struct {
				Subs []assrtItem `json:"subs"`
			} `json:"sub"`
		}
		data, err := c.request(ctx, "GET", "sub/search", url.Values{"q": {q.Keyword}, "filelist": {"1"}, "cnt": {"15"}, "pos": {strconv.Itoa(page * 15)}}, nil)
		if err != nil {
			return nil, err
		}
		if json.Unmarshal(data, &result) != nil {
			return nil, errors.New("Assrt 搜索响应无效")
		}
		if result.Status == nil || *result.Status != 0 {
			return nil, errors.New("Assrt 搜索失败或额度不足")
		}
		for _, v := range result.Sub.Subs {
			candidate := Candidate{Provider: "assrt", Resource: strconv.Itoa(v.ID), Name: v.Name, Release: v.Video, Language: Language(v.Lang.Desc + " " + v.Name), Page: fmt.Sprintf("https://assrt.net/xml/sub/%d/%d.xml", v.ID, v.ID), Metadata: Metadata{Assrt: v.metadata(false)}}
			if v.Rating != nil {
				candidate.Rating = *v.Rating
			}
			if v.Files != nil {
				n := len(v.Files)
				candidate.SourceFileCount = &n
			}
			out = append(out, candidate)
		}
		if len(result.Sub.Subs) < 15 {
			break
		}
	}
	return out, nil
}
func (c *assrtClient) detail(ctx context.Context, candidate Candidate) (assrtItem, error) {
	var result struct {
		Status *int `json:"status"`
		Sub    struct {
			Subs []assrtItem `json:"subs"`
		} `json:"sub"`
	}
	data, err := c.request(ctx, "GET", "sub/detail", url.Values{"id": {candidate.Resource}}, nil)
	if err != nil {
		return assrtItem{}, err
	}
	if json.Unmarshal(data, &result) != nil {
		return assrtItem{}, errors.New("Assrt 详情响应无效")
	}
	if result.Status == nil || *result.Status != 0 || len(result.Sub.Subs) != 1 {
		return assrtItem{}, errors.New("Assrt 字幕详情不可用")
	}
	return result.Sub.Subs[0], nil
}
func (c *assrtClient) Details(ctx context.Context, candidate Candidate) (Metadata, error) {
	v, err := c.detail(ctx, candidate)
	if err != nil {
		return Metadata{}, err
	}
	return Metadata{Assrt: v.metadata(true)}, nil
}
func (c *assrtClient) ResolveDownload(ctx context.Context, candidate Candidate) (Download, error) {
	v, err := c.detail(ctx, candidate)
	if err != nil {
		return Download{}, err
	}
	return Download{Name: v.Filename, URL: v.URL, Headers: http.Header{}, Metadata: Metadata{Assrt: v.metadata(true)}}, nil
}
