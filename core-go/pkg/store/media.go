package store

import (
	"database/sql"
	"fmt"

	"app.missu/core/pkg/contract"
)

// --- Video History (cap 200, dedup (source_id, id)) ---

func (s *Store) RecordVideoHistory(entry contract.VideoHistoryEntry) error {
	if entry.ID == "" {
		return fmt.Errorf("video history id is required")
	}
	if entry.SourceID == "" {
		entry.SourceID = string(contract.VideoSourceMissAV)
	}
	if entry.UpdatedAt <= 0 {
		entry.UpdatedAt = s.nowMillis()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO video_history(source_id, id, title, thumbnail_url, duration, position_ms, episode_id, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(source_id, id) DO UPDATE SET
			title = excluded.title,
			thumbnail_url = excluded.thumbnail_url,
			duration = excluded.duration,
			position_ms = excluded.position_ms,
			episode_id = excluded.episode_id,
			updated_at = excluded.updated_at`,
		entry.SourceID, entry.ID, entry.Title, entry.ThumbnailURL, entry.Duration, entry.PositionMs, entry.EpisodeID, entry.UpdatedAt,
	)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
		DELETE FROM video_history WHERE rowid NOT IN (
			SELECT rowid FROM video_history ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxVideoHistory)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetVideoHistory(sourceID, id string) (*contract.VideoHistoryEntry, bool, error) {
	if sourceID == "" {
		sourceID = string(contract.VideoSourceMissAV)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var e contract.VideoHistoryEntry
	err := s.db.QueryRow(`
		SELECT source_id, id, title, thumbnail_url, duration, position_ms, episode_id, updated_at
		FROM video_history WHERE source_id = ? AND id = ?`, sourceID, id,
	).Scan(&e.SourceID, &e.ID, &e.Title, &e.ThumbnailURL, &e.Duration, &e.PositionMs, &e.EpisodeID, &e.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &e, true, nil
}

func (s *Store) ListVideoHistory(limit int) ([]contract.VideoHistoryEntry, error) {
	if limit <= 0 || limit > MaxVideoHistory {
		limit = MaxVideoHistory
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT source_id, id, title, thumbnail_url, duration, position_ms, episode_id, updated_at
		FROM video_history ORDER BY updated_at DESC, rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]contract.VideoHistoryEntry, 0)
	for rows.Next() {
		var e contract.VideoHistoryEntry
		if err := rows.Scan(&e.SourceID, &e.ID, &e.Title, &e.ThumbnailURL, &e.Duration, &e.PositionMs, &e.EpisodeID, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ClearVideoHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT source_id, id FROM video_history`)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var src, id string
		if scanErr := rows.Scan(&src, &id); scanErr == nil && id != "" {
			if src == "" {
				src = string(contract.VideoSourceMissAV)
			}
			keys = append(keys, "vhist:"+src+":"+id)
		}
	}
	rows.Close()

	if _, err := tx.Exec(`DELETE FROM video_history`); err != nil {
		return err
	}
	if err := s.recordTombstonesTx(tx, keys, s.nowMillis()); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Video Favorites (cap 500, dedup (source, video_id)) ---

func (s *Store) ListVideoFavorites() ([]contract.VideoFavoriteEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT source, video_id, title, cover_url, cover_referer, duration, updated_at
		FROM video_favorites ORDER BY updated_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]contract.VideoFavoriteEntry, 0)
	for rows.Next() {
		var e contract.VideoFavoriteEntry
		if err := rows.Scan(&e.Source, &e.VideoID, &e.Title, &e.CoverURL, &e.CoverReferer, &e.Duration, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) IsVideoFavorite(source, videoID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var one int
	err := s.db.QueryRow(`SELECT 1 FROM video_favorites WHERE source = ? AND video_id = ?`, source, videoID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ToggleVideoFavorite(entry contract.VideoFavoriteEntry) (bool, error) {
	if entry.Source == "" || entry.VideoID == "" {
		return false, fmt.Errorf("video favorite source and videoId are required")
	}
	if entry.UpdatedAt <= 0 {
		entry.UpdatedAt = s.nowMillis()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`DELETE FROM video_favorites WHERE source = ? AND video_id = ?`, entry.Source, entry.VideoID)
	if err != nil {
		return false, err
	}
	if affected, _ := res.RowsAffected(); affected > 0 {
		if err := s.recordTombstonesTx(tx, []string{"vfav:" + entry.Source + ":" + entry.VideoID}, s.nowMillis()); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}

	_, err = tx.Exec(`
		INSERT INTO video_favorites(source, video_id, title, cover_url, cover_referer, duration, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		entry.Source, entry.VideoID, entry.Title, entry.CoverURL, entry.CoverReferer, entry.Duration, entry.UpdatedAt,
	)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(`
		DELETE FROM video_favorites WHERE rowid NOT IN (
			SELECT rowid FROM video_favorites ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxVideoFavorites)
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *Store) RemoveVideoFavorite(source, videoID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`DELETE FROM video_favorites WHERE source = ? AND video_id = ?`, source, videoID)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected > 0 {
		if err := s.recordTombstonesTx(tx, []string{"vfav:" + source + ":" + videoID}, s.nowMillis()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// --- Comic Favorites (cap 500, dedup (source, manga_id)) ---

func (s *Store) ListComicFavorites() ([]contract.ComicFavoriteEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT source, manga_id, title, cover_url, cover_referer, updated_at
		FROM comic_favorites ORDER BY updated_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]contract.ComicFavoriteEntry, 0)
	for rows.Next() {
		var e contract.ComicFavoriteEntry
		if err := rows.Scan(&e.Source, &e.MangaID, &e.Title, &e.CoverURL, &e.CoverReferer, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) IsComicFavorite(source, mangaID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var one int
	err := s.db.QueryRow(`SELECT 1 FROM comic_favorites WHERE source = ? AND manga_id = ?`, source, mangaID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ToggleComicFavorite(entry contract.ComicFavoriteEntry) (bool, error) {
	if entry.Source == "" || entry.MangaID == "" {
		return false, fmt.Errorf("comic favorite source and mangaId are required")
	}
	if entry.UpdatedAt <= 0 {
		entry.UpdatedAt = s.nowMillis()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`DELETE FROM comic_favorites WHERE source = ? AND manga_id = ?`, entry.Source, entry.MangaID)
	if err != nil {
		return false, err
	}
	if affected, _ := res.RowsAffected(); affected > 0 {
		if err := s.recordTombstonesTx(tx, []string{"cfav:" + entry.Source + ":" + entry.MangaID}, s.nowMillis()); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}

	_, err = tx.Exec(`
		INSERT INTO comic_favorites(source, manga_id, title, cover_url, cover_referer, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		entry.Source, entry.MangaID, entry.Title, entry.CoverURL, entry.CoverReferer, entry.UpdatedAt,
	)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(`
		DELETE FROM comic_favorites WHERE rowid NOT IN (
			SELECT rowid FROM comic_favorites ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxComicFavorites)
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// --- Comic History (cap 200, dedup (source, manga_id)) ---

func (s *Store) ListComicHistory() ([]contract.ComicHistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT source, manga_id, title, cover_url, cover_referer, chapter_id, chapter_title, page, updated_at
		FROM comic_history ORDER BY updated_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]contract.ComicHistoryEntry, 0)
	for rows.Next() {
		var e contract.ComicHistoryEntry
		if err := rows.Scan(&e.Source, &e.MangaID, &e.Title, &e.CoverURL, &e.CoverReferer, &e.ChapterID, &e.ChapterTitle, &e.Page, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) GetComicHistory(source, mangaID string) (*contract.ComicHistoryEntry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var e contract.ComicHistoryEntry
	err := s.db.QueryRow(`
		SELECT source, manga_id, title, cover_url, cover_referer, chapter_id, chapter_title, page, updated_at
		FROM comic_history WHERE source = ? AND manga_id = ?`, source, mangaID,
	).Scan(&e.Source, &e.MangaID, &e.Title, &e.CoverURL, &e.CoverReferer, &e.ChapterID, &e.ChapterTitle, &e.Page, &e.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &e, true, nil
}

func (s *Store) RecordComicHistory(entry contract.ComicHistoryEntry) error {
	if entry.Source == "" || entry.MangaID == "" {
		return fmt.Errorf("comic history source and mangaId are required")
	}
	if entry.Page < 0 {
		entry.Page = 0
	}
	if entry.UpdatedAt <= 0 {
		entry.UpdatedAt = s.nowMillis()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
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
		entry.Source, entry.MangaID, entry.Title, entry.CoverURL, entry.CoverReferer, entry.ChapterID, entry.ChapterTitle, entry.Page, entry.UpdatedAt,
	)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
		DELETE FROM comic_history WHERE rowid NOT IN (
			SELECT rowid FROM comic_history ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxComicHistory)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UpdateComicPosition(source, mangaID, chapterID, chapterTitle string, page int) error {
	if page < 0 {
		page = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`
		UPDATE comic_history
		SET chapter_id = ?, chapter_title = ?, page = ?, updated_at = ?
		WHERE source = ? AND manga_id = ?`,
		chapterID, chapterTitle, page, s.nowMillis(), source, mangaID,
	)
	return err
}

func (s *Store) ClearComicHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT source, manga_id FROM comic_history`)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var src, id string
		if scanErr := rows.Scan(&src, &id); scanErr == nil && src != "" && id != "" {
			keys = append(keys, "chist:"+src+":"+id)
		}
	}
	rows.Close()

	if _, err := tx.Exec(`DELETE FROM comic_history`); err != nil {
		return err
	}
	if err := s.recordTombstonesTx(tx, keys, s.nowMillis()); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Novel Favorites (cap 500, dedup (source, novel_id)) ---

func (s *Store) ListNovelFavorites() ([]contract.NovelFavoriteEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT source, novel_id, title, cover_url, cover_referer, updated_at
		FROM novel_favorites ORDER BY updated_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]contract.NovelFavoriteEntry, 0)
	for rows.Next() {
		var e contract.NovelFavoriteEntry
		if err := rows.Scan(&e.Source, &e.NovelID, &e.Title, &e.CoverURL, &e.CoverReferer, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) IsNovelFavorite(source, novelID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var one int
	err := s.db.QueryRow(`SELECT 1 FROM novel_favorites WHERE source = ? AND novel_id = ?`, source, novelID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ToggleNovelFavorite(entry contract.NovelFavoriteEntry) (bool, error) {
	if entry.Source == "" || entry.NovelID == "" {
		return false, fmt.Errorf("novel favorite source and novelId are required")
	}
	if entry.UpdatedAt <= 0 {
		entry.UpdatedAt = s.nowMillis()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`DELETE FROM novel_favorites WHERE source = ? AND novel_id = ?`, entry.Source, entry.NovelID)
	if err != nil {
		return false, err
	}
	if affected, _ := res.RowsAffected(); affected > 0 {
		if err := s.recordTombstonesTx(tx, []string{"nfav:" + entry.Source + ":" + entry.NovelID}, s.nowMillis()); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}

	_, err = tx.Exec(`
		INSERT INTO novel_favorites(source, novel_id, title, cover_url, cover_referer, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		entry.Source, entry.NovelID, entry.Title, entry.CoverURL, entry.CoverReferer, entry.UpdatedAt,
	)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(`
		DELETE FROM novel_favorites WHERE rowid NOT IN (
			SELECT rowid FROM novel_favorites ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxNovelFavorites)
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// --- Novel History (cap 200, dedup (source, novel_id)) ---

func (s *Store) ListNovelHistory() ([]contract.NovelHistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT source, novel_id, title, cover_url, cover_referer, chapter_id, chapter_title, paragraph, updated_at
		FROM novel_history ORDER BY updated_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]contract.NovelHistoryEntry, 0)
	for rows.Next() {
		var e contract.NovelHistoryEntry
		if err := rows.Scan(&e.Source, &e.NovelID, &e.Title, &e.CoverURL, &e.CoverReferer, &e.ChapterID, &e.ChapterTitle, &e.Paragraph, &e.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) GetNovelHistory(source, novelID string) (*contract.NovelHistoryEntry, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var e contract.NovelHistoryEntry
	err := s.db.QueryRow(`
		SELECT source, novel_id, title, cover_url, cover_referer, chapter_id, chapter_title, paragraph, updated_at
		FROM novel_history WHERE source = ? AND novel_id = ?`, source, novelID,
	).Scan(&e.Source, &e.NovelID, &e.Title, &e.CoverURL, &e.CoverReferer, &e.ChapterID, &e.ChapterTitle, &e.Paragraph, &e.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &e, true, nil
}

func (s *Store) RecordNovelHistory(entry contract.NovelHistoryEntry) error {
	if entry.Source == "" || entry.NovelID == "" {
		return fmt.Errorf("novel history source and novelId are required")
	}
	if entry.Paragraph < 0 {
		entry.Paragraph = 0
	}
	if entry.UpdatedAt <= 0 {
		entry.UpdatedAt = s.nowMillis()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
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
		entry.Source, entry.NovelID, entry.Title, entry.CoverURL, entry.CoverReferer, entry.ChapterID, entry.ChapterTitle, entry.Paragraph, entry.UpdatedAt,
	)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
		DELETE FROM novel_history WHERE rowid NOT IN (
			SELECT rowid FROM novel_history ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxNovelHistory)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UpdateNovelPosition(source, novelID, chapterID, chapterTitle string, paragraph int) error {
	if paragraph < 0 {
		paragraph = 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(`
		UPDATE novel_history
		SET chapter_id = ?, chapter_title = ?, paragraph = ?, updated_at = ?
		WHERE source = ? AND novel_id = ?`,
		chapterID, chapterTitle, paragraph, s.nowMillis(), source, novelID,
	)
	return err
}

func (s *Store) ClearNovelHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT source, novel_id FROM novel_history`)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var src, id string
		if scanErr := rows.Scan(&src, &id); scanErr == nil && src != "" && id != "" {
			keys = append(keys, "nhist:"+src+":"+id)
		}
	}
	rows.Close()

	if _, err := tx.Exec(`DELETE FROM novel_history`); err != nil {
		return err
	}
	if err := s.recordTombstonesTx(tx, keys, s.nowMillis()); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Literature Favorites (unbounded set) ---

func (s *Store) ListLiteratureFavorites() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`SELECT id FROM literature_favorites ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) IsLiteratureFavorite(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var one int
	err := s.db.QueryRow(`SELECT 1 FROM literature_favorites WHERE id = ?`, id).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (s *Store) ToggleLiteratureFavorite(id string) (bool, error) {
	if id == "" {
		return false, fmt.Errorf("literature favorite id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`DELETE FROM literature_favorites WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	if affected, _ := res.RowsAffected(); affected > 0 {
		if err := s.recordTombstonesTx(tx, []string{"lfav:" + id}, s.nowMillis()); err != nil {
			return false, err
		}
		return false, tx.Commit()
	}

	if _, err := tx.Exec(`INSERT INTO literature_favorites(id, created_at) VALUES (?, ?)`, id, s.nowMillis()); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// --- Literature History (cap 200, dedup id) ---

func (s *Store) ListLiteratureHistory() ([]contract.LiteratureHistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT id, title, author, kind, updated_at
		FROM literature_history ORDER BY updated_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]contract.LiteratureHistoryEntry, 0)
	for rows.Next() {
		var (
			e       contract.LiteratureHistoryEntry
			kindStr string
		)
		if err := rows.Scan(&e.ID, &e.Title, &e.Author, &kindStr, &e.UpdatedAt); err != nil {
			return nil, err
		}
		e.Kind = contract.LiteratureKind(kindStr)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) RecordLiteratureHistory(entry contract.LiteratureHistoryEntry) error {
	if entry.ID == "" {
		return fmt.Errorf("literature history id is required")
	}
	if entry.Kind == "" {
		entry.Kind = contract.LiteratureKindPoem
	}
	if entry.UpdatedAt <= 0 {
		entry.UpdatedAt = s.nowMillis()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`
		INSERT INTO literature_history(id, title, author, kind, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			author = excluded.author,
			kind = excluded.kind,
			updated_at = excluded.updated_at`,
		entry.ID, entry.Title, entry.Author, string(entry.Kind), entry.UpdatedAt,
	)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`
		DELETE FROM literature_history WHERE rowid NOT IN (
			SELECT rowid FROM literature_history ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxLiteratureHistory)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ClearLiteratureHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT id FROM literature_history`)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var id string
		if scanErr := rows.Scan(&id); scanErr == nil && id != "" {
			keys = append(keys, "lhist:"+id)
		}
	}
	rows.Close()

	if _, err := tx.Exec(`DELETE FROM literature_history`); err != nil {
		return err
	}
	if err := s.recordTombstonesTx(tx, keys, s.nowMillis()); err != nil {
		return err
	}
	return tx.Commit()
}
