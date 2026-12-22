package app

import (
	"joycurator/internal/organizer"
	"net/http"
	"strconv"
)

func subtitleRoutes(a Dependencies, add func(string, endpoint)) {
	add("POST /api/subtitles/providers/{provider}/test", func(w http.ResponseWriter, r *http.Request) error {
		var input struct {
			SubtitleSourceUpdate
			ProxyURL string `json:"proxyURL"`
		}
		if err := read(r, &input); err != nil {
			return err
		}
		return respond(w, map[string]bool{"ok": true}, a.Config.TestSubtitleSource(r.Context(), r.PathValue("provider"), input.ProxyURL, input.SubtitleSourceUpdate))
	})
	add("GET /api/subtitles/pool", func(w http.ResponseWriter, r *http.Request) error {
		return respond(w, a.Organizer.SubtitlePoolRead(), nil)
	})
	add("POST /api/subtitles/searches", func(w http.ResponseWriter, r *http.Request) error {
		var input organizer.SubtitleSearchInput
		if err := read(r, &input); err != nil {
			return err
		}
		value, err := a.Organizer.SubtitleKeywordSearch(input)
		return respond(w, value, err)
	})
	add("DELETE /api/subtitles/searches/{id}", func(w http.ResponseWriter, r *http.Request) error {
		return respond(w, map[string]bool{"ok": true}, a.Organizer.SubtitleSearchDelete(r.PathValue("id")))
	})
	add("POST /api/subtitles/pool/download", func(w http.ResponseWriter, r *http.Request) error {
		var input struct{ Resources []string }
		if err := read(r, &input); err != nil {
			return err
		}
		return respond(w, map[string]bool{"ok": true}, a.Organizer.SubtitlePoolDownload(input.Resources))
	})
	add("POST /api/subtitles/pool/{id}/details", func(w http.ResponseWriter, r *http.Request) error {
		value, err := a.Organizer.SubtitleResourceDetails(r.PathValue("id"))
		return respond(w, value, err)
	})
	add("DELETE /api/subtitles/pool/{id}", func(w http.ResponseWriter, r *http.Request) error {
		return respond(w, map[string]bool{"ok": true}, a.Organizer.SubtitlePoolRemove(r.PathValue("id")))
	})
	add("GET /api/subtitles/folders", func(w http.ResponseWriter, r *http.Request) error {
		return respond(w, a.Organizer.SubtitleFolders(), nil)
	})
	add("POST /api/subtitles/folders", func(w http.ResponseWriter, r *http.Request) error {
		var input organizer.SubtitleFolderInput
		if err := read(r, &input); err != nil {
			return err
		}
		value, err := a.Organizer.SubtitleFolderCreate(input)
		return respond(w, value, err)
	})
	add("GET /api/subtitles/folders/{id}", func(w http.ResponseWriter, r *http.Request) error {
		value, err := a.Organizer.SubtitleFolderRead(r.PathValue("id"))
		return respond(w, value, err)
	})
	add("DELETE /api/subtitles/folders/{id}", func(w http.ResponseWriter, r *http.Request) error {
		return respond(w, map[string]bool{"ok": true}, a.Organizer.SubtitleFolderDelete(r.PathValue("id")))
	})
	add("PUT /api/subtitles/folders/{id}/current", func(w http.ResponseWriter, r *http.Request) error {
		var input organizer.SubtitleFolderEdit
		if err := read(r, &input); err != nil {
			return err
		}
		value, err := a.Organizer.SubtitleFolderNavigate(r.PathValue("id"), input)
		return respond(w, value, err)
	})
	add("PUT /api/subtitles/folders/{id}/videos/{video}", func(w http.ResponseWriter, r *http.Request) error {
		var input organizer.SubtitleVideoSave
		if err := read(r, &input); err != nil {
			return err
		}
		value, err := a.Organizer.SubtitleFolderSave(r.PathValue("id"), r.PathValue("video"), input)
		return respond(w, value, err)
	})
	for _, action := range []string{"rescan", "preview", "back", "execute"} {
		add("POST /api/subtitles/folders/{id}/"+action, func(w http.ResponseWriter, r *http.Request) error {
			var input struct{ Revision int }
			if err := read(r, &input); err != nil {
				return err
			}
			id := r.PathValue("id")
			if action == "execute" {
				value, err := a.Organizer.SubtitleFolderExecute(id, input.Revision)
				return respond(w, value, err)
			}
			if action == "rescan" {
				value, err := a.Organizer.SubtitleFolderRescan(id, input.Revision)
				return respond(w, value, err)
			}
			if action == "back" {
				value, err := a.Organizer.SubtitleFolderBack(id, input.Revision)
				return respond(w, value, err)
			}
			value, err := a.Organizer.SubtitleFolderPreview(id, input.Revision)
			return respond(w, value, err)
		})
	}
	add("GET /api/subtitles/runs", func(w http.ResponseWriter, r *http.Request) error {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		value, err := a.Organizer.SubtitleRecords(page, organizer.RunFilter{Search: r.URL.Query().Get("search"), State: r.URL.Query().Get("state")})
		return respond(w, value, err)
	})
	add("GET /api/subtitles/runs/{id}", func(w http.ResponseWriter, r *http.Request) error {
		value, err := a.Organizer.SubtitleRecord(r.PathValue("id"))
		return respond(w, value, err)
	})
	for _, action := range []string{"retry", "undo", "cancel"} {
		add("POST /api/subtitles/runs/{id}/"+action, func(w http.ResponseWriter, r *http.Request) error {
			value, err := a.Organizer.SubtitleAction(r.PathValue("id"), action)
			return respond(w, value, err)
		})
	}
}
