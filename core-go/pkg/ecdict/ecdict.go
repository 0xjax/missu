package ecdict

import (
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	"app.missu/core/pkg/contract"
	_ "github.com/ncruces/go-sqlite3/driver"
)

// Dictionary 提供离线英汉词典查询：优先查询可选挂载的 ECDICT SQLite（stardict 表），
// 未挂载或未命中时回落至内置精简核心词表，并对常见英文词形变化做词元归并。
type Dictionary struct {
	mu   sync.RWMutex
	db   *sql.DB
	path string
}

// New 创建仅含内置精简核心词表的词典实例。
func New() *Dictionary {
	return &Dictionary{}
}

// HasFullDB 报告当前是否已成功挂载外部 ECDICT SQLite 数据库。
func (d *Dictionary) HasFullDB() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.db != nil
}

// LoadDB 打开并校验标准 ECDICT SQLite 库（含 stardict 表），在锁保护下原子替换当前连接。
func (d *Dictionary) LoadDB(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve ecdict path %s: %w", path, err)
	}
	slash := filepath.ToSlash(absPath)
	parts := strings.Split(slash, "/")
	for i, seg := range parts {
		if i == 0 && len(seg) == 2 && seg[1] == ':' {
			continue
		}
		parts[i] = url.PathEscape(seg)
	}
	uri := (&url.URL{
		Scheme:   "file",
		Opaque:   strings.Join(parts, "/"),
		RawQuery: "mode=ro",
	}).String()

	db, err := sql.Open("sqlite3", uri)
	if err != nil {
		return fmt.Errorf("open ecdict sqlite %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)

	// 验证 stardict 表及核心列存在
	var probe string
	err = db.QueryRow(`SELECT word FROM stardict LIMIT 1`).Scan(&probe)
	if err != nil && err != sql.ErrNoRows {
		_ = db.Close()
		return fmt.Errorf("validate ecdict stardict table: %w", err)
	}

	d.mu.Lock()
	old := d.db
	d.db = db
	d.path = path
	d.mu.Unlock()

	if old != nil {
		_ = old.Close()
	}
	return nil
}

// Close 关闭已挂载的外部 ECDICT SQLite 数据库。
func (d *Dictionary) Close() error {
	d.mu.Lock()
	old := d.db
	d.db = nil
	d.path = ""
	d.mu.Unlock()
	if old != nil {
		return old.Close()
	}
	return nil
}

// Lookup 查词：先清洗标点与大小写，再按原词与词形还原候选依次查找外部 SQLite 与内置核心词表。
func (d *Dictionary) Lookup(word string) (*contract.DictEntry, bool) {
	norm := Normalize(word)
	if norm == "" {
		return nil, false
	}
	candidates := lemmaCandidates(norm)

	d.mu.RLock()
	db := d.db
	d.mu.RUnlock()

	if db != nil {
		for _, cand := range candidates {
			if entry, ok := querySQLite(db, cand); ok {
				return entry, true
			}
		}
	}

	for _, cand := range candidates {
		if entry, ok := coreWords[cand]; ok {
			cp := entry
			return &cp, true
		}
	}
	return nil, false
}

// Normalize 将用户输入清洗为小写纯英文词形，剥离首尾标点、引号及所有格后缀（'s / ’s）。
func Normalize(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// 统一弯引号以便剥离所有格
	s = strings.ReplaceAll(s, "’", "'")
	s = strings.ReplaceAll(s, "‘", "'")

	// 剥离首尾非字母字符
	s = strings.TrimFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r)
	})
	s = strings.ToLower(s)
	if strings.HasSuffix(s, "'s") && len(s) > 2 {
		s = s[:len(s)-2]
	}
	s = strings.TrimFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r)
	})
	return s
}

func querySQLite(db *sql.DB, word string) (*contract.DictEntry, bool) {
	const q = `SELECT word,
		COALESCE(phonetic, ''),
		COALESCE(definition, ''),
		COALESCE(translation, ''),
		COALESCE(exchange, '')
		FROM stardict WHERE word = ? COLLATE NOCASE LIMIT 1`
	var e contract.DictEntry
	err := db.QueryRow(q, word).Scan(&e.Word, &e.Phonetic, &e.Definition, &e.Translation, &e.Exchange)
	if err != nil {
		return nil, false
	}
	return &e, true
}

// lemmaCandidates 生成常见英文屈折/派生词形归并候选列表（原词排首位，保持去重顺序）。
func lemmaCandidates(word string) []string {
	seen := make(map[string]struct{}, 12)
	out := make([]string, 0, 12)
	add := func(cand string) {
		if len(cand) < 2 {
			return
		}
		if _, ok := seen[cand]; ok {
			return
		}
		seen[cand] = struct{}{}
		out = append(out, cand)
	}

	add(word)

	// 复数与第三人称单数
	if strings.HasSuffix(word, "ies") && len(word) > 4 {
		add(word[:len(word)-3] + "y")
	}
	if strings.HasSuffix(word, "ves") && len(word) > 4 {
		add(word[:len(word)-3] + "f")
		add(word[:len(word)-3] + "fe")
	}
	if strings.HasSuffix(word, "es") && len(word) > 3 {
		add(word[:len(word)-2])
		add(word[:len(word)-1])
	}
	if strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") && len(word) > 2 {
		add(word[:len(word)-1])
	}

	// 过去式 / 过去分词
	if strings.HasSuffix(word, "ied") && len(word) > 4 {
		add(word[:len(word)-3] + "y")
	}
	if strings.HasSuffix(word, "ed") && len(word) > 3 {
		stem := word[:len(word)-2]
		add(stem)
		add(word[:len(word)-1]) // gazed -> gaze
		if hasDoubledConsonant(stem) {
			add(stem[:len(stem)-1]) // stopped -> stop
		}
	}

	// 现在分词 / 动名词
	if strings.HasSuffix(word, "ying") && len(word) > 4 {
		add(word[:len(word)-4] + "ie") // dying -> die
	}
	if strings.HasSuffix(word, "ing") && len(word) > 4 {
		stem := word[:len(word)-3]
		add(stem)
		add(stem + "e") // blazing -> blaze
		if hasDoubledConsonant(stem) {
			add(stem[:len(stem)-1]) // running -> run
		}
	}

	// 副词 -ly
	if strings.HasSuffix(word, "ily") && len(word) > 4 {
		add(word[:len(word)-3] + "y") // heavily -> heavy
	}
	if strings.HasSuffix(word, "ally") && len(word) > 5 {
		add(word[:len(word)-2]) // magically -> magical
	}
	if strings.HasSuffix(word, "ly") && len(word) > 3 {
		add(word[:len(word)-2]) // fiercely -> fierce
		add(word[:len(word)-2] + "le")
	}

	// 比较级 / 最高级
	if strings.HasSuffix(word, "ier") && len(word) > 4 {
		add(word[:len(word)-3] + "y")
	}
	if strings.HasSuffix(word, "iest") && len(word) > 5 {
		add(word[:len(word)-4] + "y")
	}
	if strings.HasSuffix(word, "er") && len(word) > 3 {
		stem := word[:len(word)-2]
		add(stem)
		add(word[:len(word)-1])
		if hasDoubledConsonant(stem) {
			add(stem[:len(stem)-1])
		}
	}
	if strings.HasSuffix(word, "est") && len(word) > 4 {
		stem := word[:len(word)-3]
		add(stem)
		add(word[:len(word)-2])
		if hasDoubledConsonant(stem) {
			add(stem[:len(stem)-1])
		}
	}

	return out
}

func hasDoubledConsonant(s string) bool {
	if len(s) < 3 {
		return false
	}
	last := s[len(s)-1]
	prev := s[len(s)-2]
	if last != prev {
		return false
	}
	switch last {
	case 'a', 'e', 'i', 'o', 'u':
		return false
	default:
		return last >= 'a' && last <= 'z'
	}
}
