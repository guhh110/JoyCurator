package subtitles

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"joycurator/internal/model"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProviderSearchParametersAndCredentials(t *testing.T) {
	for _, provider := range []string{"assrt", "opensubtitles", "subdl"} {
		t.Run(provider, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if provider == "assrt" {
					if r.Header.Get("Authorization") != "Bearer test-key" || r.URL.Query().Get("q") != "Show S01" {
						t.Error(r.URL, r.Header)
					}
					json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "sub": map[string]interface{}{"subs": []interface{}{map[string]interface{}{"id": 12, "native_name": "Show.S01E01.简体", "videoname": "Show.S01E01.WEB-DL", "filelist": []interface{}{map[string]string{"f": "Show.srt"}, map[string]string{"f": "readme.txt"}}}}}})
					return
				}
				if provider == "opensubtitles" {
					if r.Header.Get("Api-Key") != "test-key" || r.URL.Query().Get("query") != "Show S01" || r.URL.Query().Get("type") != "all" {
						t.Error(r.URL, r.Header)
					}
					w.Write([]byte(`{"data":[{"id":"12","attributes":{"language":"zh-cn","release":"Show.S01E01","files":[{"file_id":44,"file_name":"Show.S01E01.srt"}]}}]}`))
					return
				}
				if r.URL.Query().Get("api_key") != "test-key" || r.URL.Query().Get("languages") != "ZH,ZH_BG" || r.URL.Query().Get("film_name") != "Show S01" || r.URL.Query().Get("tmdb_id") != "" {
					t.Error(r.URL)
				}
				w.Write([]byte(`{"status":true,"subtitles":[{"name":"Show.S01E01.zip","language":"Chinese","url":"/subtitle/12.zip","season":1,"episode":1}]}`))
			}))
			defer server.Close()
			client, err := testClient(model.SubtitleSource{Provider: provider, Key: "test-key"}, server)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Source.Close()

			values, err := client.Source.Search(context.Background(), Query{Type: "tv", Keyword: "Show S01"})
			if err != nil || len(values) != 1 || values[0].Provider != provider {
				t.Fatal(values, err)
			}
			if provider == "assrt" && (values[0].SourceFileCount == nil || *values[0].SourceFileCount != 2) {
				t.Fatal(values)
			}
			if provider == "opensubtitles" && values[0].FileID != 44 {
				t.Fatal(values)
			}
		})
	}
}
func TestProviderFailuresDoNotExposeCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429); w.Write([]byte("test-key")) }))
	defer server.Close()
	client, _ := testClient(model.SubtitleSource{Provider: "subdl", Key: "test-key"}, server)
	defer client.Source.Close()

	_, err := client.Source.Search(context.Background(), Query{Type: "movie", Keyword: "Film"})
	if err == nil || strings.Contains(err.Error(), "test-key") {
		t.Fatal(err)
	}
}
func TestSubDLNoMovieContinuesToTV(t *testing.T) {
	requests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Query().Get("type"))
		if r.URL.Query().Get("type") == "movie" {
			w.Write([]byte(`{"status":false,"error":"can't find movie or tv"}`))
			return
		}
		w.Write([]byte(`{"status":true,"totalPages":1,"subtitles":[{"name":"Mob.Psycho.100.S01.zip","language":"Chinese","url":"/subtitle/1.zip"}]}`))
	}))
	defer server.Close()
	client, _ := testClient(model.SubtitleSource{Provider: "subdl", Key: "key"}, server)
	defer client.Source.Close()

	items, err := client.Source.Search(context.Background(), Query{Keyword: "灵能百分百"})
	if err != nil || len(items) != 1 || strings.Join(requests, ",") != "movie,tv" {
		t.Fatal(items, requests, err)
	}
}
func TestSubDLEmptyAndFailureReasons(t *testing.T) {
	for _, payload := range []string{`{"status":false,"error":"can't find movie or tv"}`, `{"status":false,"error":"Daily Limit","message":"key=test-key user=test-user password=sample-pass"}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(payload)) }))
		client, _ := testClient(model.SubtitleSource{Provider: "subdl", Key: "test-key", Username: "test-user", Password: "sample-pass"}, server)

		items, err := client.Source.Search(context.Background(), Query{Keyword: "missing"})
		client.Source.Close()
		server.Close()
		if strings.Contains(payload, "can't find") {
			if err != nil || len(items) != 0 {
				t.Fatal(items, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "Daily Limit") || strings.Contains(err.Error(), "test-key") || strings.Contains(err.Error(), "test-user") || strings.Contains(err.Error(), "sample-pass") {
			t.Fatal(err)
		}
	}
}
func TestSourceTestDoesNotDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/infos/languages" {
			t.Error(r.URL)
		}
		w.Write([]byte(`{"data":[]}`))
	}))
	defer server.Close()
	client, _ := testClient(model.SubtitleSource{Provider: "opensubtitles", Key: "key"}, server)
	defer client.Source.Close()

	if err := client.Source.Test(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadsResolveFreshLinksAndPreserveSubtitleContent(t *testing.T) {
	for _, provider := range []string{"assrt", "opensubtitles", "subdl"} {
		t.Run(provider, func(t *testing.T) {
			var server *httptest.Server
			downloads := 0
			server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/file.srt" {
					downloads++
					w.Write(subtitleText)
					return
				}
				if provider == "assrt" {
					json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "sub": map[string]interface{}{"subs": []interface{}{map[string]interface{}{"filename": "film.chs.srt", "url": server.URL + "/file.srt", "filelist": []interface{}{map[string]interface{}{"f": "film.chs.srt", "url": server.URL + "/file.srt"}}}}}})
					return
				}
				if provider == "opensubtitles" {
					if r.URL.Path != "/download" {
						t.Error(r.URL)
					}
					var input struct {
						FileID int `json:"file_id"`
					}
					json.NewDecoder(r.Body).Decode(&input)
					if input.FileID != 44 {
						t.Error(input)
					}
					json.NewEncoder(w).Encode(map[string]string{"link": server.URL + "/file.srt", "file_name": "film.chs.srt"})
					return
				}
				t.Error("unexpected API call", r.URL)
			}))
			defer server.Close()
			client, _ := testClient(model.SubtitleSource{Provider: provider, Key: "key"}, server)

			defer client.Source.Close()
			files, err := client.Prepare(context.Background(), Candidate{Resource: "123", FileID: 44, Name: "film.chs.srt", URL: server.URL + "/file.srt"}, NewProgress(nil), func(Metadata) error { return nil })
			if err != nil || len(files) != 1 || string(files[0].Content) != string(subtitleText) || downloads != 1 {
				t.Fatal(files, err, downloads)
			}
		})
	}
}
func TestSearchPagination(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		json.NewEncoder(w).Encode(map[string]interface{}{"total_pages": 2, "data": []interface{}{map[string]interface{}{"id": r.URL.Query().Get("page"), "attributes": map[string]interface{}{"language": "zh-cn", "files": []interface{}{map[string]interface{}{"file_id": requests, "file_name": "film.srt"}}}}}})
	}))
	defer server.Close()
	client, _ := testClient(model.SubtitleSource{Provider: "opensubtitles", Key: "key"}, server)
	defer client.Source.Close()

	values, err := client.Source.Search(context.Background(), Query{Type: "movie", Keyword: "Film"})
	if err != nil || len(values) != 2 || requests != 2 {
		t.Fatal(values, err, requests)
	}
}

func TestDownloadProgressKnownAndUnknownLength(t *testing.T) {
	for _, known := range []bool{true, false} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if known {
				w.Header().Set("Content-Length", fmt.Sprint(len(subtitleText)))
			}
			w.Write(subtitleText[:10])
			w.(http.Flusher).Flush()
			time.Sleep(280 * time.Millisecond)
			w.Write(subtitleText[10:])
		}))
		client, _ := testClient(model.SubtitleSource{Provider: "subdl", Key: "private-key"}, server)
		updates := []Progress{}
		progress := NewProgress(func(p Progress) { updates = append(updates, p) })
		files, err := client.Prepare(context.Background(), Candidate{Name: "film.srt", URL: server.URL + "/file?temporary=private-key"}, progress, func(Metadata) error { return nil })
		client.Source.Close()
		server.Close()
		if err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
		last := updates[len(updates)-1]
		if last.Stage != "validating" || last.Validated != 1 || last.DownloadedBytes != int64(len(subtitleText)) {
			t.Fatal(last)
		}
		foundSpeed := false
		for _, p := range updates {
			if strings.Contains(p.File, "private-key") {
				t.Fatal("link leaked into progress")
			}
			if p.Stage != "downloading" {
				continue
			}
			if known && p.TotalBytes != 0 && p.TotalBytes != int64(len(subtitleText)) {
				t.Fatal(p)
			}
			if !known && p.TotalBytes != 0 {
				t.Fatal("invented total", p)
			}
			if p.Bytes > 0 && p.SpeedBps > 0 {
				foundSpeed = true
			}
		}
		if !foundSpeed {
			t.Fatal("missing measured speed", updates)
		}
	}
}

func TestAssrtDownloadsOriginalArchiveAndDecodesLocally(t *testing.T) {
	var body bytes.Buffer
	writer := zip.NewWriter(&body)
	for _, name := range []string{"S01E01.chs.srt", "S01E02.chs.srt"} {
		file, _ := writer.Create(name)
		file.Write(subtitleText)
	}
	writer.Close()
	requests := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.URL.Path)
		if r.URL.Path == "/sub/detail" {
			json.NewEncoder(w).Encode(map[string]interface{}{"status": 0, "sub": map[string]interface{}{"subs": []interface{}{map[string]interface{}{"filename": "season.zip", "url": "http://" + r.Host + "/original.zip", "filelist": []interface{}{map[string]string{"f": "S01E01.chs.srt", "url": "http://" + r.Host + "/onthefly/first.srt"}}}}}})
			return
		}
		if r.URL.Path != "/original.zip" {
			t.Error("requested online extraction", r.URL.Path)
			w.WriteHeader(493)
			return
		}
		w.Write(body.Bytes())
	}))
	defer server.Close()
	client, _ := testClient(model.SubtitleSource{Provider: "assrt", Key: "key"}, server)
	defer client.Source.Close()

	stages := []string{}
	progress := NewProgress(func(p Progress) {
		if len(stages) == 0 || stages[len(stages)-1] != p.Stage {
			stages = append(stages, p.Stage)
		}
	})
	files, err := client.Prepare(context.Background(), Candidate{Resource: "123", Name: "Show"}, progress, func(Metadata) error { return nil })
	if err != nil || len(files) != 2 || files[0].Container != "zip" || !bytes.Equal(files[1].Content, subtitleText) || strings.Join(requests, ",") != "/sub/detail,/original.zip" || strings.Join(stages, ",") != "resolving,downloading,extracting,validating" {
		t.Fatal(files, requests, stages, err)
	}
}
func TestAssrtSearchDistinguishesMissingAndEmptyFileLists(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("{\"status\":0,\"sub\":{\"subs\":[{\"id\":1},{\"id\":2,\"filelist\":[]}]}}"))
	}))
	defer server.Close()
	client, _ := testClient(model.SubtitleSource{Provider: "assrt", Key: "key"}, server)
	defer client.Source.Close()

	items, err := client.Source.Search(context.Background(), Query{Keyword: "Show"})
	if err != nil || len(items) != 2 || items[0].SourceFileCount != nil || items[1].SourceFileCount == nil || *items[1].SourceFileCount != 0 {
		t.Fatal(items, err)
	}
}

func testClient(source model.SubtitleSource, server *httptest.Server) (*Session, error) {
	return Open(source, Options{HTTP: server.Client(), Base: server.URL + "/"})
}

func TestProviderMetadataKeepsFactsAndExcludesDownloadSecrets(t *testing.T) {
	fixtures := map[string]string{
		"assrt":         "{\"status\":0,\"sub\":{\"subs\":[{\"id\":12,\"native_name\":\"Show\",\"videoname\":\"BluRay\",\"subtype\":\"ASS\",\"release_site\":\"Group\",\"upload_time\":\"2026-01-01\",\"revision\":0,\"vote_score\":0,\"vote_machine_translate\":0,\"lang\":{\"desc\":\"简体\",\"langlist\":{\"chs\":true}},\"filelist\":[{\"f\":\"a.ass\",\"s\":\"0B\",\"url\":\"https://secret/file\"}]}]}}",
		"opensubtitles": "{\"total_pages\":1,\"data\":[{\"id\":\"12\",\"attributes\":{\"subtitle_id\":\"22\",\"release\":\"BluRay\",\"language\":\"zh-cn\",\"upload_date\":\"2026-01-01\",\"download_count\":0,\"ratings\":0,\"votes\":0,\"fps\":23.976,\"hd\":false,\"hearing_impaired\":false,\"foreign_parts_only\":false,\"from_trusted\":true,\"ai_translated\":false,\"machine_translated\":false,\"comments\":\"<b>note</b>\",\"uploader\":{\"uploader_id\":9,\"name\":\"Author\",\"rank\":\"trusted\"},\"feature_details\":{\"title\":\"Show\",\"season_number\":0,\"episode_number\":1,\"tmdb_id\":42},\"related_links\":[{\"label\":\"valid\",\"url\":\"https://example.com/page\"},{\"url\":\"javascript:alert(1)\"},{\"url\":\"https://example.com/?token=secret\"}],\"files\":[{\"file_id\":44,\"file_name\":\"a.srt\"}]}}]}",
		"subdl":         "{\"status\":true,\"subtitles\":[{\"name\":\"Show.zip\",\"url\":\"/secret/archive.zip\",\"subtitlePage\":\"/subtitle/show\",\"language\":\"Chinese\",\"author\":\"Author\",\"season\":0,\"episode\":1,\"episode_from\":1,\"episode_end\":23,\"full_season\":true,\"hi\":false,\"forced\":false,\"ai_translated\":false,\"releases\":[\"BluRay\",\"WEB-DL\"]}]}"}
	for provider, payload := range fixtures {
		t.Run(provider, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(payload)) }))
			defer server.Close()
			client, err := testClient(model.SubtitleSource{Provider: provider, Key: "key"}, server)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Source.Close()
			items, err := client.Source.Search(context.Background(), Query{Keyword: "Show", Type: "tv"})
			if err != nil || len(items) != 1 {
				t.Fatal(items, err)
			}
			m := items[0].Metadata
			raw, _ := json.Marshal(m)
			if strings.Contains(string(raw), "secret") {
				t.Fatal("download secrets leaked", string(raw))
			}
			if a := m.Assrt; a != nil && (a.Revision == nil || *a.Revision != 0 || a.Score == nil || a.MachineVote == nil || a.Files[0].Size == nil || *a.Files[0].Size != 0 || a.Format != "ASS") {
				t.Fatal(a)
			}
			if o := m.OpenSubtitles; o != nil && (o.HD == nil || *o.HD || o.Downloads == nil || o.Rating == nil || o.Feature.Season == nil || *o.Feature.Season != 0 || o.Uploader != "Author" || len(o.Links) != 1 || o.MachineTranslated == nil) {
				t.Fatal(o)
			}
			if s := m.SubDL; s != nil && (s.FullSeason == nil || !*s.FullSeason || s.HearingImpaired == nil || *s.HearingImpaired || s.AITranslated == nil || len(s.Releases) != 2 || s.EpisodeEnd == nil || *s.EpisodeEnd != 23) {
				t.Fatal(s)
			}
		})
	}
}
func TestAssrtDetailsAndDownloadShareDecodedMetadata(t *testing.T) {
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		json.NewEncoder(w).Encode(struct {
			Status int
			Sub    struct{ Subs []assrtItem }
		}{Status: 0, Sub: struct{ Subs []assrtItem }{Subs: []assrtItem{{Name: "Show", Filename: "season.rar", URL: "https://secret/download", Producer: struct {
			Uploader string "json:\"uploader\""
			Producer string "json:\"producer\""
			Verifier string "json:\"verifier\""
			Source   string "json:\"source\""
		}{Uploader: "Author"}}}}})
	}))
	defer server.Close()
	client, _ := testClient(model.SubtitleSource{Provider: "assrt", Key: "key"}, server)
	defer client.Source.Close()
	descriptor, err := client.Source.ResolveDownload(context.Background(), Candidate{Resource: "12"})
	if err != nil || descriptor.Metadata.Assrt == nil || !descriptor.Metadata.Assrt.Detailed || descriptor.Metadata.Assrt.Uploader != "Author" || count != 1 {
		t.Fatal(descriptor.Metadata, count, err)
	}
	raw, _ := json.Marshal(descriptor.Metadata)
	if strings.Contains(string(raw), "secret") {
		t.Fatal(string(raw))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = client.Source.Search(ctx, Query{Keyword: "Show"}); err == nil {
		t.Fatal("cancelled rate wait succeeded")
	}
}

func TestAssrtRealSearchAndDetailFileSizeText(t *testing.T) {
	for _, action := range []string{"search", "detail"} {
		t.Run(action, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "tests", "backend", "infra", "subtitles", "testdata", "assrt-"+action+".json"))
			if err != nil {
				t.Fatal(err)
			}
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests++; w.Write(data) }))
			defer server.Close()
			client, _ := testClient(model.SubtitleSource{Provider: "assrt", Key: "key"}, server)
			defer client.Source.Close()
			if action == "search" {
				items, err := client.Source.Search(context.Background(), Query{Keyword: "灵能百分百"})
				if err != nil || len(items) != 2 || items[0].SourceFileCount == nil || *items[0].SourceFileCount != 2 || items[0].Metadata.Assrt.Files[0].Size == nil || *items[0].Metadata.Assrt.Files[0].Size != 46*1024 {
					t.Fatal(len(items), err)
				}
			}
			if action == "detail" {
				m, err := client.Source.(DetailProvider).Details(context.Background(), Candidate{Resource: "662898"})
				if err != nil || !m.Assrt.Detailed || len(m.Assrt.Files) != 2 || m.Assrt.Files[0].Size == nil || *m.Assrt.Files[0].Size != 46*1024 {
					t.Fatal(m, err)
				}
			}
			if requests != 1 {
				t.Fatal(requests)
			}
		})
	}
}
func TestAssrtFileSizeUnits(t *testing.T) {
	for text, want := range map[string]int64{"0B": 0, "631B": 631, "46KB": 46 * 1024, "1.5MB": 1572864, "2GB": 2 << 30} {
		var size assrtFileSize
		data, _ := json.Marshal(text)
		if err := json.Unmarshal(data, &size); err != nil || int64(size) != want {
			t.Fatal(text, size, err)
		}
	}
	for _, text := range []string{"unknown", "-1KB", "NaNKB", "InfMB"} {
		var size assrtFileSize
		data, _ := json.Marshal(text)
		if json.Unmarshal(data, &size) == nil {
			t.Fatal(text)
		}
	}
}
