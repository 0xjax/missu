package server

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/mediaproxy"
)

func TestServerLoopbackTokenAndBuiltinRoutes(t *testing.T) {
	cfg := contract.NewRuntimeConfig()
	srv, err := New(Options{Config: cfg})
	if err != nil {
		t.Fatalf("New server failed: %v", err)
	}
	if len(srv.Token()) != 64 {
		t.Fatalf("token length = %d, want 64 hex chars", len(srv.Token()))
	}
	if _, err := hex.DecodeString(srv.Token()); err != nil {
		t.Fatalf("token not valid hex: %v", err)
	}

	if err := srv.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}()

	if !strings.HasPrefix(srv.Addr(), "127.0.0.1:") {
		t.Fatalf("Addr = %q, must bind strictly to 127.0.0.1", srv.Addr())
	}

	client := &http.Client{Timeout: 5 * time.Second}

	// 1. 缺少 X-Missu-Token 返回 401 统一错误信封。
	resp, err := client.Get(srv.BaseURL() + "/api/health")
	if err != nil {
		t.Fatalf("GET /api/health without token: %v", err)
	}
	var errEnv Envelope[any]
	_ = json.NewDecoder(resp.Body).Decode(&errEnv)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || errEnv.OK || errEnv.Error == nil || errEnv.Error.Code != contract.ErrInvalidCredentials {
		t.Fatalf("unexpected unauth response: status=%d env=%+v", resp.StatusCode, errEnv)
	}

	// 2. 带正确令牌请求 /api/health。
	req, _ := http.NewRequest(http.MethodGet, srv.BaseURL()+"/api/health", nil)
	req.Header.Set(HeaderSessionToken, srv.Token())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/health with token: %v", err)
	}
	var healthEnv Envelope[healthPayload]
	_ = json.NewDecoder(resp.Body).Decode(&healthEnv)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !healthEnv.OK || healthEnv.Data.Status != "ok" || healthEnv.Data.Language != "cn" {
		t.Fatalf("unexpected health response: status=%d env=%+v", resp.StatusCode, healthEnv)
	}

	// 3. POST /api/config/language 更新语言并回显 Accept-Language。
	postReq, _ := http.NewRequest(http.MethodPost, srv.BaseURL()+"/api/config/language", strings.NewReader(`{"language":"ja"}`))
	postReq.Header.Set(HeaderSessionToken, srv.Token())
	postReq.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(postReq)
	if err != nil {
		t.Fatalf("POST /api/config/language: %v", err)
	}
	var langEnv Envelope[languagePayload]
	_ = json.NewDecoder(resp.Body).Decode(&langEnv)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !langEnv.OK || langEnv.Data.Language != "ja" || !strings.HasPrefix(langEnv.Data.AcceptLanguage, "ja-JP") {
		t.Fatalf("unexpected language response: status=%d env=%+v", resp.StatusCode, langEnv)
	}
	if cfg.ContentLanguage() != "ja" {
		t.Fatalf("cfg.ContentLanguage() = %q, want ja", cfg.ContentLanguage())
	}
}

func TestServerRegistrationProxyAndErrorMapping(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10})
	}))
	defer upstream.Close()

	srv, err := New(Options{Token: "fixed_test_token"})
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}

	proxy := mediaproxy.NewHandler(mediaproxy.Options{
		HTTPClient: upstream.Client(),
		Config:     srv.Config(),
		Token:      srv.Token(),
	})
	srv.MountProxy(proxy)

	// 通过 RegisterRoutes 与 HandleAPI 挂载扩展路由。
	srv.Register(RouteRegistrarFunc(func(mux *http.ServeMux) {
		mux.HandleFunc("/api/custom/raw", func(w http.ResponseWriter, r *http.Request) {
			WriteOK(w, map[string]string{"hello": "world"})
		})
	}))
	srv.HandleAPI("/api/custom/challenge", func(w http.ResponseWriter, r *http.Request) (any, error) {
		return nil, contract.NewChallengeError("missav", "challenge required")
	})
	srv.HandleAPI("/api/custom/panic", func(w http.ResponseWriter, r *http.Request) (any, error) {
		panic("boom")
	})

	h := srv.Handler()

	// 1. /proxy/* 缺少 ?t= 拦截返回 401 JSON 信封。
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/proxy/image?u="+upstream.URL+"/a.jpg", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/proxy without t status = %d, want 401", rec.Code)
	}

	// 2. /proxy/* 携带正确 ?t= 放行到 mediaproxy.Handler。
	recOK := httptest.NewRecorder()
	imgURL := mediaproxy.BuildImageURL("", srv.Token(), upstream.URL+"/a.jpg", "", "")
	h.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, imgURL, nil))
	if recOK.Code != http.StatusOK || !bytes.Equal(recOK.Body.Bytes(), []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}) {
		t.Fatalf("/proxy with valid t failed: status=%d body=%x", recOK.Code, recOK.Body.Bytes())
	}

	// 3. 扩展路由成功返回信封。
	rawReq := httptest.NewRequest(http.MethodGet, "/api/custom/raw", nil)
	rawReq.Header.Set(HeaderSessionToken, srv.Token())
	rawRec := httptest.NewRecorder()
	h.ServeHTTP(rawRec, rawReq)
	if rawRec.Code != http.StatusOK || !strings.Contains(rawRec.Body.String(), `"hello":"world"`) {
		t.Fatalf("custom raw failed: status=%d body=%s", rawRec.Code, rawRec.Body.String())
	}

	// 4. APIError 映射（CHALLENGE_REQUIRED -> 403）。
	chReq := httptest.NewRequest(http.MethodGet, "/api/custom/challenge", nil)
	chReq.Header.Set(HeaderSessionToken, srv.Token())
	chRec := httptest.NewRecorder()
	h.ServeHTTP(chRec, chReq)
	var chEnv Envelope[any]
	_ = json.NewDecoder(io.NopCloser(chRec.Body)).Decode(&chEnv)
	if chRec.Code != http.StatusForbidden || chEnv.OK || chEnv.Error == nil || chEnv.Error.Code != contract.ErrChallengeRequired {
		t.Fatalf("challenge error mapping failed: status=%d env=%+v", chRec.Code, chEnv)
	}

	// 5. Panic 恢复为 500 INTERNAL_ERROR。
	pReq := httptest.NewRequest(http.MethodGet, "/api/custom/panic", nil)
	pReq.Header.Set(HeaderSessionToken, srv.Token())
	pRec := httptest.NewRecorder()
	h.ServeHTTP(pRec, pReq)
	var pEnv Envelope[any]
	_ = json.Unmarshal(pRec.Body.Bytes(), &pEnv)
	if pRec.Code != http.StatusInternalServerError || pEnv.OK || pEnv.Error == nil || pEnv.Error.Code != contract.ErrInternal {
		t.Fatalf("panic recovery failed: status=%d env=%+v", pRec.Code, pEnv)
	}

	// 6. 未知非 /api 非 /proxy 路径返回 404 NOT_FOUND。
	nfRec := httptest.NewRecorder()
	h.ServeHTTP(nfRec, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if nfRec.Code != http.StatusNotFound {
		t.Fatalf("unknown route status = %d, want 404", nfRec.Code)
	}
}
