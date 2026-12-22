package sqlite

import (
	"fmt"
	"joycurator/internal/infra/subtitles"
	"joycurator/internal/model"
	"joycurator/internal/organizer"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func TestSubtitleIndependentVideoSnapshotsAndBytesSurviveQueueRestart(t *testing.T) {
	root := t.TempDir()
	settings := model.DefaultSettings()
	settings.SourceRoot = filepath.Join(root, "source")
	settings.TargetRoot = filepath.Join(root, "target")
	store, err := Open(root, settings)
	if err != nil {
		t.Fatal(err)
	}
	video := organizer.SubtitleVideoSnapshot{Path: filepath.Join(settings.TargetRoot, "Unknown.mkv"), Identity: "video-identity", Size: 321, MTime: 456}
	run := organizer.Run{ID: "subtitle", Purpose: "subtitle", Mode: "subtitle", State: "queued", Version: 1, SubtitleVideos: []organizer.SubtitleVideoSnapshot{video}, Ops: []organizer.Work{{Owner: video.Path, Operation: organizer.Operation{Kind: "subtitle_download", Content: []byte("original bytes"), Target: video.Path + ".srt", Status: "pending", Subtitle: &organizer.SubtitleSnapshot{Provider: "subdl", Resource: "resource", Filename: "original.chs.srt", Language: "zh-Hans"}}}}}
	if err = store.Enqueue([]organizer.Run{run}); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store, err = Open(root, settings)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	runs, err := store.QueuedRuns()
	if err != nil || len(runs) != 1 || len(runs[0].Mappings) != 0 || len(runs[0].SubtitleVideos) != 1 || runs[0].SubtitleVideos[0] != video || string(runs[0].Ops[0].Content) != "original bytes" || runs[0].Ops[0].Subtitle.Filename != "original.chs.srt" {
		t.Fatal(runs, err)
	}
	mapping, err := store.Mapping(video.Path)
	if err != nil || mapping != nil {
		t.Fatal("subtitle registered media", mapping, err)
	}
	run.State = "completed"
	run.Ops[0].Status = "completed"
	if err = store.SaveCheckpoint(run, []int{0}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err = store.FinishQueued(run); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Run(run.ID)
	if err != nil || loaded.SubtitleVideos[0] != video {
		t.Fatal(loaded, err)
	}
}

func TestSubtitlePoolPersistsSearchesBytesAndManualCleanup(t *testing.T) {
	dir := t.TempDir()
	settings := model.DefaultSettings()
	settings.SourceRoot = filepath.Join(dir, "source")
	settings.TargetRoot = filepath.Join(dir, "target")
	store, err := Open(dir, settings)
	if err != nil {
		t.Fatal(err)
	}
	count := 52
	resource := organizer.SavedSubtitleResource{Key: "credential:resource:0", URL: "/subtitle/1.zip", FileID: 7, View: organizer.SubtitlePoolResource{ID: "resource", Candidate: subtitles.Candidate{ID: "resource", Provider: "subdl", Resource: "upstream", Name: "Show.zip", Release: "BluRay", Language: "zh-Hans", SourceFileCount: &count}, State: "ready", Container: "zip", Progress: &subtitles.Progress{Stage: "ready", Validated: 1, DownloadedBytes: 300, Timings: []subtitles.StageTiming{{Stage: "downloading", DurationMs: 200}}}, Files: []subtitles.File{{ID: "file", Name: "Show.chs.srt", Container: "zip", Language: "zh-Hans", Content: []byte("saved subtitle bytes")}}}}
	search := organizer.SavedSubtitleSearch{View: organizer.SubtitleKeywordSearch{ID: "search", Keyword: "Show", State: "ready", Updated: "2026-01-01", Providers: []string{"subdl"}, Resources: []string{"resource"}, Results: []organizer.SubtitleSearchProvider{{Provider: "subdl", State: "completed", Count: 1}}}, Credentials: []string{"credential"}}
	if err = store.SaveSubtitleSearch(search, []organizer.SavedSubtitleResource{resource}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.subtitleDB.Exec("CREATE TRIGGER reject_file BEFORE INSERT ON files WHEN NEW.id='rejected' BEGIN SELECT RAISE(ABORT,'full'); END"); err != nil {
		t.Fatal(err)
	}
	resource.View.State = "failed"
	resource.View.Files = append(resource.View.Files, subtitles.File{ID: "rejected", Name: "second.srt", Content: []byte("second")})
	if err = store.SaveSubtitleResource(resource); err == nil {
		t.Fatal("partial save succeeded")
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(dir, settings)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	searches, resources, err := store.LoadSubtitlePool()
	if err != nil || len(searches) != 1 || len(resources) != 1 || resources[0].View.State != "ready" || len(resources[0].View.Files) != 1 || string(resources[0].View.Files[0].Content) != "saved subtitle bytes" || resources[0].View.Files[0].Size != 20 || resources[0].View.Candidate.SourceFileCount == nil || *resources[0].View.Candidate.SourceFileCount != 52 || resources[0].URL != "/subtitle/1.zip" || resources[0].FileID != 7 || resources[0].View.Progress.Timings[0].DurationMs != 200 || searches[0].Credentials[0] != "credential" {
		t.Fatal(searches, resources, err)
	}
	if err = store.DeleteSubtitleSearch("search"); err != nil {
		t.Fatal(err)
	}
	searches, resources, err = store.LoadSubtitlePool()
	if err != nil || len(searches) != 0 || len(resources) != 1 {
		t.Fatal(searches, resources, err)
	}
	search.View.ID = "second"
	if err = store.SaveSubtitleSearch(search, nil); err != nil {
		t.Fatal(err)
	}
	if err = store.DeleteSubtitleResource("resource"); err != nil {
		t.Fatal(err)
	}
	searches, resources, err = store.LoadSubtitlePool()
	if err != nil || len(resources) != 0 || len(searches[0].View.Resources) != 0 {
		t.Fatal(searches, resources, err)
	}
	var version int
	if err = store.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 9 {
		t.Fatal(version, err)
	}
	info, err := os.Stat(filepath.Join(dir, "subtitles.db"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
}

func TestSubtitleMetadataRelationalRoundTripAndRollback(t *testing.T) {
	dir := t.TempDir()
	settings := model.DefaultSettings()
	settings.SourceRoot = filepath.Join(dir, "source")
	settings.TargetRoot = filepath.Join(dir, "target")
	store, err := Open(dir, settings)
	if err != nil {
		t.Fatal(err)
	}
	zero := 0
	size := int64(0)
	score := 0.0
	no := false
	yes := true
	cases := []subtitles.Metadata{
		{Assrt: &subtitles.AssrtMetadata{NativeName: "Show", VideoName: "BluRay", Format: "ASS", ReleaseSite: "Group", Uploaded: "2026", Revision: &zero, Score: &score, MachineVote: &zero, Language: "简体", Languages: []string{"chs", "eng"}, Title: "title", PackageName: "show.zip", PackageSize: &size, Views: &zero, Downloads: &zero, Uploader: "up", Producer: "maker", Verifier: "checker", Source: "source", Detailed: true, Files: []subtitles.SourceFile{{Name: "episode.ass", Size: &size}, {Name: "readme.txt"}}}},
		{OpenSubtitles: &subtitles.OpenSubtitlesMetadata{SubtitleID: "subtitle", LegacyID: &zero, Language: "zh-cn", Release: "release", Uploaded: "2026", Downloads: &zero, NewDownloads: &zero, Rating: &score, Votes: &zero, FPS: &score, HD: &no, HearingImpaired: &no, ForeignPartsOnly: &no, Trusted: &yes, AITranslated: &no, MachineTranslated: &no, Comments: "<script>literal</script>", UploaderID: &zero, Uploader: "up", UploaderRank: "rank", Feature: subtitles.Feature{ID: &zero, Type: "episode", Year: &zero, Title: "Show", MovieName: "episode", IMDBID: &zero, TMDBID: &zero, Season: &zero, Episode: &zero, ParentIMDBID: &zero, ParentTMDBID: &zero, ParentID: &zero, ParentTitle: "series"}, Files: []subtitles.SourceFile{{Name: "movie.srt", ID: &zero}}, Links: []subtitles.SourceLink{{Label: "info", URL: "https://example.com"}}}},
		{SubDL: &subtitles.SubDLMetadata{Name: "show.zip", Author: "maker", Language: "Chinese", Season: &zero, Episode: &zero, EpisodeFrom: &zero, EpisodeEnd: &zero, FullSeason: &yes, HearingImpaired: &no, Forced: &no, AITranslated: &no, Releases: []string{"first", "second"}}},
	}
	for i, m := range cases {
		v := organizer.SavedSubtitleResource{Key: fmt.Sprint(i), View: organizer.SubtitlePoolResource{ID: fmt.Sprint(i), DetailState: "ready", Candidate: subtitles.Candidate{Metadata: m}, State: "pending"}}
		if err = store.SaveSubtitleResource(v); err != nil {
			t.Fatal(err)
		}
	}
	store.Close()
	store, err = Open(dir, settings)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, loaded, err := store.LoadSubtitlePool()
	if err != nil || len(loaded) != 3 {
		t.Fatal(loaded, err)
	}
	for _, v := range loaded {
		i, _ := strconv.Atoi(v.View.ID)
		if !reflect.DeepEqual(v.View.Candidate.Metadata, cases[i]) {
			t.Fatalf("metadata %d: %#v != %#v", i, v.View.Candidate.Metadata, cases[i])
		}
	}
	if _, err = store.subtitleDB.Exec("CREATE TRIGGER reject_metadata BEFORE INSERT ON metadata_files BEGIN SELECT RAISE(ABORT,'full'); END"); err != nil {
		t.Fatal(err)
	}
	changed := loaded[0]
	changed.View.DetailState = "failed"
	changed.View.Candidate.Metadata.Assrt.NativeName = "uncommitted"
	if err = store.SaveSubtitleResource(changed); err == nil {
		t.Fatal("accepted partial detail save")
	}
	_, loaded, err = store.LoadSubtitlePool()
	if err != nil || loaded[0].View.Candidate.Metadata.Assrt.NativeName != "Show" || loaded[0].View.DetailState != "ready" {
		t.Fatal(loaded, err)
	}
	if err = store.DeleteSubtitleResource("0"); err != nil {
		t.Fatal(err)
	}
	var count int
	store.subtitleDB.QueryRow("SELECT COUNT(*) FROM metadata_files WHERE resource_id='0'").Scan(&count)
	if count != 0 {
		t.Fatal("metadata orphaned")
	}
}
