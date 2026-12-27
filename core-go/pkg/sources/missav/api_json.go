package missav

import (
	"encoding/json"
	"strings"

	"app.missu/core/pkg/contract"
)

// ParseSavedState 解析 `/api/items/{id}/view` 的 `{"saved":true}` 响应。
// NOTE: 字段缺失、类型不对或非 JSON 一律回退为 false，不抛错。
func ParseSavedState(rawJSON string) bool {
	var obj map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &obj); err != nil {
		return false
	}
	v, ok := obj["saved"].(bool)
	return ok && v
}

// ParseVideoPlaylists 解析 `/api/playlists/{dvdId}` 的 `{"data":[{"key":"...","name":"...","is_added":true}]}`。
// NOTE: 没有有效 key 的条目直接丢弃（无 key 无法写回）；name 缺失时用 key 兜底。
func ParseVideoPlaylists(rawJSON string) []contract.VideoPlaylist {
	dec := json.NewDecoder(strings.NewReader(rawJSON))
	dec.UseNumber()
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return []contract.VideoPlaylist{}
	}
	rawList, ok := root["data"].([]any)
	if !ok {
		return []contract.VideoPlaylist{}
	}

	out := make([]contract.VideoPlaylist, 0, len(rawList))
	for _, entry := range rawList {
		item, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		key := jsonPrimitiveString(item["key"])
		if strings.TrimSpace(key) == "" {
			continue
		}
		name := jsonPrimitiveString(item["name"])
		if strings.TrimSpace(name) == "" {
			name = key
		}
		added, _ := item["is_added"].(bool)
		out = append(out, contract.VideoPlaylist{
			Key:   key,
			Name:  name,
			Added: added,
		})
	}
	return out
}

func jsonPrimitiveString(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case json.Number:
		return val.String()
	default:
		return ""
	}
}
