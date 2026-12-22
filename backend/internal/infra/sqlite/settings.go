package sqlite

import (
	"errors"
	"joycurator/internal/model"
	"path/filepath"
)

func (a *Store) SaveSettings(v model.Settings) error {
	return transaction(a.db, func(tx queryer) error { return writeConfig(tx, "1", "1", "", 0, v) })
}
func (a *Store) LoadSettings() (model.Settings, error) { return snapshotRead(a.db, loadSettings) }
func loadSettings(q queryer) (model.Settings, error) {
	v, err := scanConfig(q.QueryRow("SELECT " + columnsConfig + " FROM config WHERE id='1'"))
	if err != nil {
		return v, err
	}
	rows, err := q.Query("SELECT provider,enabled,api_key,username,password FROM subtitle_sources ORDER BY provider")
	if err != nil {
		return v, err
	}
	v.SubtitleSources = []model.SubtitleSource{}
	for rows.Next() {
		var source model.SubtitleSource
		if err = rows.Scan(&source.Provider, &source.Enabled, &source.Key, &source.Username, &source.Password); err != nil {
			rows.Close()
			return v, err
		}
		v.SubtitleSources = append(v.SubtitleSources, source)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return v, err
	}
	if len(v.SubtitleSources) != 3 {
		return v, errors.New("字幕源配置格式无效")
	}
	for _, source := range v.SubtitleSources {
		if source.Provider != "opensubtitles" && source.Username != "" {
			return v, errors.New("字幕源配置格式无效")
		}
		if source.Enabled && source.Key == "" || (source.Username == "") != (source.Password == "") {
			return v, errors.New("字幕源凭据不完整")
		}
	}
	cats, err := readConfigCategories(q, "1")
	if err != nil {
		return v, err
	}
	v.Rules.Categories = []model.Category{}
	for _, c := range cats {
		v.Rules.Categories = append(v.Rules.Categories, c.Value)
	}
	if !filepath.IsAbs(v.SourceRoot) || !filepath.IsAbs(v.TargetRoot) || v.Version < 1 {
		return v, errors.New("源目录、目标目录或设置版本无效")
	}
	return v, nil
}
