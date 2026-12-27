package video

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/htmlx"
)

func mustMeta(id contract.VideoSourceID) contract.VideoSourceMeta {
	meta, ok := contract.VideoSourceByID(id)
	if !ok {
		panic("unknown video source id: " + string(id))
	}
	return meta
}

func parseJSONAny(raw string) any {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil
	}
	return out
}

func parseJSONObject(raw string) map[string]any {
	return asObject(parseJSONAny(raw))
}

func parseJSONArray(raw string) []any {
	return asArray(parseJSONAny(raw))
}

func asObject(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asArray(v any) []any {
	if arr, ok := v.([]any); ok {
		return arr
	}
	return nil
}

// asText 对齐 Kotlin NovelJson.kt 的 novelText()：string / number / bool 均转为字符串，null/对象/数组返回 false。
func asText(v any) (string, bool) {
	switch val := v.(type) {
	case string:
		return val, true
	case json.Number:
		return val.String(), true
	case bool:
		if val {
			return "true", true
		}
		return "false", true
	default:
		return "", false
	}
}

func textOf(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := asText(m[key])
	return s
}

func trimmedTextOf(m map[string]any, key string) string {
	return strings.TrimSpace(textOf(m, key))
}

func asInt(v any) (int, bool) {
	switch val := v.(type) {
	case json.Number:
		if n, err := val.Int64(); err == nil {
			return int(n), true
		}
		if f, err := val.Float64(); err == nil {
			return int(f), true
		}
		return 0, false
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(val))
		if err != nil {
			return 0, false
		}
		return n, true
	case float64:
		return int(val), true
	case int:
		return val, true
	default:
		return 0, false
	}
}

func asInt64(v any) (int64, bool) {
	switch val := v.(type) {
	case json.Number:
		if n, err := val.Int64(); err == nil {
			return n, true
		}
		return 0, false
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func asBool(v any) (bool, bool) {
	switch val := v.(type) {
	case bool:
		return val, true
	case string:
		switch strings.ToLower(strings.TrimSpace(val)) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}
	return false, false
}

func htmlToText(raw string) string {
	doc, err := htmlx.ParseHTML(raw, "")
	if err != nil {
		return strings.TrimSpace(raw)
	}
	return htmlx.CleanText(doc.Selection)
}

type queryParam struct {
	key   string
	value string
}

// buildOrderedURL 按固定参数顺序构造 URL，并以 `%20` 编码空格（对齐 OkHttp HttpUrl.Builder）。
func buildOrderedURL(base string, params []queryParam) string {
	if len(params) == 0 {
		return base
	}
	parts := make([]string, 0, len(params))
	for _, p := range params {
		parts = append(parts, encodeQueryComponent(p.key)+"="+encodeQueryComponent(p.value))
	}
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + strings.Join(parts, "&")
}

func encodeQueryComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func appendPathSegments(base, rawSegments string) string {
	trimmedBase := strings.TrimRight(base, "/")
	parts := strings.Split(strings.TrimLeft(rawSegments, "/"), "/")
	escaped := make([]string, 0, len(parts))
	for _, seg := range parts {
		if seg == "" {
			continue
		}
		escaped = append(escaped, url.PathEscape(seg))
	}
	if len(escaped) == 0 {
		return trimmedBase
	}
	return trimmedBase + "/" + strings.Join(escaped, "/")
}

func formatMinuteSecond(seconds int) string {
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func defaultResolveEpisode(meta contract.VideoSourceMeta, videoID string, ep contract.VideoEpisode) (*contract.VideoPlayback, error) {
	u := strings.TrimSpace(ep.PlaybackURL)
	if u == "" {
		return nil, &contract.APIError{
			Code:      contract.ErrNotFound,
			Source:    string(meta.ID),
			Detail:    fmt.Sprintf("missing playback URL for %s:%s/%s", meta.ID, videoID, ep.ID),
			Retryable: false,
		}
	}
	return &contract.VideoPlayback{URL: u}, nil
}

func filterOptionExists(options []contract.VideoFilterOption, id string) bool {
	for _, o := range options {
		if o.ID == id {
			return true
		}
	}
	return false
}

func nextPagePtr(v int) *int {
	p := v
	return &p
}
