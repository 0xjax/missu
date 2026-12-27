package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
)

// KV 偏好命名空间常量，对应 Android 端各 SharedPreferences 存储。
const (
	NamespaceListQuery    = "list_query"
	NamespaceListSort     = "list_sort"
	NamespaceVideoSources = "video_sources"
	NamespaceComicSource  = "comic_source"
	NamespaceComicPrefs   = "comic_prefs"
	NamespaceNovelSource  = "novel_source"
	NamespaceProfile      = "profile"
	NamespaceSettings     = "settings"
	NamespaceReaderPrefs  = "reader_prefs"
	NamespaceSync         = "sync"
)

// VideoFilterScope 对应 VideoSourceStore 的 3 个筛选作用域（主浏览 / 标签 / 搜索）。
type VideoFilterScope string

const (
	VideoFilterScopeBrowse VideoFilterScope = "browse"
	VideoFilterScopeTag    VideoFilterScope = "tag"
	VideoFilterScopeSearch VideoFilterScope = "search"
)

// AppSettings 对应 SettingsStore.kt 的全套应用偏好。
type AppSettings struct {
	AppLanguage               string  `json:"appLanguage"`
	ThemeMode                 string  `json:"themeMode"`
	ColorSource               string  `json:"colorSource"`
	StartupTab                string  `json:"startupTab"`
	PureBlack                 bool    `json:"pureBlack"`
	SingleColumnVideos        bool    `json:"singleColumnVideos"`
	ComicColumns              int     `json:"comicColumns"`
	NovelColumns              int     `json:"novelColumns"`
	ContinuousReminderEnabled bool    `json:"continuousReminderEnabled"`
	ContinuousReminderMinutes int     `json:"continuousReminderMinutes"`
	PlaybackSpeed             float64 `json:"playbackSpeed"`
	Autoplay                  bool    `json:"autoplay"`
	FillScreen                bool    `json:"fillScreen"`
}

// DefaultSettings 返回与 Android SettingsStore.kt 完全一致的默认值。
func DefaultSettings() AppSettings {
	return AppSettings{
		AppLanguage:               "SYSTEM",
		ThemeMode:                 "SYSTEM",
		ColorSource:               "BRAND",
		StartupTab:                "HOME",
		PureBlack:                 false,
		SingleColumnVideos:        false,
		ComicColumns:              3,
		NovelColumns:              3,
		ContinuousReminderEnabled: false,
		ContinuousReminderMinutes: 25,
		PlaybackSpeed:             1.0,
		Autoplay:                  true,
		FillScreen:                false,
	}
}

func normalizeSettings(s AppSettings) AppSettings {
	def := DefaultSettings()
	if s.AppLanguage == "" {
		s.AppLanguage = def.AppLanguage
	}
	if s.ThemeMode == "" {
		s.ThemeMode = def.ThemeMode
	}
	if s.ColorSource == "" {
		s.ColorSource = def.ColorSource
	}
	switch strings.ToUpper(strings.TrimSpace(s.StartupTab)) {
	case "EXPLORE":
		s.StartupTab = "EXPLORE"
	default:
		s.StartupTab = "HOME"
	}
	if s.ComicColumns < 1 {
		s.ComicColumns = 1
	} else if s.ComicColumns > 3 {
		s.ComicColumns = 3
	}
	if s.NovelColumns < 1 {
		s.NovelColumns = 1
	} else if s.NovelColumns > 3 {
		s.NovelColumns = 3
	}
	switch s.ContinuousReminderMinutes {
	case 15, 25, 45, 60:
	default:
		s.ContinuousReminderMinutes = 25
	}
	if s.PlaybackSpeed <= 0 {
		s.PlaybackSpeed = 1.0
	}
	return s
}

// --- 通用 KV 读写 ---

func (s *Store) GetKV(namespace, key string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var val string
	err := s.db.QueryRow(`SELECT value FROM kv_prefs WHERE namespace = ? AND key = ?`, namespace, key).Scan(&val)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

func (s *Store) SetKV(namespace, key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`
		INSERT INTO kv_prefs(namespace, key, value, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(namespace, key) DO UPDATE SET
			value = excluded.value,
			updated_at = excluded.updated_at`,
		namespace, key, value, s.nowMillis(),
	)
	return err
}

func (s *Store) DeleteKV(namespace, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM kv_prefs WHERE namespace = ? AND key = ?`, namespace, key)
	return err
}

func (s *Store) DeleteKVNamespace(namespace string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM kv_prefs WHERE namespace = ?`, namespace)
	return err
}

func (s *Store) GetJSON(namespace, key string, dst any) (bool, error) {
	raw, ok, err := s.GetKV(namespace, key)
	if err != nil || !ok {
		return ok, err
	}
	if err := json.Unmarshal([]byte(raw), dst); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) SetJSON(namespace, key string, src any) error {
	data, err := json.Marshal(src)
	if err != nil {
		return err
	}
	return s.SetKV(namespace, key, string(data))
}

// --- list_query ---

func (s *Store) GetListQuery(path string) (contract.VideoListQuery, error) {
	group := contract.VideoListSortGroup(path)
	q := contract.VideoListQuery{Path: path}
	if v, ok, err := s.GetKV(NamespaceListQuery, group+"|sort"); err != nil {
		return q, err
	} else if ok {
		q.Sort = contract.VideoListSort(v)
	}
	if v, ok, err := s.GetKV(NamespaceListQuery, group+"|filter"); err != nil {
		return q, err
	} else if ok {
		q.Filter = contract.VideoListFilter(v)
	}
	return q, nil
}

func (s *Store) SetListQuery(q contract.VideoListQuery) error {
	group := contract.VideoListSortGroup(q.Path)
	if q.Sort == "" {
		if err := s.DeleteKV(NamespaceListQuery, group+"|sort"); err != nil {
			return err
		}
	} else if err := s.SetKV(NamespaceListQuery, group+"|sort", string(q.Sort)); err != nil {
		return err
	}
	if q.Filter == "" {
		return s.DeleteKV(NamespaceListQuery, group+"|filter")
	}
	return s.SetKV(NamespaceListQuery, group+"|filter", string(q.Filter))
}

// --- list_sort ---

func (s *Store) GetListSort(path string) (contract.VideoListSort, bool, error) {
	group := contract.VideoListSortGroup(path)
	v, ok, err := s.GetKV(NamespaceListSort, group)
	if err != nil || !ok || v == "" {
		return "", false, err
	}
	return contract.VideoListSort(v), true, nil
}

func (s *Store) SetListSort(path string, sortVal contract.VideoListSort) error {
	if sortVal == "" {
		return nil
	}
	return s.SetKV(NamespaceListSort, contract.VideoListSortGroup(path), string(sortVal))
}

// --- video_sources (按大类记源 + 按源与 3 作用域记筛选) ---

func (s *Store) GetVideoSource(category contract.VideoCategory) (contract.VideoSourceID, error) {
	raw, ok, err := s.GetKV(NamespaceVideoSources, "source_"+string(category))
	if err != nil {
		return "", err
	}
	if ok {
		if meta, found := contract.VideoSourceByID(contract.VideoSourceID(raw)); found && meta.Category == category {
			return meta.ID, nil
		}
	}
	sources := contract.VideoSourcesForCategory(category)
	if len(sources) > 0 {
		return sources[0].ID, nil
	}
	return "", nil
}

func (s *Store) SetVideoSource(category contract.VideoCategory, source contract.VideoSourceID) error {
	meta, found := contract.VideoSourceByID(source)
	if !found || meta.Category != category {
		return nil
	}
	return s.SetKV(NamespaceVideoSources, "source_"+string(category), string(source))
}

func videoFilterKey(source contract.VideoSourceID, scope VideoFilterScope) string {
	switch scope {
	case VideoFilterScopeTag:
		return "filters_tag_" + string(source)
	case VideoFilterScopeSearch:
		return "filters_search_" + string(source)
	default:
		return "filters_" + string(source)
	}
}

func (s *Store) GetVideoFilters(source contract.VideoSourceID, scope VideoFilterScope) (map[string]string, error) {
	var raw map[string]string
	ok, err := s.GetJSON(NamespaceVideoSources, videoFilterKey(source, scope), &raw)
	if err != nil || !ok {
		return map[string]string{}, err
	}
	clean := make(map[string]string, len(raw))
	for k, v := range raw {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			clean[k] = v
		}
	}
	return clean, nil
}

func (s *Store) SetVideoFilters(source contract.VideoSourceID, scope VideoFilterScope, filters map[string]string) error {
	key := videoFilterKey(source, scope)
	clean := make(map[string]string, len(filters))
	for k, v := range filters {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			clean[k] = v
		}
	}
	if len(clean) == 0 {
		return s.DeleteKV(NamespaceVideoSources, key)
	}
	return s.SetJSON(NamespaceVideoSources, key, clean)
}

// --- comic_source / comic_prefs / novel_source ---

func (s *Store) GetComicSource() (string, error) {
	v, _, err := s.GetKV(NamespaceComicSource, "source")
	return v, err
}

func (s *Store) SetComicSource(source string) error {
	return s.SetKV(NamespaceComicSource, "source", source)
}

func (s *Store) GetComicChapterDescending() (bool, error) {
	v, ok, err := s.GetKV(NamespaceComicPrefs, "chapter_descending")
	if err != nil || !ok {
		return false, err
	}
	return v == "true" || v == "1", nil
}

func (s *Store) SetComicChapterDescending(desc bool) error {
	if desc {
		return s.SetKV(NamespaceComicPrefs, "chapter_descending", "true")
	}
	return s.SetKV(NamespaceComicPrefs, "chapter_descending", "false")
}

func (s *Store) GetNovelSource() (string, error) {
	v, _, err := s.GetKV(NamespaceNovelSource, "source")
	return v, err
}

func (s *Store) SetNovelSource(source string) error {
	return s.SetKV(NamespaceNovelSource, "source", source)
}

// --- profile (只存邮箱与昵称，不存密码) ---

func (s *Store) GetProfile() (*contract.AccountUser, error) {
	var user contract.AccountUser
	ok, err := s.GetJSON(NamespaceProfile, "user", &user)
	if err != nil || !ok || user.Email == "" {
		return nil, err
	}
	return &user, nil
}

func (s *Store) SetProfile(user contract.AccountUser) error {
	return s.SetJSON(NamespaceProfile, "user", user)
}

func (s *Store) ClearProfile() error {
	return s.DeleteKVNamespace(NamespaceProfile)
}

// --- settings ---

func (s *Store) GetSettings() (AppSettings, error) {
	settings, _, err := s.GetSettingsWithTimestamp()
	return settings, err
}

func (s *Store) GetSettingsWithTimestamp() (AppSettings, int64, error) {
	s.mu.Lock()
	var (
		raw       string
		updatedAt int64
	)
	err := s.db.QueryRow(`SELECT value, updated_at FROM kv_prefs WHERE namespace = ? AND key = ?`, NamespaceSettings, "app").Scan(&raw, &updatedAt)
	s.mu.Unlock()
	if err == sql.ErrNoRows {
		return DefaultSettings(), 0, nil
	}
	if err != nil {
		return DefaultSettings(), 0, err
	}
	settings := DefaultSettings()
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		return DefaultSettings(), 0, err
	}
	return normalizeSettings(settings), updatedAt, nil
}

func (s *Store) SetSettings(settings AppSettings) error {
	return s.SetJSON(NamespaceSettings, "app", normalizeSettings(settings))
}

func (s *Store) SetSettingsWithTimestamp(settings AppSettings, updatedAt int64) error {
	data, err := json.Marshal(normalizeSettings(settings))
	if err != nil {
		return err
	}
	if updatedAt < 0 {
		updatedAt = s.nowMillis()
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err = s.db.Exec(`
		INSERT INTO kv_prefs(namespace, key, value, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(namespace, key) DO UPDATE SET
			value = excluded.value,
			updated_at = excluded.updated_at`,
		NamespaceSettings, "app", string(data), updatedAt,
	)
	return err
}

// --- 快照导出与批量应用辅助方法（供 syncdata 跨端同步使用）---

// ExportUsageRaw 导出 usage_stats 表中全部非零的每日分类时长映射。
func (s *Store) ExportUsageRaw() (map[string]map[contract.UsageCategory]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`SELECT date, category, duration_ms FROM usage_stats WHERE duration_ms > 0 ORDER BY date ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]map[contract.UsageCategory]int64)
	for rows.Next() {
		var (
			date string
			cat  string
			ms   int64
		)
		if err := rows.Scan(&date, &cat, &ms); err != nil {
			return nil, err
		}
		if ms <= 0 {
			continue
		}
		dayMap, ok := out[date]
		if !ok {
			dayMap = make(map[contract.UsageCategory]int64)
			out[date] = dayMap
		}
		dayMap[contract.UsageCategory(cat)] = ms
	}
	return out, rows.Err()
}

// PutUsageRaw 以事务方式全量替换 usage_stats 表，并按最近 90 天窗口裁剪。
func (s *Store) PutUsageRaw(usage map[string]map[contract.UsageCategory]int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM usage_stats`); err != nil {
		return err
	}

	var maxDate time.Time
	hasMax := false
	for date, cats := range usage {
		parsed, err := time.Parse(usageDateLayout, date)
		if err != nil {
			continue
		}
		for cat, ms := range cats {
			if ms <= 0 {
				continue
			}
			if !isValidUsageCategory(cat) {
				cat = contract.UsageOther
			}
			if !hasMax || parsed.After(maxDate) {
				maxDate = parsed
				hasMax = true
			}
			if _, err := tx.Exec(`
				INSERT INTO usage_stats(date, category, duration_ms)
				VALUES (?, ?, ?)
				ON CONFLICT(date, category) DO UPDATE SET
					duration_ms = MAX(usage_stats.duration_ms, excluded.duration_ms)`,
				date, string(cat), ms,
			); err != nil {
				return err
			}
		}
	}

	if hasMax {
		cutoff := maxDate.AddDate(0, 0, -(UsageRetainedDays - 1)).Format(usageDateLayout)
		if _, err := tx.Exec(`DELETE FROM usage_stats WHERE date < ?`, cutoff); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AllSearchHistory 按命名空间导出全部搜索历史（最新在前，各命名空间上限 MaxSearchHistory）。
func (s *Store) AllSearchHistory() (map[string][]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT namespace, keyword
		FROM search_history
		ORDER BY namespace ASC, updated_at DESC, seq DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string][]string)
	for rows.Next() {
		var ns, kw string
		if err := rows.Scan(&ns, &kw); err != nil {
			return nil, err
		}
		if len(out[ns]) >= MaxSearchHistory {
			continue
		}
		out[ns] = append(out[ns], kw)
	}
	return out, rows.Err()
}

// ReplaceSearchHistory 以事务方式全量替换各命名空间搜索历史，保持切片原有新旧顺序。
func (s *Store) ReplaceSearchHistory(all map[string][]string) error {
	nowMs := s.nowMillis()

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM search_history`); err != nil {
		return err
	}

	namespaces := make([]string, 0, len(all))
	for ns := range all {
		namespaces = append(namespaces, ns)
	}
	sort.Strings(namespaces)

	for _, ns := range namespaces {
		cleanNS := strings.TrimSpace(ns)
		if cleanNS == "" {
			cleanNS = "video"
		}
		seen := make(map[string]struct{}, MaxSearchHistory)
		deduped := make([]string, 0, MaxSearchHistory)
		for _, kw := range all[ns] {
			trimmed := strings.TrimSpace(kw)
			if trimmed == "" {
				continue
			}
			lower := strings.ToLower(trimmed)
			if _, ok := seen[lower]; ok {
				continue
			}
			seen[lower] = struct{}{}
			deduped = append(deduped, trimmed)
			if len(deduped) >= MaxSearchHistory {
				break
			}
		}
		total := len(deduped)
		for idx, kw := range deduped {
			seq := int64(total - idx)
			if _, err := tx.Exec(`
				INSERT INTO search_history(namespace, keyword_lower, keyword, updated_at, seq)
				VALUES (?, ?, ?, ?, ?)
				ON CONFLICT(namespace, keyword_lower) DO UPDATE SET
					keyword = excluded.keyword,
					updated_at = excluded.updated_at,
					seq = excluded.seq`,
				cleanNS, strings.ToLower(kw), kw, nowMs, seq,
			); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// ReplaceVideoFavorites 以事务方式全量替换视频收藏（保持上限 MaxVideoFavorites）。
func (s *Store) ReplaceVideoFavorites(entries []contract.VideoFavoriteEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM video_favorites`); err != nil {
		return err
	}
	for _, e := range entries {
		if e.Source == "" || e.VideoID == "" {
			continue
		}
		if _, err := tx.Exec(`
			INSERT INTO video_favorites(source, video_id, title, cover_url, cover_referer, duration, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(source, video_id) DO UPDATE SET
				title = excluded.title,
				cover_url = excluded.cover_url,
				cover_referer = excluded.cover_referer,
				duration = excluded.duration,
				updated_at = excluded.updated_at`,
			e.Source, e.VideoID, e.Title, e.CoverURL, e.CoverReferer, e.Duration, e.UpdatedAt,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		DELETE FROM video_favorites WHERE rowid NOT IN (
			SELECT rowid FROM video_favorites ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxVideoFavorites); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceVideoHistory 以事务方式全量替换视频播放历史（保持上限 MaxVideoHistory）。
func (s *Store) ReplaceVideoHistory(entries []contract.VideoHistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM video_history`); err != nil {
		return err
	}
	for _, e := range entries {
		if e.ID == "" {
			continue
		}
		if e.SourceID == "" {
			e.SourceID = string(contract.VideoSourceMissAV)
		}
		if _, err := tx.Exec(`
			INSERT INTO video_history(source_id, id, title, thumbnail_url, duration, position_ms, episode_id, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(source_id, id) DO UPDATE SET
				title = excluded.title,
				thumbnail_url = excluded.thumbnail_url,
				duration = excluded.duration,
				position_ms = excluded.position_ms,
				episode_id = excluded.episode_id,
				updated_at = excluded.updated_at`,
			e.SourceID, e.ID, e.Title, e.ThumbnailURL, e.Duration, e.PositionMs, e.EpisodeID, e.UpdatedAt,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		DELETE FROM video_history WHERE rowid NOT IN (
			SELECT rowid FROM video_history ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxVideoHistory); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceComicFavorites 以事务方式全量替换漫画收藏（保持上限 MaxComicFavorites）。
func (s *Store) ReplaceComicFavorites(entries []contract.ComicFavoriteEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM comic_favorites`); err != nil {
		return err
	}
	for _, e := range entries {
		if e.Source == "" || e.MangaID == "" {
			continue
		}
		if _, err := tx.Exec(`
			INSERT INTO comic_favorites(source, manga_id, title, cover_url, cover_referer, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(source, manga_id) DO UPDATE SET
				title = excluded.title,
				cover_url = excluded.cover_url,
				cover_referer = excluded.cover_referer,
				updated_at = excluded.updated_at`,
			e.Source, e.MangaID, e.Title, e.CoverURL, e.CoverReferer, e.UpdatedAt,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		DELETE FROM comic_favorites WHERE rowid NOT IN (
			SELECT rowid FROM comic_favorites ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxComicFavorites); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceComicHistory 以事务方式全量替换漫画阅读历史（保持上限 MaxComicHistory）。
func (s *Store) ReplaceComicHistory(entries []contract.ComicHistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM comic_history`); err != nil {
		return err
	}
	for _, e := range entries {
		if e.Source == "" || e.MangaID == "" {
			continue
		}
		if e.Page < 0 {
			e.Page = 0
		}
		if _, err := tx.Exec(`
			INSERT INTO comic_history(source, manga_id, title, cover_url, cover_referer, chapter_id, chapter_title, page, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(source, manga_id) DO UPDATE SET
				title = excluded.title,
				cover_url = excluded.cover_url,
				cover_referer = excluded.cover_referer,
				chapter_id = excluded.chapter_id,
				chapter_title = excluded.chapter_title,
				page = excluded.page,
				updated_at = excluded.updated_at`,
			e.Source, e.MangaID, e.Title, e.CoverURL, e.CoverReferer, e.ChapterID, e.ChapterTitle, e.Page, e.UpdatedAt,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		DELETE FROM comic_history WHERE rowid NOT IN (
			SELECT rowid FROM comic_history ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxComicHistory); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceNovelFavorites 以事务方式全量替换小说收藏（保持上限 MaxNovelFavorites）。
func (s *Store) ReplaceNovelFavorites(entries []contract.NovelFavoriteEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM novel_favorites`); err != nil {
		return err
	}
	for _, e := range entries {
		if e.Source == "" || e.NovelID == "" {
			continue
		}
		if _, err := tx.Exec(`
			INSERT INTO novel_favorites(source, novel_id, title, cover_url, cover_referer, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(source, novel_id) DO UPDATE SET
				title = excluded.title,
				cover_url = excluded.cover_url,
				cover_referer = excluded.cover_referer,
				updated_at = excluded.updated_at`,
			e.Source, e.NovelID, e.Title, e.CoverURL, e.CoverReferer, e.UpdatedAt,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		DELETE FROM novel_favorites WHERE rowid NOT IN (
			SELECT rowid FROM novel_favorites ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxNovelFavorites); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceNovelHistory 以事务方式全量替换小说阅读历史（保持上限 MaxNovelHistory）。
func (s *Store) ReplaceNovelHistory(entries []contract.NovelHistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM novel_history`); err != nil {
		return err
	}
	for _, e := range entries {
		if e.Source == "" || e.NovelID == "" {
			continue
		}
		if e.Paragraph < 0 {
			e.Paragraph = 0
		}
		if _, err := tx.Exec(`
			INSERT INTO novel_history(source, novel_id, title, cover_url, cover_referer, chapter_id, chapter_title, paragraph, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(source, novel_id) DO UPDATE SET
				title = excluded.title,
				cover_url = excluded.cover_url,
				cover_referer = excluded.cover_referer,
				chapter_id = excluded.chapter_id,
				chapter_title = excluded.chapter_title,
				paragraph = excluded.paragraph,
				updated_at = excluded.updated_at`,
			e.Source, e.NovelID, e.Title, e.CoverURL, e.CoverReferer, e.ChapterID, e.ChapterTitle, e.Paragraph, e.UpdatedAt,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		DELETE FROM novel_history WHERE rowid NOT IN (
			SELECT rowid FROM novel_history ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxNovelHistory); err != nil {
		return err
	}
	return tx.Commit()
}

// maxTombstones 限制同步墓碑条数上限，避免长期使用后 KV 无限增长。
const maxTombstones = 2000

// recordTombstonesTx 在当前事务内原子写入删除墓碑（NamespaceSync / "tombstones"），确保取消收藏与清空历史可跨端同步。
func (s *Store) recordTombstonesTx(tx *sql.Tx, keys []string, deletedAt int64) error {
	if len(keys) == 0 {
		return nil
	}
	if deletedAt <= 0 {
		deletedAt = s.nowMillis()
	}
	tombstones := make(map[string]int64)
	var raw string
	err := tx.QueryRow(`SELECT value FROM kv_prefs WHERE namespace = ? AND key = ?`, NamespaceSync, "tombstones").Scan(&raw)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &tombstones)
	}
	changed := false
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if deletedAt > tombstones[k] {
			tombstones[k] = deletedAt
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if len(tombstones) > maxTombstones {
		type kv struct {
			k  string
			ts int64
		}
		all := make([]kv, 0, len(tombstones))
		for k, ts := range tombstones {
			all = append(all, kv{k: k, ts: ts})
		}
		sort.Slice(all, func(i, j int) bool {
			if all[i].ts != all[j].ts {
				return all[i].ts > all[j].ts
			}
			return all[i].k < all[j].k
		})
		trimmed := make(map[string]int64, maxTombstones)
		for _, item := range all[:maxTombstones] {
			trimmed[item.k] = item.ts
		}
		tombstones = trimmed
	}
	data, err := json.Marshal(tombstones)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
		INSERT INTO kv_prefs(namespace, key, value, updated_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(namespace, key) DO UPDATE SET
			value = excluded.value,
			updated_at = excluded.updated_at`,
		NamespaceSync, "tombstones", string(data), deletedAt,
	)
	return err
}

// GetOrCreateDeviceID 返回本机持久化的稳定设备标识（供跨端使用统计按设备分桶求和）。
func (s *Store) GetOrCreateDeviceID(prefix string) (string, error) {
	if existing, ok, err := s.GetKV(NamespaceSync, "device_id"); err != nil {
		return "", err
	} else if ok && strings.TrimSpace(existing) != "" {
		return strings.TrimSpace(existing), nil
	}
	p := strings.TrimSpace(prefix)
	if p == "" {
		p = "device"
	}
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	id := p + "-" + hex.EncodeToString(buf[:])
	if err := s.SetKV(NamespaceSync, "device_id", id); err != nil {
		return "", err
	}
	return id, nil
}

// ListLiteratureFavoriteTimes 返回全部诗文收藏及其收藏时间戳（毫秒）。
func (s *Store) ListLiteratureFavoriteTimes() (map[string]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`SELECT id, created_at FROM literature_favorites`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]int64)
	for rows.Next() {
		var (
			id string
			ts int64
		)
		if err := rows.Scan(&id, &ts); err != nil {
			return nil, err
		}
		if strings.TrimSpace(id) != "" {
			out[id] = ts
		}
	}
	return out, rows.Err()
}

// ReplaceLiteratureFavoritesWithTimes 以事务方式全量替换诗文收藏并保留收藏时间戳。
func (s *Store) ReplaceLiteratureFavoritesWithTimes(ids []string, times map[string]int64) error {
	nowMs := s.nowMillis()

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM literature_favorites`); err != nil {
		return err
	}
	for _, id := range ids {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		ts := times[trimmed]
		if ts <= 0 {
			ts = nowMs
		}
		if _, err := tx.Exec(`INSERT OR IGNORE INTO literature_favorites(id, created_at) VALUES (?, ?)`, trimmed, ts); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ReplaceLiteratureFavorites 以事务方式全量替换诗文收藏集合（无上限）。
func (s *Store) ReplaceLiteratureFavorites(ids []string) error {
	return s.ReplaceLiteratureFavoritesWithTimes(ids, nil)
}

// ReplaceLiteratureHistory 以事务方式全量替换诗文阅读历史（保持上限 MaxLiteratureHistory）。
func (s *Store) ReplaceLiteratureHistory(entries []contract.LiteratureHistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM literature_history`); err != nil {
		return err
	}
	for _, e := range entries {
		if e.ID == "" {
			continue
		}
		if e.Kind == "" {
			e.Kind = contract.LiteratureKindPoem
		}
		if _, err := tx.Exec(`
			INSERT INTO literature_history(id, title, author, kind, updated_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				title = excluded.title,
				author = excluded.author,
				kind = excluded.kind,
				updated_at = excluded.updated_at`,
			e.ID, e.Title, e.Author, string(e.Kind), e.UpdatedAt,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		DELETE FROM literature_history WHERE rowid NOT IN (
			SELECT rowid FROM literature_history ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxLiteratureHistory); err != nil {
		return err
	}
	return tx.Commit()
}

// ReplaceListHistory 以事务方式全量替换列表浏览历史（置顶无限，未置顶上限 MaxUnpinnedListHist）。
func (s *Store) ReplaceListHistory(entries []contract.ListHistoryEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM list_history`); err != nil {
		return err
	}
	for _, e := range entries {
		if e.Title == "" || e.Query.Path == "" {
			continue
		}
		normPath := contract.ContentPath(e.Query.Path)
		pinnedVal := 0
		if e.Pinned {
			pinnedVal = 1
		}
		if _, err := tx.Exec(`
			INSERT INTO list_history(norm_path, sort, filter, raw_path, title, updated_at, pinned)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(norm_path, sort, filter) DO UPDATE SET
				raw_path = excluded.raw_path,
				title = excluded.title,
				updated_at = excluded.updated_at,
				pinned = excluded.pinned`,
			normPath, string(e.Query.Sort), string(e.Query.Filter), e.Query.Path, e.Title, e.UpdatedAt, pinnedVal,
		); err != nil {
			return fmt.Errorf("replace list history: %w", err)
		}
	}
	if _, err := tx.Exec(`
		DELETE FROM list_history
		WHERE pinned = 0 AND rowid NOT IN (
			SELECT rowid FROM list_history WHERE pinned = 0 ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxUnpinnedListHist); err != nil {
		return err
	}
	return tx.Commit()
}
