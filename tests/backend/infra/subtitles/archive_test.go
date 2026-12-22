package subtitles

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

var subtitleText = []byte("1\n00:00:01,000 --> 00:00:02,000\n测试字幕\n")

func TestZipEnumeratesFilesAndPreservesBytes(t *testing.T) {
	var body bytes.Buffer
	writer := zip.NewWriter(&body)
	for _, name := range []string{"Show.S01E01.chs.srt", "Show.S01E02.chs.srt", "readme.txt"} {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		file.Write(subtitleText)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	files, err := Decode(context.Background(), "season.zip", body.Bytes(), NewProgress(nil))
	if err != nil || len(files) != 2 || files[0].Container != "zip" || files[0].Language != "zh-Hans" || !bytes.Equal(files[0].Content, subtitleText) {
		t.Fatal(files, err)
	}
}
func TestArchiveRejectsPathsAndInvalidContents(t *testing.T) {
	for _, name := range []string{"../outside.srt", "/outside.srt", "C:/outside.srt"} {
		var body bytes.Buffer
		writer := zip.NewWriter(&body)
		file, _ := writer.Create(name)
		file.Write(subtitleText)
		writer.Close()
		if _, err := Decode(context.Background(), "bad.zip", body.Bytes(), NewProgress(nil)); err == nil {
			t.Fatal(name)
		}
	}
	for _, data := range [][]byte{[]byte("<html>download quota exceeded</html>"), []byte("PKbad"), []byte("Rar!bad"), {55, 122, 188, 175, 39, 28}} {
		if _, err := Decode(context.Background(), "file.srt", data, NewProgress(nil)); err == nil {
			t.Fatal("invalid data accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Decode(ctx, "file.srt", subtitleText, NewProgress(nil)); err == nil {
		t.Fatal("cancel ignored")
	}
}
func TestLanguageMarkers(t *testing.T) {
	for input, want := range map[string]string{"zh-cn file.srt": "zh-Hans", "file.chs.eng.ass": "zh-Hans.en", "ZH_BG file.srt": "zh-Hant", "file.zh-Hans.srt": "zh-Hans", "简体双语": "zh-Hans.en", "Chinese": "zh", "unknown": "und"} {
		if got := Language(input); got != want {
			t.Errorf("%s: %s != %s", input, got, want)
		}
	}
}

func TestRARAndSevenZipSubtitleArchives(t *testing.T) {
	for _, name := range []string{"text.rar", "text.7z"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "tests", "backend", "infra", "subtitles", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		files, err := Decode(context.Background(), name, data, NewProgress(nil))
		if err != nil || len(files) != 1 || files[0].Name != "Film.chs.srt" || files[0].Language != "zh-Hans" {
			t.Fatal(files, err)
		}
	}
}

func TestDecodeReportsArchiveAndValidationStages(t *testing.T) {
	for _, name := range []string{"text.rar", "text.7z"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "tests", "backend", "infra", "subtitles", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		updates := []Progress{}
		files, err := Decode(context.Background(), name, data, NewProgress(func(p Progress) { updates = append(updates, p) }))
		if err != nil {
			t.Fatal(err)
		}
		extracted := false
		for _, p := range updates {
			if p.Stage == "extracting" {
				extracted = true
				if name == "text.rar" && p.TotalEntries != 0 {
					t.Fatal("RAR total must stay unknown", p)
				}
			}
		}
		last := updates[len(updates)-1]
		if !extracted || last.Stage != "validating" || last.Entries != len(files) || last.Validated != len(files) || last.ContentBytes != int64(files[0].Size) {
			t.Fatal(updates)
		}
	}
	var body bytes.Buffer
	writer := zip.NewWriter(&body)
	file, _ := writer.Create("invalid.srt")
	file.Write([]byte("not a subtitle"))
	writer.Close()
	last := Progress{}
	_, err := Decode(context.Background(), "bad.zip", body.Bytes(), NewProgress(func(p Progress) { last = p }))
	if err == nil || last.Stage != "validating" || last.Validated != 0 {
		t.Fatal(last, err)
	}
}
