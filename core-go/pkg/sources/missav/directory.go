package missav

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
)

var countSuffixRe = regexp.MustCompile(`(?i)\s+\d+\s+(?:條|条)?影片|\s+\d+\s+本の動画|\s+\d+\s+videos?\b|\s+第\s*\d+\s*名|\s+(?:No\.?|#)\s*\d+`)

// ParseDirectory 解析目录页（女优 / 类型 / 厂商），自动归一化 `/dmNNN` 与语言前缀，
// 排除 `/ranking`，并对无头像首字占位条目按最长名字合并。
func ParseDirectory(rawHTML, kind string, page int) contract.DirectoryList {
	if page <= 0 {
		page = 1
	}
	doc, err := htmlx.ParseHTML(rawHTML, contract.MissavBaseURL)
	if err != nil {
		return contract.DirectoryList{Items: []contract.DirectoryItem{}}
	}

	marker := "/" + kind + "/"
	byPath := make(map[string]contract.DirectoryItem)
	order := make([]string, 0)

	doc.Find("a.text-nord13[href]").Each(func(_ int, anchor *goquery.Selection) {
		href := attrOrAbs(doc, anchor, "href")
		u, parseErr := url.Parse(href)
		if parseErr != nil || u.Path == "" {
			return
		}
		path := contract.ContentPath(u.Path)
		if !strings.Contains(path, marker) || strings.HasSuffix(path, "/ranking") {
			return
		}

		raw := htmlx.CleanText(anchor)
		if raw == "" {
			return
		}

		loc := countSuffixRe.FindStringIndex(raw)
		name := raw
		if loc != nil && loc[0] > 0 {
			name = strings.TrimSpace(raw[:loc[0]])
		}
		if name == "" {
			return
		}

		parentText := htmlx.CleanText(anchor.Parent())
		tail := strings.TrimSpace(strings.TrimPrefix(raw, name))
		if tail == "" {
			tail = strings.TrimSpace(strings.ReplaceAll(parentText, raw, ""))
		}

		var countText, debutText string
		if loc != nil {
			countText = strings.TrimSpace(raw[loc[0]:loc[1]])
			debutText = strings.TrimSpace(raw[loc[1]:])
		} else {
			countText = tail
		}

		card := anchor.Parent().Parent()
		imageURL := ""
		if card.Length() > 0 {
			img := card.Find("img").First()
			if img.Length() > 0 {
				rawImg, _ := img.Attr("data-src")
				if rawImg == "" {
					rawImg, _ = img.Attr("src")
				}
				if strings.TrimSpace(rawImg) != "" {
					imageURL = resolveMissavURL(rawImg)
				}
			}
		}

		existing, exists := byPath[path]
		if !exists {
			order = append(order, path)
		}
		if !exists || utf8.RuneCountInString(name) > utf8.RuneCountInString(existing.Name) {
			byPath[path] = contract.DirectoryItem{
				ID:        path,
				Path:      path,
				Name:      name,
				CountText: countText,
				DebutText: debutText,
				ImageURL:  imageURL,
			}
		}
	})

	items := make([]contract.DirectoryItem, 0, len(order))
	for _, p := range order {
		items = append(items, byPath[p])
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
	return contract.DirectoryList{
		Items:    items,
		NextPage: nextPage,
	}
}
