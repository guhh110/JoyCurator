package organizer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"joycurator/internal/infra/fsops"
	"joycurator/internal/infra/subtitles"
	"joycurator/internal/matching"
	"joycurator/internal/model"
	"joycurator/internal/trace"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func folderFixture(t *testing.T) (*Service, *memoryRuns, SubtitleFolderTask) {
	t.Helper()
	service, store, _ := executionFixture(t, nil)
	settings, _ := service.settings.Load()
	directory := filepath.Join(settings.TargetRoot, "Show")
	if err := os.Mkdir(directory, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Show.S01E02.mkv", "Show.S01E01.1080p.mkv", "Show.S01E01.720p.mkv", "Show.S01E10.mkv"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("video"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(directory, "Show.S01E02.en.srt"), []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	task, err := service.SubtitleFolderCreate(SubtitleFolderInput{Directory: directory})
	if err != nil {
		t.Fatal(err)
	}
	task = awaitFolder(t, service, task.ID)
	content := []byte("1\n00:00:01,000 --> 00:00:02,000\n字幕\n")
	entry := &subtitlePoolEntry{key: "key", view: SubtitlePoolResource{ID: "resource", Candidate: subtitles.Candidate{ID: "resource", Provider: "subdl", Resource: "season", Name: "Show Season 01.zip"}, State: "ready", Container: "zip", Files: []subtitles.File{{ID: "f1", Name: "Show.S01E01.chs.srt", Language: "zh-Hans", Content: content}, {ID: "f2", Name: "Show.S01E02.chs.srt", Language: "zh-Hans", Content: content}, {ID: "f3", Name: "Show.S01E01.alt.chs.srt", Language: "zh-Hans", Content: content}}}}
	service.subtitles.mu.Lock()
	service.subtitles.resources["resource"] = entry
	service.subtitles.mu.Unlock()
	return service, store, task
}
func awaitFolder(t *testing.T, service *Service, id string) SubtitleFolderTask {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		task, err := service.SubtitleFolderRead(id)
		if err != nil {
			t.Fatal(err)
		}
		if task.State != "scanning" {
			if task.State == "failed" {
				t.Fatal(task.Error)
			}
			return task
		}
		if time.Now().After(deadline) {
			t.Fatal("scan not completed")
		}
		time.Sleep(time.Millisecond)
	}
}
func TestSubtitleFolderNaturalOrderExistingAndIndependentSnapshots(t *testing.T) {
	service, store, task := folderFixture(t)
	if len(task.Videos) != 4 || !strings.Contains(task.Videos[0].Path, "E01.720") || !strings.Contains(task.Videos[2].Path, "E02") || !strings.Contains(task.Videos[3].Path, "E10") {
		t.Fatal(task.Videos)
	}
	if len(task.Videos[2].Existing) != 1 {
		t.Fatal(task.Videos[2])
	}
	for _, video := range task.Videos {
		mapping, err := store.Mapping(video.Path)
		if err != nil || mapping != nil {
			t.Fatal("scan registered media", err)
		}
	}
	view, err := service.SubtitleFolderRead(task.ID)
	if err != nil || view.Current != task.Videos[0].ID {
		t.Fatal(view, err)
	}
	if _, err = service.SubtitleFolderCreate(SubtitleFolderInput{Directory: service.access.Roots[0]}); err == nil {
		t.Fatal("source folder accepted")
	}
}
func TestSubtitlePoolAssignManyFilesReuseAcrossVersionsPreviewExecuteUndo(t *testing.T) {
	service, store, task := folderFixture(t)
	service.runner = func(func(context.Context, string) ([]byte, error)) Runner { return &Engine{FS: service.access} }
	service.factory = func(model.Settings, *trace.Recorder) (matching.Provider, error) {
		t.Error("subtitle queried metadata")
		return nil, errors.New("unexpected")
	}
	first := task.Videos[0]
	var err error
	task, err = service.SubtitleFolderSave(task.ID, first.ID, SubtitleVideoSave{Revision: task.Revision, Files: []string{"f1", "f3"}})
	if err != nil {
		t.Fatal(err)
	}
	if task.Current != task.Videos[1].ID {
		t.Fatal("did not advance", task)
	}
	second := task.Videos[1]
	task, err = service.SubtitleFolderSave(task.ID, second.ID, SubtitleVideoSave{Revision: task.Revision, Files: []string{"f1"}})
	if err != nil {
		t.Fatal(err)
	}
	// Explicit season/episode differences are allowed by manual allocation.
	third := task.Videos[2]
	task, err = service.SubtitleFolderSave(task.ID, third.ID, SubtitleVideoSave{Revision: task.Revision, Files: []string{"f1"}})
	if err != nil {
		t.Fatal(err)
	}
	if err = service.SubtitlePoolRemove("resource"); err == nil {
		t.Fatal("referenced file removed")
	}
	task, err = service.SubtitleFolderPreview(task.ID, task.Revision)
	if err != nil || len(task.Preview.Rows) != 4 || !strings.HasSuffix(task.Preview.Rows[1].Target, ".zh-Hans.2.srt") {
		t.Fatal(task, err)
	}
	preview := task.Preview
	batch, err := service.SubtitleFolderExecute(task.ID, task.Revision)
	if err != nil {
		t.Fatal(err)
	}
	awaitIdle(t, service)
	run, err := service.SubtitleRecord(batch.Runs[0].ID)
	if err != nil || run.State != "completed" || len(run.Mappings) != 0 || len(run.SubtitleVideos) != 3 {
		t.Fatal(run, err)
	}
	for _, row := range preview.Rows {
		content, err := os.ReadFile(row.Target)
		if err != nil || !strings.Contains(string(content), "字幕") {
			t.Fatal(row, err)
		}
		mapping, _ := store.Mapping(row.Source)
		if mapping != nil {
			t.Fatal("execution registered media")
		}
	}
	if err = service.SubtitlePoolRemove("resource"); err != nil {
		t.Fatal("submitted content kept draft reference", err)
	}
	if _, err = service.SubtitleAction(run.ID, "undo"); err != nil {
		t.Fatal(err)
	}
	awaitIdle(t, service)
	for _, row := range preview.Rows {
		if _, err = os.Stat(row.Target); !errors.Is(err, os.ErrNotExist) {
			t.Fatal(row.Target, err)
		}
	}
}
func TestSubtitleFolderStaleDuplicateSkipAndRescan(t *testing.T) {
	service, _, task := folderFixture(t)
	first := task.Videos[0]
	if _, err := service.SubtitleFolderSave(task.ID, first.ID, SubtitleVideoSave{Revision: task.Revision, Files: []string{"f1", "f1"}}); err == nil {
		t.Fatal("duplicate accepted")
	}
	value, err := service.SubtitleFolderSave(task.ID, first.ID, SubtitleVideoSave{Revision: task.Revision, Skip: true})
	if err != nil || !value.Videos[0].Skipped {
		t.Fatal(value, err)
	}
	if _, err = service.SubtitleFolderSave(task.ID, first.ID, SubtitleVideoSave{Revision: task.Revision, Files: []string{"f1"}}); err == nil {
		t.Fatal("stale edit accepted")
	}
	value, err = service.SubtitleFolderSave(task.ID, first.ID, SubtitleVideoSave{Revision: value.Revision, Files: []string{"f1"}})
	if err != nil || value.Videos[0].Skipped {
		t.Fatal(value, err)
	}
	if err = os.WriteFile(first.Path, []byte("changed-video"), 0600); err != nil {
		t.Fatal(err)
	}
	changedPreview, previewErr := service.SubtitleFolderPreview(task.ID, value.Revision)
	if previewErr == nil && len(changedPreview.Preview.Issues) == 0 {
		t.Fatal("changed video preview accepted")
	}
	latest, _ := service.SubtitleFolderRead(task.ID)
	value, err = service.SubtitleFolderRescan(task.ID, latest.Revision)
	if err != nil {
		t.Fatal(err)
	}
	value = awaitFolder(t, service, task.ID)
	if !value.Videos[0].Changed || len(value.Videos[0].Files) != 0 || value.Videos[0].ID != first.ID {
		t.Fatal(value.Videos[0])
	}
	value, err = service.SubtitleFolderSave(task.ID, first.ID, SubtitleVideoSave{Revision: value.Revision, Files: []string{"f1"}})
	if err != nil || value.Videos[0].Changed {
		t.Fatal(value, err)
	}
	if _, err = service.SubtitleFolderPreview(task.ID, value.Revision); err != nil {
		t.Fatal(err)
	}
}
func TestSubtitleDownloadConcurrentDedupAndCredentials(t *testing.T) {
	var count atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count.Add(1) == 1 {
			close(entered)
			<-release
		}
		w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\n字幕\n"))
	}))
	defer server.Close()
	service, _, _ := folderFixture(t)
	service.subtitleFactory = func(source model.SubtitleSource, _ string) (*subtitles.Session, error) {
		return subtitles.Open(source, subtitles.Options{HTTP: server.Client(), Base: server.URL + "/"})
	}
	source := model.SubtitleSource{Provider: "subdl", Key: "key"}
	candidate := subtitles.Candidate{Provider: "subdl", Resource: "resource", Name: "Show.S01E01.chs.srt", URL: server.URL + "/file", Language: "zh-Hans"}
	results := make(chan []subtitles.File, 2)
	for i := 0; i < 2; i++ {
		go func() {
			files, err := service.subtitleDownload(context.Background(), source, "", candidate)
			if err != nil {
				t.Error(err)
			}
			results <- files
		}()
	}
	await(t, entered)
	close(release)
	a, b := <-results, <-results
	if count.Load() != 1 || len(a) != 1 || a[0].ID != b[0].ID {
		t.Fatal(count.Load(), a, b)
	}
	source.Key = "different"
	if _, err := service.subtitleDownload(context.Background(), source, "", candidate); err != nil {
		t.Fatal(err)
	}
	if count.Load() != 2 {
		t.Fatal(count.Load())
	}
	service.subtitles.mu.Lock()
	service.subtitles.bytes = subtitleMemoryLimit
	service.subtitles.mu.Unlock()
	candidate.Resource = "uncached"
	if _, err := service.subtitleDownload(context.Background(), source, "", candidate); err == nil {
		t.Fatal("capacity exceeded")
	}
}
func TestSubtitleReadClaimBlocksVideoWriteAndQueueRetryUsesStoredBytes(t *testing.T) {
	service, _, task := folderFixture(t)
	snapshot := service.subtitles.tasks[task.ID].snapshots[task.Videos[0].ID]
	run := Run{ID: "read", Purpose: "subtitle", SubtitleVideos: []SubtitleVideoSnapshot{snapshot}, Ops: []Work{{Owner: snapshot.Path, Operation: Operation{Kind: "subtitle_download", Target: snapshot.Path + ".srt", Mode: "copy", Status: "pending", Content: []byte("stored")}}}}
	claims := claimsFor(run)
	if claims[pathKey(snapshot.Path)] {
		t.Fatal("video should be read claim")
	}
	service.coordinator.Lock()
	service.coordinator.lanes["organize"].active = &Run{Title: "moving"}
	service.coordinator.lanes["organize"].claims = map[string]bool{pathKey(snapshot.Path): true}
	reason := service.coordinator.conflictLocked("subtitle", claims)
	service.coordinator.lanes["organize"].active = nil
	service.coordinator.Unlock()
	if reason == "" {
		t.Fatal("write did not conflict")
	}
	settings, _ := service.settings.Load()
	run.Version = settings.Version
	run.State = "cancelled"
	if err := service.store.(*memoryRuns).SaveRun(run); err != nil {
		t.Fatal(err)
	}
	service.runner = func(func(context.Context, string) ([]byte, error)) Runner { return &Engine{FS: service.access} }
	if _, err := service.SubtitleAction(run.ID, "retry"); err != nil {
		t.Fatal(err)
	}
	awaitIdle(t, service)
	written, err := os.ReadFile(run.Ops[0].Target)
	if err != nil || string(written) != "stored" {
		t.Fatal(string(written), err)
	}
}
func TestSubtitleNaturalOrdering(t *testing.T) {
	items := []string{"S01E10", "S01E2", "S01E1"}
	slices.SortFunc(items, func(a, b string) int {
		if subtitleNaturalLess(a, b) {
			return -1
		}
		if a == b {
			return 0
		}
		return 1
	})
	if strings.Join(items, ",") != "S01E1,S01E2,S01E10" {
		t.Fatal(items)
	}
}
func TestSubtitleSnapshotIdentity(t *testing.T) {
	service, _, task := folderFixture(t)
	video := task.Videos[0]
	info, _ := os.Stat(video.Path)
	snapshot := service.subtitles.tasks[task.ID].snapshots[video.ID]
	if snapshot.Identity != fsops.Identity(info) {
		t.Fatal(snapshot)
	}
}
func TestSubtitleKeywordSearchCacheAndDownloadsEnterSharedPool(t *testing.T) {
	var requests atomic.Int32
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/subtitles" {
			requests.Add(1)
			if r.URL.Query().Get("film_name") != "Show S01" || r.URL.Query().Get("tmdb_id") != "" {
				t.Error(r.URL)
			}
			json.NewEncoder(w).Encode(struct {
				Status    bool `json:"status"`
				Subtitles []struct {
					Name     string `json:"name"`
					Language string `json:"language"`
					URL      string `json:"url"`
				} `json:"subtitles"`
			}{true, []struct {
				Name     string `json:"name"`
				Language string `json:"language"`
				URL      string `json:"url"`
			}{{"Show.S01E01.chs.srt", "Chinese", server.URL + "/ok"}, {"broken.zip", "Chinese", server.URL + "/bad"}}})
			return
		}
		if r.URL.Path == "/bad" {
			w.WriteHeader(500)
			return
		}
		w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\n字幕\n"))
	}))
	defer server.Close()
	service, _, _ := folderFixture(t)
	defer service.coordinator.Close()
	service.subtitleFactory = func(source model.SubtitleSource, _ string) (*subtitles.Session, error) {
		return subtitles.Open(source, subtitles.Options{HTTP: server.Client(), Base: server.URL + "/api/v1/"})
	}
	settings, _ := service.settings.Load()
	settings.SubtitleSources = []model.SubtitleSource{{Provider: "subdl", Key: "key", Enabled: true}}
	service.settings = fixedSettings{settings}
	input := SubtitleSearchInput{Keyword: "  Show S01  ", Providers: []string{"subdl"}}
	search, err := service.SubtitleKeywordSearch(input)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		pool := service.SubtitlePoolRead()
		index := slices.IndexFunc(pool.Searches, func(job SubtitleKeywordSearch) bool { return job.ID == search.ID })
		if index >= 0 && pool.Searches[index].State == "ready" {
			search = pool.Searches[index]
			break
		}
		time.Sleep(time.Millisecond)
	}
	if search.State != "ready" || len(search.Resources) != 2 || requests.Load() != 2 {
		t.Fatal(search, requests.Load())
	}
	cached, err := service.SubtitleKeywordSearch(input)
	if err != nil || cached.ID != search.ID || requests.Load() != 2 {
		t.Fatal(cached, err)
	}
	if err = service.SubtitlePoolDownload(search.Resources); err != nil {
		t.Fatal(err)
	}
	for time.Now().Before(deadline) {
		pool := service.SubtitlePoolRead()
		active := false
		for _, entry := range pool.Resources {
			if entry.State == "downloading" {
				active = true
			}
		}
		if !active {
			break
		}
		time.Sleep(time.Millisecond)
	}
	pool := service.SubtitlePoolRead()
	ready, failed := 0, 0
	for _, entry := range pool.Resources {
		if entry.State == "ready" {
			ready++
			if entry.ID != "resource" && (len(entry.Files) != 1 || entry.Files[0].Content == nil || entry.Progress == nil || entry.Progress.Stage != "ready" || entry.Progress.Validated != 1 || entry.Progress.DownloadedBytes == 0) {
				t.Fatal(entry)
			}
		}
		if entry.State == "failed" {
			failed++
			if entry.Progress == nil || entry.Progress.Stage != "downloading" {
				t.Fatal(entry)
			}
		}
	}
	if ready != 2 || failed != 1 {
		t.Fatal("fixture ready resource plus new resource and failure", pool.Resources)
	}
	// Returned progress snapshots must not mutate the cached task.
	for _, entry := range pool.Resources {
		if entry.Progress != nil && len(entry.Progress.Timings) > 0 {
			entry.Progress.Timings[0].DurationMs = -1
		}
	}
	for _, entry := range service.SubtitlePoolRead().Resources {
		if entry.Progress != nil && len(entry.Progress.Timings) > 0 && entry.Progress.Timings[0].DurationMs < 0 {
			t.Fatal("progress snapshot shares mutable timing")
		}
	}
	// Search result snapshots never serialize original subtitle bytes.
	raw, _ := json.Marshal(pool)
	if strings.Contains(string(raw), "00:00:01") {
		t.Fatal("raw subtitle returned in DTO")
	}
	if err = service.SubtitlePoolDownload(search.Resources); err != nil {
		t.Fatal(err)
	}
	if _, err = service.SubtitleKeywordSearch(SubtitleSearchInput{Keyword: "Show S01", Providers: input.Providers, Refresh: true}); err != nil {
		t.Fatal(err)
	}
}

func TestSubtitleDetailsSharedTaskCacheAndDownloadEnrichment(t *testing.T) {
	var details, downloads atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/sub/detail" {
			if details.Add(1) == 1 {
				close(entered)
				<-release
			}
			fmt.Fprintf(w, "{\"status\":0,\"sub\":{\"subs\":[{\"id\":12,\"native_name\":\"Show\",\"filename\":\"show.chs.srt\",\"url\":%q,\"producer\":{\"uploader\":\"Author\"},\"filelist\":[{\"f\":\"show.chs.srt\",\"s\":\"42B\"}]}]}}", server.URL+"/file")
			return
		}
		downloads.Add(1)
		w.Write([]byte("1\n00:00:01,000 --> 00:00:02,000\n字幕\n"))
	}))
	defer server.Close()
	service, _, task := folderFixture(t)
	defer service.coordinator.Close()
	source := model.SubtitleSource{Provider: "assrt", Enabled: true, Key: "key"}
	settings, _ := service.settings.Load()
	settings.SubtitleSources = []model.SubtitleSource{source}
	service.settings = fixedSettings{settings}
	service.subtitleFactory = func(source model.SubtitleSource, _ string) (*subtitles.Session, error) {
		return subtitles.Open(source, subtitles.Options{HTTP: server.Client(), Base: server.URL + "/"})
	}
	candidate := subtitles.Candidate{ID: "assrt-resource", Provider: "assrt", Resource: "12", Name: "Show"}
	key := subtitleResourceKey(source, candidate)
	service.subtitles.mu.Lock()
	service.subtitles.resources[candidate.ID] = &subtitlePoolEntry{key: key, source: source, view: SubtitlePoolResource{ID: candidate.ID, Candidate: candidate, State: "pending", Files: []subtitles.File{}}}
	service.subtitles.resourceKeys[key] = candidate.ID
	service.subtitles.mu.Unlock()
	if _, err := service.SubtitleResourceDetails(candidate.ID); err != nil {
		t.Fatal(err)
	}
	await(t, entered)
	if _, err := service.SubtitleResourceDetails(candidate.ID); err != nil {
		t.Fatal(err)
	}
	close(release)
	deadline := time.Now().Add(10 * time.Second)
	for {
		pool := service.SubtitlePoolRead()
		entry := pool.Resources[slices.IndexFunc(pool.Resources, func(r SubtitlePoolResource) bool { return r.ID == candidate.ID })]
		if entry.DetailState == "ready" {
			if entry.State != "pending" || entry.Candidate.Metadata.Assrt.Uploader != "Author" || entry.Candidate.SourceFileCount == nil || *entry.Candidate.SourceFileCount != 1 {
				t.Fatal(entry)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(entry)
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := service.SubtitleResourceDetails(candidate.ID); err != nil {
		t.Fatal(err)
	}
	if details.Load() != 1 || downloads.Load() != 0 {
		t.Fatal(details.Load(), downloads.Load())
	}
	before, _ := service.SubtitleFolderRead(task.ID)
	if err := service.SubtitlePoolDownload([]string{candidate.ID}); err != nil {
		t.Fatal(err)
	}
	for {
		pool := service.SubtitlePoolRead()
		entry := pool.Resources[slices.IndexFunc(pool.Resources, func(r SubtitlePoolResource) bool { return r.ID == candidate.ID })]
		if entry.State == "ready" {
			if !entry.Candidate.Metadata.Assrt.Detailed || len(entry.Files) != 1 {
				t.Fatal(entry)
			}
			break
		}
		if time.Now().After(deadline.Add(4 * time.Second)) {
			t.Fatal(entry)
		}
		time.Sleep(time.Millisecond)
	}
	after, _ := service.SubtitleFolderRead(task.ID)
	if after.Revision != before.Revision || details.Load() != 2 || downloads.Load() != 1 {
		t.Fatal(after, details.Load(), downloads.Load())
	}
}
