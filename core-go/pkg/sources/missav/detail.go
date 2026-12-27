package missav

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
)

var (
	packedPatternRe  = regexp.MustCompile(`eval\(function\(p,a,c,k,e,d\)[\s\S]*?\}\('((?:\\.|[^'\\])*)',(\d+),(\d+),'((?:\\.|[^'\\])*)'\.split\('\|'\)`)
	urlPatternRe     = regexp.MustCompile(`https?://[^\s"'<>\\]+`)
	wordPatternRe    = regexp.MustCompile(`\b\w+\b`)
	internalIDRe     = regexp.MustCompile(`(?i)/api/items/([a-z0-9]+)/view`)
	thumbnailBlockRe = regexp.MustCompile(`\bthumbnail\s*:\s*\{([\s\S]*?)\}`)
	enabledFieldRe   = regexp.MustCompile(`\benabled\s*:\s*(true|false)`)
	urlsFieldRe      = regexp.MustCompile(`\burls\s*:\s*(\[[\s\S]*?\])`)
)

// ParseDetail 解析 MissAV 详情页 HTML（元信息、信息行、packed HLS 播放地址与 Plyr seek 雪碧图）。
func ParseDetail(rawHTML, id string) contract.VideoDetail {
	doc, err := htmlx.ParseHTML(rawHTML, contract.MissavBaseURL)
	if err != nil {
		return contract.VideoDetail{
			ID:      id,
			Title:   id,
			PageURL: contract.MissavBaseURL + "/" + encodePathSegment(id),
		}
	}

	title := metaContent(doc, "og:title", "property")
	if title == "" {
		title = htmlx.CleanText(doc.Find("h1").First())
	}
	if title == "" {
		title = id
	}

	duration := ""
	if durStr := metaContent(doc, "og:video:duration", "property"); durStr != "" {
		if sec, convErr := strconv.Atoi(strings.TrimSpace(durStr)); convErr == nil && sec >= 0 {
			duration = formatSeconds(sec)
		}
	}

	thumbnailURL := ""
	if ogImg := metaContent(doc, "og:image", "property"); ogImg != "" {
		thumbnailURL = resolveMissavURL(ogImg)
	}

	description := metaContent(doc, "og:description", "property")
	if description == "" {
		description = metaContent(doc, "description", "name")
	}

	releaseDate := metaContent(doc, "og:video:release_date", "property")

	var actors []string
	doc.Find("meta[property='og:video:actor']").Each(func(_ int, sel *goquery.Selection) {
		if content, ok := sel.Attr("content"); ok {
			if trimmed := strings.TrimSpace(content); trimmed != "" {
				actors = append(actors, trimmed)
			}
		}
	})

	internalID := ""
	if m := internalIDRe.FindStringSubmatch(rawHTML); len(m) >= 2 {
		internalID = m[1]
	}

	return contract.VideoDetail{
		ID:           id,
		Title:        title,
		PageURL:      contract.MissavBaseURL + "/" + encodePathSegment(id),
		ThumbnailURL: thumbnailURL,
		Duration:     duration,
		Description:  description,
		ReleaseDate:  releaseDate,
		Actors:       actors,
		PlaybackURL:  extractPlaybackURLDoc(doc),
		SeekPreview:  extractSeekPreviewDoc(doc),
		InternalID:   internalID,
		Info:         parseDetailInfo(doc),
	}
}

// ExtractPlaybackURL 从页面内联 Dean Edwards packed 脚本中解包并提取 `.m3u8` 播放地址。
func ExtractPlaybackURL(rawHTML string) string {
	doc, err := htmlx.ParseHTML(rawHTML, contract.MissavBaseURL)
	if err != nil {
		return ""
	}
	return extractPlaybackURLDoc(doc)
}

func extractPlaybackURLDoc(doc *goquery.Document) string {
	var found string
	doc.Find("script").EachWithBreak(func(_ int, script *goquery.Selection) bool {
		data := script.Text()
		for _, match := range packedPatternRe.FindAllStringSubmatch(data, -1) {
			if len(match) < 5 {
				continue
			}
			radix, err1 := strconv.Atoi(match[2])
			count, err2 := strconv.Atoi(match[3])
			if err1 != nil || err2 != nil || radix < 2 || radix > 62 {
				continue
			}
			unpacked := unpackPackedJS(match[1], radix, count, match[4])
			for _, candidate := range urlPatternRe.FindAllString(unpacked, -1) {
				if u, err := url.Parse(candidate); err == nil && strings.HasSuffix(u.Path, ".m3u8") {
					found = candidate
					return false
				}
			}
		}
		return true
	})
	return found
}

// extractSeekPreviewDoc 消费详情页内联 Plyr `thumbnail` 雪碧图配置，不推导图片地址。
func extractSeekPreviewDoc(doc *goquery.Document) *contract.SeekPreviewSpec {
	var spec *contract.SeekPreviewSpec
	doc.Find("script").EachWithBreak(func(_ int, script *goquery.Selection) bool {
		data := script.Text()
		m := thumbnailBlockRe.FindStringSubmatch(data)
		if len(m) < 2 {
			return true
		}
		block := m[1]
		em := enabledFieldRe.FindStringSubmatch(block)
		if len(em) < 2 || em[1] != "true" {
			return true
		}
		frameCount, ok1 := intField(block, "pic_num")
		width, ok2 := intField(block, "width")
		height, ok3 := intField(block, "height")
		columns, ok4 := intField(block, "col")
		rows, ok5 := intField(block, "row")
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
			return true
		}
		um := urlsFieldRe.FindStringSubmatch(block)
		if len(um) < 2 {
			return true
		}
		var urls []string
		if err := json.Unmarshal([]byte(um[1]), &urls); err != nil {
			return true
		}
		if frameCount <= 0 || width <= 0 || height <= 0 || columns <= 0 || rows <= 0 || len(urls) == 0 {
			return true
		}
		spec = &contract.SeekPreviewSpec{
			FrameCount:  frameCount,
			FrameWidth:  width,
			FrameHeight: height,
			Columns:     columns,
			Rows:        rows,
			SpriteURLs:  urls,
		}
		return false
	})
	return spec
}

func parseDetailInfo(doc *goquery.Document) []contract.DetailInfoRow {
	rows := make([]contract.DetailInfoRow, 0)
	doc.Find("div.text-secondary").Each(func(_ int, row *goquery.Selection) {
		children := row.Children()
		if children.Length() < 2 {
			return
		}
		labelNode := children.First()
		if !strings.EqualFold(goquery.NodeName(labelNode), "span") {
			return
		}
		label := htmlx.CleanText(labelNode)
		if label == "" {
			return
		}

		values := make([]contract.DetailInfoValue, 0, children.Length()-1)
		children.Slice(1, children.Length()).Each(func(_ int, node *goquery.Selection) {
			text := htmlx.CleanText(node)
			if text == "" {
				return
			}
			path := ""
			if href, ok := node.Attr("href"); ok && href != "" && (strings.HasPrefix(href, "http") || strings.HasPrefix(href, "/")) {
				if u, err := url.Parse(resolveMissavURL(href)); err == nil {
					path = contract.ContentPath(u.Path)
				}
			}
			values = append(values, contract.DetailInfoValue{Text: text, Path: path})
		})

		if len(values) > 0 {
			rows = append(rows, contract.DetailInfoRow{Label: label, Values: values})
		}
	})
	return rows
}

func intField(block, name string) (int, bool) {
	re := regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\s*:\s*(\d+)`)
	m := re.FindStringSubmatch(block)
	if len(m) < 2 {
		return 0, false
	}
	v, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return v, true
}

func metaContent(doc *goquery.Document, key, attr string) string {
	sel := doc.Find(fmt.Sprintf("meta[%s='%s']", attr, key)).First()
	if sel.Length() == 0 {
		return ""
	}
	content, _ := sel.Attr("content")
	if strings.TrimSpace(content) == "" {
		return ""
	}
	return content
}

func encodePathSegment(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

func formatSeconds(seconds int) string {
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

func encodeBase(value, radix int) string {
	const digits = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	rest := value
	var buf [16]byte
	pos := len(buf)
	for {
		pos--
		buf[pos] = digits[rest%radix]
		rest /= radix
		if rest <= 0 {
			break
		}
	}
	return string(buf[pos:])
}

func decodePacked(value string) string {
	var out strings.Builder
	out.Grow(len(value))
	for i := 0; i < len(value); {
		c := value[i]
		if c != '\\' {
			out.WriteByte(c)
			i++
			continue
		}
		i++
		if i >= len(value) {
			break
		}
		escaped := value[i]
		switch escaped {
		case 'x':
			end := i + 3
			if end > len(value) {
				end = len(value)
			}
			hexStr := value[i+1 : end]
			if cp, err := strconv.ParseInt(hexStr, 16, 32); err == nil {
				out.WriteRune(rune(cp))
			} else {
				out.WriteByte(' ')
			}
			i += 3
		case 'u':
			end := i + 5
			if end > len(value) {
				end = len(value)
			}
			hexStr := value[i+1 : end]
			if cp, err := strconv.ParseInt(hexStr, 16, 32); err == nil {
				out.WriteRune(rune(cp))
			} else {
				out.WriteByte(' ')
			}
			i += 5
		default:
			switch escaped {
			case 'n':
				out.WriteByte('\n')
			case 'r':
				out.WriteByte('\r')
			case 't':
				out.WriteByte('\t')
			case 'b':
				out.WriteByte('\b')
			case 'f':
				out.WriteByte('\f')
			case 'v':
				out.WriteByte('\v')
			default:
				out.WriteByte(escaped)
			}
			i++
		}
	}
	return out.String()
}

func unpackPackedJS(payload string, radix, count int, keywords string) string {
	dict := make(map[string]string, count)
	words := strings.Split(decodePacked(keywords), "|")
	for index := 0; index < count; index++ {
		key := encodeBase(index, radix)
		if index < len(words) && words[index] != "" {
			dict[key] = words[index]
		} else {
			dict[key] = key
		}
	}
	decoded := decodePacked(payload)
	return wordPatternRe.ReplaceAllStringFunc(decoded, func(word string) string {
		if replacement, ok := dict[word]; ok {
			return replacement
		}
		return word
	})
}
