package organizer

import (
	"joycurator/internal/model"
)

type SubtitleVideoSnapshot struct {
	Path     string `json:"path"`
	Identity string `json:"identity"`
	Size     int64  `json:"size"`
	MTime    int64  `json:"mtime"`
}
type Run struct {
	SubtitleVideos []SubtitleVideoSnapshot `json:"subtitleVideos,omitempty"`
	ID             string                  `json:"id"`
	Title          string                  `json:"title"`
	Mode           string                  `json:"mode"`
	State          string                  `json:"state"`
	Created        string                  `json:"created"`
	Error          string                  `json:"error"`
	Completed      int                     `json:"completed"`
	Total          int                     `json:"total"`
	Undo           bool                    `json:"undo"`
	Ops            []Work                  `json:"ops,omitempty"`
	BatchID        string                  `json:"batchId,omitempty"`
	Version        int                     `json:"version,omitempty"`
	RecognitionID  string                  `json:"recognitionId,omitempty"`
	Purpose        string                  `json:"purpose"`
	Mappings       []model.MediaMapping    `json:"mappings,omitempty"`
}

type ScrapePreviewRequest struct {
	Paths       []string `json:"paths"`
	Content     string   `json:"content"`
	OnlyMissing bool     `json:"onlyMissing"`
}

type ScrapeBatchPreviewRequest struct {
	RecognitionID string `json:"recognitionId"`
	Revision      int    `json:"revision"`
	Content       string `json:"content"`
	OnlyMissing   bool   `json:"onlyMissing"`
}

type ScrapePlan struct {
	Posters     []PosterChoice `json:"posters"`
	Groups      []ScrapePlan   `json:"groups,omitempty"`
	Content     string         `json:"content"`
	OnlyMissing bool           `json:"onlyMissing"`
	Skipped     []string       `json:"skipped"`
	ID          string         `json:"id"`
	Title       string         `json:"title"`
	Type        string         `json:"type"`
	TMDBID      int            `json:"tmdbId"`
	Targets     []string       `json:"targets"`
	Artifacts   []string       `json:"artifacts"`
	Issues      []string       `json:"issues"`
	Required    int64          `json:"required"`
}

type PosterChoice struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Targets    []string        `json:"targets"`
	Candidates []model.Artwork `json:"candidates"`
	Selected   string          `json:"selected"`
	Skipped    bool            `json:"skipped"`
}

type PosterSelection struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

type ScrapeExecuteRequest struct {
	ID      string            `json:"id"`
	Posters []PosterSelection `json:"posters"`
}

type Batch struct {
	ID       string `json:"id"`
	Runs     []Run  `json:"runs"`
	Active   bool   `json:"active"`
	State    string `json:"state"`
	Position int    `json:"position"`
}

// RunPage contains summaries; file operations are loaded through Run(id).
type RunPage struct {
	Items []Run `json:"items"`
	Total int   `json:"total"`
	Page  int   `json:"page"`
}

type SubtitleSnapshot struct {
	Provider string `json:"provider"`
	Resource string `json:"resource"`
	Filename string `json:"filename"`
	Language string `json:"language"`
}

// Operation is one file action the organizer knows how to run and reverse.
type Operation struct {
	Subtitle         *SubtitleSnapshot `json:"subtitle,omitempty"`
	ID               int64             `json:"id"`
	Kind             string            `json:"kind"`
	Source           string            `json:"source"`
	Target           string            `json:"target"`
	Mode             string            `json:"mode"`
	Size             int64             `json:"size"`
	MTime            int64             `json:"mtime"`
	Content          []byte            `json:"content,omitempty"`
	URL              string            `json:"url,omitempty"`
	ConvertJPEG      bool              `json:"convertJpeg,omitempty"`
	Status           string            `json:"status"`
	Error            string            `json:"error"`
	DurationMs       *float64          `json:"durationMs"`
	SpeedBps         *float64          `json:"speedBps"`
	Hash             string            `json:"hash"`
	Temp             string            `json:"temp"`
	ReplaceHold      string            `json:"replaceHold,omitempty"`
	RemoveHold       string            `json:"removeHold,omitempty"`
	SourceRemoveHold string            `json:"sourceRemoveHold,omitempty"`
	Identity         string            `json:"identity"`
	SourceIdentity   string            `json:"sourceIdentity"`
	Replace          bool              `json:"replace,omitempty"`
	ReplaceIdentity  string            `json:"replaceIdentity,omitempty"`
	ReplaceSize      int64             `json:"replaceSize,omitempty"`
	ReplaceMTime     int64             `json:"replaceMtime,omitempty"`
	Undo             *Operation        `json:"undo,omitempty"`
}

type Work struct {
	Operation
	Owner  string   `json:"owner"`
	Owners []string `json:"owners,omitempty"`
	Reused bool     `json:"reused,omitempty"`
}

type LaneStatus struct {
	Current       *Run   `json:"current"`
	Queued        int    `json:"queued"`
	QueuedBatches int    `json:"queuedBatches"`
	WaitReason    string `json:"waitReason"`
}
type QueueStatus struct {
	Revision    int64      `json:"revision"`
	Recognizing bool       `json:"recognizing"`
	Active      bool       `json:"active"`
	Organize    LaneStatus `json:"organize"`
	Subtitle    LaneStatus `json:"subtitle"`
	Scrape      LaneStatus `json:"scrape"`
}
type BatchPage struct {
	Items []Batch `json:"items"`
	Total int     `json:"total"`
	Page  int     `json:"page"`
}

// RunFilter applies to summaries before pagination.
type RunFilter struct {
	Search string
	State  string
}
