package contract

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	MissavBaseURL    = "https://missav.ai"
	DefaultUserAgent = "Mozilla/5.0 (Linux; Android 16; V2507A) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36"
	KalamUserAgent   = "Mozilla/5.0 (Linux; Android 13) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36"
)

var (
	missavLangSegments = map[string]bool{
		"cn": true, "en": true, "ja": true, "ko": true, "ms": true, "th": true,
	}
	dmPrefixRegex = regexp.MustCompile(`^dm\d+$`)
	entityKinds   = map[string]bool{
		"actresses": true, "genres": true, "makers": true,
	}
)

// RuntimeConfig 持有线程安全的站点语言与当前平台同步后的默认 User-Agent。
type RuntimeConfig struct {
	mu              sync.RWMutex
	contentLanguage string
	userAgent       string
}

func NewRuntimeConfig() *RuntimeConfig {
	return &RuntimeConfig{
		contentLanguage: "cn",
		userAgent:       DefaultUserAgent,
	}
}

func (c *RuntimeConfig) ContentLanguage() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.contentLanguage
}

func (c *RuntimeConfig) SetContentLanguage(lang string) {
	lang = strings.TrimSpace(strings.ToLower(lang))
	if lang == "" {
		lang = "cn"
	}
	c.mu.Lock()
	c.contentLanguage = lang
	c.mu.Unlock()
}

func (c *RuntimeConfig) UserAgent() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.userAgent == "" {
		return DefaultUserAgent
	}
	return c.userAgent
}

func (c *RuntimeConfig) SetUserAgent(ua string) {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return
	}
	c.mu.Lock()
	c.userAgent = ua
	c.mu.Unlock()
}

// AcceptLanguage 由当前内容语言派生，保证 HTTP 客户端与 WebView 验证页报相同语言。
func (c *RuntimeConfig) AcceptLanguage() string {
	return AcceptLanguageFor(c.ContentLanguage())
}

func AcceptLanguageFor(lang string) string {
	switch lang {
	case "cn":
		return "zh-CN,zh;q=0.9,en;q=0.8"
	case "tw":
		return "zh-TW,zh;q=0.9,en;q=0.8"
	case "ja":
		return "ja-JP,ja;q=0.9,en;q=0.8"
	case "ko":
		return "ko-KR,ko;q=0.9,en;q=0.8"
	case "ms":
		return "ms-MY,ms;q=0.9,en;q=0.8"
	case "th":
		return "th-TH,th;q=0.9,en;q=0.8"
	default:
		return "en-US,en;q=0.9"
	}
}

// LocalizedPath 按 MissAV 规则剥离 `/dmNNN` 与旧语言段，再按当前语言重建路径。
func (c *RuntimeConfig) LocalizedPath(rawPath string) string {
	return LocalizedPathFor(rawPath, c.ContentLanguage())
}

func LocalizedPathFor(rawPath, lang string) string {
	withoutQuery, query, hasQuery := strings.Cut(rawPath, "?")
	segs := splitNonEmpty(withoutQuery)
	if len(segs) > 0 && dmPrefixRegex.MatchString(segs[0]) {
		segs = segs[1:]
	}
	if len(segs) > 0 && missavLangSegments[segs[0]] {
		segs = segs[1:]
	}
	clean := "/" + strings.Join(segs, "/")
	suffix := ""
	if hasQuery && query != "" {
		suffix = "?" + query
	}
	switch {
	case lang == "tw":
		return clean + suffix
	case clean == "/":
		return "/" + lang + suffix
	default:
		return "/" + lang + clean + suffix
	}
}

func (c *RuntimeConfig) LocalizedURL(rawPath string) string {
	return MissavBaseURL + c.LocalizedPath(rawPath)
}

// ContentPath 去掉 `/dmNNN` 前缀与语言段，得到稳定的站点内容路径。
func ContentPath(pathname string) string {
	withoutQuery, _, _ := strings.Cut(pathname, "?")
	segs := splitNonEmpty(withoutQuery)
	if len(segs) > 0 && dmPrefixRegex.MatchString(segs[0]) {
		segs = segs[1:]
	}
	if len(segs) > 0 && missavLangSegments[segs[0]] {
		segs = segs[1:]
	}
	return "/" + strings.Join(segs, "/")
}

func splitNonEmpty(p string) []string {
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, s := range parts {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// VideoListSort 对应 MissAV `?sort=` 7 档取值；空字符串表示站点默认序。
type VideoListSort string

const (
	SortDefault      VideoListSort = ""
	SortReleasedAt   VideoListSort = "released_at"
	SortPublishedAt  VideoListSort = "published_at"
	SortSaved        VideoListSort = "saved"
	SortTodayViews   VideoListSort = "today_views"
	SortWeeklyViews  VideoListSort = "weekly_views"
	SortMonthlyViews VideoListSort = "monthly_views"
	SortViews        VideoListSort = "views"
)

// VideoListFilter 对应 MissAV `?filters=` 3 档互斥取值；空字符串表示全部。
type VideoListFilter string

const (
	FilterAll             VideoListFilter = ""
	FilterChineseSubtitle VideoListFilter = "chinese-subtitle"
	FilterIndividual      VideoListFilter = "individual"
	FilterMultiple        VideoListFilter = "multiple"
)

// VideoListPath 拼出 `path?sort=...&filters=...&page=N`，保留原路径 query。
func VideoListPath(path string, page int, sort VideoListSort, filter VideoListFilter) string {
	params := make([]string, 0, 3)
	if sort != "" {
		params = append(params, "sort="+string(sort))
	}
	if filter != "" {
		params = append(params, "filters="+string(filter))
	}
	if page > 1 {
		params = append(params, fmt.Sprintf("page=%d", page))
	}
	if len(params) == 0 {
		return path
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + strings.Join(params, "&")
}

// VideoListSortGroup 将同类实体列表归到同一默认排序学习组（`/actresses/…` 等）。
func VideoListSortGroup(path string) string {
	normalized := ContentPath(path)
	segs := splitNonEmpty(normalized)
	if len(segs) == 2 && entityKinds[segs[0]] {
		return "/" + segs[0] + "/…"
	}
	return normalized
}

// FilterOption 与 FilterSection 供女优目录等结构化筛选项使用。
type FilterOption struct {
	Value string `json:"value"`
}

type FilterSection struct {
	Key     string         `json:"key"`
	Options []FilterOption `json:"options"`
}

const (
	ActressSortVideos  = "videos"
	ActressSortDebut   = "debut"
	ActressSortRanking = "ranking"
)

// ActressFilterSections 返回女优筛选 4 组取值（身高/罩杯/年龄/出道年份）。
func ActressFilterSections() []FilterSection {
	heights := []string{
		"131-135", "136-140", "141-145", "146-150", "151-155", "156-160",
		"161-165", "166-170", "171-175", "176-180", "181-185", "186-190",
	}
	hOpts := make([]FilterOption, len(heights))
	for i, h := range heights {
		hOpts[i] = FilterOption{Value: h}
	}
	cOpts := make([]FilterOption, 0, 17)
	for ch := 'A'; ch <= 'Q'; ch++ {
		cOpts = append(cOpts, FilterOption{Value: string(ch)})
	}
	ages := []string{"0-20", "20-30", "30-40", "40-50", "50-60", "60-99"}
	aOpts := make([]FilterOption, len(ages))
	for i, a := range ages {
		aOpts[i] = FilterOption{Value: a}
	}
	curYear := time.Now().Year()
	dOpts := make([]FilterOption, 0, curYear-1999)
	for y := curYear; y >= 2000; y-- {
		dOpts = append(dOpts, FilterOption{Value: fmt.Sprintf("%d", y)})
	}
	return []FilterSection{
		{Key: "height", Options: hOpts},
		{Key: "cup", Options: cOpts},
		{Key: "age", Options: aOpts},
		{Key: "debut", Options: dOpts},
	}
}
