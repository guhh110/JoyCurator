package subtitles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

func (s *Session) Prepare(ctx context.Context, candidate Candidate, progress *ProgressTracker, metadata func(Metadata) error) ([]File, error) {
	defer progress.publish(true)
	progress.stage("resolving", candidate.Name)
	descriptor, err := s.Source.ResolveDownload(ctx, candidate)
	if err != nil {
		return nil, err
	}
	if err = metadata(descriptor.Metadata); err != nil {
		return nil, err
	}
	data, err := download(ctx, s.http, descriptor, progress)
	if err != nil {
		return nil, err
	}
	return Decode(ctx, descriptor.Name, data, progress)
}
func download(ctx context.Context, client *http.Client, descriptor Download, progress *ProgressTracker) ([]byte, error) {
	progress.value.Bytes = 0
	progress.value.TotalBytes = 0
	progress.stage("downloading", descriptor.Name)
	parsed, err := url.Parse(descriptor.URL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return nil, errors.New("字幕下载地址无效")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", descriptor.URL, nil)
	if err != nil {
		return nil, errors.New("字幕下载地址无效")
	}
	req.Header = descriptor.Headers.Clone()
	req.Header.Set("User-Agent", "JoyCurator v1")
	response, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("字幕下载失败")
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return nil, fmt.Errorf("字幕下载失败（HTTP %d）", response.StatusCode)
	}
	if response.ContentLength > 0 && !response.Uncompressed {
		progress.value.TotalBytes = response.ContentLength
	}
	progress.publish(true)
	data, err := io.ReadAll(io.LimitReader(&downloadReader{reader: response.Body, progress: progress, sampled: time.Now()}, 64<<20+1))
	progress.publish(true)
	if err != nil {
		return nil, errors.New("字幕下载内容读取失败")
	}
	if len(data) > 64<<20 {
		return nil, errors.New("字幕包超过 64 MiB")
	}
	return data, nil
}
