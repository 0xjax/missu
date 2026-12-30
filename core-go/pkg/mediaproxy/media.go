package mediaproxy

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"app.missu/core/pkg/contract"
)

const maxPlaylistBytes = 8 << 20 // 8 MiB

var hlsURIAttrRe = regexp.MustCompile(`URI="([^"]+)"`)

// RewriteHLSPlaylist 改写 HLS（.m3u8）主播放列表与媒体分片列表中的所有相对/绝对 URI：
// 覆盖分片行、子码率 m3u8 行，以及 `#EXT-X-KEY` / `#EXT-X-MAP` / `#EXT-X-MEDIA` 等标签中的 `URI="..."` 属性。
func RewriteHLSPlaylist(playlist string, playlistURL *url.URL, proxyBase, token, referer, sourceID string) string {
	lines := strings.Split(playlist, "\n")
	out := make([]string, len(lines))

	rewriteRef := func(rawRef string) string {
		trimmed := strings.TrimSpace(rawRef)
		if trimmed == "" {
			return rawRef
		}
		resolved := resolveMediaRef(playlistURL, trimmed)
		if resolved == "" {
			return rawRef
		}
		return BuildMediaURL(proxyBase, token, resolved, referer, sourceID)
	}

	for i, line := range lines {
		hasCR := strings.HasSuffix(line, "\r")
		clean := strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(clean)

		var rewritten string
		switch {
		case trimmed == "":
			rewritten = clean
		case strings.HasPrefix(trimmed, "#"):
			if strings.Contains(clean, `URI="`) {
				rewritten = hlsURIAttrRe.ReplaceAllStringFunc(clean, func(match string) string {
					sub := hlsURIAttrRe.FindStringSubmatch(match)
					if len(sub) < 2 {
						return match
					}
					return `URI="` + rewriteRef(sub[1]) + `"`
				})
			} else {
				rewritten = clean
			}
		default:
			rewritten = rewriteRef(trimmed)
		}

		if hasCR {
			rewritten += "\r"
		}
		out[i] = rewritten
	}
	return strings.Join(out, "\n")
}

func resolveMediaRef(base *url.URL, rawRef string) string {
	if strings.HasPrefix(rawRef, "//") {
		if base != nil && base.Scheme != "" {
			rawRef = base.Scheme + ":" + rawRef
		} else {
			rawRef = "https:" + rawRef
		}
	}
	ref, err := url.Parse(rawRef)
	if err != nil {
		return ""
	}
	if ref.IsAbs() {
		return ref.String()
	}
	if base == nil {
		return ""
	}
	return base.ResolveReference(ref).String()
}

func isHLSByURLOrHeader(u *url.URL, contentType string) bool {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "mpegurl") {
		return true
	}
	if u != nil && strings.HasSuffix(strings.ToLower(u.Path), ".m3u8") {
		return true
	}
	return false
}

func (h *Handler) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	target, ok := parseTargetURL(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	referer := strings.TrimSpace(q.Get("r"))
	sourceID := strings.TrimSpace(q.Get("s"))
	if referer == "" && strings.EqualFold(sourceID, "missav") {
		referer = contract.MissavBaseURL + "/"
	}

	upReq, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), nil)
	if err != nil {
		http.Error(w, "invalid target url", http.StatusBadRequest)
		return
	}
	upReq.Header.Set("User-Agent", h.cfg.UserAgent())
	if referer != "" {
		upReq.Header.Set("Referer", referer)
		if refURL, parseErr := url.Parse(referer); parseErr == nil && refURL.Scheme != "" && refURL.Host != "" {
			upReq.Header.Set("Origin", refURL.Scheme+"://"+refURL.Host)
		}
	}
	for _, hdr := range []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since"} {
		if val := r.Header.Get(hdr); val != "" {
			upReq.Header.Set(hdr, val)
		}
	}

	upResp, err := h.client.Do(upReq)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer upResp.Body.Close()

	finalURL := target
	if upResp.Request != nil && upResp.Request.URL != nil {
		finalURL = upResp.Request.URL
	}

	isHLS := false
	var bodyReader io.Reader = upResp.Body
	if upResp.StatusCode >= 200 && upResp.StatusCode < 300 && r.Method == http.MethodGet {
		if isHLSByURLOrHeader(finalURL, upResp.Header.Get("Content-Type")) {
			isHLS = true
		} else if r.Header.Get("Range") == "" {
			// 部分 CDN 返回 m3u8 但使用 text/plain 或 application/octet-stream，嗅探前 7 字节 `#EXTM3U`。
			br := bufio.NewReaderSize(upResp.Body, 4096)
			peeked, _ := br.Peek(7)
			if bytes.Equal(peeked, []byte("#EXTM3U")) {
				isHLS = true
			}
			bodyReader = br
		}
	}

	if isHLS {
		raw, readErr := io.ReadAll(io.LimitReader(bodyReader, maxPlaylistBytes+1))
		if readErr != nil {
			http.Error(w, readErr.Error(), http.StatusBadGateway)
			return
		}
		if len(raw) > maxPlaylistBytes {
			http.Error(w, "playlist too large", http.StatusBadGateway)
			return
		}
		proxyBase := h.proxyBaseURL(r)
		token := q.Get("t")
		if token == "" {
			token = h.token
		}
		rewritten := RewriteHLSPlaylist(string(raw), finalURL, proxyBase, token, referer, sourceID)
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(rewritten)))
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(upResp.StatusCode)
		_, _ = io.WriteString(w, rewritten)
		return
	}

	// MP4 Range（206 Partial Content）/ TS 分片 / AES 密钥直通流式转发。
	for _, hdr := range []string{
		"Content-Type",
		"Content-Length",
		"Content-Range",
		"Accept-Ranges",
		"ETag",
		"Last-Modified",
		"Cache-Control",
	} {
		if val := upResp.Header.Get(hdr); val != "" {
			w.Header().Set(hdr, val)
		}
	}
	w.WriteHeader(upResp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, bodyReader)
	}
}

func (h *Handler) proxyBaseURL(r *http.Request) string {
	if h.baseURL != "" {
		return h.baseURL
	}
	if r != nil && r.Host != "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		return scheme + "://" + r.Host
	}
	return ""
}
