package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"joycurator/internal/infra/subtitles"
	"joycurator/internal/organizer"
	"os"
	"path/filepath"
	"strings"
)

const subtitleSchema = `CREATE TABLE searches(id TEXT PRIMARY KEY,keyword TEXT NOT NULL,state TEXT NOT NULL,updated TEXT NOT NULL);
CREATE TABLE search_sources(search_id TEXT NOT NULL REFERENCES searches(id) ON DELETE CASCADE,position INTEGER NOT NULL,provider TEXT NOT NULL,credential TEXT NOT NULL,state TEXT NOT NULL,count INTEGER NOT NULL,error TEXT NOT NULL,PRIMARY KEY(search_id,position));
CREATE TABLE resources(id TEXT PRIMARY KEY,resource_key TEXT NOT NULL UNIQUE,provider TEXT NOT NULL,resource TEXT NOT NULL,name TEXT NOT NULL,language TEXT NOT NULL,release TEXT NOT NULL,page TEXT NOT NULL,downloads INTEGER NOT NULL,rating REAL NOT NULL,season INTEGER NOT NULL,episode INTEGER NOT NULL,url TEXT NOT NULL,file_id INTEGER NOT NULL,state TEXT NOT NULL,container TEXT NOT NULL,error TEXT NOT NULL,stage TEXT NOT NULL,current_file TEXT NOT NULL,bytes INTEGER NOT NULL,total_bytes INTEGER NOT NULL,speed REAL NOT NULL,downloaded_bytes INTEGER NOT NULL,entries INTEGER NOT NULL,total_entries INTEGER NOT NULL,content_bytes INTEGER NOT NULL,validated INTEGER NOT NULL);
CREATE TABLE search_resources(search_id TEXT NOT NULL REFERENCES searches(id) ON DELETE CASCADE,position INTEGER NOT NULL,resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,PRIMARY KEY(search_id,position));
CREATE TABLE files(id TEXT PRIMARY KEY,resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,position INTEGER NOT NULL,name TEXT NOT NULL,language TEXT NOT NULL,container TEXT NOT NULL,content BLOB NOT NULL,UNIQUE(resource_id,position));
CREATE TABLE resource_inventory(resource_id TEXT PRIMARY KEY REFERENCES resources(id) ON DELETE CASCADE,file_count INTEGER NOT NULL CHECK(file_count>=0));
CREATE TABLE timings(resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,position INTEGER NOT NULL,stage TEXT NOT NULL,duration_ms INTEGER NOT NULL,PRIMARY KEY(resource_id,position));`

func openSubtitlePool(dir string) (*sql.DB, error) {
	path := filepath.Join(dir, "subtitles.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	fail := func(err error) (*sql.DB, error) {
		db.Close()
		return nil, fmt.Errorf("字幕数据库 %s：%w", path, err)
	}
	if _, err = db.Exec("PRAGMA busy_timeout=5000;PRAGMA foreign_keys=ON"); err != nil {
		return fail(err)
	}
	var version, tables int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fail(err)
	}
	if err = db.QueryRow("SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&tables); err != nil {
		return fail(err)
	}
	if version == 0 && tables == 0 {
		if err = transaction(db, func(q queryer) error {
			_, e := q.Exec(subtitleSchema + subtitleMetadataSchema + "PRAGMA user_version=3")
			return e
		}); err != nil {
			return fail(err)
		}
	}
	if (tables != 0 || version != 0) && version != 3 {
		return fail(errors.New("字幕存储格式不符，未重建数据"))
	}
	for _, stmt := range strings.Split(subtitleSchema+subtitleMetadataSchema, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		name := strings.Split(strings.Fields(stmt)[2], "(")[0]
		var actual string
		if err = db.QueryRow("SELECT sql FROM sqlite_schema WHERE name=?", name).Scan(&actual); err != nil {
			return fail(err)
		}
		if strings.Join(strings.Fields(actual), " ") != strings.Join(strings.Fields(stmt), " ") {
			return fail(fmt.Errorf("字幕表结构不符：%s", name))
		}
	}

	if err = validateReferences(db); err != nil {
		return fail(err)
	}
	if _, err = db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return fail(err)
	}
	if err = os.Chmod(path, 0600); err != nil {
		return fail(err)
	}
	return db, nil
}
func saveSubtitleResource(q queryer, v organizer.SavedSubtitleResource) error {
	p := subtitles.Progress{}
	if v.View.Progress != nil {
		p = *v.View.Progress
	}
	c := v.View.Candidate
	_, err := q.Exec(`INSERT INTO resources VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,language=excluded.language,release=excluded.release,page=excluded.page,url=excluded.url,state=excluded.state,container=excluded.container,error=excluded.error,stage=excluded.stage,current_file=excluded.current_file,bytes=excluded.bytes,total_bytes=excluded.total_bytes,speed=excluded.speed,downloaded_bytes=excluded.downloaded_bytes,entries=excluded.entries,total_entries=excluded.total_entries,content_bytes=excluded.content_bytes,validated=excluded.validated`, v.View.ID, v.Key, c.Provider, c.Resource, c.Name, c.Language, c.Release, c.Page, c.Downloads, c.Rating, c.Season, c.Episode, v.URL, v.FileID, v.View.State, v.View.Container, v.View.Error, p.Stage, p.File, p.Bytes, p.TotalBytes, p.SpeedBps, p.DownloadedBytes, p.Entries, p.TotalEntries, p.ContentBytes, p.Validated)
	if err != nil {
		return err
	}
	if _, err = q.Exec("INSERT INTO metadata_status VALUES(?,?,?) ON CONFLICT(resource_id) DO UPDATE SET state=excluded.state,error=excluded.error", v.View.ID, v.View.DetailState, v.View.DetailError); err != nil {
		return err
	}
	if err = saveSubtitleMetadata(q, v.View.ID, c.Metadata); err != nil {
		return err
	}
	if c.SourceFileCount != nil {
		if _, err = q.Exec("INSERT INTO resource_inventory VALUES(?,?) ON CONFLICT(resource_id) DO UPDATE SET file_count=excluded.file_count", v.View.ID, *c.SourceFileCount); err != nil {
			return err
		}
	}
	if _, err = q.Exec("DELETE FROM timings WHERE resource_id=?", v.View.ID); err != nil {
		return err
	}
	for i, t := range p.Timings {
		if _, err = q.Exec("INSERT INTO timings VALUES(?,?,?,?)", v.View.ID, i, t.Stage, t.DurationMs); err != nil {
			return err
		}
	}
	for i, f := range v.View.Files {
		if _, err = q.Exec("INSERT INTO files VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING", f.ID, v.View.ID, i, f.Name, f.Language, f.Container, f.Content); err != nil {
			return err
		}
	}
	return nil
}
func (a *Store) SaveSubtitleResource(v organizer.SavedSubtitleResource) error {
	return transaction(a.subtitleDB, func(q queryer) error { return saveSubtitleResource(q, v) })
}
func (a *Store) SaveSubtitleSearch(v organizer.SavedSubtitleSearch, resources []organizer.SavedSubtitleResource) error {
	return transaction(a.subtitleDB, func(q queryer) error {
		for _, r := range resources {
			if err := saveSubtitleResource(q, r); err != nil {
				return err
			}
		}
		if _, err := q.Exec("INSERT INTO searches VALUES(?,?,?,?) ON CONFLICT(id) DO UPDATE SET state=excluded.state,updated=excluded.updated", v.View.ID, v.View.Keyword, v.View.State, v.View.Updated); err != nil {
			return err
		}
		if _, err := q.Exec("DELETE FROM search_sources WHERE search_id=?", v.View.ID); err != nil {
			return err
		}
		for i, provider := range v.View.Providers {
			result := organizer.SubtitleSearchProvider{}
			for _, r := range v.View.Results {
				if r.Provider == provider {
					result = r
					break
				}
			}
			if _, err := q.Exec("INSERT INTO search_sources VALUES(?,?,?,?,?,?,?)", v.View.ID, i, provider, v.Credentials[i], result.State, result.Count, result.Error); err != nil {
				return err
			}
		}
		if _, err := q.Exec("DELETE FROM search_resources WHERE search_id=?", v.View.ID); err != nil {
			return err
		}
		for i, id := range v.View.Resources {
			if _, err := q.Exec("INSERT INTO search_resources VALUES(?,?,?)", v.View.ID, i, id); err != nil {
				return err
			}
		}
		return nil
	})
}
func (a *Store) DeleteSubtitleSearch(id string) error {
	_, err := a.subtitleDB.Exec("DELETE FROM searches WHERE id=?", id)
	return err
}
func (a *Store) DeleteSubtitleResource(id string) error {
	_, err := a.subtitleDB.Exec("DELETE FROM resources WHERE id=?", id)
	return err
}
func (a *Store) LoadSubtitlePool() ([]organizer.SavedSubtitleSearch, []organizer.SavedSubtitleResource, error) {
	searches := []organizer.SavedSubtitleSearch{}
	resources := []organizer.SavedSubtitleResource{}
	err := transaction(a.subtitleDB, func(q queryer) error {
		rows, err := q.Query("SELECT * FROM searches ORDER BY updated DESC")
		if err != nil {
			return err
		}
		for rows.Next() {
			v := organizer.SavedSubtitleSearch{View: organizer.SubtitleKeywordSearch{Providers: []string{}, Resources: []string{}, Results: []organizer.SubtitleSearchProvider{}}}
			if err = rows.Scan(&v.View.ID, &v.View.Keyword, &v.View.State, &v.View.Updated); err != nil {
				rows.Close()
				return err
			}
			searches = append(searches, v)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for i := range searches {
			v := &searches[i]
			rows, err = q.Query("SELECT provider,credential,state,count,error FROM search_sources WHERE search_id=? ORDER BY position", v.View.ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var r organizer.SubtitleSearchProvider
				var key string
				if err = rows.Scan(&r.Provider, &key, &r.State, &r.Count, &r.Error); err != nil {
					rows.Close()
					return err
				}
				v.View.Providers = append(v.View.Providers, r.Provider)
				v.Credentials = append(v.Credentials, key)
				if r.State != "" {
					v.View.Results = append(v.View.Results, r)
				}
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
			rows, err = q.Query("SELECT resource_id FROM search_resources WHERE search_id=? ORDER BY position", v.View.ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var id string
				if err = rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				v.View.Resources = append(v.View.Resources, id)
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
		}
		rows, err = q.Query("SELECT * FROM resources")
		if err != nil {
			return err
		}
		for rows.Next() {
			v := organizer.SavedSubtitleResource{}
			c := &v.View.Candidate
			p := subtitles.Progress{Timings: []subtitles.StageTiming{}}
			v.View.Files = []subtitles.File{}
			if err = rows.Scan(&v.View.ID, &v.Key, &c.Provider, &c.Resource, &c.Name, &c.Language, &c.Release, &c.Page, &c.Downloads, &c.Rating, &c.Season, &c.Episode, &v.URL, &v.FileID, &v.View.State, &v.View.Container, &v.View.Error, &p.Stage, &p.File, &p.Bytes, &p.TotalBytes, &p.SpeedBps, &p.DownloadedBytes, &p.Entries, &p.TotalEntries, &p.ContentBytes, &p.Validated); err != nil {
				rows.Close()
				return err
			}
			c.ID = v.View.ID
			if p.Stage != "" {
				v.View.Progress = &p
			}
			resources = append(resources, v)
		}
		if err = rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for i := range resources {
			v := &resources[i]
			if err = q.QueryRow("SELECT state,error FROM metadata_status WHERE resource_id=?", v.View.ID).Scan(&v.View.DetailState, &v.View.DetailError); err != nil && err != sql.ErrNoRows {
				return err
			}
			v.View.Candidate.Metadata, err = loadSubtitleMetadata(q, v.View.ID)
			if err != nil {
				return err
			}
			var count sql.NullInt64
			if err = q.QueryRow("SELECT file_count FROM resource_inventory WHERE resource_id=?", v.View.ID).Scan(&count); err != nil && err != sql.ErrNoRows {
				return err
			}
			if count.Valid {
				n := int(count.Int64)
				v.View.Candidate.SourceFileCount = &n
			}
			rows, err = q.Query("SELECT id,name,language,container,content FROM files WHERE resource_id=? ORDER BY position", v.View.ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var f subtitles.File
				if err = rows.Scan(&f.ID, &f.Name, &f.Language, &f.Container, &f.Content); err != nil {
					rows.Close()
					return err
				}
				f.Size = len(f.Content)
				v.View.Files = append(v.View.Files, f)
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
			rows, err = q.Query("SELECT stage,duration_ms FROM timings WHERE resource_id=? ORDER BY position", v.View.ID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var t subtitles.StageTiming
				if err = rows.Scan(&t.Stage, &t.DurationMs); err != nil {
					rows.Close()
					return err
				}
				v.View.Progress.Timings = append(v.View.Progress.Timings, t)
			}
			if err = rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
		}
		return nil
	})
	return searches, resources, err
}
