package subtitles

import (
	"io"
	"slices"
	"time"
)

type StageTiming struct {
	Stage      string `json:"stage"`
	DurationMs int64  `json:"durationMs"`
}
type Progress struct {
	Stage           string        `json:"stage"`
	File            string        `json:"file"`
	Bytes           int64         `json:"bytes"`
	TotalBytes      int64         `json:"totalBytes"`
	SpeedBps        float64       `json:"speedBps"`
	DownloadedBytes int64         `json:"downloadedBytes"`
	Entries         int           `json:"entries"`
	TotalEntries    int           `json:"totalEntries"`
	ContentBytes    int64         `json:"contentBytes"`
	Validated       int           `json:"validated"`
	Timings         []StageTiming `json:"timings"`
}
type ProgressTracker struct {
	value     Progress
	report    func(Progress)
	started   time.Time
	published time.Time
}

func NewProgress(report func(Progress)) *ProgressTracker {
	return &ProgressTracker{report: report, value: Progress{Timings: []StageTiming{}}}
}
func (p *ProgressTracker) stage(stage, file string) {
	now := time.Now()
	if p.value.Stage != stage {
		if p.value.Stage != "" {
			p.value.Timings[len(p.value.Timings)-1].DurationMs += now.Sub(p.started).Milliseconds()
		}
		index := slices.IndexFunc(p.value.Timings, func(item StageTiming) bool { return item.Stage == stage })
		if index < 0 {
			p.value.Timings = append(p.value.Timings, StageTiming{Stage: stage})
		}
		if index >= 0 {
			item := p.value.Timings[index]
			p.value.Timings = append(slices.Delete(p.value.Timings, index, index+1), item)
		}
		p.started = now
	}
	p.value.Stage = stage
	p.value.File = file
	p.value.SpeedBps = 0
	p.publish(true)
}
func (p *ProgressTracker) publish(force bool) {
	now := time.Now()
	if !force && now.Sub(p.published) < 250*time.Millisecond {
		return
	}
	p.published = now
	if p.report == nil {
		return
	}
	value := p.value
	value.Timings = slices.Clone(value.Timings)
	if len(value.Timings) > 0 {
		value.Timings[len(value.Timings)-1].DurationMs += now.Sub(p.started).Milliseconds()
	}
	p.report(value)
}

type downloadReader struct {
	reader      io.Reader
	progress    *ProgressTracker
	sampled     time.Time
	sampleBytes int64
}

func (r *downloadReader) Read(data []byte) (int, error) {
	n, err := r.reader.Read(data)
	r.progress.value.Bytes += int64(n)
	r.progress.value.DownloadedBytes += int64(n)
	elapsed := time.Since(r.sampled)
	if elapsed >= 250*time.Millisecond || err != nil && n > 0 {
		r.progress.value.SpeedBps = float64(r.progress.value.Bytes-r.sampleBytes) / elapsed.Seconds()
		r.sampled = time.Now()
		r.sampleBytes = r.progress.value.Bytes
	}
	r.progress.publish(err != nil)
	return n, err
}
