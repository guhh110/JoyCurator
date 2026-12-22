package subtitles

import (
	"net/url"
	"strings"
)

type SourceFile struct {
	Name string `json:"name"`
	Size *int64 `json:"size"`
	ID   *int   `json:"id"`
}
type AssrtMetadata struct {
	NativeName  string       `json:"nativeName"`
	VideoName   string       `json:"videoName"`
	Format      string       `json:"format"`
	ReleaseSite string       `json:"releaseSite"`
	Uploaded    string       `json:"uploaded"`
	Revision    *int         `json:"revision"`
	Score       *float64     `json:"score"`
	MachineVote *int         `json:"machineVote"`
	Language    string       `json:"language"`
	Languages   []string     `json:"languages"`
	Title       string       `json:"title"`
	PackageName string       `json:"packageName"`
	PackageSize *int64       `json:"packageSize"`
	Views       *int         `json:"views"`
	Downloads   *int         `json:"downloads"`
	Uploader    string       `json:"uploader"`
	Producer    string       `json:"producer"`
	Verifier    string       `json:"verifier"`
	Source      string       `json:"source"`
	Detailed    bool         `json:"detailed"`
	Files       []SourceFile `json:"files"`
}
type Feature struct {
	ID           *int   `json:"id"`
	Type         string `json:"type"`
	Year         *int   `json:"year"`
	Title        string `json:"title"`
	MovieName    string `json:"movieName"`
	IMDBID       *int   `json:"imdbId"`
	TMDBID       *int   `json:"tmdbId"`
	Season       *int   `json:"season"`
	Episode      *int   `json:"episode"`
	ParentIMDBID *int   `json:"parentImdbId"`
	ParentTMDBID *int   `json:"parentTmdbId"`
	ParentID     *int   `json:"parentId"`
	ParentTitle  string `json:"parentTitle"`
}
type SourceLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}
type OpenSubtitlesMetadata struct {
	SubtitleID        string       `json:"subtitleId"`
	LegacyID          *int         `json:"legacyId"`
	Language          string       `json:"language"`
	Release           string       `json:"release"`
	Uploaded          string       `json:"uploaded"`
	Downloads         *int         `json:"downloads"`
	NewDownloads      *int         `json:"newDownloads"`
	Rating            *float64     `json:"rating"`
	Votes             *int         `json:"votes"`
	FPS               *float64     `json:"fps"`
	HD                *bool        `json:"hd"`
	HearingImpaired   *bool        `json:"hearingImpaired"`
	ForeignPartsOnly  *bool        `json:"foreignPartsOnly"`
	Trusted           *bool        `json:"trusted"`
	AITranslated      *bool        `json:"aiTranslated"`
	MachineTranslated *bool        `json:"machineTranslated"`
	Comments          string       `json:"comments"`
	UploaderID        *int         `json:"uploaderId"`
	Uploader          string       `json:"uploader"`
	UploaderRank      string       `json:"uploaderRank"`
	Feature           Feature      `json:"feature"`
	Files             []SourceFile `json:"files"`
	Links             []SourceLink `json:"links"`
}
type SubDLMetadata struct {
	Name            string   `json:"name"`
	Author          string   `json:"author"`
	Language        string   `json:"language"`
	Season          *int     `json:"season"`
	Episode         *int     `json:"episode"`
	EpisodeFrom     *int     `json:"episodeFrom"`
	EpisodeEnd      *int     `json:"episodeEnd"`
	FullSeason      *bool    `json:"fullSeason"`
	HearingImpaired *bool    `json:"hearingImpaired"`
	Forced          *bool    `json:"forced"`
	AITranslated    *bool    `json:"aiTranslated"`
	Releases        []string `json:"releases"`
}
type Metadata struct {
	Assrt         *AssrtMetadata         `json:"assrt"`
	OpenSubtitles *OpenSubtitlesMetadata `json:"openSubtitles"`
	SubDL         *SubDLMetadata         `json:"subdl"`
}

func publicURL(value string) string {
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return ""
	}
	for key := range u.Query() {
		if key = strings.ToLower(key); key == "api_key" || key == "token" || key == "access_token" || key == "signature" {
			return ""
		}
	}
	return u.String()
}
