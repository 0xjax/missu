package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"
)

const currentSchemaVersion = 1

const (
	MaxVideoHistory      = 200
	MaxVideoFavorites    = 500
	MaxComicFavorites    = 500
	MaxComicHistory      = 200
	MaxNovelFavorites    = 500
	MaxNovelHistory      = 200
	MaxLiteratureHistory = 200
	MaxUnpinnedListHist  = 20
	MaxSearchHistory     = 20
	UsageRetainedDays    = 90
)

// Store 是统一的非敏感本地 SQLite 存储（user.db，WAL 模式，纯 Go 零 CGO）。
type Store struct {
	mu  sync.Mutex
	db  *sql.DB
	now func() time.Time
}

// Open 打开或创建 user.db，启用 WAL 模式并执行版本化迁移。
// 传入 ":memory:" 可创建纯内存数据库用于测试。
func Open(path string) (*Store, error) {
	if path != ":memory:" {
		if dir := filepath.Dir(path); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("create store dir: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, fmt.Errorf("open user store %s: %w", path, err)
	}
	// 单连接串行写避免 SQLITE_BUSY，兼顾事务一致性与高并发安全。
	db.SetMaxOpenConns(1)

	s := &Store{
		db:  db,
		now: time.Now,
	}
	if err := s.initPragmas(path != ":memory:"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close 关闭底层数据库连接。
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *Store) nowMillis() int64 {
	return s.now().UnixMilli()
}

func (s *Store) initPragmas(fileBacked bool) error {
	pragmas := []string{
		"PRAGMA busy_timeout = 10000",
		"PRAGMA foreign_keys = ON",
		"PRAGMA synchronous = NORMAL",
	}
	if fileBacked {
		pragmas = append([]string{"PRAGMA journal_mode = WAL"}, pragmas...)
	}
	for _, p := range pragmas {
		if _, err := s.db.Exec(p); err != nil {
			return fmt.Errorf("exec %s: %w", p, err)
		}
	}
	return nil
}

func (s *Store) migrate() error {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("read user_version: %w", err)
	}
	if version >= currentSchemaVersion {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if version < 1 {
		if err := applyMigrationV1(tx); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", currentSchemaVersion)); err != nil {
		return fmt.Errorf("set user_version: %w", err)
	}
	return tx.Commit()
}

func applyMigrationV1(tx *sql.Tx) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS video_history (
			source_id TEXT NOT NULL,
			id TEXT NOT NULL,
			title TEXT NOT NULL,
			thumbnail_url TEXT NOT NULL DEFAULT '',
			duration TEXT NOT NULL DEFAULT '',
			position_ms INTEGER NOT NULL DEFAULT 0,
			episode_id TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (source_id, id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_video_history_updated ON video_history(updated_at DESC)`,

		`CREATE TABLE IF NOT EXISTS video_favorites (
			source TEXT NOT NULL,
			video_id TEXT NOT NULL,
			title TEXT NOT NULL,
			cover_url TEXT NOT NULL DEFAULT '',
			cover_referer TEXT NOT NULL DEFAULT '',
			duration TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (source, video_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_video_favorites_updated ON video_favorites(updated_at DESC)`,

		`CREATE TABLE IF NOT EXISTS comic_favorites (
			source TEXT NOT NULL,
			manga_id TEXT NOT NULL,
			title TEXT NOT NULL,
			cover_url TEXT NOT NULL DEFAULT '',
			cover_referer TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (source, manga_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_comic_favorites_updated ON comic_favorites(updated_at DESC)`,

		`CREATE TABLE IF NOT EXISTS comic_history (
			source TEXT NOT NULL,
			manga_id TEXT NOT NULL,
			title TEXT NOT NULL,
			cover_url TEXT NOT NULL DEFAULT '',
			cover_referer TEXT NOT NULL DEFAULT '',
			chapter_id TEXT NOT NULL,
			chapter_title TEXT NOT NULL DEFAULT '',
			page INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (source, manga_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_comic_history_updated ON comic_history(updated_at DESC)`,

		`CREATE TABLE IF NOT EXISTS novel_favorites (
			source TEXT NOT NULL,
			novel_id TEXT NOT NULL,
			title TEXT NOT NULL,
			cover_url TEXT NOT NULL DEFAULT '',
			cover_referer TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (source, novel_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_novel_favorites_updated ON novel_favorites(updated_at DESC)`,

		`CREATE TABLE IF NOT EXISTS novel_history (
			source TEXT NOT NULL,
			novel_id TEXT NOT NULL,
			title TEXT NOT NULL,
			cover_url TEXT NOT NULL DEFAULT '',
			cover_referer TEXT NOT NULL DEFAULT '',
			chapter_id TEXT NOT NULL,
			chapter_title TEXT NOT NULL DEFAULT '',
			paragraph INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (source, novel_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_novel_history_updated ON novel_history(updated_at DESC)`,

		`CREATE TABLE IF NOT EXISTS literature_favorites (
			id TEXT PRIMARY KEY NOT NULL,
			created_at INTEGER NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS literature_history (
			id TEXT PRIMARY KEY NOT NULL,
			title TEXT NOT NULL,
			author TEXT NOT NULL,
			kind TEXT NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_literature_history_updated ON literature_history(updated_at DESC)`,

		`CREATE TABLE IF NOT EXISTS list_history (
			norm_path TEXT NOT NULL,
			sort TEXT NOT NULL,
			filter TEXT NOT NULL,
			raw_path TEXT NOT NULL,
			title TEXT NOT NULL,
			updated_at INTEGER NOT NULL,
			pinned INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (norm_path, sort, filter)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_list_history_order ON list_history(pinned DESC, updated_at DESC)`,

		`CREATE TABLE IF NOT EXISTS search_history (
			namespace TEXT NOT NULL,
			keyword_lower TEXT NOT NULL,
			keyword TEXT NOT NULL,
			updated_at INTEGER NOT NULL,
			seq INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (namespace, keyword_lower)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_search_history_order ON search_history(namespace, updated_at DESC, seq DESC)`,

		`CREATE TABLE IF NOT EXISTS kv_prefs (
			namespace TEXT NOT NULL,
			key TEXT NOT NULL,
			value TEXT NOT NULL,
			updated_at INTEGER NOT NULL,
			PRIMARY KEY (namespace, key)
		)`,

		`CREATE TABLE IF NOT EXISTS usage_stats (
			date TEXT NOT NULL,
			category TEXT NOT NULL,
			duration_ms INTEGER NOT NULL,
			PRIMARY KEY (date, category)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_usage_stats_date ON usage_stats(date)`,
	}

	for _, stmt := range stmts {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("migration v1 failed: %w", err)
		}
	}
	return nil
}
