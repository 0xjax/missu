package syncdata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/store"
)

// CurrentSchemaVersion 是备份与跨端同步快照的当前结构版本号。
const CurrentSchemaVersion = 1

const (
	kvKeyTombstones    = "tombstones"
	kvKeyLastSyncAt    = "lan_last_sync_at"
	kvKeyLastPeer      = "lan_last_peer"
	kvKeyLastChanged   = "lan_last_changed"
	kvKeyUsageByDevice = "usage_by_device"
	kvKeySyncScope     = "sync_scope"
	kvKeyLANAutoStart  = "lan_auto_start"
	kvKeyLANTLSCert    = "lan_tls_cert"
	kvKeyTrustedPeers  = "lan_trusted_peers"
	usageDateLayout    = "2006-01-02"
)

// SyncScope 控制跨端同步的 3 个最小化细粒度开关（默认全开）。
type SyncScope struct {
	Library     bool `json:"library"`     // 收藏与历史（含列表历史与搜索历史）
	Usage       bool `json:"usage"`       // 每日使用统计
	Preferences bool `json:"preferences"` // 外观与播放偏好（不含纯黑与屏幕列数密度）
}

// DefaultSyncScope 返回默认全开的同步范围。
func DefaultSyncScope() SyncScope {
	return SyncScope{
		Library:     true,
		Usage:       true,
		Preferences: true,
	}
}

// Intersect 返回双方都允许同步的交集范围，确保任一端关闭某项时双方均互不覆盖。
func (s SyncScope) Intersect(other SyncScope) SyncScope {
	return SyncScope{
		Library:     s.Library && other.Library,
		Usage:       s.Usage && other.Usage,
		Preferences: s.Preferences && other.Preferences,
	}
}

// PortableSettings 仅包含可跨端同步的非敏感、非设备专属应用偏好。
// 明确排除：站点凭据、Cookie、pureBlack、屏幕列数密度、设备方向与亮度。
type PortableSettings struct {
	AppLanguage               string  `json:"appLanguage"`
	ThemeMode                 string  `json:"themeMode"`
	ColorSource               string  `json:"colorSource"`
	StartupTab                string  `json:"startupTab"`
	SingleColumnVideos        bool    `json:"singleColumnVideos,omitempty"`
	ComicColumns              int     `json:"comicColumns,omitempty"`
	NovelColumns              int     `json:"novelColumns,omitempty"`
	ContinuousReminderEnabled bool    `json:"continuousReminderEnabled"`
	ContinuousReminderMinutes int     `json:"continuousReminderMinutes"`
	PlaybackSpeed             float64 `json:"playbackSpeed"`
	Autoplay                  bool    `json:"autoplay"`
	FillScreen                bool    `json:"fillScreen"`
	UpdatedAt                 int64   `json:"updatedAt"`
}

// BackupSnapshot 是 Missu 跨端导入/导出与局域网双向同步的统一快照格式。
type BackupSnapshot struct {
	SchemaVersion           int                                                  `json:"schemaVersion"`
	ExportedAt              int64                                                `json:"exportedAt"`
	Device                  string                                               `json:"device,omitempty"`
	DeviceID                string                                               `json:"deviceId,omitempty"`
	Settings                *PortableSettings                                    `json:"settings,omitempty"`
	VideoFavorites          []contract.VideoFavoriteEntry                        `json:"videoFavorites"`
	VideoHistory            []contract.VideoHistoryEntry                         `json:"videoHistory"`
	ComicFavorites          []contract.ComicFavoriteEntry                        `json:"comicFavorites"`
	ComicHistory            []contract.ComicHistoryEntry                         `json:"comicHistory"`
	NovelFavorites          []contract.NovelFavoriteEntry                        `json:"novelFavorites"`
	NovelHistory            []contract.NovelHistoryEntry                         `json:"novelHistory"`
	LiteratureFavorites     []string                                             `json:"literatureFavorites"`
	LiteratureFavoriteTimes map[string]int64                                     `json:"literatureFavoriteTimes,omitempty"`
	LiteratureHistory       []contract.LiteratureHistoryEntry                    `json:"literatureHistory"`
	ListHistory             []contract.ListHistoryEntry                          `json:"listHistory"`
	SearchHistory           map[string][]string                                  `json:"searchHistory"`
	UsageByDay              map[string]map[contract.UsageCategory]int64          `json:"usageByDay"`
	UsageByDevice           map[string]map[string]map[contract.UsageCategory]int64 `json:"usageByDevice,omitempty"`
	Tombstones              map[string]int64                                     `json:"tombstones,omitempty"`
}

// 墓碑键名构造函数，跨端统一格式，用于同步删除语义。
func VideoFavTombstoneKey(source, videoID string) string {
	return "vfav:" + source + ":" + videoID
}

func VideoHistTombstoneKey(sourceID, id string) string {
	return "vhist:" + sourceID + ":" + id
}

func ComicFavTombstoneKey(source, mangaID string) string {
	return "cfav:" + source + ":" + mangaID
}

func ComicHistTombstoneKey(source, mangaID string) string {
	return "chist:" + source + ":" + mangaID
}

func NovelFavTombstoneKey(source, novelID string) string {
	return "nfav:" + source + ":" + novelID
}

func NovelHistTombstoneKey(source, novelID string) string {
	return "nhist:" + source + ":" + novelID
}

func LiteratureFavTombstoneKey(id string) string {
	return "lfav:" + id
}

func LiteratureHistTombstoneKey(id string) string {
	return "lhist:" + id
}

func ListHistTombstoneKey(q contract.VideoListQuery) string {
	return "list:" + listHistoryCanonicalKey(q)
}

func listHistoryCanonicalKey(q contract.VideoListQuery) string {
	return contract.ContentPath(q.Path) + "|" + string(q.Sort) + "|" + string(q.Filter)
}

func roundPlaybackSpeed(v float64) float64 {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 1.0
	}
	return math.Round(v*100) / 100
}

// NormalizePortableSettings 归一化可同步应用偏好字段并按 2 位小数舍入倍速。
func NormalizePortableSettings(in PortableSettings) PortableSettings {
	def := store.DefaultSettings()
	out := in
	if strings.TrimSpace(out.AppLanguage) == "" {
		out.AppLanguage = def.AppLanguage
	}
	if strings.TrimSpace(out.ThemeMode) == "" {
		out.ThemeMode = def.ThemeMode
	}
	if strings.TrimSpace(out.ColorSource) == "" {
		out.ColorSource = def.ColorSource
	}
	switch strings.ToUpper(strings.TrimSpace(out.StartupTab)) {
	case "EXPLORE":
		out.StartupTab = "EXPLORE"
	default:
		out.StartupTab = "HOME"
	}
	if out.ComicColumns < 1 {
		out.ComicColumns = 1
	} else if out.ComicColumns > 3 {
		out.ComicColumns = 3
	}
	if out.NovelColumns < 1 {
		out.NovelColumns = 1
	} else if out.NovelColumns > 3 {
		out.NovelColumns = 3
	}
	switch out.ContinuousReminderMinutes {
	case 15, 25, 45, 60:
	default:
		out.ContinuousReminderMinutes = 25
	}
	out.PlaybackSpeed = roundPlaybackSpeed(out.PlaybackSpeed)
	if out.UpdatedAt < 0 {
		out.UpdatedAt = 0
	}
	return out
}

func portableFromAppSettings(app store.AppSettings, updatedAt int64) *PortableSettings {
	ps := NormalizePortableSettings(PortableSettings{
		AppLanguage:               app.AppLanguage,
		ThemeMode:                 app.ThemeMode,
		ColorSource:               app.ColorSource,
		StartupTab:                app.StartupTab,
		SingleColumnVideos:        app.SingleColumnVideos,
		ComicColumns:              app.ComicColumns,
		NovelColumns:              app.NovelColumns,
		ContinuousReminderEnabled: app.ContinuousReminderEnabled,
		ContinuousReminderMinutes: app.ContinuousReminderMinutes,
		PlaybackSpeed:             app.PlaybackSpeed,
		Autoplay:                  app.Autoplay,
		FillScreen:                app.FillScreen,
		UpdatedAt:                 updatedAt,
	})
	return &ps
}

// CountRecords 返回快照内的有效记录总数（收藏 + 历史 + 列表历史 + 搜索词 + 每日分类使用记录）。
func CountRecords(s *BackupSnapshot) int {
	if s == nil {
		return 0
	}
	total := len(s.VideoFavorites) +
		len(s.VideoHistory) +
		len(s.ComicFavorites) +
		len(s.ComicHistory) +
		len(s.NovelFavorites) +
		len(s.NovelHistory) +
		len(s.LiteratureFavorites) +
		len(s.LiteratureHistory) +
		len(s.ListHistory)

	for _, kws := range s.SearchHistory {
		total += len(kws)
	}
	for _, day := range s.UsageByDay {
		for _, ms := range day {
			if ms > 0 {
				total++
			}
		}
	}
	return total
}

// ParseBackupJSON 校验并解析快照 JSON；格式损坏或版本不受支持时返回 ErrInvalidArgument。
func ParseBackupJSON(raw []byte) (*BackupSnapshot, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, invalidArg("empty backup JSON")
	}
	var snap BackupSnapshot
	if err := json.Unmarshal(trimmed, &snap); err != nil {
		return nil, &contract.APIError{
			Code:      contract.ErrInvalidArgument,
			Detail:    fmt.Sprintf("invalid backup JSON: %v", err),
			Retryable: false,
			Cause:     err,
		}
	}
	if snap.SchemaVersion < 1 || snap.SchemaVersion > CurrentSchemaVersion {
		return nil, invalidArg(fmt.Sprintf("unsupported backup schemaVersion: %d", snap.SchemaVersion))
	}
	normalizeSnapshot(&snap)
	return &snap, nil
}

// ExportFromStore 从本地 SQLite Store 导出完整的可同步快照。
func ExportFromStore(st *store.Store, device string) (*BackupSnapshot, error) {
	if st == nil {
		return nil, invalidArg("store is required")
	}
	settings, settingsUpdatedAt, err := st.GetSettingsWithTimestamp()
	if err != nil {
		return nil, err
	}
	vFavs, err := st.ListVideoFavorites()
	if err != nil {
		return nil, err
	}
	vHist, err := st.ListVideoHistory(store.MaxVideoHistory)
	if err != nil {
		return nil, err
	}
	cFavs, err := st.ListComicFavorites()
	if err != nil {
		return nil, err
	}
	cHist, err := st.ListComicHistory()
	if err != nil {
		return nil, err
	}
	nFavs, err := st.ListNovelFavorites()
	if err != nil {
		return nil, err
	}
	nHist, err := st.ListNovelHistory()
	if err != nil {
		return nil, err
	}
	litFavs, err := st.ListLiteratureFavorites()
	if err != nil {
		return nil, err
	}
	litFavTimes, err := st.ListLiteratureFavoriteTimes()
	if err != nil {
		return nil, err
	}
	litHist, err := st.ListLiteratureHistory()
	if err != nil {
		return nil, err
	}
	listHist, err := st.ListListHistory()
	if err != nil {
		return nil, err
	}
	searchHist, err := st.AllSearchHistory()
	if err != nil {
		return nil, err
	}
	usageRaw, err := st.ExportUsageRaw()
	if err != nil {
		return nil, err
	}
	deviceName := strings.TrimSpace(device)
	deviceID, err := st.GetOrCreateDeviceID(deviceName)
	if err != nil {
		return nil, err
	}
	usageByDevice := computeLocalUsageByDevice(st, deviceID, trimUsageToRetainedWindow(usageRaw))
	tombstones, err := loadTombstones(st)
	if err != nil {
		return nil, err
	}

	snap := &BackupSnapshot{
		SchemaVersion:           CurrentSchemaVersion,
		ExportedAt:              time.Now().UnixMilli(),
		Device:                  deviceName,
		DeviceID:                deviceID,
		Settings:                portableFromAppSettings(settings, settingsUpdatedAt),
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
		UsageByDay:              aggregateUsageByDevice(usageByDevice, trimUsageToRetainedWindow(usageRaw)),
		UsageByDevice:           usageByDevice,
		Tombstones:              tombstones,
	}
	normalizeSnapshot(snap)
	return snap, nil
}

// ApplyToStore 将合并后的快照原子化回写至本地 Store（保留本机专属设置如 pureBlack 与屏幕列数密度）。
func ApplyToStore(st *store.Store, merged *BackupSnapshot) error {
	return ApplyToStoreWithScope(st, merged, DefaultSyncScope())
}

// ApplyToStoreWithScope 按同步范围开关将合并后的快照回写至本地 Store；未勾选的分类完全保留本机原样。
func ApplyToStoreWithScope(st *store.Store, merged *BackupSnapshot, scope SyncScope) error {
	if st == nil {
		return invalidArg("store is required")
	}
	if merged == nil {
		return invalidArg("snapshot is required")
	}
	if merged.SchemaVersion < 1 || merged.SchemaVersion > CurrentSchemaVersion {
		return invalidArg(fmt.Sprintf("unsupported backup schemaVersion: %d", merged.SchemaVersion))
	}

	if scope.Preferences && merged.Settings != nil {
		cur, curUpdatedAt, err := st.GetSettingsWithTimestamp()
		if err != nil {
			return err
		}
		ps := NormalizePortableSettings(*merged.Settings)
		if ps.UpdatedAt > 0 || curUpdatedAt == 0 {
			// NOTE: 屏幕列数密度（SingleColumnVideos / ComicColumns / NovelColumns）随设备尺寸而异，不跨端覆盖。
			cur.AppLanguage = ps.AppLanguage
			cur.ThemeMode = ps.ThemeMode
			cur.ColorSource = ps.ColorSource
			cur.StartupTab = ps.StartupTab
			cur.ContinuousReminderEnabled = ps.ContinuousReminderEnabled
			cur.ContinuousReminderMinutes = ps.ContinuousReminderMinutes
			cur.PlaybackSpeed = ps.PlaybackSpeed
			cur.Autoplay = ps.Autoplay
			cur.FillScreen = ps.FillScreen
			if err := st.SetSettingsWithTimestamp(cur, ps.UpdatedAt); err != nil {
				return err
			}
		}
	}

	if scope.Library {
		if err := st.ReplaceVideoFavorites(merged.VideoFavorites); err != nil {
			return err
		}
		if err := st.ReplaceVideoHistory(merged.VideoHistory); err != nil {
			return err
		}
		if err := st.ReplaceComicFavorites(merged.ComicFavorites); err != nil {
			return err
		}
		if err := st.ReplaceComicHistory(merged.ComicHistory); err != nil {
			return err
		}
		if err := st.ReplaceNovelFavorites(merged.NovelFavorites); err != nil {
			return err
		}
		if err := st.ReplaceNovelHistory(merged.NovelHistory); err != nil {
			return err
		}
		if err := st.ReplaceLiteratureFavoritesWithTimes(merged.LiteratureFavorites, merged.LiteratureFavoriteTimes); err != nil {
			return err
		}
		if err := st.ReplaceLiteratureHistory(merged.LiteratureHistory); err != nil {
			return err
		}
		if err := st.ReplaceListHistory(merged.ListHistory); err != nil {
			return err
		}
		if err := st.ReplaceSearchHistory(merged.SearchHistory); err != nil {
			return err
		}
		if err := saveTombstones(st, merged.Tombstones); err != nil {
			return err
		}
	}

	if scope.Usage {
		if err := saveUsageByDevice(st, merged.UsageByDevice); err != nil {
			return err
		}
		if err := st.PutUsageRaw(trimUsageToRetainedWindow(merged.UsageByDay)); err != nil {
			return err
		}
	}
	return nil
}

func loadUsageByDevice(st *store.Store) map[string]map[string]map[contract.UsageCategory]int64 {
	if st == nil {
		return nil
	}
	var raw map[string]map[string]map[contract.UsageCategory]int64
	ok, err := st.GetJSON(store.NamespaceSync, kvKeyUsageByDevice, &raw)
	if err != nil || !ok || len(raw) == 0 {
		return nil
	}
	return raw
}

func saveUsageByDevice(st *store.Store, byDev map[string]map[string]map[contract.UsageCategory]int64) error {
	if st == nil {
		return nil
	}
	cleaned := trimUsageByDeviceToWindow(byDev)
	if len(cleaned) == 0 {
		return st.DeleteKV(store.NamespaceSync, kvKeyUsageByDevice)
	}
	return st.SetJSON(store.NamespaceSync, kvKeyUsageByDevice, cleaned)
}

// computeLocalUsageByDevice 从本地总时长减去已知其他设备的分桶时长，推导出本设备的最新单调增量（G-Counter）。
func computeLocalUsageByDevice(
	st *store.Store,
	selfDeviceID string,
	localTotal map[string]map[contract.UsageCategory]int64,
) map[string]map[string]map[contract.UsageCategory]int64 {
	stored := loadUsageByDevice(st)
	out := make(map[string]map[string]map[contract.UsageCategory]int64, len(stored)+1)
	otherSum := make(map[string]map[contract.UsageCategory]int64)

	for dev, days := range stored {
		dev = strings.TrimSpace(dev)
		if dev == "" {
			continue
		}
		dayCopy := make(map[string]map[contract.UsageCategory]int64, len(days))
		for date, cats := range days {
			catCopy := make(map[contract.UsageCategory]int64, len(cats))
			for cat, ms := range cats {
				if ms <= 0 {
					continue
				}
				normCat := normalizeUsageCategory(cat)
				catCopy[normCat] = ms
				if dev != selfDeviceID {
					if otherSum[date] == nil {
						otherSum[date] = make(map[contract.UsageCategory]int64)
					}
					otherSum[date][normCat] += ms
				}
			}
			if len(catCopy) > 0 {
				dayCopy[date] = catCopy
			}
		}
		if len(dayCopy) > 0 {
			out[dev] = dayCopy
		}
	}

	if selfDeviceID != "" {
		selfDays := out[selfDeviceID]
		if selfDays == nil {
			selfDays = make(map[string]map[contract.UsageCategory]int64)
		}
		for date, cats := range localTotal {
			for cat, totalMs := range cats {
				if totalMs <= 0 {
					continue
				}
				normCat := normalizeUsageCategory(cat)
				otherMs := int64(0)
				if otherSum[date] != nil {
					otherMs = otherSum[date][normCat]
				}
				ownMs := totalMs - otherMs
				if ownMs < 0 {
					ownMs = 0
				}
				if selfDays[date] == nil {
					selfDays[date] = make(map[contract.UsageCategory]int64)
				}
				if ownMs > selfDays[date][normCat] {
					selfDays[date][normCat] = ownMs
				}
			}
		}
		if len(selfDays) > 0 {
			out[selfDeviceID] = selfDays
		}
	}

	return trimUsageByDeviceToWindow(out)
}

func trimUsageByDeviceToWindow(raw map[string]map[string]map[contract.UsageCategory]int64) map[string]map[string]map[contract.UsageCategory]int64 {
	if len(raw) == 0 {
		return nil
	}
	var maxDate time.Time
	hasMax := false
	for _, days := range raw {
		for date, cats := range days {
			parsed, err := time.Parse(usageDateLayout, date)
			if err != nil {
				continue
			}
			for _, ms := range cats {
				if ms > 0 {
					if !hasMax || parsed.After(maxDate) {
						maxDate = parsed
						hasMax = true
					}
					break
				}
			}
		}
	}
	if !hasMax {
		return nil
	}
	cutoff := maxDate.AddDate(0, 0, -(store.UsageRetainedDays - 1)).Format(usageDateLayout)
	out := make(map[string]map[string]map[contract.UsageCategory]int64, len(raw))
	for dev, days := range raw {
		dev = strings.TrimSpace(dev)
		if dev == "" {
			continue
		}
		devOut := make(map[string]map[contract.UsageCategory]int64)
		for date, cats := range days {
			if _, err := time.Parse(usageDateLayout, date); err != nil || date < cutoff {
				continue
			}
			dayOut := make(map[contract.UsageCategory]int64)
			for cat, ms := range cats {
				if ms <= 0 {
					continue
				}
				normCat := normalizeUsageCategory(cat)
				if ms > dayOut[normCat] {
					dayOut[normCat] = ms
				}
			}
			if len(dayOut) > 0 {
				devOut[date] = dayOut
			}
		}
		if len(devOut) > 0 {
			out[dev] = devOut
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func aggregateUsageByDevice(
	byDev map[string]map[string]map[contract.UsageCategory]int64,
	fallback map[string]map[contract.UsageCategory]int64,
) map[string]map[contract.UsageCategory]int64 {
	summed := make(map[string]map[contract.UsageCategory]int64)
	for _, days := range byDev {
		for date, cats := range days {
			for cat, ms := range cats {
				if ms <= 0 {
					continue
				}
				normCat := normalizeUsageCategory(cat)
				if summed[date] == nil {
					summed[date] = make(map[contract.UsageCategory]int64)
				}
				summed[date][normCat] += ms
			}
		}
	}
	for date, cats := range fallback {
		for cat, ms := range cats {
			if ms <= 0 {
				continue
			}
			normCat := normalizeUsageCategory(cat)
			if summed[date] == nil {
				summed[date] = make(map[contract.UsageCategory]int64)
			}
			if ms > summed[date][normCat] {
				summed[date][normCat] = ms
			}
		}
	}
	return trimUsageToRetainedWindow(summed)
}

func loadTombstones(st *store.Store) (map[string]int64, error) {
	var raw map[string]int64
	ok, err := st.GetJSON(store.NamespaceSync, kvKeyTombstones, &raw)
	if err != nil {
		return nil, err
	}
	if !ok || len(raw) == 0 {
		return nil, nil
	}
	clean := make(map[string]int64, len(raw))
	for k, ts := range raw {
		if k != "" && ts > 0 {
			clean[k] = ts
		}
	}
	if len(clean) == 0 {
		return nil, nil
	}
	return clean, nil
}

func saveTombstones(st *store.Store, tombstones map[string]int64) error {
	clean := make(map[string]int64, len(tombstones))
	for k, ts := range tombstones {
		if k != "" && ts > 0 {
			clean[k] = ts
		}
	}
	if len(clean) == 0 {
		return st.DeleteKV(store.NamespaceSync, kvKeyTombstones)
	}
	return st.SetJSON(store.NamespaceSync, kvKeyTombstones, clean)
}

func normalizeSnapshot(s *BackupSnapshot) {
	if s.VideoFavorites == nil {
		s.VideoFavorites = []contract.VideoFavoriteEntry{}
	}
	if s.VideoHistory == nil {
		s.VideoHistory = []contract.VideoHistoryEntry{}
	}
	if s.ComicFavorites == nil {
		s.ComicFavorites = []contract.ComicFavoriteEntry{}
	}
	if s.ComicHistory == nil {
		s.ComicHistory = []contract.ComicHistoryEntry{}
	}
	if s.NovelFavorites == nil {
		s.NovelFavorites = []contract.NovelFavoriteEntry{}
	}
	if s.NovelHistory == nil {
		s.NovelHistory = []contract.NovelHistoryEntry{}
	}
	if s.LiteratureFavorites == nil {
		s.LiteratureFavorites = []string{}
	}
	if s.LiteratureHistory == nil {
		s.LiteratureHistory = []contract.LiteratureHistoryEntry{}
	}
	if s.ListHistory == nil {
		s.ListHistory = []contract.ListHistoryEntry{}
	}
	if s.SearchHistory == nil {
		s.SearchHistory = map[string][]string{}
	}
	if s.UsageByDay == nil {
		s.UsageByDay = map[string]map[contract.UsageCategory]int64{}
	}
	if s.Settings != nil {
		ps := NormalizePortableSettings(*s.Settings)
		s.Settings = &ps
	}
	if len(s.Tombstones) == 0 {
		s.Tombstones = nil
	}
}

func trimUsageToRetainedWindow(raw map[string]map[contract.UsageCategory]int64) map[string]map[contract.UsageCategory]int64 {
	out := make(map[string]map[contract.UsageCategory]int64)
	if len(raw) == 0 {
		return out
	}

	validDates := make([]string, 0, len(raw))
	parsedDates := make(map[string]time.Time, len(raw))
	var maxDate time.Time
	hasMax := false

	for date, cats := range raw {
		parsed, err := time.Parse(usageDateLayout, date)
		if err != nil {
			continue
		}
		hasPositive := false
		for _, ms := range cats {
			if ms > 0 {
				hasPositive = true
				break
			}
		}
		if !hasPositive {
			continue
		}
		validDates = append(validDates, date)
		parsedDates[date] = parsed
		if !hasMax || parsed.After(maxDate) {
			maxDate = parsed
			hasMax = true
		}
	}
	if !hasMax {
		return out
	}

	cutoff := maxDate.AddDate(0, 0, -(store.UsageRetainedDays - 1)).Format(usageDateLayout)
	sort.Strings(validDates)
	for _, date := range validDates {
		if date < cutoff {
			continue
		}
		cats := raw[date]
		dayOut := make(map[contract.UsageCategory]int64, len(cats))
		for cat, ms := range cats {
			if ms <= 0 {
				continue
			}
			normCat := normalizeUsageCategory(cat)
			if ms > dayOut[normCat] {
				dayOut[normCat] = ms
			}
		}
		if len(dayOut) > 0 {
			out[date] = dayOut
		}
	}
	return out
}

func normalizeUsageCategory(c contract.UsageCategory) contract.UsageCategory {
	switch c {
	case contract.UsageLiterature, contract.UsageNovels, contract.UsageVideos, contract.UsageComics, contract.UsageOther:
		return c
	default:
		return contract.UsageOther
	}
}

func invalidArg(detail string) *contract.APIError {
	return &contract.APIError{
		Code:      contract.ErrInvalidArgument,
		Detail:    detail,
		Retryable: false,
	}
}
