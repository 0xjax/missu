// Package resources 嵌入 Missu 桌面端共享静态资源（应用图标、播放器 HTML 与离线 hls.js）。
package resources

import (
	_ "embed"
	"strings"
)

//go:embed icon.png
var IconPNG []byte

//go:embed player.html
var PlayerHTML string

//go:embed hls.min.js
var HLSJS string

const hlsPlaceholder = "<!--MISSU_HLS_JS-->"

// PlayerHTMLDocument 返回内联了离线 hls.js 的完整播放器 HTML 文档。
func PlayerHTMLDocument() string {
	if HLSJS == "" {
		return PlayerHTML
	}
	// WARNING: 防止脚本文本里出现 `</script>` 提前截断 HTML script 标签。
	safeJS := strings.ReplaceAll(HLSJS, "</script>", `<\/script>`)
	return strings.Replace(PlayerHTML, hlsPlaceholder, "<script>"+safeJS+"</script>", 1)
}
