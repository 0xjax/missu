package literature

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode"

	"app.missu/core/pkg/contract"
	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
)

func init() {
	// v0.39 的 ncruces/go-sqlite3 默认将 FTS5 拆为独立扩展模块，自动注册后所有连接均支持 FTS5。
	sqlite3.AutoExtension(fts5.Register)
}

const defaultPageSize = 50

// Repository 封装只读诗文 SQLite 库（v6），支持 FTS5 检索、分页、排序与热切换。
type Repository struct {
	mu         sync.RWMutex
	db         *sql.DB
	path       string
	generation int
}

// Open 打开指定路径的诗文 SQLite 数据库（只读模式，避免在资产目录产生写文件）。
func Open(path string) (*Repository, error) {
	db, err := openReadOnlySQLite(path)
	if err != nil {
		return nil, err
	}
	return &Repository{
		db:   db,
		path: path,
	}, nil
}

// Close 关闭当前底层数据库连接。
func (r *Repository) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.db == nil {
		return nil
	}
	err := r.db.Close()
	r.db = nil
	return err
}

// Generation 返回数据库热切换代数，每次 ReplaceDB 成功后递增。
func (r *Repository) Generation() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.generation
}

// Path 返回当前挂载的数据库路径。
func (r *Repository) Path() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.path
}

// WarmUp 验证底层数据库连接可用。
func (r *Repository) WarmUp(ctx context.Context) error {
	r.mu.RLock()
	db := r.db
	r.mu.RUnlock()
	if db == nil {
		return fmt.Errorf("literature repository is closed")
	}
	var one int
	return db.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

// Count 返回当前文库作品总数。
func (r *Repository) Count(ctx context.Context) (int, error) {
	r.mu.RLock()
	db := r.db
	r.mu.RUnlock()
	if db == nil {
		return 0, fmt.Errorf("literature repository is closed")
	}
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM works").Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// ReplaceDB 在互斥锁下热切换至新的诗文 SQLite 库；若新库打开或预热失败则保留原库。
func (r *Repository) ReplaceDB(path string) error {
	newDB, err := openReadOnlySQLite(path)
	if err != nil {
		return err
	}
	var one int
	if err := newDB.QueryRow("SELECT 1").Scan(&one); err != nil {
		_ = newDB.Close()
		return fmt.Errorf("warm up replacement db: %w", err)
	}

	r.mu.Lock()
	oldDB := r.db
	r.db = newDB
	r.path = path
	r.generation++
	r.mu.Unlock()

	if oldDB != nil {
		_ = oldDB.Close()
	}
	return nil
}

// GetByID 按作品 ID 查询完整诗文详情；未找到返回 (nil, nil)。
func (r *Repository) GetByID(ctx context.Context, id string) (*contract.LiteratureWork, error) {
	r.mu.RLock()
	db := r.db
	r.mu.RUnlock()
	if db == nil {
		return nil, fmt.Errorf("literature repository is closed")
	}

	const q = `SELECT id, kind, title, author, text, chapters, source, prominence, theme, notes, translation, appreciation
		FROM works WHERE id = ?`
	var (
		work             contract.LiteratureWork
		kindStr          string
		chaptersJSON     string
		themeJSON        string
		notesJSON        string
		translationJSON  string
		appreciationJSON string
	)
	err := db.QueryRowContext(ctx, q, id).Scan(
		&work.ID,
		&kindStr,
		&work.Title,
		&work.Author,
		&work.Text,
		&chaptersJSON,
		&work.Source,
		&work.Prominence,
		&themeJSON,
		&notesJSON,
		&translationJSON,
		&appreciationJSON,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	work.Kind = contract.LiteratureKind(kindStr)

	if chaptersJSON != "" {
		if err := json.Unmarshal([]byte(chaptersJSON), &work.Chapters); err != nil {
			return nil, fmt.Errorf("decode chapters for %s: %w", id, err)
		}
	}
	if themeJSON != "" {
		if err := json.Unmarshal([]byte(themeJSON), &work.Theme); err != nil {
			return nil, fmt.Errorf("decode theme for %s: %w", id, err)
		}
	}
	if notesJSON != "" {
		if err := json.Unmarshal([]byte(notesJSON), &work.Notes); err != nil {
			return nil, fmt.Errorf("decode notes for %s: %w", id, err)
		}
	}
	if translationJSON != "" {
		if err := json.Unmarshal([]byte(translationJSON), &work.Translation); err != nil {
			return nil, fmt.Errorf("decode translation for %s: %w", id, err)
		}
	}
	if appreciationJSON != "" {
		if err := json.Unmarshal([]byte(appreciationJSON), &work.Appreciation); err != nil {
			return nil, fmt.Errorf("decode appreciation for %s: %w", id, err)
		}
	}
	return &work, nil
}

// List 按体裁、排序、FTS5 关键词与收藏筛选分页查询作品摘要（LIMIT+1 判断 HasMore）。
func (r *Repository) List(
	ctx context.Context,
	kind contract.LiteratureKind,
	sortBy contract.LiteratureSort,
	query string,
	favoriteIDs []string,
	onlyFavorites bool,
	offset int,
	limit int,
) (*contract.LiteraturePage, error) {
	if limit <= 0 {
		limit = defaultPageSize
	}
	if offset < 0 {
		offset = 0
	}
	if onlyFavorites && len(favoriteIDs) == 0 {
		return &contract.LiteraturePage{
			Items:   []contract.LiteratureWorkSummary{},
			HasMore: false,
			Offset:  offset,
		}, nil
	}

	searchExpr, hasQuery := BuildSearchExpression(query)
	if hasQuery && searchExpr == "" {
		// 非空白但无有效词元（如纯标点），与 Kotlin 返回空结果保持一致。
		return &contract.LiteraturePage{
			Items:   []contract.LiteratureWorkSummary{},
			HasMore: false,
			Offset:  offset,
		}, nil
	}

	if sortBy == "" {
		sortBy = contract.LiteratureSortProminence
	}

	var (
		sb   strings.Builder
		args []any
	)
	sb.WriteString("SELECT id, kind, title, author, theme FROM works WHERE 1=1")
	if kind != contract.LiteratureKindAll {
		sb.WriteString(" AND kind = ?")
		args = append(args, string(kind))
	}
	if onlyFavorites {
		sortedFavs := make([]string, len(favoriteIDs))
		copy(sortedFavs, favoriteIDs)
		sort.Strings(sortedFavs)
		sb.WriteString(" AND id IN (")
		for i, id := range sortedFavs {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteByte('?')
			args = append(args, id)
		}
		sb.WriteByte(')')
	}
	if hasQuery {
		sb.WriteString(" AND rowid IN (SELECT rowid FROM works_search WHERE works_search MATCH ?)")
		args = append(args, searchExpr)
	}
	sb.WriteString(` ORDER BY
		CASE ? WHEN 'TITLE' THEN title WHEN 'AUTHOR' THEN author END COLLATE NOCASE,
		CASE WHEN ? = 'AUTHOR' THEN title END COLLATE NOCASE,
		prominence DESC, rowid
		LIMIT ? OFFSET ?`)
	args = append(args, string(sortBy), string(sortBy), limit+1, offset)

	r.mu.RLock()
	db := r.db
	r.mu.RUnlock()
	if db == nil {
		return nil, fmt.Errorf("literature repository is closed")
	}

	rows, err := db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]contract.LiteratureWorkSummary, 0, limit+1)
	for rows.Next() {
		var (
			item      contract.LiteratureWorkSummary
			kindStr   string
			themeJSON string
		)
		if err := rows.Scan(&item.ID, &kindStr, &item.Title, &item.Author, &themeJSON); err != nil {
			return nil, err
		}
		item.Kind = contract.LiteratureKind(kindStr)
		if themeJSON != "" {
			if err := json.Unmarshal([]byte(themeJSON), &item.Theme); err != nil {
				return nil, fmt.Errorf("decode theme for %s: %w", item.ID, err)
			}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return &contract.LiteraturePage{
		Items:   items,
		HasMore: hasMore,
		Offset:  offset,
	}, nil
}

// Tokenize 按与 Kotlin LiteratureRepository.kt 100% 同构的规则切分查询词：
// 连续汉字切为单字 unigram + 相邻双字 bigram；其余字母与数字保持整段 token；保持首次出现顺序去重。
func Tokenize(value string) []string {
	lower := strings.ToLower(value)
	runes := []rune(lower)
	seen := make(map[string]struct{})
	tokens := make([]string, 0, len(runes))
	add := func(tok string) {
		if tok == "" {
			return
		}
		if _, ok := seen[tok]; ok {
			return
		}
		seen[tok] = struct{}{}
		tokens = append(tokens, tok)
	}

	i := 0
	for i < len(runes) {
		r := runes[i]
		if unicode.Is(unicode.Han, r) {
			start := i
			for i < len(runes) && unicode.Is(unicode.Han, runes[i]) {
				i++
			}
			part := runes[start:i]
			for _, ch := range part {
				add(string(ch))
			}
			for j := 0; j+1 < len(part); j++ {
				add(string(part[j : j+2]))
			}
			continue
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			start := i
			for i < len(runes) && !unicode.Is(unicode.Han, runes[i]) && (unicode.IsLetter(runes[i]) || unicode.IsNumber(runes[i])) {
				i++
			}
			add(string(runes[start:i]))
			continue
		}
		i++
	}
	return tokens
}

// BuildSearchExpression 生成 FTS5 unicode61 MATCH 表达式。
// hasQuery 为 false 表示输入为空白，调用方不施加全文条件。
func BuildSearchExpression(query string) (expr string, hasQuery bool) {
	if strings.TrimSpace(query) == "" {
		return "", false
	}
	tokens := Tokenize(query)
	if len(tokens) == 0 {
		return "", true
	}
	parts := make([]string, len(tokens))
	for i, tok := range tokens {
		parts[i] = `"` + strings.ReplaceAll(tok, `"`, `""`) + `"`
	}
	return strings.Join(parts, " AND "), true
}

func openReadOnlySQLite(path string) (*sql.DB, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve sqlite path %s: %w", path, err)
	}
	uri := sqliteFileURI(absPath, "mode=ro&immutable=1")
	db, err := driver.Open(uri, fts5.Register)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	var one int
	if err := db.QueryRow("SELECT 1").Scan(&one); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("verify sqlite %s: %w", path, err)
	}
	return db, nil
}

// sqliteFileURI 将本地绝对路径（兼容 Windows 盘符与空格）转为 SQLite file: URI。
func sqliteFileURI(absPath, rawQuery string) string {
	slash := filepath.ToSlash(absPath)
	parts := strings.Split(slash, "/")
	for i, seg := range parts {
		// 保留 Windows 盘符如 "D:"，对其余路径段做转义以兼容空格与特殊字符。
		if i == 0 && len(seg) == 2 && seg[1] == ':' {
			continue
		}
		parts[i] = url.PathEscape(seg)
	}
	return (&url.URL{
		Scheme:   "file",
		Opaque:   strings.Join(parts, "/"),
		RawQuery: rawQuery,
	}).String()
}
