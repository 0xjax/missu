package htmlx

import (
	"testing"
)

func TestParseHTMLAndAbsURL(t *testing.T) {
	raw := `<!doctype html>
<html>
<head><title>Demo</title></head>
<body>
  <a id="rel" href="/manga/123?p=1">rel</a>
  <a id="proto" href="//cdn.example.com/a.jpg">proto</a>
  <a id="abs" href="https://other.example.com/x">abs</a>
  <a id="sub" href="chapter/2">sub</a>
  <a id="empty" href="   ">empty</a>
</body>
</html>`
	doc, err := ParseHTML(raw, "https://site.example.com/dir/page.html")
	if err != nil {
		t.Fatalf("ParseHTML failed: %v", err)
	}
	if doc.Url == nil || doc.Url.String() != "https://site.example.com/dir/page.html" {
		t.Fatalf("unexpected doc.Url: %v", doc.Url)
	}

	cases := []struct {
		id   string
		want string
	}{
		{"#rel", "https://site.example.com/manga/123?p=1"},
		{"#proto", "https://cdn.example.com/a.jpg"},
		{"#abs", "https://other.example.com/x"},
		{"#sub", "https://site.example.com/dir/chapter/2"},
		{"#empty", ""},
	}
	for _, tc := range cases {
		got := AbsURLFromDoc(doc, doc.Find(tc.id), "href")
		if got != tc.want {
			t.Errorf("AbsURLFromDoc(%s) = %q, want %q", tc.id, got, tc.want)
		}
	}

	// 验证 <base href> 生效。
	withBase := `<html><head><base href="https://mirror.example.com/v2/"></head><body><a href="book/9">b</a></body></html>`
	doc2, err := ParseHTML(withBase, "https://site.example.com/")
	if err != nil {
		t.Fatalf("ParseHTML with base failed: %v", err)
	}
	if got := AbsURLFromDoc(doc2, doc2.Find("a"), "href"); got != "https://mirror.example.com/v2/book/9" {
		t.Fatalf("base tag absUrl = %q", got)
	}
}

func TestWholeTextAndCleanText(t *testing.T) {
	raw := `<div id="box">
  <style>.hidden { display: none; }</style>
  <script>var secret = "ignore me";</script>
  <p>第一段&nbsp;&nbsp;内容</p>
  <p>第二段<br>换行</p>
</div>`
	doc, err := ParseHTML(raw, "")
	if err != nil {
		t.Fatalf("ParseHTML failed: %v", err)
	}
	box := doc.Find("#box")

	whole := WholeText(box)
	if whole == "" || whole == "第一段 内容 第二段 换行" {
		t.Fatalf("WholeText should preserve newlines/spaces, got %q", whole)
	}
	if contains(whole, "secret") || contains(whole, "display") {
		t.Fatalf("WholeText must skip script/style, got %q", whole)
	}

	withBreaks := WholeTextWithBreaks(doc.Find("p").Eq(1))
	if withBreaks != "第二段\n换行" {
		t.Fatalf("WholeTextWithBreaks = %q, want %q", withBreaks, "第二段\n换行")
	}

	clean := CleanText(box)
	if clean != "第一段 内容 第二段 换行" {
		t.Fatalf("CleanText = %q, want %q", clean, "第一段 内容 第二段 换行")
	}
}

func TestDirectChildren(t *testing.T) {
	raw := `<ul id="root">
  <li class="top">one<ul><li class="nested">sub</li></ul></li>
  <li class="top">two</li>
  <span>ignored</span>
</ul>`
	doc, err := ParseHTML(raw, "")
	if err != nil {
		t.Fatalf("ParseHTML failed: %v", err)
	}
	root := doc.Find("#root")

	if got := DirectChildren(root, "").Length(); got != 3 {
		t.Fatalf("DirectChildren all = %d, want 3", got)
	}
	if got := DirectChildren(root, "li").Length(); got != 2 {
		t.Fatalf("DirectChildren(li) = %d, want 2", got)
	}
	if got := DirectChildren(root, "> li.top").Length(); got != 2 {
		t.Fatalf("DirectChildren(> li.top) = %d, want 2", got)
	}
}

func TestStripAndTextNonDestructive(t *testing.T) {
	raw := `<article><span class="ad">广告</span>正文内容<div class="note">注释</div></article>`
	doc, err := ParseHTML(raw, "")
	if err != nil {
		t.Fatalf("ParseHTML failed: %v", err)
	}
	art := doc.Find("article")

	stripped := StripAndText(art, ".ad", ".note")
	if stripped != "正文内容" {
		t.Fatalf("StripAndText = %q, want %q", stripped, "正文内容")
	}
	// 确认原始 DOM 未被破坏。
	if orig := CleanText(art); orig != "广告正文内容 注释" {
		t.Fatalf("original DOM mutated, got %q", orig)
	}
}

func TestUnescapeAttrAndHasMetaOrAttr(t *testing.T) {
	raw := `<html>
<head>
  <meta property="og:image" content="https://img.example.com/a.jpg?x=1&amp;amp;y=2">
  <meta name="description" content="简介">
</head>
<body>
  <img id="cover" data-src="  https://cdn.example.com/1.webp?a=1&amp;b=2  " title="Tom &amp;amp; Jerry">
</body>
</html>`
	doc, err := ParseHTML(raw, "")
	if err != nil {
		t.Fatalf("ParseHTML failed: %v", err)
	}
	img := doc.Find("#cover")

	if got := UnescapeAttr(img, "title"); got != "Tom & Jerry" {
		t.Fatalf("UnescapeAttr = %q, want %q", got, "Tom & Jerry")
	}
	if got := FirstAttr(img, "data-original", "data-src", "src"); got != "https://cdn.example.com/1.webp?a=1&b=2" {
		t.Fatalf("FirstAttr = %q", got)
	}
	if !HasMetaOrAttr(doc.Selection, "og:image") {
		t.Fatalf("expected HasMetaOrAttr(og:image) true")
	}
	if !HasMetaOrAttr(img, "data-src") {
		t.Fatalf("expected HasMetaOrAttr(data-src) true")
	}
	if HasMetaOrAttr(doc.Selection, "non-existent") {
		t.Fatalf("expected HasMetaOrAttr(non-existent) false")
	}
	if got := MetaOrAttr(doc.Selection, "OG:IMAGE"); got != "https://img.example.com/a.jpg?x=1&y=2" {
		t.Fatalf("MetaOrAttr(OG:IMAGE) = %q", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
