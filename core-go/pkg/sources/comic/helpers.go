package comic

import (
	"encoding/json"
	"math/big"
	"net/url"
	"regexp"
	"strings"

	"app.missu/core/pkg/contract"
)

func mustMeta(id contract.ComicSourceID) contract.ComicSourceMeta {
	meta, ok := contract.ComicSourceByID(id)
	if !ok {
		panic("comic: unknown source id " + string(id))
	}
	return meta
}

func intPtr(v int) *int { return &v }

func parseJSON(raw string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

func parseJSONObj(raw string) map[string]any {
	v, err := parseJSON(raw)
	if err != nil {
		return nil
	}
	return jsonObj(v)
}

func jsonObj(v any) map[string]any {
	if v == nil {
		return nil
	}
	m, _ := v.(map[string]any)
	return m
}

func jsonArr(v any) []any {
	if v == nil {
		return nil
	}
	s, _ := v.([]any)
	return s
}

func jsonText(v any) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "", false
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

func jsonTextOrEmpty(v any) string {
	s, _ := jsonText(v)
	return s
}

func jsonInt(v any) (int, bool) {
	n, ok := jsonInt64(v)
	if !ok {
		return 0, false
	}
	return int(n), true
}

func jsonInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case nil:
		return 0, false
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, true
		}
		if f, err := x.Float64(); err == nil && float64(int64(f)) == f {
			return int64(f), true
		}
		return 0, false
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0, false
		}
		n, err := json.Number(s).Int64()
		if err != nil {
			return 0, false
		}
		return n, true
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		if float64(int64(x)) == x {
			return int64(x), true
		}
		return 0, false
	default:
		return 0, false
	}
}

func jsonBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}
	return false, false
}

func jsonAt(obj map[string]any, path ...string) any {
	var cur any = obj
	for _, seg := range path {
		m := jsonObj(cur)
		if m == nil {
			return nil
		}
		cur = m[seg]
	}
	return cur
}

func jsonListAt(obj map[string]any, path ...string) []any {
	return jsonArr(jsonAt(obj, path...))
}

func parseJSONStringAssignment(html, name string) (string, bool) {
	re := regexp.MustCompile(`\b(?:var|let|const)\s+` + regexp.QuoteMeta(name) + `\s*=\s*`)
	loc := re.FindStringIndex(html)
	if loc == nil {
		return "", false
	}
	start := loc[1]
	if start >= len(html) || html[start] != '"' {
		return "", false
	}
	escaped := false
	for i := start + 1; i < len(html); i++ {
		ch := html[i]
		if ch == '"' && !escaped {
			var out string
			if err := json.Unmarshal([]byte(html[start:i+1]), &out); err != nil {
				return "", false
			}
			return out, true
		}
		if ch == '\\' && !escaped {
			escaped = true
		} else {
			escaped = false
		}
	}
	return "", false
}

func parseJSONObjectAssignment(html, name string) (map[string]any, bool) {
	re := regexp.MustCompile(`\b(?:var|let|const)\s+` + regexp.QuoteMeta(name) + `\s*=\s*`)
	loc := re.FindStringIndex(html)
	if loc == nil {
		return nil, false
	}
	start := loc[1]
	if start >= len(html) || html[start] != '{' {
		return nil, false
	}
	return parseBalancedJSONObject(html, start)
}

func parseBalancedJSONObject(text string, start int) (map[string]any, bool) {
	if start < 0 || start >= len(text) || text[start] != '{' {
		return nil, false
	}
	depth := 0
	quoted := false
	escaped := false
	for i := start; i < len(text); i++ {
		ch := text[i]
		if quoted {
			if ch == '"' && !escaped {
				quoted = false
			}
			if ch == '\\' && !escaped {
				escaped = true
			} else {
				escaped = false
			}
			continue
		}
		switch ch {
		case '"':
			quoted = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				obj := parseJSONObj(text[start : i+1])
				return obj, obj != nil
			}
		}
	}
	return nil, false
}

// normalizeDecimal 将数字字符串按 Java BigDecimal.stripTrailingZeros().toPlainString() 规则归一化，
// 并返回用于精确数值排序的 *big.Rat。
func normalizeDecimal(raw string) (string, *big.Rat, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil, false
	}
	rat, ok := new(big.Rat).SetString(s)
	if !ok {
		return "", nil, false
	}
	if rat.Sign() == 0 {
		return "0", new(big.Rat), true
	}
	// 普通十进制形式直接规整，避免科学计数法。
	plain, plainOK := stripDecimalString(s)
	if plainOK {
		return plain, rat, true
	}
	// 兜底处理科学计数法（如 1e2）。
	return formatRatPlain(rat), rat, true
}

func stripDecimalString(s string) (string, bool) {
	sign := ""
	body := s
	if strings.HasPrefix(body, "+") {
		body = body[1:]
	} else if strings.HasPrefix(body, "-") {
		sign = "-"
		body = body[1:]
	}
	if body == "" || strings.ContainsAny(body, "eE/") {
		return "", false
	}
	intPart, fracPart, hasDot := strings.Cut(body, ".")
	if hasDot && strings.Contains(fracPart, ".") {
		return "", false
	}
	if intPart == "" && fracPart == "" {
		return "", false
	}
	for i := 0; i < len(intPart); i++ {
		if intPart[i] < '0' || intPart[i] > '9' {
			return "", false
		}
	}
	for i := 0; i < len(fracPart); i++ {
		if fracPart[i] < '0' || fracPart[i] > '9' {
			return "", false
		}
	}
	intPart = strings.TrimLeft(intPart, "0")
	if intPart == "" {
		intPart = "0"
	}
	fracPart = strings.TrimRight(fracPart, "0")
	if intPart == "0" && fracPart == "" {
		return "0", true
	}
	if fracPart == "" {
		return sign + intPart, true
	}
	return sign + intPart + "." + fracPart, true
}

func formatRatPlain(r *big.Rat) string {
	s := r.FloatString(12)
	if plain, ok := stripDecimalString(s); ok {
		return plain
	}
	return s
}

func parseDecimalRatOrZero(raw string) *big.Rat {
	_, rat, ok := normalizeDecimal(raw)
	if !ok {
		return new(big.Rat)
	}
	return rat
}

func reverseSlice[T any](items []T) {
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
}

func distinctNonEmpty(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, s := range items {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		if _, exists := seen[t]; exists {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

func joinNonEmpty(sep string, parts ...string) string {
	filtered := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.TrimSpace(p) != "" {
			filtered = append(filtered, p)
		}
	}
	return strings.Join(filtered, sep)
}

func buildOrderedQuery(params [][2]string) string {
	if len(params) == 0 {
		return ""
	}
	var b strings.Builder
	for i, p := range params {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(url.QueryEscape(p[0]))
		b.WriteByte('=')
		b.WriteString(url.QueryEscape(p[1]))
	}
	return b.String()
}
