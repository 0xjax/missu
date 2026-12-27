package mediaproxy

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"app.missu/core/pkg/contract"
	_ "golang.org/x/image/webp"
)

const (
	banshanrenReferer = "https://www.banshanren.com/"
	banshanrenIVSize  = 16
	banshanrenKey     = "V4@.Tx+uXZn)AiH>"

	defaultMaxSliceHeight = 4096
	maxImageBodyBytes     = 64 << 20 // 64 MiB 安全上限
)

type asuraTilePayload struct {
	Tiles    []int `json:"tiles"`
	TileCols int   `json:"tile_cols"`
	TileRows int   `json:"tile_rows"`
}

// ResolveImageHeaders 按 Android ComicImageInterceptor / BanshanrenImageInterceptor 规则
// 与 comix/czbooks 剥离 Referer 约定，生成上游图片请求的 UA 与 Referer。
func ResolveImageHeaders(target *url.URL, explicitReferer, sourceID, defaultUA string) (ua, referer string) {
	ua = strings.TrimSpace(defaultUA)
	if ua == "" {
		ua = contract.DefaultUserAgent
	}
	host := strings.ToLower(target.Hostname())
	if host == "cdn.asurascans.com" && ua == "" {
		ua = contract.DefaultUserAgent
	}

	// NOTE: comix 与 czbooks 源站要求不带 Referer（对齐 referrerpolicy 约定）。
	src := strings.ToLower(strings.TrimSpace(sourceID))
	if src == "comix" || src == "czbooks" {
		return ua, ""
	}

	if ref := strings.TrimSpace(explicitReferer); ref != "" {
		return ua, ref
	}
	return ua, defaultImageReferer(host, target.EscapedPath())
}

func defaultImageReferer(host, escapedPath string) string {
	switch {
	case host == "image.kalaimg.top":
		return "https://image.kalaimg.top/"
	case strings.HasSuffix(host, "webtoon-phinf.pstatic.net"):
		return "https://www.webtoons.com/"
	case host == "cdn.asurascans.com":
		return "https://asurascans.com/"
	case host == "mycomic.com" || strings.HasSuffix(host, ".mycomic.com") ||
		host == "biccam.com" || strings.HasSuffix(host, ".biccam.com"):
		return "https://mycomic.com/cn"
	case strings.HasSuffix(host, "swiftpipe.net") && strings.HasPrefix(escapedPath, "/image/"):
		return banshanrenReferer
	default:
		return ""
	}
}

func isBanshanrenEncryptedURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return strings.HasSuffix(host, "swiftpipe.net") && strings.HasPrefix(u.EscapedPath(), "/image/")
}

// DecryptBanshanrenImage 解密搬山人 AES-128-CBC/PKCS7 加密封面（前 16B 为 IV，密钥 V4@.Tx+uXZn)AiH>）。
// 明文图片或长度非法时直接原样返回，对齐 BanshanrenImageInterceptor.kt。
func DecryptBanshanrenImage(raw []byte) ([]byte, bool) {
	if len(raw) <= banshanrenIVSize || isPlainImage(raw) || (len(raw)-banshanrenIVSize)%aes.BlockSize != 0 {
		return raw, false
	}
	block, err := aes.NewCipher([]byte(banshanrenKey))
	if err != nil {
		return raw, false
	}
	iv := raw[:banshanrenIVSize]
	cipherText := raw[banshanrenIVSize:]
	decrypted := make([]byte, len(cipherText))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(decrypted, cipherText)

	unpadded, ok := pkcs7Unpad(decrypted, aes.BlockSize)
	if !ok {
		return raw, false
	}
	return unpadded, true
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, bool) {
	n := len(data)
	if n == 0 || n%blockSize != 0 {
		return nil, false
	}
	pad := int(data[n-1])
	if pad <= 0 || pad > blockSize || pad > n {
		return nil, false
	}
	for i := n - pad; i < n; i++ {
		if int(data[i]) != pad {
			return nil, false
		}
	}
	return data[:n-pad], true
}

func isPlainImage(b []byte) bool {
	if len(b) < 12 {
		return false
	}
	isWebp := b[0] == 'R' && b[1] == 'I' && b[2] == 'F' && b[3] == 'F' &&
		b[8] == 'W' && b[9] == 'E' && b[10] == 'B' && b[11] == 'P'
	isJPEG := b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF
	isPNG := b[0] == 0x89 && b[1] == 0x50 && b[2] == 0x4E && b[3] == 0x47
	return isWebp || isJPEG || isPNG
}

func sniffImageContentType(b []byte, fallback string) string {
	if len(b) >= 12 && b[0] == 'R' && b[1] == 'I' && b[2] == 'F' && b[3] == 'F' &&
		b[8] == 'W' && b[9] == 'E' && b[10] == 'B' && b[11] == 'P' {
		return "image/webp"
	}
	if len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF {
		return "image/jpeg"
	}
	if len(b) >= 4 && b[0] == 0x89 && b[1] == 0x50 && b[2] == 0x4E && b[3] == 0x47 {
		return "image/png"
	}
	if fallback != "" && !strings.EqualFold(fallback, "application/octet-stream") {
		return fallback
	}
	return http.DetectContentType(b)
}

func parseAsuraFragment(fragment string) (*asuraTilePayload, bool) {
	frag := strings.TrimSpace(fragment)
	if !strings.HasPrefix(frag, "{") {
		return nil, false
	}
	var payload asuraTilePayload
	if err := json.Unmarshal([]byte(frag), &payload); err != nil {
		return nil, false
	}
	total := payload.TileCols * payload.TileRows
	if payload.TileCols <= 0 || payload.TileRows <= 0 || len(payload.Tiles) != total {
		return nil, false
	}
	for _, dst := range payload.Tiles {
		if dst < 0 || dst >= total {
			return nil, false
		}
	}
	return &payload, true
}

// UnscrambleAsuraImage 按 Asura 分块清单重排像素并返回重建后的图像（对齐 AsuraImageInterceptor.kt）。
func UnscrambleAsuraImage(raw []byte, fragment string) (image.Image, bool, error) {
	payload, ok := parseAsuraFragment(fragment)
	if !ok {
		return nil, false, nil
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, true, fmt.Errorf("mediaproxy: decode asura image: %w", err)
	}
	bounds := src.Bounds()
	cols, rows := payload.TileCols, payload.TileRows
	tileW := bounds.Dx() / cols
	tileH := bounds.Dy() / rows
	if tileW <= 0 || tileH <= 0 {
		return nil, true, errors.New("mediaproxy: invalid asura tile dimensions")
	}

	out := image.NewNRGBA(image.Rect(0, 0, tileW*cols, tileH*rows))
	for idx, dest := range payload.Tiles {
		srcCol := idx % cols
		srcRow := idx / cols
		dstCol := dest % cols
		dstRow := dest / cols

		srcPt := image.Pt(bounds.Min.X+srcCol*tileW, bounds.Min.Y+srcRow*tileH)
		dstRect := image.Rect(
			dstCol*tileW,
			dstRow*tileH,
			(dstCol+1)*tileW,
			(dstRow+1)*tileH,
		)
		draw.Draw(out, dstRect, src, srcPt, draw.Src)
	}
	return out, true, nil
}

func sliceVerticalImage(img image.Image, sliceIdx, maxSliceHeight int) (image.Image, error) {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if maxSliceHeight <= 0 {
		maxSliceHeight = defaultMaxSliceHeight
	}
	y0 := sliceIdx * maxSliceHeight
	if sliceIdx < 0 || y0 >= h {
		return nil, fmt.Errorf("slice %d out of bounds for height %d", sliceIdx, h)
	}
	y1 := y0 + maxSliceHeight
	if y1 > h {
		y1 = h
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, y1-y0))
	draw.Draw(dst, dst.Bounds(), img, image.Pt(bounds.Min.X, bounds.Min.Y+y0), draw.Src)
	return dst, nil
}

func computeImageMeta(w, h, maxSliceHeight int) ImageMeta {
	if maxSliceHeight <= 0 {
		maxSliceHeight = defaultMaxSliceHeight
	}
	count := 1
	if h > 0 {
		count = (h + maxSliceHeight - 1) / maxSliceHeight
		if count < 1 {
			count = 1
		}
	}
	return ImageMeta{
		Width:       w,
		Height:      h,
		SliceHeight: maxSliceHeight,
		SliceCount:  count,
	}
}

func (h *Handler) fetchImageUpstream(r *http.Request, target *url.URL, explicitReferer, sourceID string) ([]byte, string, int, error) {
	fetchURL := *target
	fetchURL.Fragment = ""

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, fetchURL.String(), nil)
	if err != nil {
		return nil, "", http.StatusBadRequest, err
	}
	ua, referer := ResolveImageHeaders(target, explicitReferer, sourceID, h.cfg.UserAgent())
	req.Header.Set("User-Agent", ua)
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, "", http.StatusBadGateway, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, resp.Header.Get("Content-Type"), resp.StatusCode, nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBodyBytes+1))
	if err != nil {
		return nil, "", http.StatusBadGateway, err
	}
	if len(raw) > maxImageBodyBytes {
		return nil, "", http.StatusBadGateway, errors.New("image exceeds maximum size")
	}

	ct := resp.Header.Get("Content-Type")
	if isBanshanrenEncryptedURL(target) {
		if decrypted, ok := DecryptBanshanrenImage(raw); ok {
			raw = decrypted
			ct = sniffImageContentType(raw, ct)
		}
	}
	return raw, ct, resp.StatusCode, nil
}

func (h *Handler) handleImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	target, ok := parseTargetURL(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	raw, ct, status, err := h.fetchImageUpstream(r, target, q.Get("r"), q.Get("s"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	if status < 200 || status >= 300 {
		w.WriteHeader(status)
		return
	}

	var decoded image.Image
	needPNG := false

	if unscrambled, matched, uErr := UnscrambleAsuraImage(raw, target.Fragment); matched {
		if uErr != nil {
			http.Error(w, uErr.Error(), http.StatusBadGateway)
			return
		}
		decoded = unscrambled
		needPNG = true
	}

	if sliceParam := strings.TrimSpace(q.Get("slice")); sliceParam != "" {
		sliceIdx, parseErr := strconv.Atoi(sliceParam)
		if parseErr != nil || sliceIdx < 0 {
			http.Error(w, "invalid slice parameter", http.StatusBadRequest)
			return
		}
		maxH := h.resolveMaxSliceHeight(q.Get("maxSliceHeight"))
		if decoded == nil {
			img, _, dErr := image.Decode(bytes.NewReader(raw))
			if dErr != nil {
				http.Error(w, "failed to decode image for slicing", http.StatusBadGateway)
				return
			}
			decoded = img
		}
		sliced, sErr := sliceVerticalImage(decoded, sliceIdx, maxH)
		if sErr != nil {
			http.Error(w, sErr.Error(), http.StatusBadRequest)
			return
		}
		decoded = sliced
		needPNG = true
	}

	if needPNG && decoded != nil {
		var buf bytes.Buffer
		if err := png.Encode(&buf, decoded); err != nil {
			http.Error(w, "failed to encode png", http.StatusInternalServerError)
			return
		}
		out := buf.Bytes()
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", strconv.Itoa(len(out)))
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(out)
		}
		return
	}

	ct = sniffImageContentType(raw, ct)
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(raw)
	}
}

func (h *Handler) handleImageMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	target, ok := parseTargetURL(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	raw, _, status, err := h.fetchImageUpstream(r, target, q.Get("r"), q.Get("s"))
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	if status < 200 || status >= 300 {
		w.WriteHeader(status)
		return
	}

	var width, height int
	if payload, matched := parseAsuraFragment(target.Fragment); matched {
		cfg, _, cfgErr := image.DecodeConfig(bytes.NewReader(raw))
		if cfgErr != nil {
			http.Error(w, "failed to decode image config", http.StatusBadGateway)
			return
		}
		width = (cfg.Width / payload.TileCols) * payload.TileCols
		height = (cfg.Height / payload.TileRows) * payload.TileRows
	} else {
		cfg, _, cfgErr := image.DecodeConfig(bytes.NewReader(raw))
		if cfgErr != nil {
			http.Error(w, "failed to decode image config", http.StatusBadGateway)
			return
		}
		width = cfg.Width
		height = cfg.Height
	}

	maxH := h.resolveMaxSliceHeight(q.Get("maxSliceHeight"))
	meta := computeImageMeta(width, height, maxH)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=300")
	_ = json.NewEncoder(w).Encode(meta)
}

func (h *Handler) resolveMaxSliceHeight(rawParam string) int {
	if s := strings.TrimSpace(rawParam); s != "" {
		if v, err := strconv.Atoi(s); err == nil && v > 0 {
			return v
		}
	}
	if h.maxSliceHeight > 0 {
		return h.maxSliceHeight
	}
	return defaultMaxSliceHeight
}
