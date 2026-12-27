package missav

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
)

var (
	playlistPathRe       = regexp.MustCompile(`^/playlists/[^/]+$`)
	playlistVisibilityRe = regexp.MustCompile(`(?i)^(私人|公開|公开|Private|Public)$`)
	playlistUpdatedRe    = regexp.MustCompile(`(?i)更新|Updated`)
	playlistDateRe       = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	playlistTitlePrefRe  = regexp.MustCompile(`(?i)^(?:片單|片单|Playlist)[:：]\s*`)
)

// ParsePlaylists 解析 `/playlists` 页面上的片单列表。
// WARNING: 站点没有片单列表的 JSON 接口，只能解析服务端直出 HTML。
func ParsePlaylists(rawHTML string) []contract.PlaylistSummary {
	doc, err := htmlx.ParseHTML(rawHTML, contract.MissavBaseURL)
	if err != nil {
		return []contract.PlaylistSummary{}
	}

	seen := make(map[string]bool)
	result := make([]contract.PlaylistSummary, 0)

	doc.Find("a[href*='/playlists/']").Each(func(_ int, anchor *goquery.Selection) {
		href := attrOrAbs(doc, anchor, "href")
		u, parseErr := url.Parse(href)
		if parseErr != nil || u.Path == "" {
			return
		}
		path := contract.ContentPath(u.Path)
		if !playlistPathRe.MatchString(path) || path == "/playlists/create" {
			return
		}
		if seen[path] {
			return
		}
		seen[path] = true

		// NOTE: 使用 WholeText 保留换行结构，按行切分名称 / 可见性 / 作者 / 更新时间。
		rawLines := strings.Split(htmlx.WholeText(anchor), "\n")
		lines := make([]string, 0, len(rawLines))
		for _, line := range rawLines {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				lines = append(lines, trimmed)
			}
		}
		if len(lines) == 0 {
			return
		}
		name := lines[0]
		if name == "" {
			return
		}

		visibility := ""
		updatedAt := ""
		owner := ""
		for _, line := range lines {
			if visibility == "" && playlistVisibilityRe.MatchString(line) {
				visibility = line
			}
			if updatedAt == "" && playlistUpdatedRe.MatchString(line) {
				updatedAt = playlistDateRe.FindString(line)
			}
		}
		for _, line := range lines {
			if line != name && line != visibility && !playlistUpdatedRe.MatchString(line) {
				owner = line
				break
			}
		}

		id := lastPathSegment(path)
		result = append(result, contract.PlaylistSummary{
			ID:         id,
			Path:       path,
			Name:       name,
			Visibility: visibility,
			Owner:      owner,
			UpdatedAt:  updatedAt,
		})
	})

	return result
}

// ParsePlaylistDetail 解析 `/playlists/{id}` 片单详情（标题与影片列表）。
func ParsePlaylistDetail(rawHTML string) contract.PlaylistDetail {
	doc, err := htmlx.ParseHTML(rawHTML, contract.MissavBaseURL)
	if err != nil {
		return contract.PlaylistDetail{Videos: []contract.VideoSummary{}}
	}
	rawTitle := htmlx.CleanText(doc.Find("h1").First())
	name := strings.TrimSpace(playlistTitlePrefRe.ReplaceAllString(rawTitle, ""))
	return contract.PlaylistDetail{
		Name:   name,
		Videos: ParseVideoCards(doc.Selection),
	}
}
