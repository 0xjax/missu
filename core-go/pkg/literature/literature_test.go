package literature

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"app.missu/core/pkg/contract"
)

func realAssetsDir(t *testing.T) string {
	t.Helper()
	// core-go/pkg/literature -> ../../../app/src/main/assets
	dir := filepath.Join("..", "..", "..", "app", "src", "main", "assets")
	abs, err := filepath.Abs(dir)
	if err != nil {
		t.Fatalf("resolve assets dir: %v", err)
	}
	return abs
}

func TestTokenizeAndSearchExpression(t *testing.T) {
	got := Tokenize("明月李白")
	want := []string{"明", "月", "李", "白", "明月", "月李", "李白"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Tokenize Han = %v, want %v", got, want)
	}

	gotMixed := Tokenize("LiBai 诗300首!")
	wantMixed := []string{"libai", "诗", "300", "首"}
	if !reflect.DeepEqual(gotMixed, wantMixed) {
		t.Fatalf("Tokenize mixed = %v, want %v", gotMixed, wantMixed)
	}

	expr, has := BuildSearchExpression("明月")
	if !has || expr != `"明" AND "月" AND "明月"` {
		t.Fatalf("BuildSearchExpression(明月) = (%q, %v)", expr, has)
	}

	exprBlank, hasBlank := BuildSearchExpression("   \t ")
	if hasBlank || exprBlank != "" {
		t.Fatalf("BuildSearchExpression(blank) = (%q, %v)", exprBlank, hasBlank)
	}
}

func TestRealCoreDatabase(t *testing.T) {
	assets := realAssetsDir(t)
	dbPath := filepath.Join(assets, "literature-core.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("real literature-core.db missing at %s: %v", dbPath, err)
	}

	repo, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open real literature-core.db: %v", err)
	}
	defer repo.Close()

	ctx := context.Background()
	if err := repo.WarmUp(ctx); err != nil {
		t.Fatalf("WarmUp: %v", err)
	}

	count, err := repo.Count(ctx)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if count != 10011 {
		t.Fatalf("real literature-core.db count = %d, want 10011", count)
	}

	// FTS5 检索测试：明月、李白、道德经
	for _, q := range []string{"明月", "李白", "道德经"} {
		page, err := repo.List(ctx, contract.LiteratureKindAll, contract.LiteratureSortProminence, q, nil, false, 0, 20)
		if err != nil {
			t.Fatalf("List query=%q: %v", q, err)
		}
		if len(page.Items) == 0 {
			t.Fatalf("expected non-empty FTS5 results for %q", q)
		}
	}

	// 纯标点查询返回空结果而非报错
	punctPage, err := repo.List(ctx, contract.LiteratureKindAll, contract.LiteratureSortProminence, "!!!", nil, false, 0, 10)
	if err != nil {
		t.Fatalf("List punctuation query: %v", err)
	}
	if len(punctPage.Items) != 0 || punctPage.HasMore {
		t.Fatalf("expected empty page for punctuation-only query, got %+v", punctPage)
	}

	// 体裁筛选 + 分页 LIMIT+1（精简库包含 POEM/CI/PROSE/BOOK，QU 可能为空但仍须严格匹配体裁）
	nonEmptyKinds := map[contract.LiteratureKind]bool{
		contract.LiteratureKindPoem:  true,
		contract.LiteratureKindCi:    true,
		contract.LiteratureKindProse: true,
		contract.LiteratureKindBook:  true,
	}
	for _, kind := range []contract.LiteratureKind{
		contract.LiteratureKindPoem,
		contract.LiteratureKindCi,
		contract.LiteratureKindQu,
		contract.LiteratureKindProse,
		contract.LiteratureKindBook,
	} {
		page, err := repo.List(ctx, kind, contract.LiteratureSortProminence, "", nil, false, 0, 5)
		if err != nil {
			t.Fatalf("List kind=%s: %v", kind, err)
		}
		if nonEmptyKinds[kind] && len(page.Items) == 0 {
			t.Fatalf("expected works for kind %s", kind)
		}
		for _, item := range page.Items {
			if item.Kind != kind {
				t.Fatalf("kind filter mismatch: got %s, want %s", item.Kind, kind)
			}
		}
	}

	// 排序维度：TITLE / AUTHOR / PROMINENCE
	for _, sortBy := range []contract.LiteratureSort{
		contract.LiteratureSortProminence,
		contract.LiteratureSortTitle,
		contract.LiteratureSortAuthor,
	} {
		p1, err := repo.List(ctx, contract.LiteratureKindPoem, sortBy, "", nil, false, 0, 10)
		if err != nil {
			t.Fatalf("List sort=%s: %v", sortBy, err)
		}
		if len(p1.Items) != 10 || !p1.HasMore {
			t.Fatalf("sort=%s page1 len=%d hasMore=%v", sortBy, len(p1.Items), p1.HasMore)
		}
		if sortBy == contract.LiteratureSortTitle {
			for i := 1; i < len(p1.Items); i++ {
				if strings.ToLower(p1.Items[i-1].Title) > strings.ToLower(p1.Items[i].Title) {
					t.Fatalf("TITLE sort out of order: %q > %q", p1.Items[i-1].Title, p1.Items[i].Title)
				}
			}
		}
		if sortBy == contract.LiteratureSortAuthor {
			for i := 1; i < len(p1.Items); i++ {
				if strings.ToLower(p1.Items[i-1].Author) > strings.ToLower(p1.Items[i].Author) {
					t.Fatalf("AUTHOR sort out of order: %q > %q", p1.Items[i-1].Author, p1.Items[i].Author)
				}
			}
		}
	}

	// GetByID 与收藏筛选
	firstPage, err := repo.List(ctx, contract.LiteratureKindAll, contract.LiteratureSortProminence, "李白", nil, false, 0, 3)
	if err != nil || len(firstPage.Items) < 2 {
		t.Fatalf("seed favorites: err=%v len=%d", err, len(firstPage.Items))
	}
	work, err := repo.GetByID(ctx, firstPage.Items[0].ID)
	if err != nil || work == nil {
		t.Fatalf("GetByID(%s): work=%v err=%v", firstPage.Items[0].ID, work, err)
	}
	if work.Title == "" || work.Author == "" {
		t.Fatalf("unexpected empty fields on work: %+v", work)
	}

	missing, err := repo.GetByID(ctx, "__does_not_exist__")
	if err != nil || missing != nil {
		t.Fatalf("GetByID missing: work=%v err=%v", missing, err)
	}

	favIDs := []string{firstPage.Items[0].ID, firstPage.Items[1].ID}
	favPage, err := repo.List(ctx, contract.LiteratureKindAll, contract.LiteratureSortProminence, "", favIDs, true, 0, 10)
	if err != nil {
		t.Fatalf("List favorites: %v", err)
	}
	if len(favPage.Items) != 2 || favPage.HasMore {
		t.Fatalf("favorites page len=%d hasMore=%v, want 2/false", len(favPage.Items), favPage.HasMore)
	}

	emptyFavPage, err := repo.List(ctx, contract.LiteratureKindAll, contract.LiteratureSortProminence, "", nil, true, 0, 10)
	if err != nil || len(emptyFavPage.Items) != 0 {
		t.Fatalf("empty favorites page: err=%v len=%d", err, len(emptyFavPage.Items))
	}
}

func TestPackManagerLifecycle(t *testing.T) {
	tmp := t.TempDir()
	corePath := filepath.Join(tmp, "core.db")
	fullSrcPath := filepath.Join(tmp, "full-src.db")
	createMiniLitDB(t, corePath, 2)
	createMiniLitDB(t, fullSrcPath, 5)

	fullRaw, err := os.ReadFile(fullSrcPath)
	if err != nil {
		t.Fatalf("read full src db: %v", err)
	}
	fullDBHash := sha256Hex(fullRaw)

	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	if _, err := gzw.Write(fullRaw); err != nil {
		t.Fatalf("gzip full db: %v", err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	gzBytes := gzBuf.Bytes()
	gzHash := sha256Hex(gzBytes)

	manifest := FullPack{
		FileName:        "literature-full.db.gz",
		DatabaseVersion: 6,
		WorkCount:       5,
		Bytes:           int64(len(gzBytes)),
		SHA256:          gzHash,
		DatabaseBytes:   int64(len(fullRaw)),
		DatabaseSHA256:  fullDBHash,
	}

	var mu sync.Mutex
	corruptArchive := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/literature-manifest.json":
			_ = json.NewEncoder(w).Encode(manifest)
		case "/literature-full.db.gz":
			mu.Lock()
			corrupt := corruptArchive
			mu.Unlock()
			if corrupt {
				bad := append([]byte(nil), gzBytes...)
				bad[len(bad)-1] ^= 0xff
				_, _ = w.Write(bad)
				return
			}
			_, _ = w.Write(gzBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	catalogBytes, _ := json.Marshal(map[string]any{
		"databaseVersion": 6,
		"core": map[string]any{
			"workCount": 2,
			"bytes":     1024,
			"sha256":    strings.Repeat("a", 64),
		},
		"full": manifest,
	})

	repo, err := Open(corePath)
	if err != nil {
		t.Fatalf("Open core: %v", err)
	}
	defer repo.Close()

	pm, err := NewPackManager(PackManagerConfig{
		CoreDBPath:   corePath,
		CatalogBytes: catalogBytes,
		DataDir:      filepath.Join(tmp, "data"),
		BaseURL:      srv.URL,
		HTTPClient:   srv.Client(),
	}, repo)
	if err != nil {
		t.Fatalf("NewPackManager: %v", err)
	}

	// 1. 损坏压缩包必须被 SHA-256 拦截
	mu.Lock()
	corruptArchive = true
	mu.Unlock()
	if err := pm.DownloadFull(context.Background(), nil); err == nil {
		t.Fatalf("expected checksum error for corrupt archive")
	}
	if pm.Status().UsingFull {
		t.Fatalf("should still be on core after corrupt download")
	}

	// 2. 正常下载、双重校验、热切换
	mu.Lock()
	corruptArchive = false
	mu.Unlock()
	var progressCount int
	if err := pm.DownloadFull(context.Background(), func(st contract.LiteraturePackStatus) {
		progressCount++
	}); err != nil {
		t.Fatalf("DownloadFull: %v", err)
	}
	if progressCount == 0 {
		t.Fatalf("expected progress callback invocations")
	}
	if !pm.Status().UsingFull || pm.Status().ActiveSHA256 != gzHash {
		t.Fatalf("unexpected pack status after download: %+v", pm.Status())
	}
	n, err := repo.Count(context.Background())
	if err != nil || n != 5 {
		t.Fatalf("Count after swap = %d, err=%v (want 5)", n, err)
	}
	if repo.Generation() != 1 {
		t.Fatalf("Generation = %d, want 1", repo.Generation())
	}

	// 3. 删除完整库并回退精简库
	if err := pm.DeleteFull(context.Background()); err != nil {
		t.Fatalf("DeleteFull: %v", err)
	}
	if pm.Status().UsingFull {
		t.Fatalf("expected UsingFull=false after DeleteFull")
	}
	n, err = repo.Count(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("Count after revert = %d, err=%v (want 2)", n, err)
	}
}

func createMiniLitDB(t *testing.T, path string, works int) {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("open mini db: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE works (
			id TEXT PRIMARY KEY NOT NULL,
			kind TEXT NOT NULL,
			title TEXT NOT NULL,
			author TEXT NOT NULL,
			text TEXT NOT NULL,
			chapters TEXT NOT NULL,
			source TEXT NOT NULL,
			prominence INTEGER NOT NULL,
			theme TEXT NOT NULL,
			notes TEXT NOT NULL,
			translation TEXT NOT NULL,
			appreciation TEXT NOT NULL
		)`,
		`CREATE VIRTUAL TABLE works_search USING fts5(tokens, tokenize='unicode61')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("init mini db: %v", err)
		}
	}
	for i := 1; i <= works; i++ {
		id := "w-" + string(rune('0'+i))
		if _, err := db.Exec(
			`INSERT INTO works VALUES (?, 'POEM', ?, '李白', '床前明月光', '[]', 'test', ?, '{}', '{}', '{}', '{}')`,
			id, "静夜思"+id, 100-i,
		); err != nil {
			t.Fatalf("insert work: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO works_search(rowid, tokens) VALUES (?, '明 月 明月 李 白 李白')`, i); err != nil {
			t.Fatalf("insert fts: %v", err)
		}
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
