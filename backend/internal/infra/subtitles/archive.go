package subtitles

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"github.com/bodgit/sevenzip"
	"github.com/nwaples/rardecode/v2"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

type File struct {
	Container string `json:"container"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	Language  string `json:"language"`
	Size      int    `json:"size"`
	Content   []byte `json:"-"`
}

func Extension(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if ext == ".srt" || ext == ".ass" || ext == ".ssa" {
		return ext
	}
	return ""
}
func Language(value string) string {
	value = strings.ToLower(value)
	if strings.Contains(value, "繁") || strings.Contains(value, "cht") || strings.Contains(value, "zh-tw") || strings.Contains(value, "zh-hant") || strings.Contains(value, "zh_bg") || strings.Contains(value, "traditional") {
		return "zh-Hant"
	}
	if strings.Contains(value, "简") || strings.Contains(value, "chs") || strings.Contains(value, "zh-cn") || strings.Contains(value, "zh-hans") || strings.Contains(value, "simplified") {
		if strings.Contains(value, "双") || strings.Contains(value, "eng") || strings.Contains(value, ".en") {
			return "zh-Hans.en"
		}
		return "zh-Hans"
	}
	if strings.Contains(value, "双") || strings.Contains(value, "bilingual") {
		return "zh.en"
	}
	if strings.Contains(value, "中") || strings.Contains(value, "chinese") || strings.HasPrefix(value, "zh ") || strings.HasPrefix(value, "ze ") || value == "zh" || value == "ze" {
		return "zh"
	}
	return "und"
}

var srtTime = regexp.MustCompile(`(?m)\d{1,2}:\d{2}:\d{2}[,.]\d{3}\s*-->`)

func textContent(data []byte, ext string) error {
	if len(data) == 0 || bytes.Contains(data, []byte{0}) {
		return errors.New("字幕内容无效")
	}
	if ext == ".srt" && !srtTime.Match(data) {
		return errors.New("SRT 时间轴格式无效")
	}
	if ext != ".srt" && (!bytes.Contains(bytes.ToLower(data), []byte("[events]")) || !bytes.Contains(bytes.ToLower(data), []byte("dialogue:"))) {
		return errors.New("ASS/SSA 内容无效")
	}
	return nil
}
func validateText(data []byte, ext string) error {
	if utf8.Valid(data) {
		return textContent(bytes.TrimPrefix(data, []byte{239, 187, 191}), ext)
	}
	if bytes.HasPrefix(data, []byte{255, 254}) || bytes.HasPrefix(data, []byte{254, 255}) {
		decoded, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(data)
		if err != nil {
			return err
		}
		return textContent(decoded, ext)
	}
	decoded, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data)
	if err == nil && textContent(decoded, ext) == nil {
		return nil
	}
	decoded, err = traditionalchinese.Big5.NewDecoder().Bytes(data)
	if err != nil {
		return err
	}
	return textContent(decoded, ext)
}

type contextReader struct {
	ctx      context.Context
	r        io.Reader
	progress *ProgressTracker
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.r.Read(p)
	r.progress.value.ContentBytes += int64(n)
	r.progress.publish(false)
	return n, err
}
func Decode(ctx context.Context, name string, data []byte, progress *ProgressTracker) ([]File, error) {
	out := []File{}
	container := "single"
	if bytes.HasPrefix(data, []byte("PK")) {
		container = "zip"
	}
	if bytes.HasPrefix(data, []byte("Rar!")) {
		container = "rar"
	}
	if bytes.HasPrefix(data, []byte{55, 122, 188, 175, 39, 28}) {
		container = "7z"
	}
	progress.value.Entries = 0
	progress.value.TotalEntries = 0
	progress.value.ContentBytes = 0
	if container != "single" {
		progress.stage("extracting", name)
	}
	if container == "single" {
		progress.stage("validating", name)
	}
	total := 0
	add := func(name string, mode fs.FileMode, reader io.Reader) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		progress.value.File = name
		progress.publish(false)
		name = strings.ReplaceAll(name, "\\", "/")
		if !fs.ValidPath(name) || strings.Contains(name, ":") {
			return errors.New("字幕包内路径无效")
		}
		if strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(path.Base(name), ".") || !mode.IsRegular() || Extension(name) == "" {
			return nil
		}
		content, err := io.ReadAll(io.LimitReader(contextReader{ctx, reader, progress}, 8<<20+1))
		if err != nil {
			return err
		}
		total += len(content)
		progress.publish(false)
		if len(content) > 8<<20 || total > 64<<20 || len(out) >= 2000 {
			return errors.New("字幕包解压内容超过限制")
		}
		out = append(out, File{Container: container, Name: name, Language: Language(name), Size: len(content), Content: content})
		return nil
	}
	switch {
	case bytes.HasPrefix(data, []byte("PK")):
		archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		if len(archive.File) > 2000 {
			return nil, errors.New("字幕包文件过多")
		}
		progress.value.TotalEntries = len(archive.File)
		for _, file := range archive.File {
			if file.FileInfo().IsDir() {
				progress.value.Entries++
				continue
			}
			reader, err := file.Open()
			if err != nil {
				return nil, err
			}
			err = add(file.Name, file.Mode(), reader)
			reader.Close()
			progress.value.Entries++
			progress.publish(false)
			if err != nil {
				return nil, err
			}
		}
	case bytes.HasPrefix(data, []byte("Rar!")):
		archive, err := rardecode.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		for count := 0; ; count++ {
			file, err := archive.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, err
			}
			if count >= 2000 {
				return nil, errors.New("字幕包文件过多")
			}
			if file.Encrypted || file.HeaderEncrypted {
				return nil, errors.New("不支持加密字幕包")
			}
			if file.IsDir {
				progress.value.Entries++
				continue
			}
			if err = add(file.Name, file.Mode(), archive); err != nil {
				return nil, err
			}
			progress.value.Entries++
			progress.publish(false)
		}
	case bytes.HasPrefix(data, []byte{55, 122, 188, 175, 39, 28}):
		archive, err := sevenzip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		if len(archive.File) > 2000 {
			return nil, errors.New("字幕包文件过多")
		}
		progress.value.TotalEntries = len(archive.File)
		for _, file := range archive.File {
			if file.FileInfo().IsDir() {
				progress.value.Entries++
				continue
			}
			reader, err := file.Open()
			if err != nil {
				return nil, err
			}
			err = add(file.Name, file.Mode(), reader)
			reader.Close()
			progress.value.Entries++
			progress.publish(false)
			if err != nil {
				return nil, err
			}
		}
	default:
		if Extension(name) == "" {
			return nil, errors.New("不支持的字幕或压缩包格式")
		}
		if err := add(path.Base(name), 0, bytes.NewReader(data)); err != nil {
			return nil, err
		}
	}
	progress.value.Entries = 0
	progress.value.TotalEntries = len(out)
	progress.stage("validating", name)
	progress.publish(true)
	for _, file := range out {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		progress.value.File = file.Name
		progress.publish(false)
		if err := validateText(file.Content, Extension(file.Name)); err != nil {
			return nil, err
		}
		progress.value.Entries++
		progress.value.Validated++
		progress.publish(false)
	}
	progress.publish(true)
	if len(out) == 0 {
		return nil, errors.New("没有找到 SRT、ASS 或 SSA 字幕")
	}
	return out, nil
}
