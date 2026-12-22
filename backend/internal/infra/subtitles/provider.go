package subtitles

import (
	"context"
	"errors"
	"joycurator/internal/model"
	"net/http"
)

type Candidate struct {
	Metadata        Metadata `json:"metadata"`
	SourceFileCount *int     `json:"sourceFileCount"`
	ID              string   `json:"id"`
	Provider        string   `json:"provider"`
	Resource        string   `json:"resource"`
	Name            string   `json:"name"`
	Language        string   `json:"language"`
	Release         string   `json:"release"`
	Page            string   `json:"page"`
	Downloads       int      `json:"downloads"`
	Rating          float64  `json:"rating"`
	Season          int      `json:"season"`
	Episode         int      `json:"episode"`
	URL             string   `json:"-"`
	FileID          int      `json:"-"`
}
type Query struct {
	Keyword string
	Type    string
}

type Download struct {
	Metadata Metadata
	Name     string
	URL      string
	Headers  http.Header
}
type DetailProvider interface {
	Details(context.Context, Candidate) (Metadata, error)
}
type Provider interface {
	Search(context.Context, Query) ([]Candidate, error)
	ResolveDownload(context.Context, Candidate) (Download, error)
	Test(context.Context) error
	Close()
}
type Options struct {
	HTTP *http.Client
	Base string
}
type Session struct {
	Source Provider
	http   *http.Client
}
type Factory func(model.SubtitleSource, string) (*Session, error)

func Connect(source model.SubtitleSource, proxy string) (*Session, error) {
	httpClient, err := newHTTP(proxy)
	if err != nil {
		return nil, err
	}
	session, err := Open(source, Options{HTTP: httpClient})
	if err != nil {
		httpClient.CloseIdleConnections()
	}
	return session, err
}
func Open(source model.SubtitleSource, options Options) (*Session, error) {
	base := options.Base
	switch source.Provider {
	case "assrt":
		if base == "" {
			base = "https://api.assrt.net/v1/"
		}
		return &Session{Source: &assrtClient{transport: transport{http: options.HTTP, base: base}, key: source.Key}, http: options.HTTP}, nil
	case "opensubtitles":
		if base == "" {
			base = "https://api.opensubtitles.com/api/v1/"
		}
		return &Session{Source: &openSubtitlesClient{transport: transport{http: options.HTTP, base: base}, source: source}, http: options.HTTP}, nil
	case "subdl":
		if base == "" {
			base = "https://api.subdl.com/api/v1/"
		}
		return &Session{Source: &subdlClient{transport: transport{http: options.HTTP, base: base}, source: source}, http: options.HTTP}, nil
	}
	return nil, errors.New("字幕源无效")
}
