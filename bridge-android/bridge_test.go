package main

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"app.missu/core/pkg/contract"
	"app.missu/core/pkg/server"
)

type fakeHostCallbacks struct {
	mu sync.Mutex

	lastChallengeReq string
	challengeResp    string
	challengeErr     error

	credsJSON      string
	loadCredsErr   error
	clearedCreds   bool
	clearCredsErr  error
	syncedCookies  []string
	syncCookiesErr error
}

func (f *fakeHostCallbacks) VerifyChallenge(reqJSON string) (string, error) {
	f.mu.Lock()
	f.lastChallengeReq = reqJSON
	resp := f.challengeResp
	err := f.challengeErr
	f.mu.Unlock()
	return resp, err
}

func (f *fakeHostCallbacks) LoadCredentials() (string, error) {
	f.mu.Lock()
	raw := f.credsJSON
	err := f.loadCredsErr
	f.mu.Unlock()
	return raw, err
}

func (f *fakeHostCallbacks) ClearCredentials() error {
	f.mu.Lock()
	f.clearedCreds = true
	err := f.clearCredsErr
	f.mu.Unlock()
	return err
}

func (f *fakeHostCallbacks) SyncCookiesToWebView(cookiesJSON string) error {
	f.mu.Lock()
	f.syncedCookies = append(f.syncedCookies, cookiesJSON)
	err := f.syncCookiesErr
	f.mu.Unlock()
	return err
}

type healthData struct {
	Status   string `json:"status"`
	Language string `json:"language"`
}

func fetchHealth(t *testing.T, client *http.Client, baseURL, token string) (int, server.Envelope[healthData]) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, baseURL+"/api/health", nil)
	if err != nil {
		t.Fatalf("new health request: %v", err)
	}
	if token != "" {
		req.Header.Set(server.HeaderSessionToken, token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do health request: %v", err)
	}
	defer resp.Body.Close()

	var env server.Envelope[healthData]
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode health envelope: %v", err)
	}
	return resp.StatusCode, env
}

func TestControllerLifecycleHealthLanguageAndCookies(t *testing.T) {
	ctrl := NewController()
	defer ctrl.Stop()

	// 未启动时同步/导出 Cookie 应返回明确错误。
	if err := ctrl.SyncCookiesFromWebView("[]"); err == nil {
		t.Fatal("expected error syncing cookies before Start")
	}
	if _, err := ctrl.ExportCookies("https://missav.ai/cn"); err == nil {
		t.Fatal("expected error exporting cookies before Start")
	}

	// 非法启动配置 JSON 应返回错误。
	if _, err := ctrl.Start("{not-valid-json", nil); err == nil {
		t.Fatal("expected error on invalid start config json")
	}

	cfg := StartConfig{
		DataDir:         t.TempDir(),
		ContentLanguage: "cn",
		UserAgent:       "MissuTestUA/1.0",
		DisableUTLS:     true,
	}
	cfgBytes, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal config: %v", err)
	}

	cb := &fakeHostCallbacks{
		credsJSON: `{"email":"tester@example.com","password":"secret-value"}`,
	}

	infoJSON, err := ctrl.Start(string(cfgBytes), cb)
	if err != nil {
		t.Fatalf("Controller.Start failed: %v", err)
	}

	var info StartInfo
	if err := json.Unmarshal([]byte(infoJSON), &info); err != nil {
		t.Fatalf("unmarshal StartInfo: %v", err)
	}
	if info.BaseURL == "" || len(info.Token) != 64 {
		t.Fatalf("unexpected StartInfo: %+v", info)
	}

	client := &http.Client{Timeout: 5 * time.Second}

	// 1. /api/health 无令牌返回 401。
	status, unauthEnv := fetchHealth(t, client, info.BaseURL, "")
	if status != http.StatusUnauthorized || unauthEnv.OK {
		t.Fatalf("expected 401 without token, got status=%d env=%+v", status, unauthEnv)
	}

	// 2. /api/health 携带令牌返回 200 且初始语言为 cn。
	status, okEnv := fetchHealth(t, client, info.BaseURL, info.Token)
	if status != http.StatusOK || !okEnv.OK || okEnv.Data.Status != "ok" || okEnv.Data.Language != "cn" {
		t.Fatalf("unexpected health response: status=%d env=%+v", status, okEnv)
	}

	// 3. SetContentLanguage 热切换为 ja，并再次验证 /api/health。
	ctrl.SetContentLanguage("ja")
	status, langEnv := fetchHealth(t, client, info.BaseURL, info.Token)
	if status != http.StatusOK || !langEnv.OK || langEnv.Data.Language != "ja" {
		t.Fatalf("expected language ja after SetContentLanguage, got status=%d env=%+v", status, langEnv)
	}

	// 4. SyncCookiesFromWebView -> ExportCookies 往返一致。
	expires := time.Now().Add(2 * time.Hour).UTC().Truncate(time.Second)
	inCookies := []contract.CookieDTO{
		{
			Name:     "cf_clearance",
			Value:    "token-abc-123",
			Domain:   "missav.ai",
			Path:     "/",
			Expires:  expires,
			Secure:   true,
			HTTPOnly: true,
		},
		{
			Name:    "session_id",
			Value:   "sess-999",
			Domain:  ".missav.ai",
			Path:    "/",
			Expires: expires,
			Secure:  true,
		},
	}
	inBytes, err := json.Marshal(inCookies)
	if err != nil {
		t.Fatalf("marshal input cookies: %v", err)
	}
	if err := ctrl.SyncCookiesFromWebView(string(inBytes)); err != nil {
		t.Fatalf("SyncCookiesFromWebView failed: %v", err)
	}

	exportedJSON, err := ctrl.ExportCookies("https://missav.ai/ja/new")
	if err != nil {
		t.Fatalf("ExportCookies failed: %v", err)
	}
	var exported []contract.CookieDTO
	if err := json.Unmarshal([]byte(exportedJSON), &exported); err != nil {
		t.Fatalf("unmarshal exported cookies: %v (raw=%s)", err, exportedJSON)
	}
	if len(exported) != 2 {
		t.Fatalf("expected 2 exported cookies, got %d (%+v)", len(exported), exported)
	}
	foundCF := false
	for _, c := range exported {
		if c.Name == "cf_clearance" && c.Value == "token-abc-123" {
			foundCF = true
		}
	}
	if !foundCF {
		t.Fatalf("cf_clearance not found in exported cookies: %+v", exported)
	}

	// 不匹配域名应返回空 JSON 数组 "[]"。
	otherJSON, err := ctrl.ExportCookies("https://example.org/")
	if err != nil {
		t.Fatalf("ExportCookies for other host failed: %v", err)
	}
	if otherJSON != "[]" {
		t.Fatalf("expected [] for non-matching host, got %s", otherJSON)
	}

	// 5. 验证 ChallengeHandler：调用前预填 Go CookieJar 的 Cookie，通过后同步回 WebView。
	resPayload, err := json.Marshal(contract.ChallengeResult{
		Passed:  true,
		FinalUA: "MissuVerifiedUA/2.0",
		Cookies: []contract.CookieDTO{
			{
				Name:    "cf_clearance",
				Value:   "refreshed-cf-777",
				Domain:  "missav.ai",
				Path:    "/",
				Expires: expires,
				Secure:  true,
			},
		},
	})
	if err != nil {
		t.Fatalf("marshal challenge result: %v", err)
	}
	cb.mu.Lock()
	cb.challengeResp = string(resPayload)
	cb.mu.Unlock()

	verifyRes, err := ctrl.engine.Coordinator.Verify(context.Background(), contract.ChallengeRequest{
		URL:  "https://missav.ai/ja",
		Kind: contract.ChallengeCloudflare,
	})
	if err != nil {
		t.Fatalf("Coordinator.Verify failed: %v", err)
	}
	if !verifyRes.Passed {
		t.Fatalf("expected verifyRes.Passed=true, got %+v", verifyRes)
	}

	cb.mu.Lock()
	reqSent := cb.lastChallengeReq
	syncedList := append([]string(nil), cb.syncedCookies...)
	cb.mu.Unlock()

	var decodedReq contract.ChallengeRequest
	if err := json.Unmarshal([]byte(reqSent), &decodedReq); err != nil {
		t.Fatalf("unmarshal sent ChallengeRequest: %v", err)
	}
	if len(decodedReq.Cookies) != 2 {
		t.Fatalf("expected 2 pre-populated cookies in ChallengeRequest, got %d (%+v)", len(decodedReq.Cookies), decodedReq.Cookies)
	}
	if len(syncedList) != 1 {
		t.Fatalf("expected 1 SyncCookiesToWebView call after challenge pass, got %d", len(syncedList))
	}
	var syncedDTOs []contract.CookieDTO
	if err := json.Unmarshal([]byte(syncedList[0]), &syncedDTOs); err != nil {
		t.Fatalf("unmarshal synced cookies: %v", err)
	}
	refreshedFound := false
	for _, c := range syncedDTOs {
		if c.Name == "cf_clearance" && c.Value == "refreshed-cf-777" {
			refreshedFound = true
		}
	}
	if !refreshedFound {
		t.Fatalf("expected refreshed cf_clearance synced to WebView, got %+v", syncedDTOs)
	}

	// 6. 验证 CredentialsProvider 桥接 Load / Clear。
	credsProv := &bridgeCredentialsProvider{cb: cb}
	loaded, err := credsProv.Load()
	if err != nil {
		t.Fatalf("credsProv.Load failed: %v", err)
	}
	if loaded == nil || loaded.Email != "tester@example.com" || loaded.Password != "secret-value" {
		t.Fatalf("unexpected loaded credentials: %+v", loaded)
	}
	if err := credsProv.Clear(); err != nil {
		t.Fatalf("credsProv.Clear failed: %v", err)
	}
	cb.mu.Lock()
	cleared := cb.clearedCreds
	cb.mu.Unlock()
	if !cleared {
		t.Fatal("expected ClearCredentials callback to be invoked")
	}

	// 7. Stop 关闭回环服务并支持幂等重复调用。
	ctrl.Stop()
	ctrl.Stop()

	req, err := http.NewRequest(http.MethodGet, info.BaseURL+"/api/health", nil)
	if err != nil {
		t.Fatalf("new post-stop request: %v", err)
	}
	req.Header.Set(server.HeaderSessionToken, info.Token)
	if resp, err := client.Do(req); err == nil {
		_ = resp.Body.Close()
		t.Fatalf("expected health request to fail after Stop, got status=%d", resp.StatusCode)
	}
}
