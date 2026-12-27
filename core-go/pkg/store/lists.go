package store

import (
	"database/sql"
	"fmt"
	"strings"

	"app.missu/core/pkg/contract"
)

// --- List History (pinned unlimited + max 20 unpinned, dedup by normalized (contentPath, sort, filter)) ---

func (s *Store) ListListHistory() ([]contract.ListHistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT title, raw_path, sort, filter, updated_at, pinned
		FROM list_history ORDER BY pinned DESC, updated_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]contract.ListHistoryEntry, 0)
	for rows.Next() {
		var (
			e         contract.ListHistoryEntry
			sortStr   string
			filterStr string
			pinnedInt int
		)
		if err := rows.Scan(&e.Title, &e.Query.Path, &sortStr, &filterStr, &e.UpdatedAt, &pinnedInt); err != nil {
			return nil, err
		}
		e.Query.Sort = contract.VideoListSort(sortStr)
		e.Query.Filter = contract.VideoListFilter(filterStr)
		e.Pinned = pinnedInt != 0
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) RecordListHistory(entry contract.ListHistoryEntry) error {
	if entry.Title == "" || entry.Query.Path == "" {
		return fmt.Errorf("list history title and query.path are required")
	}
	if entry.UpdatedAt <= 0 {
		entry.UpdatedAt = s.nowMillis()
	}
	normPath := contract.ContentPath(entry.Query.Path)
	sortKey := string(entry.Query.Sort)
	filterKey := string(entry.Query.Filter)

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 若已存在同口径条目，保留其原有置顶状态（与 ListHistoryStore.kt 同构）。
	var existingPinned int
	err = tx.QueryRow(`SELECT pinned FROM list_history WHERE norm_path = ? AND sort = ? AND filter = ?`,
		normPath, sortKey, filterKey).Scan(&existingPinned)
	pinnedVal := 0
	if err == nil {
		pinnedVal = existingPinned
	} else if err != sql.ErrNoRows {
		return err
	} else if entry.Pinned {
		pinnedVal = 1
	}

	_, err = tx.Exec(`
		INSERT INTO list_history(norm_path, sort, filter, raw_path, title, updated_at, pinned)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(norm_path, sort, filter) DO UPDATE SET
			raw_path = excluded.raw_path,
			title = excluded.title,
			updated_at = excluded.updated_at,
			pinned = excluded.pinned`,
		normPath, sortKey, filterKey, entry.Query.Path, entry.Title, entry.UpdatedAt, pinnedVal,
	)
	if err != nil {
		return err
	}

	// 置顶项无限保留；仅对未置顶项按 updated_at 截断至最多 20 条。
	_, err = tx.Exec(`
		DELETE FROM list_history
		WHERE pinned = 0 AND rowid NOT IN (
			SELECT rowid FROM list_history WHERE pinned = 0 ORDER BY updated_at DESC, rowid DESC LIMIT ?
		)`, MaxUnpinnedListHist)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ToggleListHistoryPin(query contract.VideoListQuery) (bool, error) {
	normPath := contract.ContentPath(query.Path)
	sortKey := string(query.Sort)
	filterKey := string(query.Filter)

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var current int
	err = tx.QueryRow(`SELECT pinned FROM list_history WHERE norm_path = ? AND sort = ? AND filter = ?`,
		normPath, sortKey, filterKey).Scan(&current)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	next := 1
	if current != 0 {
		next = 0
	}
	if _, err := tx.Exec(`UPDATE list_history SET pinned = ? WHERE norm_path = ? AND sort = ? AND filter = ?`,
		next, normPath, sortKey, filterKey); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return next != 0, nil
}

func (s *Store) ClearListHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT norm_path, sort, filter FROM list_history`)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var p, so, f string
		if scanErr := rows.Scan(&p, &so, &f); scanErr == nil && p != "" {
			keys = append(keys, "list:"+p+"|"+so+"|"+f)
		}
	}
	rows.Close()

	if _, err := tx.Exec(`DELETE FROM list_history`); err != nil {
		return err
	}
	if err := s.recordTombstonesTx(tx, keys, s.nowMillis()); err != nil {
		return err
	}
	return tx.Commit()
}

// --- Search History (by namespace e.g. video/comic/novel, max 20, case-insensitive dedup) ---

func (s *Store) ListSearchHistory(namespace string) ([]string, error) {
	if namespace == "" {
		namespace = "video"
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	rows, err := s.db.Query(`
		SELECT keyword FROM search_history
		WHERE namespace = ?
		ORDER BY updated_at DESC, seq DESC
		LIMIT ?`, namespace, MaxSearchHistory)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]string, 0)
	for rows.Next() {
		var kw string
		if err := rows.Scan(&kw); err != nil {
			return nil, err
		}
		out = append(out, kw)
	}
	return out, rows.Err()
}

func (s *Store) RecordSearchHistory(namespace, keyword string) error {
	if namespace == "" {
		namespace = "video"
	}
	trimmed := strings.TrimSpace(keyword)
	if trimmed == "" {
		return nil
	}
	lower := strings.ToLower(trimmed)
	nowMs := s.nowMillis()

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var maxSeq int64
	if err := tx.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM search_history WHERE namespace = ?`, namespace).Scan(&maxSeq); err != nil {
		return err
	}
	nextSeq := maxSeq + 1

	_, err = tx.Exec(`
		INSERT INTO search_history(namespace, keyword_lower, keyword, updated_at, seq)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(namespace, keyword_lower) DO UPDATE SET
			keyword = excluded.keyword,
			updated_at = excluded.updated_at,
			seq = excluded.seq`,
		namespace, lower, trimmed, nowMs, nextSeq,
	)
	if err != nil {
		return err
	}

	_, err = tx.Exec(`
		DELETE FROM search_history
		WHERE namespace = ? AND rowid NOT IN (
			SELECT rowid FROM search_history
			WHERE namespace = ?
			ORDER BY updated_at DESC, seq DESC
			LIMIT ?
		)`, namespace, namespace, MaxSearchHistory)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ClearSearchHistory(namespace string) error {
	if namespace == "" {
		namespace = "video"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM search_history WHERE namespace = ?`, namespace)
	return err
}
