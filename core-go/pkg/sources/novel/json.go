package novel

import (
	"encoding/json"
	"math/big"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
)

var (
	digitsOnlyRe = regexp.MustCompile(`^[0-9]+$`)
	alnumOnlyRe  = regexp.MustCompile(`^[A-Za-z0-9]+$`)
)

func mustNovelMeta(id contract.NovelSourceID) contract.NovelSourceMeta {
	meta, ok := contract.NovelSourceByID(id)
	if !ok {
		return contract.NovelSourceMeta{ID: id}
	}
	return meta
}

func parseJSON(raw string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func jsonObject(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func jsonArray(v any) []any {
	a, _ := v.([]any)
	return a
}

func jsonTextOK(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case bool:
		if x {
			return "true", true
		}
		return "false", true
	default:
		return "", false
	}
}

func jsonText(v any) string {
	s, _ := jsonTextOK(v)
	return s
}

func jsonIntOK(v any) (int, bool) {
	switch x := v.(type) {
	case json.Number:
		if n, err := strconv.Atoi(x.String()); err == nil {
			return n, true
		}
		return 0, false
	case string:
		if n, err := strconv.Atoi(x); err == nil {
			return n, true
		}
		return 0, false
	default:
		return 0, false
	}
}

func jsonInt(v any) int {
	n, _ := jsonIntOK(v)
	return n
}

func jsonBoolOK(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		if x == "true" {
			return true, true
		}
		if x == "false" {
			return false, true
		}
		return false, false
	default:
		return false, false
	}
}

func jsonBool(v any) bool {
	b, _ := jsonBoolOK(v)
	return b
}

// buildURL 按传入顺序向基址追加查询参数，空格编码为 %20 以对齐 OkHttp HttpUrl.Builder。
func buildURL(rawBase string, pairs ...string) string {
	if len(pairs) < 2 {
		return rawBase
	}
	var b strings.Builder
	b.WriteString(rawBase)
	sep := '?'
	if strings.ContainsRune(rawBase, '?') {
		sep = '&'
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		b.WriteRune(sep)
		sep = '&'
		b.WriteString(encodeQueryComponent(pairs[i]))
		b.WriteByte('=')
		b.WriteString(encodeQueryComponent(pairs[i+1]))
	}
	return b.String()
}

func encodeQueryComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// htmlFragmentText 提取 HTML 片段的可见文本（等价于 Jsoup.parseBodyFragment(raw).text()）。
func htmlFragmentText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	doc, err := htmlx.ParseHTML(raw, "")
	if err != nil {
		return htmlx.NormalizeSpace(raw)
	}
	return htmlx.CleanText(doc.Find("body"))
}

// ownText 仅提取元素直接文本子节点并规范空白（等价于 Jsoup Element.ownText()）。
func ownText(sel *goquery.Selection) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	var b strings.Builder
	n := sel.Nodes[0]
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return htmlx.NormalizeSpace(b.String())
}

// extractParagraphs 优先按 <p> 拆段，无 <p> 时按 <br> 与换行拆段。
func extractParagraphs(content *goquery.Selection) []string {
	if content == nil || content.Length() == 0 {
		return []string{}
	}
	ps := content.Find("p")
	if ps.Length() > 0 {
		out := make([]string, 0, ps.Length())
		ps.Each(func(_ int, p *goquery.Selection) {
			if t := htmlx.CleanText(p); t != "" {
				out = append(out, t)
			}
		})
		return out
	}
	return splitTrimNonEmpty(htmlx.WholeTextWithBreaks(content))
}

func splitTrimNonEmpty(raw string) []string {
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func joinNonBlank(sep string, parts ...string) string {
	filtered := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			filtered = append(filtered, p)
		}
	}
	return strings.Join(filtered, sep)
}

func joinTrimmedNonEmpty(sep string, parts ...string) string {
	filtered := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			filtered = append(filtered, t)
		}
	}
	return strings.Join(filtered, sep)
}

func removeSurrounding(s, prefix, suffix string) string {
	if len(s) >= len(prefix)+len(suffix) && strings.HasPrefix(s, prefix) && strings.HasSuffix(s, suffix) {
		return s[len(prefix) : len(s)-len(suffix)]
	}
	return s
}

func intPtr(v int) *int {
	return &v
}

func invalidArgErr(source contract.NovelSourceID, detail string) error {
	return &contract.APIError{
		Code:      contract.ErrInvalidArgument,
		Source:    string(source),
		Detail:    detail,
		Retryable: false,
	}
}

// normalizeDecimalNumber 等价于 BigDecimal(raw).stripTrailingZeros().toPlainString()，
// 同时返回用于精确升序排序的 *big.Rat。
func normalizeDecimalNumber(raw string) (string, *big.Rat, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil, false
	}
	rat, ok := new(big.Rat).SetString(s)
	if !ok {
		return "", nil, false
	}

	neg := false
	rest := s
	if strings.HasPrefix(rest, "+") {
		rest = rest[1:]
	} else if strings.HasPrefix(rest, "-") {
		neg = true
		rest = rest[1:]
	}

	exp := 0
	if idx := strings.IndexAny(rest, "eE"); idx >= 0 {
		parsedExp, err := strconv.Atoi(rest[idx+1:])
		if err != nil {
			return "", nil, false
		}
		exp = parsedExp
		rest = rest[:idx]
	}

	intPart, fracPart, hasDot := strings.Cut(rest, ".")
	if hasDot {
		exp -= len(fracPart)
	}
	digits := intPart + fracPart
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return "0", new(big.Rat), true
	}
	for strings.HasSuffix(digits, "0") {
		digits = digits[:len(digits)-1]
		exp++
	}

	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	switch {
	case exp >= 0:
		b.WriteString(digits)
		for i := 0; i < exp; i++ {
			b.WriteByte('0')
		}
	case len(digits)+exp > 0:
		split := len(digits) + exp
		b.WriteString(digits[:split])
		b.WriteByte('.')
		b.WriteString(digits[split:])
	default:
		b.WriteString("0.")
		for i := 0; i < -(len(digits) + exp); i++ {
			b.WriteByte('0')
		}
		b.WriteString(digits)
	}
	return b.String(), rat, true
}
