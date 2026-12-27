package htmlx

import (
	stdhtml "html"
	"net/url"
	"strings"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

// blockElements 定义在提取可见文本时应插入空白边界的块级/换行标签，对齐 Jsoup Element.text() 行为。
var blockElements = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"br": true, "caption": true, "dd": true, "details": true, "dialog": true,
	"div": true, "dl": true, "dt": true, "fieldset": true, "figcaption": true,
	"figure": true, "footer": true, "form": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "header": true, "hr": true,
	"li": true, "main": true, "nav": true, "ol": true, "p": true, "pre": true,
	"section": true, "table": true, "tbody": true, "td": true, "tfoot": true,
	"th": true, "thead": true, "tr": true, "ul": true,
}

// ParseHTML 解析 HTML 字符串并绑定文档基础地址（等价于 Jsoup.parse(html, baseUri)）。
// NOTE: 若文档中存在有效的 `<base href="...">`，会相对于 baseURL 解析后作为最终 doc.Url。
func ParseHTML(rawHTML, baseURL string) (*goquery.Document, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rawHTML))
	if err != nil {
		return nil, err
	}
	var parsedBase *url.URL
	if trimmed := strings.TrimSpace(baseURL); trimmed != "" {
		if u, parseErr := url.Parse(trimmed); parseErr == nil {
			parsedBase = u
		}
	}
	if baseTag := doc.Find("base[href]").First(); baseTag.Length() > 0 {
		if href, ok := baseTag.Attr("href"); ok {
			if resolved := resolveWithBase(parsedBase, strings.TrimSpace(href)); resolved != nil {
				parsedBase = resolved
			}
		}
	}
	if parsedBase != nil {
		doc.Url = parsedBase
	}
	return doc, nil
}

// ResolveURL 将相对或协议相对链接解析为绝对 URL；无法解析时返回空串。
func ResolveURL(baseURL, rawRef string) string {
	rawRef = strings.TrimSpace(stdhtml.UnescapeString(rawRef))
	if rawRef == "" {
		return ""
	}
	var base *url.URL
	if trimmedBase := strings.TrimSpace(baseURL); trimmedBase != "" {
		if u, err := url.Parse(trimmedBase); err == nil {
			base = u
		}
	}
	resolved := resolveWithBase(base, rawRef)
	if resolved == nil {
		return ""
	}
	return resolved.String()
}

func resolveWithBase(base *url.URL, rawRef string) *url.URL {
	if rawRef == "" {
		return nil
	}
	if strings.HasPrefix(rawRef, "//") {
		if base != nil && base.Scheme != "" {
			rawRef = base.Scheme + ":" + rawRef
		} else {
			rawRef = "https:" + rawRef
		}
	}
	ref, err := url.Parse(rawRef)
	if err != nil {
		return nil
	}
	if ref.IsAbs() {
		return ref
	}
	if base == nil || !base.IsAbs() {
		return nil
	}
	return base.ResolveReference(ref)
}

// AbsURL 读取元素指定属性并按 baseURL 解析为绝对地址（等价于 Jsoup element.absUrl(attr)）。
func AbsURL(sel *goquery.Selection, attr, baseURL string) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	raw, ok := sel.Attr(attr)
	if !ok {
		return ""
	}
	return ResolveURL(baseURL, raw)
}

// AbsURLFromDoc 使用文档的 doc.Url 作为基准解析元素属性为绝对地址。
func AbsURLFromDoc(doc *goquery.Document, sel *goquery.Selection, attr string) string {
	baseURL := ""
	if doc != nil && doc.Url != nil {
		baseURL = doc.Url.String()
	}
	return AbsURL(sel, attr, baseURL)
}

// WholeText 提取节点及其后代的原始文本并保留换行与空格，跳过 script/style（等价于 Jsoup wholeText()）。
func WholeText(sel *goquery.Selection) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	var b strings.Builder
	for _, n := range sel.Nodes {
		collectWholeText(&b, n, false)
	}
	return b.String()
}

// WholeTextWithBreaks 与 WholeText 相同，但将 `<br>` 元素转换为换行符 `\n`。
func WholeTextWithBreaks(sel *goquery.Selection) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	var b strings.Builder
	for _, n := range sel.Nodes {
		collectWholeText(&b, n, true)
	}
	return b.String()
}

func collectWholeText(b *strings.Builder, n *html.Node, brToNewline bool) {
	if n == nil {
		return
	}
	switch n.Type {
	case html.TextNode:
		b.WriteString(n.Data)
		return
	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		if tag == "script" || tag == "style" {
			return
		}
		if brToNewline && tag == "br" {
			b.WriteByte('\n')
			return
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		collectWholeText(b, c, brToNewline)
	}
}

// DirectChildren 返回匹配选择器的直接子元素（等价于 Jsoup element.select("> selector")）。
// 当 selector 为空时返回所有直接子元素；支持传入可选前导 `>`。
func DirectChildren(sel *goquery.Selection, selector string) *goquery.Selection {
	if sel == nil || sel.Length() == 0 {
		return sel
	}
	selector = strings.TrimSpace(selector)
	selector = strings.TrimSpace(strings.TrimPrefix(selector, ">"))
	if selector == "" {
		return sel.Children()
	}
	return sel.ChildrenFiltered(selector)
}

// NormalizeSpace 将连续空白字符（含 NBSP `\u00a0`）折算为单个 ASCII 空格并去除首尾空白。
func NormalizeSpace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := false
	wroteAny := false
	for _, r := range s {
		if isHTMLSpace(r) {
			if wroteAny {
				inSpace = true
			}
			continue
		}
		if inSpace {
			b.WriteByte(' ')
			inSpace = false
		}
		b.WriteRune(r)
		wroteAny = true
	}
	return b.String()
}

func isHTMLSpace(r rune) bool {
	return r == '\u00a0' || unicode.IsSpace(r)
}

// CleanText 提取可见文本并规范化空白，跳过 script/style 且在块级标签处插入空格边界（等价于 Jsoup text()）。
func CleanText(sel *goquery.Selection) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	var b strings.Builder
	for i, n := range sel.Nodes {
		if i > 0 {
			b.WriteByte(' ')
		}
		collectCleanText(&b, n)
	}
	return NormalizeSpace(b.String())
}

func collectCleanText(b *strings.Builder, n *html.Node) {
	if n == nil {
		return
	}
	switch n.Type {
	case html.TextNode:
		b.WriteString(n.Data)
		return
	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		if tag == "script" || tag == "style" {
			return
		}
		isBlock := blockElements[tag]
		if isBlock {
			b.WriteByte(' ')
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			collectCleanText(b, c)
		}
		if isBlock {
			b.WriteByte(' ')
		}
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		collectCleanText(b, c)
	}
}

// StripAndText 非破坏性克隆选区、移除匹配 removeSelectors 的子元素后返回 CleanText。
func StripAndText(sel *goquery.Selection, removeSelectors ...string) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	clone := sel.Clone()
	for _, s := range removeSelectors {
		s = strings.TrimSpace(s)
		if s != "" {
			clone.Find(s).Remove()
		}
	}
	return CleanText(clone)
}

// StripAndWholeText 非破坏性克隆选区、移除匹配 removeSelectors 的子元素后返回 WholeText。
func StripAndWholeText(sel *goquery.Selection, removeSelectors ...string) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	clone := sel.Clone()
	for _, s := range removeSelectors {
		s = strings.TrimSpace(s)
		if s != "" {
			clone.Find(s).Remove()
		}
	}
	return WholeText(clone)
}

// UnescapeAttr 读取属性值并反转义 HTML 实体与去除首尾空白。
func UnescapeAttr(sel *goquery.Selection, attr string) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	raw, ok := sel.Attr(attr)
	if !ok {
		return ""
	}
	return strings.TrimSpace(stdhtml.UnescapeString(raw))
}

// FirstAttr 按顺序返回元素上首个非空属性值（已反转义并去空白）。
func FirstAttr(sel *goquery.Selection, attrs ...string) string {
	if sel == nil || sel.Length() == 0 {
		return ""
	}
	for _, attr := range attrs {
		if v := UnescapeAttr(sel, attr); v != "" {
			return v
		}
	}
	return ""
}

// MetaOrAttr 按顺序查找元素自身属性或后代 `<meta name|property|http-equiv="...">` 的非空 content 值。
func MetaOrAttr(sel *goquery.Selection, names ...string) string {
	if sel == nil || sel.Length() == 0 || len(names) == 0 {
		return ""
	}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if v := UnescapeAttr(sel, name); v != "" {
			return v
		}
		var found string
		sel.Find("meta").EachWithBreak(func(_ int, m *goquery.Selection) bool {
			for _, keyAttr := range []string{"name", "property", "http-equiv"} {
				if k, ok := m.Attr(keyAttr); ok && strings.EqualFold(strings.TrimSpace(k), name) {
					if content := UnescapeAttr(m, "content"); content != "" {
						found = content
						return false
					}
				}
			}
			return true
		})
		if found != "" {
			return found
		}
	}
	return ""
}

// HasMetaOrAttr 判断选区自身是否包含任意指定非空属性，或包含匹配的 `<meta>` 标签。
func HasMetaOrAttr(sel *goquery.Selection, names ...string) bool {
	return MetaOrAttr(sel, names...) != ""
}
