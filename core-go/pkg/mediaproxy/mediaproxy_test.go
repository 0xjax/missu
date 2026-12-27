package mediaproxy

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/netx"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func makeTestPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}
	return buf.Bytes()
}

func encryptBanshanren(t *testing.T, plain []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher([]byte(banshanrenKey))
	if err != nil {
		t.Fatalf("aes.NewCipher: %v", err)
	}
	iv := []byte("0123456789abcdef")
	pad := aes.BlockSize - (len(plain) % aes.BlockSize)
	padded := append(append([]byte(nil), plain...), bytes.Repeat([]byte{byte(pad)}, pad)...)
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)
	return append(iv, ct...)
}

func TestImageHeadersAndStripRules(t *testing.T) {
	cases := []struct {
		rawURL      string
		explicitRef string
		sourceID    string
		wantRef     string
	}{
		{"https://image.kalaimg.top/1.jpg", "", "kalam", "https://image.kalaimg.top/"},
		{"https://swebtoon-phinf.pstatic.net/a.jpg", "", "webtoons", "https://www.webtoons.com/"},
		{"https://cdn.asurascans.com/c/1.webp", "", "asura", "https://asurascans.com/"},
		{"https://img.biccam.com/x.jpg", "", "mycomic", "https://mycomic.com/cn"},
		{"https://b.swiftpipe.net/image/cover/1.webp", "", "banshanren", "https://www.banshanren.com/"},
		// comix 与 czbooks 必须强制剥离 Referer，即使显式传入 r 参数。
		{"https://cdn.comix.li/p/1.jpg", "https://comix.li/", "comix", ""},
		{"https://img.czbooks.net/c/1.jpg", "https://czbooks.net/", "czbooks", ""},
	}
	for _, tc := range cases {
		u, _ := url.Parse(tc.rawURL)
		ua, ref := ResolveImageHeaders(u, tc.explicitRef, tc.sourceID, "")
		if ua != contract.DefaultUserAgent {
			t.Errorf("ua for %s = %q", tc.rawURL, ua)
		}
		if ref != tc.wantRef {
			t.Errorf("referer for (%s, src=%s) = %q, want %q", tc.rawURL, tc.sourceID, ref, tc.wantRef)
		}
	}
}

func TestBanshanrenDecryptionViaHandler(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	img.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 10, B: 20, A: 255})
	plainPNG := makeTestPNG(t, img)
	encrypted := encryptBanshanren(t, plainPNG)

	var seenReferer string
	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			seenReferer = req.Header.Get("Referer")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/octet-stream"}},
				Body:       io.NopCloser(bytes.NewReader(encrypted)),
				Request:    req,
			}, nil
		}),
	}

	h := NewHandler(Options{HTTPClient: mockClient, Token: "tok123"})
	proxyURL := BuildImageURL("http://127.0.0.1:9999", "tok123", "https://b.swiftpipe.net/image/cover/book1.webp", "", "banshanren")

	req := httptest.NewRequest(http.MethodGet, proxyURL, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if seenReferer != "https://www.banshanren.com/" {
		t.Fatalf("seenReferer = %q", seenReferer)
	}
	if rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("content-type = %q, want image/png", rec.Header().Get("Content-Type"))
	}
	if !bytes.Equal(rec.Body.Bytes(), plainPNG) {
		t.Fatalf("decrypted bytes mismatch")
	}

	// 明文图片应直接透传不被误解密。
	plainOut, decrypted := DecryptBanshanrenImage(plainPNG)
	if decrypted || !bytes.Equal(plainOut, plainPNG) {
		t.Fatalf("plain PNG should bypass decryption")
	}
}

func TestAsuraUnscrambleAndVerticalSlicing(t *testing.T) {
	// 构造 2x2 拼图（每块 4x4，总 8x8），四个象限为红、绿、蓝、白。
	// tiles = [3, 2, 1, 0] 表示源块 0(红)->目标 3(右下), 1(绿)->2(左下), 2(蓝)->1(右上), 3(白)->0(左上)。
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	green := color.NRGBA{R: 0, G: 255, B: 0, A: 255}
	blue := color.NRGBA{R: 0, G: 0, B: 255, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	fillQuad := func(x0, y0 int, c color.NRGBA) {
		for y := y0; y < y0+4; y++ {
			for x := x0; x < x0+4; x++ {
				src.SetNRGBA(x, y, c)
			}
		}
	}
	fillQuad(0, 0, red)
	fillQuad(4, 0, green)
	fillQuad(0, 4, blue)
	fillQuad(4, 4, white)
	rawPNG := makeTestPNG(t, src)

	mockClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"image/png"}},
				Body:       io.NopCloser(bytes.NewReader(rawPNG)),
				Request:    req,
			}, nil
		}),
	}

	h := NewHandler(Options{HTTPClient: mockClient, Token: "tok"})
	asuraURL := `https://cdn.asurascans.com/ch/01.png#{"tiles":[3,2,1,0],"tile_cols":2,"tile_rows":2}`

	// 1. 完整反拼图请求。
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, BuildImageURL("", "tok", asuraURL, "", "asura"), nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("asura status=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
	decoded, err := png.Decode(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode unscrambled png: %v", err)
	}
	checkPixel := func(x, y int, want color.NRGBA) {
		got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
		if got != want {
			t.Errorf("pixel(%d,%d) = %+v, want %+v", x, y, got, want)
		}
	}
	checkPixel(1, 1, white) // 目标 0（左上）
	checkPixel(5, 1, blue)  // 目标 1（右上）
	checkPixel(1, 5, green) // 目标 2（左下）
	checkPixel(5, 5, red)   // 目标 3（右下）

	// 2. /proxy/image-meta 返回高度 8、按 maxSliceHeight=5 分成 2 片。
	metaRec := httptest.NewRecorder()
	h.ServeHTTP(metaRec, httptest.NewRequest(http.MethodGet, BuildImageMetaURL("", "tok", asuraURL, "", "asura", 5), nil))
	if metaRec.Code != http.StatusOK {
		t.Fatalf("meta status=%d body=%s", metaRec.Code, metaRec.Body.String())
	}
	var meta ImageMeta
	if err := json.Unmarshal(metaRec.Body.Bytes(), &meta); err != nil {
		t.Fatalf("unmarshal meta: %v", err)
	}
	if meta.Width != 8 || meta.Height != 8 || meta.SliceHeight != 5 || meta.SliceCount != 2 {
		t.Fatalf("meta = %+v", meta)
	}

	// 3. &slice=1 应返回剩余 8x3 像素（y=5..8）。
	sliceRec := httptest.NewRecorder()
	h.ServeHTTP(sliceRec, httptest.NewRequest(http.MethodGet, BuildImageSliceURL("", "tok", asuraURL, "", "asura", 1, 5), nil))
	if sliceRec.Code != http.StatusOK {
		t.Fatalf("slice status=%d body=%s", sliceRec.Code, sliceRec.Body.String())
	}
	sliceImg, err := png.Decode(bytes.NewReader(sliceRec.Body.Bytes()))
	if err != nil {
		t.Fatalf("decode slice png: %v", err)
	}
	if sliceImg.Bounds().Dx() != 8 || sliceImg.Bounds().Dy() != 3 {
		t.Fatalf("slice dims = %v, want 8x3", sliceImg.Bounds())
	}
	// slice 1 的 (5, 0) 对应原图 (5, 5) 即红色。
	gotSlicePx := color.NRGBAModel.Convert(sliceImg.At(5, 0)).(color.NRGBA)
	if gotSlicePx != red {
		t.Fatalf("slice pixel = %+v, want red", gotSlicePx)
	}
}

func TestMediaHLSRewriteAndMP4RangePassthrough(t *testing.T) {
	jar, _ := netx.NewDiskCookieJar("")
	mp4Payload := []byte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ")

	var seenMediaCookie, seenMediaReferer, seenMediaUA string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/hls/master.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte(strings.Join([]string{
				"#EXTM3U",
				`#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="aac",NAME="Main",URI="audio/a.m3u8"`,
				"#EXT-X-STREAM-INF:BANDWIDTH=1000000",
				"720p/index.m3u8",
			}, "\n")))
		case "/hls/720p/index.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = w.Write([]byte(strings.Join([]string{
				"#EXTM3U",
				`#EXT-X-KEY:METHOD=AES-128,URI="../keys/enc.key",IV=0x1234`,
				"#EXTINF:6.0,",
				"seg001.ts",
				"#EXTINF:6.0,",
				"https://cdn2.example.com/seg002.ts?sig=ok",
				"#EXT-X-ENDLIST",
			}, "\n")))
		case "/video/clip.mp4":
			seenMediaCookie = r.Header.Get("Cookie")
			seenMediaReferer = r.Header.Get("Referer")
			seenMediaUA = r.Header.Get("User-Agent")
			http.ServeContent(w, r, "clip.mp4", time.Time{}, bytes.NewReader(mp4Payload))
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	upURL, _ := url.Parse(upstream.URL)
	jar.Import([]contract.CookieDTO{
		{Name: "cf_clearance", Value: "video_ok", Domain: upURL.Hostname(), Path: "/"},
	})
	cfg := contract.NewRuntimeConfig()
	cfg.SetUserAgent("MissuPlayerUA/1.0")

	h := NewHandler(Options{
		HTTPClient: &http.Client{Jar: jar},
		Config:     cfg,
		Token:      "sec_tok",
		BaseURL:    "http://127.0.0.1:4567",
	})

	// 1. 令牌错误返回 401。
	unauthRec := httptest.NewRecorder()
	h.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodGet, BuildMediaURL("", "wrong", upstream.URL+"/hls/master.m3u8", "", ""), nil))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauth status = %d, want 401", unauthRec.Code)
	}

	// 2. 主播放列表改写 #EXT-X-MEDIA URI 与子播放列表 URI。
	masterReq := httptest.NewRequest(http.MethodGet, BuildMediaURL("", "sec_tok", upstream.URL+"/hls/master.m3u8", "https://missav.ai/", "missav"), nil)
	masterRec := httptest.NewRecorder()
	h.ServeHTTP(masterRec, masterReq)
	if masterRec.Code != http.StatusOK {
		t.Fatalf("master status=%d body=%s", masterRec.Code, masterRec.Body.String())
	}
	masterBody := masterRec.Body.String()
	wantAudio := BuildMediaURL("http://127.0.0.1:4567", "sec_tok", upstream.URL+"/hls/audio/a.m3u8", "https://missav.ai/", "missav")
	wantVariant := BuildMediaURL("http://127.0.0.1:4567", "sec_tok", upstream.URL+"/hls/720p/index.m3u8", "https://missav.ai/", "missav")
	if !strings.Contains(masterBody, `URI="`+wantAudio+`"`) || !strings.Contains(masterBody, wantVariant) {
		t.Fatalf("rewritten master playlist unexpected:\n%s", masterBody)
	}

	// 3. 媒体播放列表改写 #EXT-X-KEY URI 与相对/绝对分片 URI。
	mediaReq := httptest.NewRequest(http.MethodGet, BuildMediaURL("", "sec_tok", upstream.URL+"/hls/720p/index.m3u8", "https://missav.ai/", "missav"), nil)
	mediaRec := httptest.NewRecorder()
	h.ServeHTTP(mediaRec, mediaReq)
	mediaBody := mediaRec.Body.String()
	wantKey := BuildMediaURL("http://127.0.0.1:4567", "sec_tok", upstream.URL+"/hls/keys/enc.key", "https://missav.ai/", "missav")
	wantSeg1 := BuildMediaURL("http://127.0.0.1:4567", "sec_tok", upstream.URL+"/hls/720p/seg001.ts", "https://missav.ai/", "missav")
	wantSeg2 := BuildMediaURL("http://127.0.0.1:4567", "sec_tok", "https://cdn2.example.com/seg002.ts?sig=ok", "https://missav.ai/", "missav")
	if !strings.Contains(mediaBody, `URI="`+wantKey+`"`) ||
		!strings.Contains(mediaBody, wantSeg1) ||
		!strings.Contains(mediaBody, wantSeg2) {
		t.Fatalf("rewritten media playlist unexpected:\n%s", mediaBody)
	}

	// 4. MP4 Range (206 Partial Content) 透传，附带 Referer / UA / CookieJar。
	mp4Req := httptest.NewRequest(http.MethodGet, BuildMediaURL("", "sec_tok", upstream.URL+"/video/clip.mp4", "https://site.example/", "hanime1"), nil)
	mp4Req.Header.Set("Range", "bytes=10-19")
	mp4Rec := httptest.NewRecorder()
	h.ServeHTTP(mp4Rec, mp4Req)
	if mp4Rec.Code != http.StatusPartialContent {
		t.Fatalf("mp4 status = %d, want 206", mp4Rec.Code)
	}
	if mp4Rec.Body.String() != "ABCDEFGHIJ" {
		t.Fatalf("mp4 range body = %q, want ABCDEFGHIJ", mp4Rec.Body.String())
	}
	if mp4Rec.Header().Get("Content-Range") != "bytes 10-19/36" {
		t.Fatalf("Content-Range = %q", mp4Rec.Header().Get("Content-Range"))
	}
	if !strings.Contains(seenMediaCookie, "cf_clearance=video_ok") ||
		seenMediaReferer != "https://site.example/" ||
		seenMediaUA != "MissuPlayerUA/1.0" {
		t.Fatalf("headers not forwarded: cookie=%q ref=%q ua=%q", seenMediaCookie, seenMediaReferer, seenMediaUA)
	}
}


