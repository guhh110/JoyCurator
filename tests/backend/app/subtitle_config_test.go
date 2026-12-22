package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"joycurator/internal/infra/subtitles"
	"joycurator/internal/model"
	"joycurator/internal/organizer"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSubtitleConfigPreservesAndClearsSecrets(t *testing.T) {
	a, _ := fixture(t)
	old, err := a.dependencies.Config.Load()
	if err != nil {
		t.Fatal(err)
	}
	key, password := "secret-key", "secret-password"
	update := ConfigUpdate{Settings: old, SubtitleSources: []SubtitleSourceUpdate{{Provider: "opensubtitles", Enabled: true, Key: &key, Username: "user", Password: &password}}}
	if err = a.dependencies.Config.Update(update); err != nil {
		t.Fatal(err)
	}
	view, err := a.dependencies.Config.View()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), key) || strings.Contains(string(raw), password) || !strings.Contains(string(raw), "hasKey") {
		t.Fatal(string(raw))
	}
	saved, err := a.dependencies.Config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if err = a.dependencies.Config.Update(ConfigUpdate{Settings: saved, SubtitleSources: []SubtitleSourceUpdate{{Provider: "opensubtitles", Enabled: false, Username: "user"}}}); err != nil {
		t.Fatal(err)
	}
	saved, err = a.dependencies.Config.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range saved.SubtitleSources {
		if source.Provider == "opensubtitles" && (source.Key != key || source.Password != password || source.Enabled) {
			t.Fatal(source.Provider)
		}
	}
	empty := ""
	if err = a.dependencies.Config.Update(ConfigUpdate{Settings: saved, SubtitleSources: []SubtitleSourceUpdate{{Provider: "opensubtitles", Key: &empty, Password: &empty}}}); err != nil {
		t.Fatal(err)
	}
	saved, err = a.dependencies.Config.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range saved.SubtitleSources {
		if source.Provider == "opensubtitles" && (source.Key != "" || source.Password != "" || source.Username != "") {
			t.Fatal("credentials not cleared")
		}
	}
}
func TestSubtitleSourceValidation(t *testing.T) {
	sources := model.DefaultSettings().SubtitleSources
	key := "key"
	for _, updates := range [][]SubtitleSourceUpdate{
		{{Provider: "assrt", Enabled: true}},
		{{Provider: "missing", Key: &key}},
		{{Provider: "opensubtitles", Username: "user", Key: &key}},
		{{Provider: "subdl"}, {Provider: "subdl"}},
	} {
		if _, err := mergeSubtitleSources(sources, updates); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
}

func TestSubtitleFolderReadsUnregisteredTargetWithoutConfirmation(t *testing.T) {
	a, root, _ := directoryFixture(t)
	path := targetVideo(t, root, "FilmA (2024)/FilmA.mkv")
	task, err := a.dependencies.Organizer.SubtitleFolderCreate(organizer.SubtitleFolderInput{Directory: filepath.Dir(path)})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for task.State == "scanning" && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		task, err = a.dependencies.Organizer.SubtitleFolderRead(task.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	if task.State != "ready" || len(task.Videos) != 1 || task.Videos[0].Path != path {
		t.Fatal(task)
	}
	mapping, err := a.store.Mapping(path)
	if err != nil || mapping != nil {
		t.Fatal("subtitle scan registered media", mapping, err)
	}
}

func TestSubtitlePoolRestoresAcrossAppRestartWithoutRequests(t *testing.T) {
	a, root := fixture(t)
	settings, err := a.dependencies.Config.Load()
	if err != nil {
		t.Fatal(err)
	}
	key := "saved-key"
	settings.SubtitleSources = []model.SubtitleSource{{Provider: "subdl", Key: key, Enabled: true}, {Provider: "assrt"}, {Provider: "opensubtitles"}}
	if err = a.store.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal([]string{"subdl", key, "", ""})
	credential := fmt.Sprintf("%x", sha256.Sum256(raw))
	resource := organizer.SavedSubtitleResource{Key: credential + ":source:9", FileID: 9, URL: "https://dl.subdl.com/file.zip", View: organizer.SubtitlePoolResource{ID: "saved-resource", State: "ready", Container: "single", Candidate: subtitles.Candidate{ID: "saved-resource", Provider: "subdl", Resource: "source", Name: "Show.srt"}, Files: []subtitles.File{{ID: "saved-file", Name: "Show.srt", Content: []byte("persisted"), Language: "zh-Hans", Container: "single"}}, Progress: &subtitles.Progress{Stage: "ready"}}}
	search := organizer.SavedSubtitleSearch{View: organizer.SubtitleKeywordSearch{ID: "saved-search", Keyword: "Show", Providers: []string{"subdl"}, State: "ready", Resources: []string{"saved-resource"}}, Credentials: []string{credential}}
	if err = a.store.SaveSubtitleSearch(search, []organizer.SavedSubtitleResource{resource}); err != nil {
		t.Fatal(err)
	}
	interrupted := resource
	interrupted.View.ID = "interrupted"
	interrupted.Key = "different"
	interrupted.View.State = "downloading"
	interrupted.View.Files = []subtitles.File{}
	interrupted.View.Progress = &subtitles.Progress{Stage: "extracting", SpeedBps: 200, Timings: []subtitles.StageTiming{}}
	if err = a.store.SaveSubtitleResource(interrupted); err != nil {
		t.Fatal(err)
	}
	pending := search
	pending.View.ID = "pending"
	pending.View.State = "searching"
	pending.View.Resources = []string{}
	pending.View.Results = []organizer.SubtitleSearchProvider{}
	if err = a.store.SaveSubtitleSearch(pending, nil); err != nil {
		t.Fatal(err)
	}
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := Open(filepath.Join(filepath.Dir(root), "data"), settings.SourceRoot, settings.TargetRoot, false)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	pool := next.dependencies.Organizer.SubtitlePoolRead()
	if len(pool.Resources) != 2 || pool.UsedBytes != 9 {
		t.Fatal(pool)
	}
	for _, r := range pool.Resources {
		if r.ID == "interrupted" && (r.State != "interrupted" || r.Progress.SpeedBps != 0) {
			t.Fatal(r)
		}
	}
	for _, s := range pool.Searches {
		if s.ID == "pending" && (s.State != "interrupted" || s.Results[0].State != "interrupted") {
			t.Fatal(s)
		}
	}
	cached, err := next.dependencies.Organizer.SubtitleKeywordSearch(organizer.SubtitleSearchInput{Keyword: "Show", Providers: []string{"subdl"}})
	if err != nil || (cached.ID != "saved-search" && cached.ID != "pending") {
		t.Fatal(cached, err)
	}
	if err = next.dependencies.Organizer.SubtitlePoolDownload([]string{"saved-resource"}); err != nil {
		t.Fatal(err)
	}
	pool = next.dependencies.Organizer.SubtitlePoolRead()
	for _, r := range pool.Resources {
		if r.ID == "saved-resource" && r.State != "ready" {
			t.Fatal(r)
		}
	}
	if err = next.dependencies.Organizer.SubtitleSearchDelete("saved-search"); err != nil {
		t.Fatal(err)
	}
	if len(next.dependencies.Organizer.SubtitlePoolRead().Resources) != 2 {
		t.Fatal("deleting search removed content")
	}
}
