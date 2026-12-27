package missav

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
)

var (
	homeSectionIDs = map[string]bool{
		"new":     true,
		"release": true,
		"fc2":     true,
		"random":  true,
	}
	homeSectionTitles = map[string]string{
		"新作上市": "release",
		"最近更新": "new",
		"無碼影片": "fc2",
		"无码影片": "fc2",
		"隨機":   "random",
		"随机":   "random",
	}
	durationRe    = regexp.MustCompile(`^\d+:\d{2}(:\d{2})?$`)
	dmPrefixRe    = regexp.MustCompile(`^dm\d+$`)
	collapseKeyRe = regexp.MustCompile(`showCollapse\s*===\s*'([^']+)'`)
	sortHeaderRe  = regexp.MustCompile(`>([^<>]{1,40})</span>\s*<svg[^>]*showDropdown !== 'sort'`)
	// NOTE: 筛选生效时站点把 sort= 放到第二个参数并用 &amp; 转义，必须同时兼容 ? / & / &amp;。
	sortItemRe = regexp.MustCompile(`<a\s[^>]*?href="([^"]*(?:[?&]|&amp;)sort=([a-z_]+)[^"]*)"[^>]*>\s*([^<>]{1,24}?)\s*</a>`)

	knownSorts = map[string]contract.VideoListSort{
		string(contract.SortReleasedAt):   contract.SortReleasedAt,
		string(contract.SortPublishedAt):  contract.SortPublishedAt,
		string(contract.SortSaved):        contract.SortSaved,
		string(contract.SortTodayViews):   contract.SortTodayViews,
		string(contract.SortWeeklyViews):  contract.SortWeeklyViews,
		string(contract.SortMonthlyViews): contract.SortMonthlyViews,
		string(contract.SortViews):        contract.SortViews,
	}

	missavBaseHost = func() string {
		if u, err := url.Parse(contract.MissavBaseURL); err == nil {
			return u.Hostname()
		}
		return "missav.ai"
	}()
)

// ParseHome 解析 MissAV 首页板块与视频卡片。
func ParseHome(rawHTML string) []contract.HomeSection {
	doc, err := htmlx.ParseHTML(rawHTML, contract.MissavBaseURL)
	if err != nil {
		return []contract.HomeSection{}
	}

	sections := make([]contract.HomeSection, 0, 4)
	doc.Find("h1, h2, h3").Each(func(_ int, heading *goquery.Selection) {
		title := htmlx.CleanText(heading)
		row := heading.Parent().Parent()

		type linkPair struct {
			id       string
			pathname string
		}
		var links []linkPair
		distinctIDs := make(map[string]bool)
		if row.Length() > 0 {
			row.Find("a[href]").Each(func(_ int, anchor *goquery.Selection) {
				rawHref := attrOrAbs(doc, anchor, "href")
				abs := resolveMissavURL(rawHref)
				pathname := pathnameOf(abs)
				id := lastPathSegment(pathname)
				if id != "" && homeSectionIDs[id] {
					links = append(links, linkPair{id: id, pathname: pathname})
					distinctIDs[id] = true
				}
			})
		}

		var matchedLink *linkPair
		if len(distinctIDs) == 1 {
			for id := range distinctIDs {
				for i := range links {
					if links[i].id == id {
						matchedLink = &links[i]
						break
					}
				}
			}
		}

		sectionID := homeSectionTitles[title]
		if sectionID == "" && matchedLink != nil {
			sectionID = matchedLink.id
		}
		if sectionID == "" {
			return
		}

		section := heading.Parent().Parent().Parent()
		if section.Length() == 0 {
			return
		}
		videos := ParseVideoCards(section)
		if len(videos) == 0 {
			return
		}

		morePath := ""
		if matchedLink != nil {
			morePath = matchedLink.pathname
		}
		sections = append(sections, contract.HomeSection{
			ID:       sectionID,
			Title:    title,
			Videos:   videos,
			MorePath: morePath,
		})
	})
	return sections
}

// ParseVideoList 解析列表页 / 搜索页 / 收藏页，包含分页与当前排序信号。
func ParseVideoList(rawHTML string, page int) contract.VideoList {
	if page <= 0 {
		page = 1
	}
	doc, err := htmlx.ParseHTML(rawHTML, contract.MissavBaseURL)
	if err != nil {
		return contract.VideoList{Videos: []contract.VideoSummary{}}
	}

	next := page + 1
	nextStr := strconv.Itoa(next)
	hasNext := false
	doc.Find("a[href]").EachWithBreak(func(_ int, anchor *goquery.Selection) bool {
		href := attrOrAbs(doc, anchor, "href")
		if pageParam(href) == nextStr {
			hasNext = true
			return false
		}
		return true
	})

	var nextPage *int
	if hasNext {
		nextPage = &next
	}
	return contract.VideoList{
		Videos:   ParseVideoCards(doc.Selection),
		NextPage: nextPage,
		Sort:     ParseListSort(rawHTML),
	}
}

// ParseListSort 解析列表页头部声明的当前排序（通过显示名反查下拉项的 sort= 取值）。
func ParseListSort(rawHTML string) contract.VideoListSort {
	m := sortHeaderRe.FindStringSubmatch(rawHTML)
	if len(m) < 2 {
		return contract.SortDefault
	}
	header := strings.TrimSpace(m[1])
	label := header
	if idx := strings.LastIndex(label, ":"); idx >= 0 {
		label = label[idx+1:]
	}
	if idx := strings.LastIndex(label, "："); idx >= 0 {
		label = label[idx+len("："):]
	}
	label = strings.TrimSpace(label)
	if label == "" {
		label = header
	}

	blockStart := strings.Index(rawHTML, "showDropdown === 'sort'")
	if blockStart < 0 {
		return contract.SortDefault
	}
	blockEnd := blockStart + 8000
	if blockEnd > len(rawHTML) {
		blockEnd = len(rawHTML)
	}
	block := rawHTML[blockStart:blockEnd]

	for _, match := range sortItemRe.FindAllStringSubmatch(block, -1) {
		if len(match) >= 4 && strings.TrimSpace(match[3]) == label {
			if sortVal, ok := knownSorts[match[2]]; ok {
				return sortVal
			}
		}
	}
	return contract.SortDefault
}

// ParseNav 解析首页 Alpine.js 可折叠导航分组（按项目路径序列去重桌面/移动双份导航）。
func ParseNav(rawHTML string) []contract.NavGroup {
	doc, err := htmlx.ParseHTML(rawHTML, contract.MissavBaseURL)
	if err != nil {
		return []contract.NavGroup{}
	}

	groups := make([]contract.NavGroup, 0)
	seenGroups := make(map[string]bool)

	doc.Find("a").Each(func(_ int, header *goquery.Selection) {
		href, _ := header.Attr("href")
		if href != "#" {
			return
		}
		clickAttr, _ := header.Attr("@click.prevent")
		km := collapseKeyRe.FindStringSubmatch(clickAttr)
		if len(km) < 2 {
			return
		}
		key := km[1]

		title := htmlx.CleanText(header.Find("span").First())
		if title == "" {
			return
		}
		panel := header.Next()
		if panel.Length() == 0 {
			return
		}
		xShow, _ := panel.Attr("x-show")
		if !strings.Contains(xShow, "showCollapse === '"+key+"'") {
			return
		}

		items := make([]contract.NavItem, 0)
		seenPaths := make(map[string]bool)
		pathSigParts := make([]string, 0)

		panel.Find("a[href]").Each(func(_ int, anchor *goquery.Selection) {
			rawHref := attrOrAbs(doc, anchor, "href")
			name := htmlx.CleanText(anchor)
			if name == "" || rawHref == "" || strings.HasPrefix(rawHref, "#") {
				return
			}
			u, parseErr := url.Parse(rawHref)
			if parseErr != nil || u.Hostname() != missavBaseHost {
				return
			}
			path := contract.ContentPath(pathnameOf(rawHref))
			if seenPaths[path] {
				return
			}
			seenPaths[path] = true
			pathSigParts = append(pathSigParts, path)
			items = append(items, contract.NavItem{Name: name, Path: path})
		})

		if len(items) == 0 {
			return
		}
		sig := strings.Join(pathSigParts, "\x00")
		if seenGroups[sig] {
			return
		}
		seenGroups[sig] = true
		groups = append(groups, contract.NavGroup{Title: title, Items: items})
	})

	return groups
}

// ParseVideoCardsHTML 从完整 HTML 片段提取视频卡片列表。
func ParseVideoCardsHTML(rawHTML string) []contract.VideoSummary {
	doc, err := htmlx.ParseHTML(rawHTML, contract.MissavBaseURL)
	if err != nil {
		return []contract.VideoSummary{}
	}
	return ParseVideoCards(doc.Selection)
}

// ParseVideoCards 从选区内提取所有有效视频卡片，自动过滤空结果页上的幽灵外壳。
func ParseVideoCards(root *goquery.Selection) []contract.VideoSummary {
	if root == nil || root.Length() == 0 {
		return []contract.VideoSummary{}
	}

	videos := make([]contract.VideoSummary, 0)
	root.Find(".thumbnail.group").Each(func(_ int, thumbnail *goquery.Selection) {
		anchor := thumbnail.Find("a[href]").First()
		if anchor.Length() == 0 {
			return
		}
		rawHref, _ := anchor.Attr("href")
		rawHref = strings.TrimSpace(rawHref)
		if rawHref == "" {
			return
		}
		pageURL := resolveMissavURL(rawHref)
		if pageURL == "" {
			return
		}

		beforeQuery, _, _ := strings.Cut(pageURL, "?")
		id := lastPathSegment(beforeQuery)
		// NOTE: 空结果页/页脚可能留下 `.thumbnail.group` 外壳（如末尾为 `#`），仅保留含字母或数字的番号。
		if id == "" || dmPrefixRe.MatchString(id) || !hasLetterOrDigit(id) {
			return
		}

		// NOTE: 真视频卡一定带封面 `<img>`；缺图外壳直接丢弃，避免产生幽灵卡片。
		image := thumbnail.Find("img").First()
		if image.Length() == 0 {
			return
		}

		card := thumbnail.Parent()
		if card.Length() == 0 {
			return
		}
		title := htmlx.CleanText(card.Find("a.text-secondary").First())
		if title == "" {
			title = id
		}

		rawImage, _ := image.Attr("data-src")
		if rawImage == "" {
			rawImage, _ = image.Attr("src")
		}
		thumbnailURL := ""
		if rawImage != "" && !strings.HasPrefix(rawImage, "data:") {
			thumbnailURL = resolveMissavURL(rawImage)
		}

		// NOTE: 仅消费真实直出 `video.preview[data-src]`，过滤 `javascript:;` 等占位值。
		previewURL := ""
		if rawPreview, ok := thumbnail.Find("video.preview").First().Attr("data-src"); ok && rawPreview != "" {
			resolved := resolveMissavURL(rawPreview)
			if strings.HasPrefix(resolved, "https://") || strings.HasPrefix(resolved, "http://") {
				previewURL = resolved
			}
		}

		duration := ""
		var badges []string
		thumbnail.Find("span").Each(func(_ int, span *goquery.Selection) {
			cls, _ := span.Attr("class")
			text := htmlx.CleanText(span)
			if duration == "" && durationRe.MatchString(text) {
				duration = text
			}
			if strings.Contains(cls, "bottom-1") && strings.Contains(cls, "left-1") && !strings.Contains(cls, "right-1") {
				if text != "" {
					badges = append(badges, text)
				}
			}
		})

		videos = append(videos, contract.VideoSummary{
			ID:           id,
			Title:        title,
			PageURL:      pageURL,
			ThumbnailURL: thumbnailURL,
			PreviewURL:   previewURL,
			Duration:     duration,
			Badges:       badges,
		})
	})

	return videos
}

func resolveMissavURL(raw string) string {
	resolved := htmlx.ResolveURL(contract.MissavBaseURL+"/", raw)
	if resolved == "" {
		return strings.TrimSpace(raw)
	}
	return resolved
}

func attrOrAbs(doc *goquery.Document, sel *goquery.Selection, attr string) string {
	if abs := htmlx.AbsURLFromDoc(doc, sel, attr); abs != "" {
		return abs
	}
	v, _ := sel.Attr(attr)
	return strings.TrimSpace(v)
}

func pathnameOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Path == "" {
		return rawURL
	}
	return u.Path
}

func lastPathSegment(p string) string {
	trimmed := strings.TrimRight(p, "/")
	if idx := strings.LastIndex(trimmed, "/"); idx >= 0 {
		return trimmed[idx+1:]
	}
	return trimmed
}

func pageParam(rawHref string) string {
	resolved := resolveMissavURL(rawHref)
	u, err := url.Parse(resolved)
	if err != nil || u.RawQuery == "" {
		return ""
	}
	for _, part := range strings.Split(u.RawQuery, "&") {
		if strings.HasPrefix(part, "page=") {
			return strings.TrimPrefix(part, "page=")
		}
	}
	return ""
}

func hasLetterOrDigit(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}
