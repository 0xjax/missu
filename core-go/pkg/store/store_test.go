package store

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "user.db")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%s): %v", path, err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestVideoHistoryAndFavoritesCaps(t *testing.T) {
	s := openTestStore(t)

	// 写入 210 条不同视频历史，应截断至 200 且保留最新
	for i := 1; i <= 210; i++ {
		err := s.RecordVideoHistory(contract.VideoHistoryEntry{
			ID:         fmt.Sprintf("v-%03d", i),
			SourceID:   "baofeng",
			Title:      fmt.Sprintf("Video %d", i),
			PositionMs: int64(i * 1000),
			UpdatedAt:  int64(i),
		})
		if err != nil {
			t.Fatalf("RecordVideoHistory(%d): %v", i, err)
		}
	}
	hist, err := s.ListVideoHistory(0)
	if err != nil {
		t.Fatalf("ListVideoHistory: %v", err)
	}
	if len(hist) != MaxVideoHistory {
		t.Fatalf("video history len = %d, want %d", len(hist), MaxVideoHistory)
	}
	if hist[0].ID != "v-210" || hist[len(hist)-1].ID != "v-011" {
		t.Fatalf("unexpected history bounds: first=%s last=%s", hist[0].ID, hist[len(hist)-1].ID)
	}

	// 同 ID 不同 source_id 不合并（不跨源合并）
	if err := s.RecordVideoHistory(contract.VideoHistoryEntry{
		ID:        "v-210",
		SourceID:  "liangzi",
		Title:     "Other Source",
		UpdatedAt: 999,
	}); err != nil {
		t.Fatalf("RecordVideoHistory other source: %v", err)
	}
	if _, ok, err := s.GetVideoHistory("baofeng", "v-210"); err != nil || !ok {
		t.Fatalf("baofeng v-210 should still exist: ok=%v err=%v", ok, err)
	}
	if _, ok, err := s.GetVideoHistory("liangzi", "v-210"); err != nil || !ok {
		t.Fatalf("liangzi v-210 should exist: ok=%v err=%v", ok, err)
	}

	// 收藏上限 500 + Toggle 移除
	for i := 1; i <= 505; i++ {
		added, err := s.ToggleVideoFavorite(contract.VideoFavoriteEntry{
			Source:    "baofeng",
			VideoID:   fmt.Sprintf("f-%03d", i),
			Title:     fmt.Sprintf("Fav %d", i),
			UpdatedAt: int64(i),
		})
		if err != nil || !added {
			t.Fatalf("ToggleVideoFavorite(%d): added=%v err=%v", i, added, err)
		}
	}
	favs, err := s.ListVideoFavorites()
	if err != nil || len(favs) != MaxVideoFavorites {
		t.Fatalf("video favorites len = %d, err=%v, want %d", len(favs), err, MaxVideoFavorites)
	}
	added, err := s.ToggleVideoFavorite(contract.VideoFavoriteEntry{Source: "baofeng", VideoID: "f-505"})
	if err != nil || added {
		t.Fatalf("ToggleVideoFavorite remove: added=%v err=%v", added, err)
	}
}

func TestComicNovelLiteratureStores(t *testing.T) {
	s := openTestStore(t)

	// Comic favorites & history
	for i := 1; i <= 205; i++ {
		if err := s.RecordComicHistory(contract.ComicHistoryEntry{
			Source:       "manhuagui",
			MangaID:      fmt.Sprintf("c-%d", i),
			Title:        "Comic",
			ChapterID:    "ch1",
			ChapterTitle: "Ch 1",
			Page:         i,
			UpdatedAt:    int64(i),
		}); err != nil {
			t.Fatalf("RecordComicHistory: %v", err)
		}
	}
	ch, err := s.ListComicHistory()
	if err != nil || len(ch) != MaxComicHistory {
		t.Fatalf("comic history len=%d err=%v, want %d", len(ch), err, MaxComicHistory)
	}
	if err := s.UpdateComicPosition("manhuagui", "c-205", "ch2", "Ch 2", 12); err != nil {
		t.Fatalf("UpdateComicPosition: %v", err)
	}
	gotC, ok, err := s.GetComicHistory("manhuagui", "c-205")
	if err != nil || !ok || gotC.ChapterID != "ch2" || gotC.Page != 12 {
		t.Fatalf("GetComicHistory after update: %+v ok=%v err=%v", gotC, ok, err)
	}

	// Novel favorites & history
	added, err := s.ToggleNovelFavorite(contract.NovelFavoriteEntry{
		Source:  "asura",
		NovelID: "n-1",
		Title:   "Novel 1",
	})
	if err != nil || !added {
		t.Fatalf("ToggleNovelFavorite: added=%v err=%v", added, err)
	}
	if err := s.RecordNovelHistory(contract.NovelHistoryEntry{
		Source:       "asura",
		NovelID:      "n-1",
		Title:        "Novel 1",
		ChapterID:    "c1",
		ChapterTitle: "Chapter 1",
		Paragraph:    3,
	}); err != nil {
		t.Fatalf("RecordNovelHistory: %v", err)
	}
	if err := s.UpdateNovelPosition("asura", "n-1", "c2", "Chapter 2", 9); err != nil {
		t.Fatalf("UpdateNovelPosition: %v", err)
	}
	gotN, ok, err := s.GetNovelHistory("asura", "n-1")
	if err != nil || !ok || gotN.Paragraph != 9 || gotN.ChapterID != "c2" {
		t.Fatalf("GetNovelHistory: %+v ok=%v err=%v", gotN, ok, err)
	}

	// Literature favorites (unbounded) & history (cap 200)
	for i := 0; i < 520; i++ {
		if _, err := s.ToggleLiteratureFavorite(fmt.Sprintf("lit-%04d", i)); err != nil {
			t.Fatalf("ToggleLiteratureFavorite: %v", err)
		}
	}
	litFavs, err := s.ListLiteratureFavorites()
	if err != nil || len(litFavs) != 520 {
		t.Fatalf("literature favorites should be unbounded, got %d (err=%v)", len(litFavs), err)
	}
	for i := 1; i <= 205; i++ {
		if err := s.RecordLiteratureHistory(contract.LiteratureHistoryEntry{
			ID:        fmt.Sprintf("w-%d", i),
			Title:     "静夜思",
			Author:    "李白",
			Kind:      contract.LiteratureKindPoem,
			UpdatedAt: int64(i),
		}); err != nil {
			t.Fatalf("RecordLiteratureHistory: %v", err)
		}
	}
	litHist, err := s.ListLiteratureHistory()
	if err != nil || len(litHist) != MaxLiteratureHistory {
		t.Fatalf("literature history len=%d err=%v, want %d", len(litHist), err, MaxLiteratureHistory)
	}
}

func TestListHistoryAndSearchHistory(t *testing.T) {
	s := openTestStore(t)

	// 置顶 25 条，均应保留（无上限）
	for i := 1; i <= 25; i++ {
		q := contract.VideoListQuery{Path: fmt.Sprintf("/cn/genres/pin-%d", i)}
		if err := s.RecordListHistory(contract.ListHistoryEntry{
			Title:     fmt.Sprintf("Pinned %d", i),
			Query:     q,
			UpdatedAt: int64(i),
			Pinned:    true,
		}); err != nil {
			t.Fatalf("RecordListHistory pinned: %v", err)
		}
	}
	// 再写 25 条未置顶，应仅保留最新 20 条未置顶
	for i := 1; i <= 25; i++ {
		q := contract.VideoListQuery{Path: fmt.Sprintf("/dm12/ja/genres/unpin-%d?page=2", i)}
		if err := s.RecordListHistory(contract.ListHistoryEntry{
			Title:     fmt.Sprintf("Unpinned %d", i),
			Query:     q,
			UpdatedAt: int64(100 + i),
		}); err != nil {
			t.Fatalf("RecordListHistory unpinned: %v", err)
		}
	}

	// 同规范路径去重并保持已有 pinned 状态
	if err := s.RecordListHistory(contract.ListHistoryEntry{
		Title:     "Pinned 1 Updated",
		Query:     contract.VideoListQuery{Path: "/dm99/en/genres/pin-1?foo=bar"},
		UpdatedAt: 999,
		Pinned:    false, // 应沿用已有 pinned=true
	}); err != nil {
		t.Fatalf("RecordListHistory dedup: %v", err)
	}

	entries, err := s.ListListHistory()
	if err != nil {
		t.Fatalf("ListListHistory: %v", err)
	}
	if len(entries) != 45 {
		t.Fatalf("list history len = %d, want 25 pinned + 20 unpinned = 45", len(entries))
	}
	if !entries[0].Pinned || entries[0].Title != "Pinned 1 Updated" {
		t.Fatalf("expected updated pinned entry first, got %+v", entries[0])
	}

	// TogglePin
	pinned, err := s.ToggleListHistoryPin(contract.VideoListQuery{Path: "/genres/pin-1"})
	if err != nil || pinned {
		t.Fatalf("ToggleListHistoryPin expected false, got pinned=%v err=%v", pinned, err)
	}

	// Search history: 命名空间隔离 + 大小写不敏感去重 + 上限 20
	for i := 1; i <= 25; i++ {
		if err := s.RecordSearchHistory("video", fmt.Sprintf("Key-%02d", i)); err != nil {
			t.Fatalf("RecordSearchHistory: %v", err)
		}
	}
	if err := s.RecordSearchHistory("video", "  key-20  "); err != nil {
		t.Fatalf("RecordSearchHistory case dedup: %v", err)
	}
	if err := s.RecordSearchHistory("comic", "Solo"); err != nil {
		t.Fatalf("RecordSearchHistory comic: %v", err)
	}
	vSearch, err := s.ListSearchHistory("video")
	if err != nil || len(vSearch) != MaxSearchHistory {
		t.Fatalf("video search len=%d err=%v, want %d", len(vSearch), err, MaxSearchHistory)
	}
	if vSearch[0] != "key-20" {
		t.Fatalf("expected case-insensitive deduped keyword at front, got %q", vSearch[0])
	}
	cSearch, err := s.ListSearchHistory("comic")
	if err != nil || !reflect.DeepEqual(cSearch, []string{"Solo"}) {
		t.Fatalf("comic search = %v, err=%v", cSearch, err)
	}
}

func TestKVPreferences(t *testing.T) {
	s := openTestStore(t)

	// list_query & list_sort 按 VideoListSortGroup 归组
	q := contract.VideoListQuery{
		Path:   "/cn/actresses/foo",
		Sort:   contract.SortWeeklyViews,
		Filter: contract.FilterChineseSubtitle,
	}
	if err := s.SetListQuery(q); err != nil {
		t.Fatalf("SetListQuery: %v", err)
	}
	gotQ, err := s.GetListQuery("/en/actresses/bar")
	if err != nil || gotQ.Sort != contract.SortWeeklyViews || gotQ.Filter != contract.FilterChineseSubtitle {
		t.Fatalf("GetListQuery grouped = %+v err=%v", gotQ, err)
	}

	if err := s.SetListSort("/cn/genres/a", contract.SortReleasedAt); err != nil {
		t.Fatalf("SetListSort: %v", err)
	}
	if sortVal, ok, err := s.GetListSort("/ja/genres/b"); err != nil || !ok || sortVal != contract.SortReleasedAt {
		t.Fatalf("GetListSort grouped = (%q, %v, %v)", sortVal, ok, err)
	}

	// video_sources 3 作用域隔离
	if err := s.SetVideoSource(contract.VideoCategoryMoviesTV, contract.VideoSourceLiangzi); err != nil {
		t.Fatalf("SetVideoSource: %v", err)
	}
	if src, err := s.GetVideoSource(contract.VideoCategoryMoviesTV); err != nil || src != contract.VideoSourceLiangzi {
		t.Fatalf("GetVideoSource = (%q, %v)", src, err)
	}
	_ = s.SetVideoFilters(contract.VideoSourceBaofeng, VideoFilterScopeBrowse, map[string]string{"type": "movie"})
	_ = s.SetVideoFilters(contract.VideoSourceBaofeng, VideoFilterScopeTag, map[string]string{"tag": "scifi"})
	_ = s.SetVideoFilters(contract.VideoSourceBaofeng, VideoFilterScopeSearch, map[string]string{"year": "2026"})
	fb, _ := s.GetVideoFilters(contract.VideoSourceBaofeng, VideoFilterScopeBrowse)
	ft, _ := s.GetVideoFilters(contract.VideoSourceBaofeng, VideoFilterScopeTag)
	fs, _ := s.GetVideoFilters(contract.VideoSourceBaofeng, VideoFilterScopeSearch)
	if fb["type"] != "movie" || ft["tag"] != "scifi" || fs["year"] != "2026" {
		t.Fatalf("video filter scopes leaked: browse=%v tag=%v search=%v", fb, ft, fs)
	}

	// profile & settings
	if err := s.SetProfile(contract.AccountUser{Email: "a@b.com", Username: "neo"}); err != nil {
		t.Fatalf("SetProfile: %v", err)
	}
	if u, err := s.GetProfile(); err != nil || u == nil || u.Email != "a@b.com" {
		t.Fatalf("GetProfile = (%+v, %v)", u, err)
	}
	custom := DefaultSettings()
	custom.ColorSource = "TEAL"
	custom.ComicColumns = 99 // 应钳位至 3
	custom.ContinuousReminderMinutes = 45
	if err := s.SetSettings(custom); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	gotS, err := s.GetSettings()
	if err != nil || gotS.ColorSource != "TEAL" || gotS.ComicColumns != 3 || gotS.ContinuousReminderMinutes != 45 {
		t.Fatalf("GetSettings = (%+v, %v)", gotS, err)
	}
}

func TestUsageStatsAndDominantCategory(t *testing.T) {
	s := openTestStore(t)
	today := "2026-06-15"
	anchor, _ := time.Parse("2006-01-02", today)

	// 写入超 90 天旧数据（第 91 天前），记录今日后应被裁剪
	oldDate := anchor.AddDate(0, 0, -95).Format("2006-01-02")
	if err := s.RecordDuration(oldDate, contract.UsageVideos, 60_000); err != nil {
		t.Fatalf("RecordDuration old: %v", err)
	}

	// 仅 2 天活跃，即使 >= 30 分钟且 100% 占比也不构成 DominantCategory7
	d0 := today
	d1 := anchor.AddDate(0, 0, -1).Format("2006-01-02")
	d2 := anchor.AddDate(0, 0, -2).Format("2006-01-02")
	_ = s.RecordDuration(d0, contract.UsageLiterature, 15*60_000)
	_ = s.RecordDuration(d1, contract.UsageLiterature, 20*60_000)
	_ = s.RecordDuration(d0, contract.UsageOther, 5*60_000)

	sum, err := s.GetSummary(today)
	if err != nil {
		t.Fatalf("GetSummary: %v", err)
	}
	if sum.ContentActiveDays7 != 2 || sum.DominantCategory7 != "" {
		t.Fatalf("with 2 active days expected no dominant category, got active=%d dom=%q", sum.ContentActiveDays7, sum.DominantCategory7)
	}
	if sum.TodayTotalMs != 20*60_000 || sum.TodayByCategory[contract.UsageLiterature] != 15*60_000 {
		t.Fatalf("unexpected today stats: total=%d byCat=%v", sum.TodayTotalMs, sum.TodayByCategory)
	}
	if len(sum.Last7Days) != 7 || len(sum.Last30Days) != 30 {
		t.Fatalf("unexpected array lengths: 7d=%d 30d=%d", len(sum.Last7Days), len(sum.Last30Days))
	}

	// 确认超 90 天旧记录已被裁剪
	var oldCount int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM usage_stats WHERE date = ?`, oldDate).Scan(&oldCount); err != nil || oldCount != 0 {
		t.Fatalf("expected old record pruned, count=%d err=%v", oldCount, err)
	}

	// 第 3 天增加 10 分钟视频：总内容时长 45 分钟，诗文 35/45 = 77.7% >= 60% -> Dominant = LITERATURE
	_ = s.RecordDuration(d2, contract.UsageVideos, 10*60_000)
	sum2, err := s.GetSummary(today)
	if err != nil {
		t.Fatalf("GetSummary 2: %v", err)
	}
	if sum2.ContentActiveDays7 != 3 || sum2.ContentTotalMs7 != 45*60_000 || sum2.DominantCategory7 != contract.UsageLiterature {
		t.Fatalf("expected LITERATURE dominant, got active=%d total=%d dom=%q",
			sum2.ContentActiveDays7, sum2.ContentTotalMs7, sum2.DominantCategory7)
	}

	// 再增加 20 分钟视频：总内容时长 65 分钟，诗文 35/65 = 53.8% < 60% -> 均衡（空）
	_ = s.RecordDuration(d2, contract.UsageVideos, 20*60_000)
	sum3, err := s.GetSummary(today)
	if err != nil {
		t.Fatalf("GetSummary 3: %v", err)
	}
	if sum3.DominantCategory7 != "" {
		t.Fatalf("expected balanced (empty dominant) below 60%%, got %q", sum3.DominantCategory7)
	}

	// ClearUsage 清零
	if err := s.ClearUsage(); err != nil {
		t.Fatalf("ClearUsage: %v", err)
	}
	sum4, err := s.GetSummary(today)
	if err != nil || sum4.TodayTotalMs != 0 || sum4.ContentTotalMs7 != 0 {
		t.Fatalf("expected cleared usage, got %+v err=%v", sum4, err)
	}
}

func TestStartupTabAndSnapshotHelpers(t *testing.T) {
	s := openTestStore(t)

	// StartupTab 默认 HOME，未写入时 updatedAt == 0
	def, ts0, err := s.GetSettingsWithTimestamp()
	if err != nil || def.StartupTab != "HOME" || ts0 != 0 {
		t.Fatalf("default settings = (%+v, ts=%d, err=%v)", def, ts0, err)
	}

	// 归一化：小写 explore -> EXPLORE，非法值 -> HOME
	def.StartupTab = " explore "
	if err := s.SetSettingsWithTimestamp(def, 1700000001000); err != nil {
		t.Fatalf("SetSettingsWithTimestamp: %v", err)
	}
	got, ts1, err := s.GetSettingsWithTimestamp()
	if err != nil || got.StartupTab != "EXPLORE" || ts1 != 1700000001000 {
		t.Fatalf("EXPLORE settings = (%+v, ts=%d, err=%v)", got, ts1, err)
	}
	got.StartupTab = "UNKNOWN_TAB"
	if err := s.SetSettings(got); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	got2, _, err := s.GetSettingsWithTimestamp()
	if err != nil || got2.StartupTab != "HOME" {
		t.Fatalf("invalid startupTab should normalize to HOME, got %+v err=%v", got2, err)
	}

	// ExportUsageRaw & PutUsageRaw（含 90 天裁剪）
	rawUsage := map[string]map[contract.UsageCategory]int64{
		"2026-01-01": {contract.UsageVideos: 1000}, // 超出 90 天窗口
		"2026-06-14": {contract.UsageLiterature: 60000, contract.UsageNovels: 30000},
		"2026-06-15": {contract.UsageComics: 45000},
	}
	if err := s.PutUsageRaw(rawUsage); err != nil {
		t.Fatalf("PutUsageRaw: %v", err)
	}
	exportedUsage, err := s.ExportUsageRaw()
	if err != nil {
		t.Fatalf("ExportUsageRaw: %v", err)
	}
	if _, exists := exportedUsage["2026-01-01"]; exists {
		t.Fatalf("expected date >90d ago to be trimmed, got %v", exportedUsage)
	}
	if exportedUsage["2026-06-14"][contract.UsageLiterature] != 60000 || exportedUsage["2026-06-15"][contract.UsageComics] != 45000 {
		t.Fatalf("unexpected exported usage: %v", exportedUsage)
	}

	// AllSearchHistory & ReplaceSearchHistory（保序、跨命名空间、大小写去重）
	wantSearch := map[string][]string{
		"video": {"Alpha", "Beta", "Gamma"},
		"comic": {"One Piece", "Berserk"},
	}
	if err := s.ReplaceSearchHistory(map[string][]string{
		"video": {"Alpha", "alpha", "Beta", "  ", "Gamma"},
		"comic": {"One Piece", "Berserk"},
	}); err != nil {
		t.Fatalf("ReplaceSearchHistory: %v", err)
	}
	gotSearch, err := s.AllSearchHistory()
	if err != nil {
		t.Fatalf("AllSearchHistory: %v", err)
	}
	if !reflect.DeepEqual(gotSearch, wantSearch) {
		t.Fatalf("AllSearchHistory = %#v, want %#v", gotSearch, wantSearch)
	}
}
