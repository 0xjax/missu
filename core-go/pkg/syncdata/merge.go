package syncdata

import (
	"math"
	"sort"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/store"
)

// MergeSnapshots 以纯函数、确定性且幂等的方式合并本机与远端快照：
// MergeSnapshots(MergeSnapshots(a, b), b) 与 MergeSnapshots(a, b) 完全等价且 changedCount == 0。
func MergeSnapshots(local, remote *BackupSnapshot) (merged *BackupSnapshot, changedCount int) {
	return MergeSnapshotsWithScope(local, remote, DefaultSyncScope())
}

// MergeSnapshotsWithScope 仅合并 scope 中启用的大类；未启用的大类保持 local 原样且不计入 changedCount。
func MergeSnapshotsWithScope(local, remote *BackupSnapshot, scope SyncScope) (merged *BackupSnapshot, changedCount int) {
	if local == nil {
		local = &BackupSnapshot{SchemaVersion: CurrentSchemaVersion}
	}
	if remote == nil {
		remote = &BackupSnapshot{SchemaVersion: CurrentSchemaVersion}
	}

	exportedAt := local.ExportedAt
	if remote.ExportedAt > exportedAt {
		exportedAt = remote.ExportedAt
	}
	device := strings.TrimSpace(local.Device)
	if device == "" {
		device = strings.TrimSpace(remote.Device)
	}
	deviceID := strings.TrimSpace(local.DeviceID)
	if deviceID == "" {
		deviceID = strings.TrimSpace(remote.DeviceID)
	}

	var (
		settings        *PortableSettings
		settingsChanged int
	)
	if scope.Preferences {
		settings, settingsChanged = mergeSettings(local.Settings, remote.Settings)
	} else if local.Settings != nil {
		cp := NormalizePortableSettings(*local.Settings)
		settings = &cp
	}

	var (
		tombstones      map[string]int64
		vFavs           []contract.VideoFavoriteEntry
		vHist           []contract.VideoHistoryEntry
		cFavs           []contract.ComicFavoriteEntry
		cHist           []contract.ComicHistoryEntry
		nFavs           []contract.NovelFavoriteEntry
		nHist           []contract.NovelHistoryEntry
		litFavs         []string
		litFavTimes     map[string]int64
		litHist         []contract.LiteratureHistoryEntry
		listHist        []contract.ListHistoryEntry
		searchHist      map[string][]string
		libChanges      int
	)
	if scope.Library {
		tombstones = mergeTombstones(local.Tombstones, remote.Tombstones)
		var vFavC, vHistC, cFavC, cHistC, nFavC, nHistC, litFavC, litHistC, listC, searchC int
		vFavs, vFavC = mergeVideoFavorites(local.VideoFavorites, remote.VideoFavorites, tombstones)
		vHist, vHistC = mergeVideoHistory(local.VideoHistory, remote.VideoHistory, tombstones)
		cFavs, cFavC = mergeComicFavorites(local.ComicFavorites, remote.ComicFavorites, tombstones)
		cHist, cHistC = mergeComicHistory(local.ComicHistory, remote.ComicHistory, tombstones)
		nFavs, nFavC = mergeNovelFavorites(local.NovelFavorites, remote.NovelFavorites, tombstones)
		nHist, nHistC = mergeNovelHistory(local.NovelHistory, remote.NovelHistory, tombstones)
		litFavs, litFavTimes, litFavC = mergeLiteratureFavorites(
			local.LiteratureFavorites, local.LiteratureFavoriteTimes,
			remote.LiteratureFavorites, remote.LiteratureFavoriteTimes,
			tombstones,
		)
		litHist, litHistC = mergeLiteratureHistory(local.LiteratureHistory, remote.LiteratureHistory, tombstones)
		listHist, listC = mergeListHistory(local.ListHistory, remote.ListHistory, tombstones)
		searchHist, searchC = mergeSearchHistory(local.SearchHistory, remote.SearchHistory, remote.ExportedAt > local.ExportedAt)
		libChanges = vFavC + vHistC + cFavC + cHistC + nFavC + nHistC + litFavC + litHistC + listC + searchC
	} else {
		tombstones = mergeTombstones(local.Tombstones, nil)
		vFavs = append([]contract.VideoFavoriteEntry(nil), local.VideoFavorites...)
		vHist = append([]contract.VideoHistoryEntry(nil), local.VideoHistory...)
		cFavs = append([]contract.ComicFavoriteEntry(nil), local.ComicFavorites...)
		cHist = append([]contract.ComicHistoryEntry(nil), local.ComicHistory...)
		nFavs = append([]contract.NovelFavoriteEntry(nil), local.NovelFavorites...)
		nHist = append([]contract.NovelHistoryEntry(nil), local.NovelHistory...)
		litFavs = append([]string(nil), local.LiteratureFavorites...)
		if len(local.LiteratureFavoriteTimes) > 0 {
			litFavTimes = make(map[string]int64, len(local.LiteratureFavoriteTimes))
			for k, v := range local.LiteratureFavoriteTimes {
				litFavTimes[k] = v
			}
		}
		litHist = append([]contract.LiteratureHistoryEntry(nil), local.LiteratureHistory...)
		listHist = append([]contract.ListHistoryEntry(nil), local.ListHistory...)
		if len(local.SearchHistory) > 0 {
			searchHist = make(map[string][]string, len(local.SearchHistory))
			for k, v := range local.SearchHistory {
				searchHist[k] = append([]string(nil), v...)
			}
		}
	}

	var (
		usageByDevice map[string]map[string]map[contract.UsageCategory]int64
		usageByDay    map[string]map[contract.UsageCategory]int64
		usageChanges  int
	)
	if scope.Usage {
		usageByDevice, usageByDay, usageChanges = mergeUsage(local.UsageByDevice, remote.UsageByDevice, local.UsageByDay, remote.UsageByDay)
	} else {
		usageByDevice = trimUsageByDeviceToWindow(local.UsageByDevice)
		usageByDay = trimUsageToRetainedWindow(local.UsageByDay)
	}

	changed := settingsChanged + libChanges + usageChanges

	out := &BackupSnapshot{
		SchemaVersion:           CurrentSchemaVersion,
		ExportedAt:              exportedAt,
		Device:                  device,
		DeviceID:                deviceID,
		Settings:                settings,
		VideoFavorites:          vFavs,
		VideoHistory:            vHist,
		ComicFavorites:          cFavs,
		ComicHistory:            cHist,
		NovelFavorites:          nFavs,
		NovelHistory:            nHist,
		LiteratureFavorites:     litFavs,
		LiteratureFavoriteTimes: litFavTimes,
		LiteratureHistory:       litHist,
		ListHistory:             listHist,
		SearchHistory:           searchHist,
		UsageByDay:              usageByDay,
		UsageByDevice:           usageByDevice,
		Tombstones:              tombstones,
	}
	normalizeSnapshot(out)
	return out, changed
}

func mergeTombstones(local, remote map[string]int64) map[string]int64 {
	if len(local) == 0 && len(remote) == 0 {
		return nil
	}
	out := make(map[string]int64, len(local)+len(remote))
	for k, ts := range local {
		if k != "" && ts > 0 {
			out[k] = ts
		}
	}
	for k, ts := range remote {
		if k != "" && ts > 0 && ts > out[k] {
			out[k] = ts
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func mergeSettings(local, remote *PortableSettings) (*PortableSettings, int) {
	if local == nil && remote == nil {
		return nil, 0
	}
	if local == nil {
		ps := NormalizePortableSettings(*remote)
		return &ps, 1
	}
	if remote == nil {
		ps := NormalizePortableSettings(*local)
		return &ps, 0
	}
	lNorm := NormalizePortableSettings(*local)
	rNorm := NormalizePortableSettings(*remote)
	if rNorm.UpdatedAt > lNorm.UpdatedAt {
		if portableSettingsEqual(lNorm, rNorm) {
			return &rNorm, 0
		}
		return &rNorm, 1
	}
	return &lNorm, 0
}

func portableSettingsEqual(a, b PortableSettings) bool {
	return a.AppLanguage == b.AppLanguage &&
		a.ThemeMode == b.ThemeMode &&
		a.ColorSource == b.ColorSource &&
		a.StartupTab == b.StartupTab &&
		a.ContinuousReminderEnabled == b.ContinuousReminderEnabled &&
		a.ContinuousReminderMinutes == b.ContinuousReminderMinutes &&
		int64(math.Round(a.PlaybackSpeed*100)) == int64(math.Round(b.PlaybackSpeed*100)) &&
		a.Autoplay == b.Autoplay &&
		a.FillScreen == b.FillScreen
}

func mergeVideoFavorites(local, remote []contract.VideoFavoriteEntry, tombstones map[string]int64) ([]contract.VideoFavoriteEntry, int) {
	localMap := make(map[string]contract.VideoFavoriteEntry, len(local))
	for _, e := range local {
		if e.Source == "" || e.VideoID == "" {
			continue
		}
		k := e.Source + "\x00" + e.VideoID
		if cur, ok := localMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			localMap[k] = e
		}
	}
	mergedMap := make(map[string]contract.VideoFavoriteEntry, len(localMap)+len(remote))
	for k, e := range localMap {
		mergedMap[k] = e
	}
	for _, e := range remote {
		if e.Source == "" || e.VideoID == "" {
			continue
		}
		k := e.Source + "\x00" + e.VideoID
		if cur, ok := mergedMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			mergedMap[k] = e
		}
	}

	out := make([]contract.VideoFavoriteEntry, 0, len(mergedMap))
	for _, e := range mergedMap {
		if delAt := tombstones[VideoFavTombstoneKey(e.Source, e.VideoID)]; delAt > e.UpdatedAt {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].VideoID < out[j].VideoID
	})
	if len(out) > store.MaxVideoFavorites {
		out = out[:store.MaxVideoFavorites]
	}

	finalMap := make(map[string]contract.VideoFavoriteEntry, len(out))
	for _, e := range out {
		finalMap[e.Source+"\x00"+e.VideoID] = e
	}
	return out, diffMapCount(localMap, finalMap)
}

func mergeVideoHistory(local, remote []contract.VideoHistoryEntry, tombstones map[string]int64) ([]contract.VideoHistoryEntry, int) {
	norm := func(e contract.VideoHistoryEntry) contract.VideoHistoryEntry {
		if e.SourceID == "" {
			e.SourceID = string(contract.VideoSourceMissAV)
		}
		return e
	}
	localMap := make(map[string]contract.VideoHistoryEntry, len(local))
	for _, e := range local {
		if e.ID == "" {
			continue
		}
		e = norm(e)
		k := e.SourceID + "\x00" + e.ID
		if cur, ok := localMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			localMap[k] = e
		}
	}
	mergedMap := make(map[string]contract.VideoHistoryEntry, len(localMap)+len(remote))
	for k, e := range localMap {
		mergedMap[k] = e
	}
	for _, e := range remote {
		if e.ID == "" {
			continue
		}
		e = norm(e)
		k := e.SourceID + "\x00" + e.ID
		if cur, ok := mergedMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			mergedMap[k] = e
		}
	}

	out := make([]contract.VideoHistoryEntry, 0, len(mergedMap))
	for _, e := range mergedMap {
		if delAt := tombstones[VideoHistTombstoneKey(e.SourceID, e.ID)]; delAt > e.UpdatedAt {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		if out[i].SourceID != out[j].SourceID {
			return out[i].SourceID < out[j].SourceID
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > store.MaxVideoHistory {
		out = out[:store.MaxVideoHistory]
	}

	finalMap := make(map[string]contract.VideoHistoryEntry, len(out))
	for _, e := range out {
		finalMap[e.SourceID+"\x00"+e.ID] = e
	}
	return out, diffMapCount(localMap, finalMap)
}

func mergeComicFavorites(local, remote []contract.ComicFavoriteEntry, tombstones map[string]int64) ([]contract.ComicFavoriteEntry, int) {
	localMap := make(map[string]contract.ComicFavoriteEntry, len(local))
	for _, e := range local {
		if e.Source == "" || e.MangaID == "" {
			continue
		}
		k := e.Source + "\x00" + e.MangaID
		if cur, ok := localMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			localMap[k] = e
		}
	}
	mergedMap := make(map[string]contract.ComicFavoriteEntry, len(localMap)+len(remote))
	for k, e := range localMap {
		mergedMap[k] = e
	}
	for _, e := range remote {
		if e.Source == "" || e.MangaID == "" {
			continue
		}
		k := e.Source + "\x00" + e.MangaID
		if cur, ok := mergedMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			mergedMap[k] = e
		}
	}

	out := make([]contract.ComicFavoriteEntry, 0, len(mergedMap))
	for _, e := range mergedMap {
		if delAt := tombstones[ComicFavTombstoneKey(e.Source, e.MangaID)]; delAt > e.UpdatedAt {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].MangaID < out[j].MangaID
	})
	if len(out) > store.MaxComicFavorites {
		out = out[:store.MaxComicFavorites]
	}

	finalMap := make(map[string]contract.ComicFavoriteEntry, len(out))
	for _, e := range out {
		finalMap[e.Source+"\x00"+e.MangaID] = e
	}
	return out, diffMapCount(localMap, finalMap)
}

func mergeComicHistory(local, remote []contract.ComicHistoryEntry, tombstones map[string]int64) ([]contract.ComicHistoryEntry, int) {
	localMap := make(map[string]contract.ComicHistoryEntry, len(local))
	for _, e := range local {
		if e.Source == "" || e.MangaID == "" {
			continue
		}
		if e.Page < 0 {
			e.Page = 0
		}
		k := e.Source + "\x00" + e.MangaID
		if cur, ok := localMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			localMap[k] = e
		}
	}
	mergedMap := make(map[string]contract.ComicHistoryEntry, len(localMap)+len(remote))
	for k, e := range localMap {
		mergedMap[k] = e
	}
	for _, e := range remote {
		if e.Source == "" || e.MangaID == "" {
			continue
		}
		if e.Page < 0 {
			e.Page = 0
		}
		k := e.Source + "\x00" + e.MangaID
		if cur, ok := mergedMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			mergedMap[k] = e
		}
	}

	out := make([]contract.ComicHistoryEntry, 0, len(mergedMap))
	for _, e := range mergedMap {
		if delAt := tombstones[ComicHistTombstoneKey(e.Source, e.MangaID)]; delAt > e.UpdatedAt {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].MangaID < out[j].MangaID
	})
	if len(out) > store.MaxComicHistory {
		out = out[:store.MaxComicHistory]
	}

	finalMap := make(map[string]contract.ComicHistoryEntry, len(out))
	for _, e := range out {
		finalMap[e.Source+"\x00"+e.MangaID] = e
	}
	return out, diffMapCount(localMap, finalMap)
}

func mergeNovelFavorites(local, remote []contract.NovelFavoriteEntry, tombstones map[string]int64) ([]contract.NovelFavoriteEntry, int) {
	localMap := make(map[string]contract.NovelFavoriteEntry, len(local))
	for _, e := range local {
		if e.Source == "" || e.NovelID == "" {
			continue
		}
		k := e.Source + "\x00" + e.NovelID
		if cur, ok := localMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			localMap[k] = e
		}
	}
	mergedMap := make(map[string]contract.NovelFavoriteEntry, len(localMap)+len(remote))
	for k, e := range localMap {
		mergedMap[k] = e
	}
	for _, e := range remote {
		if e.Source == "" || e.NovelID == "" {
			continue
		}
		k := e.Source + "\x00" + e.NovelID
		if cur, ok := mergedMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			mergedMap[k] = e
		}
	}

	out := make([]contract.NovelFavoriteEntry, 0, len(mergedMap))
	for _, e := range mergedMap {
		if delAt := tombstones[NovelFavTombstoneKey(e.Source, e.NovelID)]; delAt > e.UpdatedAt {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].NovelID < out[j].NovelID
	})
	if len(out) > store.MaxNovelFavorites {
		out = out[:store.MaxNovelFavorites]
	}

	finalMap := make(map[string]contract.NovelFavoriteEntry, len(out))
	for _, e := range out {
		finalMap[e.Source+"\x00"+e.NovelID] = e
	}
	return out, diffMapCount(localMap, finalMap)
}

func mergeNovelHistory(local, remote []contract.NovelHistoryEntry, tombstones map[string]int64) ([]contract.NovelHistoryEntry, int) {
	localMap := make(map[string]contract.NovelHistoryEntry, len(local))
	for _, e := range local {
		if e.Source == "" || e.NovelID == "" {
			continue
		}
		if e.Paragraph < 0 {
			e.Paragraph = 0
		}
		k := e.Source + "\x00" + e.NovelID
		if cur, ok := localMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			localMap[k] = e
		}
	}
	mergedMap := make(map[string]contract.NovelHistoryEntry, len(localMap)+len(remote))
	for k, e := range localMap {
		mergedMap[k] = e
	}
	for _, e := range remote {
		if e.Source == "" || e.NovelID == "" {
			continue
		}
		if e.Paragraph < 0 {
			e.Paragraph = 0
		}
		k := e.Source + "\x00" + e.NovelID
		if cur, ok := mergedMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			mergedMap[k] = e
		}
	}

	out := make([]contract.NovelHistoryEntry, 0, len(mergedMap))
	for _, e := range mergedMap {
		if delAt := tombstones[NovelHistTombstoneKey(e.Source, e.NovelID)]; delAt > e.UpdatedAt {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		return out[i].NovelID < out[j].NovelID
	})
	if len(out) > store.MaxNovelHistory {
		out = out[:store.MaxNovelHistory]
	}

	finalMap := make(map[string]contract.NovelHistoryEntry, len(out))
	for _, e := range out {
		finalMap[e.Source+"\x00"+e.NovelID] = e
	}
	return out, diffMapCount(localMap, finalMap)
}

func mergeLiteratureFavorites(
	local []string, localTimes map[string]int64,
	remote []string, remoteTimes map[string]int64,
	tombstones map[string]int64,
) ([]string, map[string]int64, int) {
	localSet := make(map[string]struct{}, len(local))
	mergedTimes := make(map[string]int64, len(local)+len(remote))
	for _, id := range local {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			localSet[trimmed] = struct{}{}
			if ts := localTimes[trimmed]; ts > mergedTimes[trimmed] {
				mergedTimes[trimmed] = ts
			}
		}
	}
	mergedSet := make(map[string]struct{}, len(localSet)+len(remote))
	for id := range localSet {
		mergedSet[id] = struct{}{}
	}
	for _, id := range remote {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			mergedSet[trimmed] = struct{}{}
			if ts := remoteTimes[trimmed]; ts > mergedTimes[trimmed] {
				mergedTimes[trimmed] = ts
			}
		}
	}

	out := make([]string, 0, len(mergedSet))
	finalSet := make(map[string]struct{}, len(mergedSet))
	finalTimes := make(map[string]int64, len(mergedSet))
	for id := range mergedSet {
		favAt := mergedTimes[id]
		if delAt := tombstones[LiteratureFavTombstoneKey(id)]; delAt > 0 {
			// 有收藏时间戳时按 delAt > favAt 判定（支持取消收藏后再次复活）；旧快照无时间戳则保守抑制。
			if favAt == 0 || delAt > favAt {
				continue
			}
		}
		out = append(out, id)
		finalSet[id] = struct{}{}
		if favAt > 0 {
			finalTimes[id] = favAt
		}
	}
	sort.Strings(out)
	if len(finalTimes) == 0 {
		finalTimes = nil
	}

	changed := 0
	for id := range finalSet {
		if _, ok := localSet[id]; !ok {
			changed++
		}
	}
	for id := range localSet {
		if _, ok := finalSet[id]; !ok {
			changed++
		}
	}
	return out, finalTimes, changed
}

func mergeLiteratureHistory(local, remote []contract.LiteratureHistoryEntry, tombstones map[string]int64) ([]contract.LiteratureHistoryEntry, int) {
	norm := func(e contract.LiteratureHistoryEntry) contract.LiteratureHistoryEntry {
		if e.Kind == "" {
			e.Kind = contract.LiteratureKindPoem
		}
		return e
	}
	localMap := make(map[string]contract.LiteratureHistoryEntry, len(local))
	for _, e := range local {
		if e.ID == "" {
			continue
		}
		e = norm(e)
		if cur, ok := localMap[e.ID]; !ok || e.UpdatedAt > cur.UpdatedAt {
			localMap[e.ID] = e
		}
	}
	mergedMap := make(map[string]contract.LiteratureHistoryEntry, len(localMap)+len(remote))
	for k, e := range localMap {
		mergedMap[k] = e
	}
	for _, e := range remote {
		if e.ID == "" {
			continue
		}
		e = norm(e)
		if cur, ok := mergedMap[e.ID]; !ok || e.UpdatedAt > cur.UpdatedAt {
			mergedMap[e.ID] = e
		}
	}

	out := make([]contract.LiteratureHistoryEntry, 0, len(mergedMap))
	for _, e := range mergedMap {
		if delAt := tombstones[LiteratureHistTombstoneKey(e.ID)]; delAt > e.UpdatedAt {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > store.MaxLiteratureHistory {
		out = out[:store.MaxLiteratureHistory]
	}

	finalMap := make(map[string]contract.LiteratureHistoryEntry, len(out))
	for _, e := range out {
		finalMap[e.ID] = e
	}
	return out, diffMapCount(localMap, finalMap)
}

func mergeListHistory(local, remote []contract.ListHistoryEntry, tombstones map[string]int64) ([]contract.ListHistoryEntry, int) {
	localMap := make(map[string]contract.ListHistoryEntry, len(local))
	for _, e := range local {
		if e.Title == "" || e.Query.Path == "" {
			continue
		}
		k := listHistoryCanonicalKey(e.Query)
		if cur, ok := localMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			localMap[k] = e
		}
	}
	mergedMap := make(map[string]contract.ListHistoryEntry, len(localMap)+len(remote))
	for k, e := range localMap {
		mergedMap[k] = e
	}
	for _, e := range remote {
		if e.Title == "" || e.Query.Path == "" {
			continue
		}
		k := listHistoryCanonicalKey(e.Query)
		if cur, ok := mergedMap[k]; !ok || e.UpdatedAt > cur.UpdatedAt {
			mergedMap[k] = e
		}
	}

	pinned := make([]contract.ListHistoryEntry, 0)
	unpinned := make([]contract.ListHistoryEntry, 0)
	for _, e := range mergedMap {
		if delAt := tombstones[ListHistTombstoneKey(e.Query)]; delAt > e.UpdatedAt {
			continue
		}
		if e.Pinned {
			pinned = append(pinned, e)
		} else {
			unpinned = append(unpinned, e)
		}
	}
	sortList := func(items []contract.ListHistoryEntry) {
		sort.Slice(items, func(i, j int) bool {
			if items[i].UpdatedAt != items[j].UpdatedAt {
				return items[i].UpdatedAt > items[j].UpdatedAt
			}
			return listHistoryCanonicalKey(items[i].Query) < listHistoryCanonicalKey(items[j].Query)
		})
	}
	sortList(pinned)
	sortList(unpinned)
	if len(unpinned) > store.MaxUnpinnedListHist {
		unpinned = unpinned[:store.MaxUnpinnedListHist]
	}

	out := make([]contract.ListHistoryEntry, 0, len(pinned)+len(unpinned))
	out = append(out, pinned...)
	out = append(out, unpinned...)

	finalMap := make(map[string]contract.ListHistoryEntry, len(out))
	for _, e := range out {
		finalMap[listHistoryCanonicalKey(e.Query)] = e
	}
	return out, diffMapCount(localMap, finalMap)
}

func mergeSearchHistory(local, remote map[string][]string, remoteNewer bool) (map[string][]string, int) {
	nsSet := make(map[string]struct{}, len(local)+len(remote))
	for ns := range local {
		nsSet[normalizeSearchNS(ns)] = struct{}{}
	}
	for ns := range remote {
		nsSet[normalizeSearchNS(ns)] = struct{}{}
	}

	out := make(map[string][]string, len(nsSet))
	changed := 0
	for ns := range nsSet {
		lList := dedupeSearchList(local[ns])
		rList := dedupeSearchList(remote[ns])
		primary, secondary := lList, rList
		if remoteNewer {
			primary, secondary = rList, lList
		}
		seen := make(map[string]struct{}, store.MaxSearchHistory)
		mergedList := make([]string, 0, store.MaxSearchHistory)
		appendFrom := func(src []string) {
			for _, kw := range src {
				if len(mergedList) >= store.MaxSearchHistory {
					return
				}
				lower := strings.ToLower(kw)
				if _, ok := seen[lower]; ok {
					continue
				}
				seen[lower] = struct{}{}
				mergedList = append(mergedList, kw)
			}
		}
		appendFrom(primary)
		appendFrom(secondary)
		if len(mergedList) > 0 {
			out[ns] = mergedList
		}
		if !stringSliceEqual(lList, mergedList) {
			changed += countSearchDiff(lList, mergedList)
		}
	}
	return out, changed
}

func normalizeSearchNS(ns string) string {
	trimmed := strings.TrimSpace(ns)
	if trimmed == "" {
		return "video"
	}
	return trimmed
}

func dedupeSearchList(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, kw := range in {
		trimmed := strings.TrimSpace(kw)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if _, ok := seen[lower]; ok {
			continue
		}
		seen[lower] = struct{}{}
		out = append(out, trimmed)
		if len(out) >= store.MaxSearchHistory {
			break
		}
	}
	return out
}

func stringSliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func countSearchDiff(local, merged []string) int {
	localSet := make(map[string]struct{}, len(local))
	for _, kw := range local {
		localSet[strings.ToLower(kw)] = struct{}{}
	}
	diff := 0
	for _, kw := range merged {
		if _, ok := localSet[strings.ToLower(kw)]; !ok {
			diff++
		}
	}
	if diff == 0 && !stringSliceEqual(local, merged) {
		return 1
	}
	return diff
}

// mergeUsage 使用按设备分桶 G-Counter（同设备取 max，跨设备求和），同时向下兼容无 deviceId 的旧快照。
func mergeUsage(
	localByDev, remoteByDev map[string]map[string]map[contract.UsageCategory]int64,
	localDay, remoteDay map[string]map[contract.UsageCategory]int64,
) (map[string]map[string]map[contract.UsageCategory]int64, map[string]map[contract.UsageCategory]int64, int) {
	combinedDev := make(map[string]map[string]map[contract.UsageCategory]int64, len(localByDev)+len(remoteByDev))
	addDev := func(src map[string]map[string]map[contract.UsageCategory]int64) {
		for dev, days := range src {
			dev = strings.TrimSpace(dev)
			if dev == "" {
				continue
			}
			for date, cats := range days {
				for cat, ms := range cats {
					if ms <= 0 {
						continue
					}
					normCat := normalizeUsageCategory(cat)
					if combinedDev[dev] == nil {
						combinedDev[dev] = make(map[string]map[contract.UsageCategory]int64)
					}
					if combinedDev[dev][date] == nil {
						combinedDev[dev][date] = make(map[contract.UsageCategory]int64)
					}
					if ms > combinedDev[dev][date][normCat] {
						combinedDev[dev][date][normCat] = ms
					}
				}
			}
		}
	}
	addDev(localByDev)
	addDev(remoteByDev)
	mergedDev := trimUsageByDeviceToWindow(combinedDev)

	legacyMax, _ := mergeUsageByDay(localDay, remoteDay)
	mergedDay := aggregateUsageByDevice(mergedDev, legacyMax)

	localNorm := trimUsageToRetainedWindow(localDay)
	changed := 0
	for date, cats := range mergedDay {
		lCats := localNorm[date]
		for cat, ms := range cats {
			if lCats[cat] != ms {
				changed++
			}
		}
	}
	for date, lCats := range localNorm {
		mCats := mergedDay[date]
		for cat, ms := range lCats {
			if ms > 0 && mCats[cat] == 0 {
				changed++
			}
		}
	}
	return mergedDev, mergedDay, changed
}

func mergeUsageByDay(local, remote map[string]map[contract.UsageCategory]int64) (map[string]map[contract.UsageCategory]int64, int) {
	combined := make(map[string]map[contract.UsageCategory]int64, len(local)+len(remote))
	addAll := func(src map[string]map[contract.UsageCategory]int64) {
		for date, cats := range src {
			for cat, ms := range cats {
				if ms <= 0 {
					continue
				}
				normCat := normalizeUsageCategory(cat)
				dayMap, ok := combined[date]
				if !ok {
					dayMap = make(map[contract.UsageCategory]int64)
					combined[date] = dayMap
				}
				if ms > dayMap[normCat] {
					dayMap[normCat] = ms
				}
			}
		}
	}
	addAll(local)
	addAll(remote)
	merged := trimUsageToRetainedWindow(combined)

	localNorm := trimUsageToRetainedWindow(local)
	changed := 0
	for date, cats := range merged {
		lCats := localNorm[date]
		for cat, ms := range cats {
			if lCats[cat] != ms {
				changed++
			}
		}
	}
	for date, lCats := range localNorm {
		mCats := merged[date]
		for cat, ms := range lCats {
			if ms > 0 && mCats[cat] == 0 {
				changed++
			}
		}
	}
	return merged, changed
}

func diffMapCount[V comparable](localMap, finalMap map[string]V) int {
	changed := 0
	for k, fv := range finalMap {
		if lv, ok := localMap[k]; !ok || lv != fv {
			changed++
		}
	}
	for k := range localMap {
		if _, ok := finalMap[k]; !ok {
			changed++
		}
	}
	return changed
}
