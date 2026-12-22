package sqlite

import (
	"database/sql"
	"joycurator/internal/infra/subtitles"
)

const subtitleMetadataSchema = `CREATE TABLE metadata_status(resource_id TEXT PRIMARY KEY REFERENCES resources(id) ON DELETE CASCADE,state TEXT NOT NULL,error TEXT NOT NULL);
CREATE TABLE metadata_assrt(resource_id TEXT PRIMARY KEY REFERENCES resources(id) ON DELETE CASCADE,nativename TEXT NOT NULL,videoname TEXT NOT NULL,format TEXT NOT NULL,releasesite TEXT NOT NULL,uploaded TEXT NOT NULL,revision INTEGER,score REAL,machinevote INTEGER,language TEXT NOT NULL,title TEXT NOT NULL,packagename TEXT NOT NULL,packagesize INTEGER,views INTEGER,downloads INTEGER,uploader TEXT NOT NULL,producer TEXT NOT NULL,verifier TEXT NOT NULL,source TEXT NOT NULL,detailed INTEGER NOT NULL);
CREATE TABLE metadata_opensubtitles(resource_id TEXT PRIMARY KEY REFERENCES resources(id) ON DELETE CASCADE,subtitleid TEXT NOT NULL,legacyid INTEGER,language TEXT NOT NULL,release TEXT NOT NULL,uploaded TEXT NOT NULL,downloads INTEGER,newdownloads INTEGER,rating REAL,votes INTEGER,fps REAL,hd INTEGER,hearingimpaired INTEGER,foreignpartsonly INTEGER,trusted INTEGER,aitranslated INTEGER,machinetranslated INTEGER,comments TEXT NOT NULL,uploaderid INTEGER,uploader TEXT NOT NULL,uploaderrank TEXT NOT NULL,feature_id INTEGER,feature_type TEXT NOT NULL,feature_year INTEGER,feature_title TEXT NOT NULL,feature_moviename TEXT NOT NULL,feature_imdbid INTEGER,feature_tmdbid INTEGER,feature_season INTEGER,feature_episode INTEGER,feature_parentimdbid INTEGER,feature_parenttmdbid INTEGER,feature_parentid INTEGER,feature_parenttitle TEXT NOT NULL);
CREATE TABLE metadata_subdl(resource_id TEXT PRIMARY KEY REFERENCES resources(id) ON DELETE CASCADE,name TEXT NOT NULL,author TEXT NOT NULL,language TEXT NOT NULL,season INTEGER,episode INTEGER,episodefrom INTEGER,episodeend INTEGER,fullseason INTEGER,hearingimpaired INTEGER,forced INTEGER,aitranslated INTEGER);
CREATE TABLE metadata_files(resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,position INTEGER NOT NULL,name TEXT NOT NULL,size INTEGER,file_id INTEGER,PRIMARY KEY(resource_id,position));
CREATE TABLE metadata_values(resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,kind TEXT NOT NULL,position INTEGER NOT NULL,value TEXT NOT NULL,PRIMARY KEY(resource_id,kind,position));
CREATE TABLE metadata_links(resource_id TEXT NOT NULL REFERENCES resources(id) ON DELETE CASCADE,position INTEGER NOT NULL,label TEXT NOT NULL,url TEXT NOT NULL,PRIMARY KEY(resource_id,position));`

func saveSubtitleMetadata(q queryer, id string, metadata subtitles.Metadata) error {
	if m := metadata.Assrt; m != nil {
		if _, err := q.Exec("INSERT INTO metadata_assrt VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(resource_id) DO UPDATE SET nativename=excluded.nativename,videoname=excluded.videoname,format=excluded.format,releasesite=excluded.releasesite,uploaded=excluded.uploaded,revision=excluded.revision,score=excluded.score,machinevote=excluded.machinevote,language=excluded.language,title=excluded.title,packagename=excluded.packagename,packagesize=excluded.packagesize,views=excluded.views,downloads=excluded.downloads,uploader=excluded.uploader,producer=excluded.producer,verifier=excluded.verifier,source=excluded.source,detailed=excluded.detailed", id, m.NativeName, m.VideoName, m.Format, m.ReleaseSite, m.Uploaded, m.Revision, m.Score, m.MachineVote, m.Language, m.Title, m.PackageName, m.PackageSize, m.Views, m.Downloads, m.Uploader, m.Producer, m.Verifier, m.Source, m.Detailed); err != nil {
			return err
		}
	}
	if m := metadata.OpenSubtitles; m != nil {
		if _, err := q.Exec("INSERT INTO metadata_opensubtitles VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(resource_id) DO UPDATE SET subtitleid=excluded.subtitleid,legacyid=excluded.legacyid,language=excluded.language,release=excluded.release,uploaded=excluded.uploaded,downloads=excluded.downloads,newdownloads=excluded.newdownloads,rating=excluded.rating,votes=excluded.votes,fps=excluded.fps,hd=excluded.hd,hearingimpaired=excluded.hearingimpaired,foreignpartsonly=excluded.foreignpartsonly,trusted=excluded.trusted,aitranslated=excluded.aitranslated,machinetranslated=excluded.machinetranslated,comments=excluded.comments,uploaderid=excluded.uploaderid,uploader=excluded.uploader,uploaderrank=excluded.uploaderrank,feature_id=excluded.feature_id,feature_type=excluded.feature_type,feature_year=excluded.feature_year,feature_title=excluded.feature_title,feature_moviename=excluded.feature_moviename,feature_imdbid=excluded.feature_imdbid,feature_tmdbid=excluded.feature_tmdbid,feature_season=excluded.feature_season,feature_episode=excluded.feature_episode,feature_parentimdbid=excluded.feature_parentimdbid,feature_parenttmdbid=excluded.feature_parenttmdbid,feature_parentid=excluded.feature_parentid,feature_parenttitle=excluded.feature_parenttitle", id, m.SubtitleID, m.LegacyID, m.Language, m.Release, m.Uploaded, m.Downloads, m.NewDownloads, m.Rating, m.Votes, m.FPS, m.HD, m.HearingImpaired, m.ForeignPartsOnly, m.Trusted, m.AITranslated, m.MachineTranslated, m.Comments, m.UploaderID, m.Uploader, m.UploaderRank, m.Feature.ID, m.Feature.Type, m.Feature.Year, m.Feature.Title, m.Feature.MovieName, m.Feature.IMDBID, m.Feature.TMDBID, m.Feature.Season, m.Feature.Episode, m.Feature.ParentIMDBID, m.Feature.ParentTMDBID, m.Feature.ParentID, m.Feature.ParentTitle); err != nil {
			return err
		}
	}
	if m := metadata.SubDL; m != nil {
		if _, err := q.Exec("INSERT INTO metadata_subdl VALUES(?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(resource_id) DO UPDATE SET name=excluded.name,author=excluded.author,language=excluded.language,season=excluded.season,episode=excluded.episode,episodefrom=excluded.episodefrom,episodeend=excluded.episodeend,fullseason=excluded.fullseason,hearingimpaired=excluded.hearingimpaired,forced=excluded.forced,aitranslated=excluded.aitranslated", id, m.Name, m.Author, m.Language, m.Season, m.Episode, m.EpisodeFrom, m.EpisodeEnd, m.FullSeason, m.HearingImpaired, m.Forced, m.AITranslated); err != nil {
			return err
		}
	}
	files := []subtitles.SourceFile{}
	if metadata.Assrt != nil {
		files = metadata.Assrt.Files
	}
	if metadata.OpenSubtitles != nil {
		files = metadata.OpenSubtitles.Files
	}
	if metadata.Assrt == nil && metadata.OpenSubtitles == nil && metadata.SubDL == nil {
		return nil
	}
	for _, table := range []string{"metadata_files", "metadata_values", "metadata_links"} {
		if _, err := q.Exec("DELETE FROM "+table+" WHERE resource_id=?", id); err != nil {
			return err
		}
	}
	for i, f := range files {
		if _, err := q.Exec("INSERT INTO metadata_files VALUES(?,?,?,?,?)", id, i, f.Name, f.Size, f.ID); err != nil {
			return err
		}
	}
	if m := metadata.Assrt; m != nil {
		for i, lang := range m.Languages {
			if _, err := q.Exec("INSERT INTO metadata_values VALUES(?,'language',?,?)", id, i, lang); err != nil {
				return err
			}
		}
	}
	if m := metadata.SubDL; m != nil {
		for i, release := range m.Releases {
			if _, err := q.Exec("INSERT INTO metadata_values VALUES(?,'release',?,?)", id, i, release); err != nil {
				return err
			}
		}
	}
	if m := metadata.OpenSubtitles; m != nil {
		for i, link := range m.Links {
			if _, err := q.Exec("INSERT INTO metadata_links VALUES(?,?,?,?)", id, i, link.Label, link.URL); err != nil {
				return err
			}
		}
	}
	return nil
}
func loadSubtitleMetadata(q queryer, id string) (subtitles.Metadata, error) {
	metadata := subtitles.Metadata{}
	{
		m := &subtitles.AssrtMetadata{Languages: []string{}, Files: []subtitles.SourceFile{}}
		err := q.QueryRow("SELECT nativename,videoname,format,releasesite,uploaded,revision,score,machinevote,language,title,packagename,packagesize,views,downloads,uploader,producer,verifier,source,detailed FROM metadata_assrt WHERE resource_id=?", id).Scan(&m.NativeName, &m.VideoName, &m.Format, &m.ReleaseSite, &m.Uploaded, &m.Revision, &m.Score, &m.MachineVote, &m.Language, &m.Title, &m.PackageName, &m.PackageSize, &m.Views, &m.Downloads, &m.Uploader, &m.Producer, &m.Verifier, &m.Source, &m.Detailed)
		if err != nil && err != sql.ErrNoRows {
			return metadata, err
		}
		if err == nil {
			metadata.Assrt = m
		}
	}
	{
		m := &subtitles.OpenSubtitlesMetadata{Files: []subtitles.SourceFile{}, Links: []subtitles.SourceLink{}}
		err := q.QueryRow("SELECT subtitleid,legacyid,language,release,uploaded,downloads,newdownloads,rating,votes,fps,hd,hearingimpaired,foreignpartsonly,trusted,aitranslated,machinetranslated,comments,uploaderid,uploader,uploaderrank,feature_id,feature_type,feature_year,feature_title,feature_moviename,feature_imdbid,feature_tmdbid,feature_season,feature_episode,feature_parentimdbid,feature_parenttmdbid,feature_parentid,feature_parenttitle FROM metadata_opensubtitles WHERE resource_id=?", id).Scan(&m.SubtitleID, &m.LegacyID, &m.Language, &m.Release, &m.Uploaded, &m.Downloads, &m.NewDownloads, &m.Rating, &m.Votes, &m.FPS, &m.HD, &m.HearingImpaired, &m.ForeignPartsOnly, &m.Trusted, &m.AITranslated, &m.MachineTranslated, &m.Comments, &m.UploaderID, &m.Uploader, &m.UploaderRank, &m.Feature.ID, &m.Feature.Type, &m.Feature.Year, &m.Feature.Title, &m.Feature.MovieName, &m.Feature.IMDBID, &m.Feature.TMDBID, &m.Feature.Season, &m.Feature.Episode, &m.Feature.ParentIMDBID, &m.Feature.ParentTMDBID, &m.Feature.ParentID, &m.Feature.ParentTitle)
		if err != nil && err != sql.ErrNoRows {
			return metadata, err
		}
		if err == nil {
			metadata.OpenSubtitles = m
		}
	}
	{
		m := &subtitles.SubDLMetadata{Releases: []string{}}
		err := q.QueryRow("SELECT name,author,language,season,episode,episodefrom,episodeend,fullseason,hearingimpaired,forced,aitranslated FROM metadata_subdl WHERE resource_id=?", id).Scan(&m.Name, &m.Author, &m.Language, &m.Season, &m.Episode, &m.EpisodeFrom, &m.EpisodeEnd, &m.FullSeason, &m.HearingImpaired, &m.Forced, &m.AITranslated)
		if err != nil && err != sql.ErrNoRows {
			return metadata, err
		}
		if err == nil {
			metadata.SubDL = m
		}
	}
	rows, err := q.Query("SELECT name,size,file_id FROM metadata_files WHERE resource_id=? ORDER BY position", id)
	if err != nil {
		return metadata, err
	}
	for rows.Next() {
		var f subtitles.SourceFile
		if err = rows.Scan(&f.Name, &f.Size, &f.ID); err != nil {
			rows.Close()
			return metadata, err
		}
		if metadata.Assrt != nil {
			metadata.Assrt.Files = append(metadata.Assrt.Files, f)
		}
		if metadata.OpenSubtitles != nil {
			metadata.OpenSubtitles.Files = append(metadata.OpenSubtitles.Files, f)
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return metadata, err
	}
	rows.Close()
	rows, err = q.Query("SELECT kind,value FROM metadata_values WHERE resource_id=? ORDER BY position", id)
	if err != nil {
		return metadata, err
	}
	for rows.Next() {
		var kind, value string
		if err = rows.Scan(&kind, &value); err != nil {
			rows.Close()
			return metadata, err
		}
		if kind == "language" {
			metadata.Assrt.Languages = append(metadata.Assrt.Languages, value)
		}
		if kind == "release" {
			metadata.SubDL.Releases = append(metadata.SubDL.Releases, value)
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return metadata, err
	}
	rows.Close()
	rows, err = q.Query("SELECT label,url FROM metadata_links WHERE resource_id=? ORDER BY position", id)
	if err != nil {
		return metadata, err
	}
	for rows.Next() {
		var link subtitles.SourceLink
		if err = rows.Scan(&link.Label, &link.URL); err != nil {
			rows.Close()
			return metadata, err
		}
		metadata.OpenSubtitles.Links = append(metadata.OpenSubtitles.Links, link)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return metadata, err
	}
	rows.Close()
	return metadata, nil
}
