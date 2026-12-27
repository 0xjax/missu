package syncdata

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "user.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestParseBackupJSONValidation(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"empty", "   "},
		{"corrupt", "{bad json"},
		{"schemaZero", `{"schemaVersion":0}`},
		{"schemaFuture", `{"schemaVersion":99}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseBackupJSON([]byte(tc.raw))
			if !contract.HasCode(err, contract.ErrInvalidArgument) {
				t.Fatalf("ParseBackupJSON(%s): got err=%v, want ErrInvalidArgument", tc.name, err)
			}
		})
	}

	snap, err := ParseBackupJSON([]byte(`{"schemaVersion":1,"exportedAt":1234,"device":"android"}`))
	if err != nil {
		t.Fatalf("valid ParseBackupJSON: %v", err)
	}
	if snap.SchemaVersion != 1 || snap.Device != "android" || snap.VideoFavorites == nil || snap.SearchHistory == nil || snap.UsageByDay == nil {
		t.Fatalf("unexpected normalized snapshot: %+v", snap)
	}
}

func TestExportAndApplyPreservesLocalPureBlack(t *testing.T) {
	st := openTestStore(t)

	// 本机开启 pureBlack（设备专属，不可跨端覆盖）
	localSettings := store.DefaultSettings()
	localSettings.PureBlack = true
	localSettings.StartupTab = "HOME"
	localSettings.ColorSource = "BRAND"
	if err := st.SetSettingsWithTimestamp(localSettings, 1000); err != nil {
		t.Fatalf("SetSettingsWithTimestamp: %v", err)
	}
	_, _ = st.ToggleVideoFavorite(contract.VideoFavoriteEntry{
		Source: "baofeng", VideoID: "v1", Title: "Video 1", UpdatedAt: 100,
	})
	_ = st.RecordComicHistory(contract.ComicHistoryEntry{
		Source: "copy", MangaID: "c1", Title: "Comic 1", ChapterID: "ch1", Page: 4, UpdatedAt: 200,
	})
	_, _ = st.ToggleLiteratureFavorite("poem-1")
	_ = st.RecordSearchHistory("novel", "Lord of Mysteries")
	_ = st.RecordDuration("2026-06-15", contract.UsageLiterature, 120000)

	exported, err := ExportFromStore(st, "windows")
	if err != nil {
		t.Fatalf("ExportFromStore: %v", err)
	}
	if CountRecords(exported) != 5 {
		t.Fatalf("CountRecords = %d, want 5", CountRecords(exported))
	}

	// 验证序列化 JSON 不含 pureBlack 字段
	rawJSON, err := json.Marshal(exported)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if strings.Contains(string(rawJSON), "pureBlack") {
		t.Fatalf("exported JSON must not include pureBlack: %s", string(rawJSON))
	}

	// 应用一个新快照（StartupTab=EXPLORE, ColorSource=TEAL, UpdatedAt=2000），验证 pureBlack 仍保留为 true
	exported.Settings.StartupTab = "EXPLORE"
	exported.Settings.ColorSource = "TEAL"
	exported.Settings.PlaybackSpeed = 1.5
	exported.Settings.UpdatedAt = 2000
	if err := ApplyToStore(st, exported); err != nil {
		t.Fatalf("ApplyToStore: %v", err)
	}
	after, afterTS, err := st.GetSettingsWithTimestamp()
	if err != nil {
		t.Fatalf("GetSettingsWithTimestamp: %v", err)
	}
	if !after.PureBlack || after.StartupTab != "EXPLORE" || after.ColorSource != "TEAL" || afterTS != 2000 {
		t.Fatalf("unexpected settings after ApplyToStore: %+v ts=%d", after, afterTS)
	}
}

func TestMergeSnapshotsIdempotentTombstonesCapsAndUsage(t *testing.T) {
	local := &BackupSnapshot{
		SchemaVersion: CurrentSchemaVersion,
		ExportedAt:    1000,
		Device:        "windows",
		Settings: &PortableSettings{
			AppLanguage:   "ZH",
			ThemeMode:     "DARK",
			ColorSource:   "BRAND",
			StartupTab:    "HOME",
			ComicColumns:  2,
			NovelColumns:  2,
			PlaybackSpeed: 1.0,
			UpdatedAt:     1000,
		},
		VideoFavorites: []contract.VideoFavoriteEntry{
			{Source: "baofeng", VideoID: "v-keep", Title: "Old Title", UpdatedAt: 100},
			{Source: "baofeng", VideoID: "v-del", Title: "Deleted Remotely", UpdatedAt: 150},
			{Source: "baofeng", VideoID: "v-revive", Title: "Revived Locally", UpdatedAt: 500},
		},
		LiteratureFavorites: []string{"lit-a", "lit-deleted"},
		ListHistory: []contract.ListHistoryEntry{
			{Title: "Old Path", Query: contract.VideoListQuery{Path: "/cn/genres/action?page=1"}, UpdatedAt: 100, Pinned: false},
		},
		SearchHistory: map[string][]string{
			"video": {"local-1", "shared"},
		},
		UsageByDay: map[string]map[contract.UsageCategory]int64{
			"2026-01-01": {contract.UsageVideos: 999999}, // >90d, should be trimmed
			"2026-06-15": {contract.UsageVideos: 60000, contract.UsageLiterature: 30000},
		},
		Tombstones: map[string]int64{
			VideoFavTombstoneKey("baofeng", "v-revive"): 300, // older than revived entry (500)
		},
	}

	remote := &BackupSnapshot{
		SchemaVersion: CurrentSchemaVersion,
		ExportedAt:    2000,
		Device:        "android",
		Settings: &PortableSettings{
			AppLanguage:   "EN",
			ThemeMode:     "LIGHT",
			ColorSource:   "TEAL",
			StartupTab:    "EXPLORE",
			ComicColumns:  3,
			NovelColumns:  3,
			PlaybackSpeed: 1.25,
			UpdatedAt:     2000,
		},
		VideoFavorites: []contract.VideoFavoriteEntry{
			{Source: "baofeng", VideoID: "v-keep", Title: "Newer Title", UpdatedAt: 300},
			{Source: "liangzi", VideoID: "v-remote", Title: "Remote Only", UpdatedAt: 400},
		},
		LiteratureFavorites: []string{"lit-b"},
		ListHistory: []contract.ListHistoryEntry{
			{Title: "Newer Path", Query: contract.VideoListQuery{Path: "/dm12/ja/genres/action?page=3"}, UpdatedAt: 250, Pinned: true},
		},
		SearchHistory: map[string][]string{
			"video": {"remote-1", "SHARED"},
			"comic": {"chainsaw"},
		},
		UsageByDay: map[string]map[contract.UsageCategory]int64{
			"2026-06-15": {contract.UsageVideos: 40000, contract.UsageLiterature: 90000, contract.UsageComics: 15000},
		},
		Tombstones: map[string]int64{
			VideoFavTombstoneKey("baofeng", "v-del"): 400, // newer than v-del (150) -> suppresses
			LiteratureFavTombstoneKey("lit-deleted"): 400,
		},
	}

	merged, changed := MergeSnapshots(local, remote)
	if changed <= 0 {
		t.Fatalf("expected positive changedCount on first merge, got %d", changed)
	}

	// 1. Settings LWW
	if merged.Settings == nil || merged.Settings.StartupTab != "EXPLORE" || merged.Settings.AppLanguage != "EN" {
		t.Fatalf("expected remote newer settings to win, got %+v", merged.Settings)
	}

	// 2. Favorites LWW + tombstone suppression + revival
	if len(merged.VideoFavorites) != 3 {
		t.Fatalf("expected 3 video favorites (v-revive, v-remote, v-keep), got %+v", merged.VideoFavorites)
	}
	if merged.VideoFavorites[0].VideoID != "v-revive" ||
		merged.VideoFavorites[1].VideoID != "v-remote" ||
		merged.VideoFavorites[2].VideoID != "v-keep" ||
		merged.VideoFavorites[2].Title != "Newer Title" {
		t.Fatalf("unexpected video favorites merge: %+v", merged.VideoFavorites)
	}

	// 3. Literature favorites tombstone
	if !reflect.DeepEqual(merged.LiteratureFavorites, []string{"lit-a", "lit-b"}) {
		t.Fatalf("unexpected literature favorites: %v", merged.LiteratureFavorites)
	}

	// 4. List history canonical dedup
	if len(merged.ListHistory) != 1 || !merged.ListHistory[0].Pinned || merged.ListHistory[0].Title != "Newer Path" {
		t.Fatalf("unexpected list history merge: %+v", merged.ListHistory)
	}

	// 5. UsageByDay max (no double count) + 90-day trim
	if _, oldPresent := merged.UsageByDay["2026-01-01"]; oldPresent {
		t.Fatalf("expected >90d usage trimmed, got %v", merged.UsageByDay)
	}
	day15 := merged.UsageByDay["2026-06-15"]
	if day15[contract.UsageVideos] != 60000 || day15[contract.UsageLiterature] != 90000 || day15[contract.UsageComics] != 15000 {
		t.Fatalf("unexpected usage max merge: %v", day15)
	}

	// 6. Search history merge (remote newer prioritized, case-insensitive dedup)
	if !reflect.DeepEqual(merged.SearchHistory["video"], []string{"remote-1", "SHARED", "local-1"}) {
		t.Fatalf("unexpected video search history: %v", merged.SearchHistory["video"])
	}
	if !reflect.DeepEqual(merged.SearchHistory["comic"], []string{"chainsaw"}) {
		t.Fatalf("unexpected comic search history: %v", merged.SearchHistory["comic"])
	}

	// 7. Strict idempotency: Merge(Merge(a, b), b) == Merge(a, b) with changedCount == 0
	mergedAgain, changedAgain := MergeSnapshots(merged, remote)
	if changedAgain != 0 {
		t.Fatalf("expected changedCount=0 on idempotent re-merge, got %d", changedAgain)
	}
	if !reflect.DeepEqual(merged, mergedAgain) {
		t.Fatalf("MergeSnapshots is not idempotent!\nfirst:  %+v\nsecond: %+v", merged, mergedAgain)
	}
}

func TestMergeSnapshotsCaps(t *testing.T) {
	a := &BackupSnapshot{SchemaVersion: CurrentSchemaVersion}
	b := &BackupSnapshot{SchemaVersion: CurrentSchemaVersion}

	for i := 1; i <= 300; i++ {
		a.VideoFavorites = append(a.VideoFavorites, contract.VideoFavoriteEntry{
			Source: "s1", VideoID: fmt.Sprintf("a-%03d", i), Title: "A", UpdatedAt: int64(i),
		})
		b.VideoFavorites = append(b.VideoFavorites, contract.VideoFavoriteEntry{
			Source: "s1", VideoID: fmt.Sprintf("b-%03d", i), Title: "B", UpdatedAt: int64(300 + i),
		})
	}
	for i := 1; i <= 150; i++ {
		a.ComicHistory = append(a.ComicHistory, contract.ComicHistoryEntry{
			Source: "copy", MangaID: fmt.Sprintf("a-%03d", i), UpdatedAt: int64(i),
		})
		b.ComicHistory = append(b.ComicHistory, contract.ComicHistoryEntry{
			Source: "copy", MangaID: fmt.Sprintf("b-%03d", i), UpdatedAt: int64(150 + i),
		})
	}
	for i := 1; i <= 25; i++ {
		a.ListHistory = append(a.ListHistory, contract.ListHistoryEntry{
			Title: fmt.Sprintf("Pin %d", i), Query: contract.VideoListQuery{Path: fmt.Sprintf("/genres/pin-%d", i)}, UpdatedAt: int64(i), Pinned: true,
		})
		b.ListHistory = append(b.ListHistory, contract.ListHistoryEntry{
			Title: fmt.Sprintf("Unpin %d", i), Query: contract.VideoListQuery{Path: fmt.Sprintf("/genres/unpin-%d", i)}, UpdatedAt: int64(100 + i), Pinned: false,
		})
	}
	a.SearchHistory = map[string][]string{"video": make([]string, 0, 15)}
	b.SearchHistory = map[string][]string{"video": make([]string, 0, 15)}
	for i := 1; i <= 15; i++ {
		a.SearchHistory["video"] = append(a.SearchHistory["video"], fmt.Sprintf("ka-%02d", i))
		b.SearchHistory["video"] = append(b.SearchHistory["video"], fmt.Sprintf("kb-%02d", i))
	}

	merged, _ := MergeSnapshots(a, b)
	if len(merged.VideoFavorites) != store.MaxVideoFavorites {
		t.Fatalf("VideoFavorites len = %d, want %d", len(merged.VideoFavorites), store.MaxVideoFavorites)
	}
	if len(merged.ComicHistory) != store.MaxComicHistory {
		t.Fatalf("ComicHistory len = %d, want %d", len(merged.ComicHistory), store.MaxComicHistory)
	}
	if len(merged.ListHistory) != 25+store.MaxUnpinnedListHist {
		t.Fatalf("ListHistory len = %d, want %d (25 pinned + 20 unpinned)", len(merged.ListHistory), 25+store.MaxUnpinnedListHist)
	}
	if len(merged.SearchHistory["video"]) != store.MaxSearchHistory {
		t.Fatalf("SearchHistory[video] len = %d, want %d", len(merged.SearchHistory["video"]), store.MaxSearchHistory)
	}
}

func TestAutoTombstonesDeviceColumnsAndPerDeviceUsageSum(t *testing.T) {
	// 1. 手机端（1 列）与桌面端（3 列）各自独立使用与删除
	winStore := openTestStore(t)
	winSet := store.DefaultSettings()
	winSet.ComicColumns = 3
	winSet.ThemeMode = "LIGHT"
	_ = winStore.SetSettingsWithTimestamp(winSet, 1000)
	_, _ = winStore.ToggleVideoFavorite(contract.VideoFavoriteEntry{
		Source: "baofeng", VideoID: "v-del", Title: "Will Delete", UpdatedAt: 1000,
	})
	_, _ = winStore.ToggleLiteratureFavorite("lit-del")
	_ = winStore.RecordDuration("2026-06-15", contract.UsageVideos, 20*60_000)

	andStore := openTestStore(t)
	andSet := store.DefaultSettings()
	andSet.ComicColumns = 1
	andSet.ThemeMode = "DARK"
	_ = andStore.SetSettingsWithTimestamp(andSet, 2000)
	_, _ = andStore.ToggleVideoFavorite(contract.VideoFavoriteEntry{
		Source: "baofeng", VideoID: "v-del", Title: "Will Delete", UpdatedAt: 1000,
	})
	// 在手机上取消收藏 -> Store 自动落墓碑
	time.Sleep(5 * time.Millisecond)
	_, _ = andStore.ToggleVideoFavorite(contract.VideoFavoriteEntry{
		Source: "baofeng", VideoID: "v-del", Title: "Will Delete",
	})
	_, _ = andStore.ToggleLiteratureFavorite("lit-del")
	time.Sleep(5 * time.Millisecond)
	_, _ = andStore.ToggleLiteratureFavorite("lit-del")
	_ = andStore.RecordDuration("2026-06-15", contract.UsageVideos, 30*60_000)

	// 2. 启动局域网 TLS 1.3 同步宿主并执行双向同步
	winMgr := NewManager(winStore)
	defer winMgr.Close()
	st, err := winMgr.StartLANHost(LANHostOptions{
		Device:        "windows",
		DeviceName:    "Test-PC",
		ListenAddr:    "127.0.0.1:0",
		DiscoveryPort: -1,
	})
	if err != nil {
		t.Fatalf("StartLANHost: %v", err)
	}
	if !st.Running || len(st.PairCode) != 6 || st.Port <= 0 || st.Fingerprint == "" {
		t.Fatalf("unexpected LANHostStatus: %+v", st)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", st.Port)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	andMgr := NewManager(andStore)
	defer andMgr.Close()

	// 校验 Ping 在线探测
	pingRes, err := andMgr.PingLANPeer(ctx, addr, st.Fingerprint)
	if err != nil || !pingRes.Online || pingRes.HostName != "Test-PC" || pingRes.Fingerprint != st.Fingerprint {
		t.Fatalf("PingLANPeer failed: res=%+v err=%v", pingRes, err)
	}

	// 校验错误配对码被拒绝
	andDeviceID, _ := andStore.GetOrCreateDeviceID("android")
	if _, err := andMgr.PairWithLANPeer(ctx, addr, "000000", st.Fingerprint, andDeviceID, "Pixel-Test"); !contract.HasCode(err, contract.ErrInvalidCredentials) {
		if st.PairCode != "000000" {
			t.Fatalf("expected ErrInvalidCredentials on wrong pair code, got %v", err)
		}
	}

	// 一次性 6 位码配对 -> 换取长期 TrustToken
	pairRes, err := andMgr.PairWithLANPeer(ctx, addr, st.PairCode, st.Fingerprint, andDeviceID, "Pixel-Test")
	if err != nil {
		t.Fatalf("PairWithLANPeer: %v", err)
	}
	if pairRes.TrustToken == "" || pairRes.HostName != "Test-PC" || pairRes.Fingerprint != st.Fingerprint {
		t.Fatalf("unexpected PairWithLANPeer result: %+v", pairRes)
	}
	if curStatus := winMgr.LANStatus(); len(curStatus.TrustedPeers) != 1 || curStatus.TrustedPeers[0].Token != "" {
		t.Fatalf("expected 1 redacted trusted peer on host, got %+v", curStatus.TrustedPeers)
	}

	// 使用 TrustToken 免配对码直接双向合并
	res1, err := andMgr.SyncStoreWithLANPeer(ctx, LANSyncClientRequest{
		Address:             addr,
		TrustToken:          pairRes.TrustToken,
		DeviceID:            andDeviceID,
		ClientName:          "Pixel-Test",
		ExpectedFingerprint: st.Fingerprint,
	}, "android")
	if err != nil {
		t.Fatalf("SyncStoreWithLANPeer #1: %v", err)
	}
	if res1.PeerName != "Test-PC" || res1.ClockSkewWarning {
		t.Fatalf("unexpected sync result #1: %+v", res1)
	}

	// 验证删除墓碑生效：两边都不再包含 v-del 与 lit-del
	if favs, _ := winStore.ListVideoFavorites(); len(favs) != 0 {
		t.Fatalf("expected v-del tombstone to suppress on windows, got %+v", favs)
	}
	if lfavs, _ := winStore.ListLiteratureFavorites(); len(lfavs) != 0 {
		t.Fatalf("expected lit-del tombstone to suppress on windows, got %+v", lfavs)
	}

	// 验证设备屏幕列数未被覆盖，但 ThemeMode 已同步为更新的 DARK
	winAfter, _ := winStore.GetSettings()
	if winAfter.ThemeMode != "DARK" || winAfter.ComicColumns != 3 {
		t.Fatalf("windows settings after sync: got ThemeMode=%s ComicColumns=%d, want DARK & 3", winAfter.ThemeMode, winAfter.ComicColumns)
	}
	andAfter, _ := andStore.GetSettings()
	if andAfter.ComicColumns != 1 {
		t.Fatalf("android ComicColumns should stay 1, got %d", andAfter.ComicColumns)
	}

	// 验证跨设备使用时长精准求和（20m + 30m = 50m），且再次同步严格幂等不翻倍
	winUsage, _ := winStore.ExportUsageRaw()
	andUsage, _ := andStore.ExportUsageRaw()
	want50m := int64(50 * 60_000)
	if winUsage["2026-06-15"][contract.UsageVideos] != want50m || andUsage["2026-06-15"][contract.UsageVideos] != want50m {
		t.Fatalf("expected 50m summed usage on both devices, got win=%v and=%v", winUsage, andUsage)
	}

	res2, err := andMgr.SyncStoreWithLANPeer(ctx, LANSyncClientRequest{
		Address:             addr,
		TrustToken:          pairRes.TrustToken,
		DeviceID:            andDeviceID,
		ClientName:          "Pixel-Test",
		ExpectedFingerprint: st.Fingerprint,
	}, "android")
	if err != nil {
		t.Fatalf("SyncStoreWithLANPeer #2: %v", err)
	}
	if res2.ChangedCount != 0 || res2.PeerChangedCount != 0 {
		t.Fatalf("expected idempotent 0 changes on repeat sync, got %+v", res2)
	}
	winUsage2, _ := winStore.ExportUsageRaw()
	if winUsage2["2026-06-15"][contract.UsageVideos] != want50m {
		t.Fatalf("usage doubled on repeat sync: %v", winUsage2)
	}

	// 手机端再增加 10 分钟，再次同步应变成 60 分钟
	_ = andStore.RecordDuration("2026-06-15", contract.UsageVideos, 10*60_000)
	if _, err := andMgr.SyncStoreWithLANPeer(ctx, LANSyncClientRequest{
		Address:             addr,
		TrustToken:          pairRes.TrustToken,
		DeviceID:            andDeviceID,
		ClientName:          "Pixel-Test",
		ExpectedFingerprint: st.Fingerprint,
	}, "android"); err != nil {
		t.Fatalf("SyncStoreWithLANPeer #3: %v", err)
	}
	winUsage3, _ := winStore.ExportUsageRaw()
	if winUsage3["2026-06-15"][contract.UsageVideos] != int64(60*60_000) {
		t.Fatalf("expected 60m after +10m incremental sync, got %v", winUsage3)
	}

	// 验证 SyncScope 交集：关闭 Usage 与 Preferences 后，两端的设置与时长互不修改，仅合并收藏
	if err := winMgr.SetSyncScope(SyncScope{Library: true, Usage: false, Preferences: false}); err != nil {
		t.Fatalf("SetSyncScope: %v", err)
	}
	andSetNew, _ := andStore.GetSettings()
	andSetNew.ThemeMode = "LIGHT"
	_ = andStore.SetSettingsWithTimestamp(andSetNew, 9000)
	_ = andStore.RecordDuration("2026-06-15", contract.UsageVideos, 15*60_000)
	_, _ = andStore.ToggleVideoFavorite(contract.VideoFavoriteEntry{
		Source: "baofeng", VideoID: "v-scoped", Title: "Scoped Only", UpdatedAt: 9000,
	})
	res4, err := andMgr.SyncStoreWithLANPeer(ctx, LANSyncClientRequest{
		Address:             addr,
		TrustToken:          pairRes.TrustToken,
		DeviceID:            andDeviceID,
		ClientName:          "Pixel-Test",
		ExpectedFingerprint: st.Fingerprint,
	}, "android")
	if err != nil {
		t.Fatalf("SyncStoreWithLANPeer #4 (scoped): %v", err)
	}
	if !res4.EffectiveScope.Library || res4.EffectiveScope.Usage || res4.EffectiveScope.Preferences {
		t.Fatalf("unexpected effective scope: %+v", res4.EffectiveScope)
	}
	if favs, _ := winStore.ListVideoFavorites(); len(favs) != 1 || favs[0].VideoID != "v-scoped" {
		t.Fatalf("expected v-scoped synced under library scope, got %+v", favs)
	}
	if winSetAfter, _ := winStore.GetSettings(); winSetAfter.ThemeMode != "DARK" {
		t.Fatalf("windows ThemeMode should remain DARK when preferences scope is off, got %s", winSetAfter.ThemeMode)
	}
	if winUsage4, _ := winStore.ExportUsageRaw(); winUsage4["2026-06-15"][contract.UsageVideos] != int64(60*60_000) {
		t.Fatalf("windows usage should remain 60m when usage scope is off, got %v", winUsage4)
	}

	// 解除配对后原 TrustToken 应被拒绝
	if err := winMgr.RemoveTrustedPeer(andDeviceID); err != nil {
		t.Fatalf("RemoveTrustedPeer: %v", err)
	}
	if _, err := andMgr.SyncStoreWithLANPeer(ctx, LANSyncClientRequest{
		Address:             addr,
		TrustToken:          pairRes.TrustToken,
		DeviceID:            andDeviceID,
		ExpectedFingerprint: st.Fingerprint,
	}, "android"); !contract.HasCode(err, contract.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials after unpair, got %v", err)
	}
}
