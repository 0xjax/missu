package platform

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"app.missu/core/pkg/contract"
)

func TestPathsEnsureDirsAndPriority(t *testing.T) {
	tmp := t.TempDir()
	baseDir := filepath.Join(tmp, "localappdata", "Missu")
	exeDir := filepath.Join(tmp, "install")
	repoRoot := filepath.Join(tmp, "repo")
	cwd := filepath.Join(repoRoot, "desktop")

	for _, d := range []string{
		filepath.Join(exeDir, "data"),
		filepath.Join(baseDir, "data"),
		filepath.Join(repoRoot, "app", "src", "main", "assets"),
		cwd,
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	p := NewPaths(baseDir, exeDir, cwd)
	if err := p.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs failed: %v", err)
	}
	for _, sub := range []string{p.DataDir(), p.CacheDir(), p.LogsDir()} {
		if info, err := os.Stat(sub); err != nil || !info.IsDir() {
			t.Fatalf("expected dir %s to exist, err=%v", sub, err)
		}
	}

	// 1. 仅存在 dev repo 回退资产
	devAsset := filepath.Join(repoRoot, "app", "src", "main", "assets", LiteratureCoreDBName)
	if err := os.WriteFile(devAsset, []byte("dev"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok := p.LiteratureCoreDBPath()
	if !ok || got != devAsset {
		t.Fatalf("expected dev fallback %q, got %q (ok=%v)", devAsset, got, ok)
	}

	// 2. %LOCALAPPDATA%\Missu\data 优先于 dev repo 回退
	userAsset := filepath.Join(baseDir, "data", LiteratureCoreDBName)
	if err := os.WriteFile(userAsset, []byte("user"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok = p.LiteratureCoreDBPath()
	if !ok || got != userAsset {
		t.Fatalf("expected user data asset %q, got %q (ok=%v)", userAsset, got, ok)
	}

	// 3. 可执行文件同级 data/ 优先级最高
	exeAsset := filepath.Join(exeDir, "data", LiteratureCoreDBName)
	if err := os.WriteFile(exeAsset, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok = p.LiteratureCoreDBPath()
	if !ok || got != exeAsset {
		t.Fatalf("expected exe data asset %q, got %q (ok=%v)", exeAsset, got, ok)
	}

	// 4. articles.json 在当前真实开发仓库中应可通过 Resolve() 定位到
	if realPaths := Resolve(); realPaths != nil {
		if artPath, found := realPaths.ArticlesJSONPath(); !found {
			t.Logf("articles.json not found from cwd=%s (acceptable outside repo)", realPaths.cwd)
		} else if !fileExists(artPath) {
			t.Fatalf("resolved articles.json does not exist: %s", artPath)
		}
	}
}

func TestDPAPICredentialsRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI round-trip test requires Windows")
	}

	tmp := t.TempDir()
	credPath := filepath.Join(tmp, "data", CredentialsFileName)
	prov := NewDPAPICredentialsProvider(credPath)

	// 初始不存在文件 -> (nil, nil)
	loaded, err := prov.Load()
	if err != nil {
		t.Fatalf("Load on missing file returned error: %v", err)
	}
	if loaded != nil {
		t.Fatalf("expected nil credentials on missing file, got %+v", loaded)
	}

	want := contract.Credentials{
		Email:    "user@example.com",
		Password: "s3cr3t-password-中文!",
	}
	if err := prov.Save(want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// 确认磁盘文件是密文，不含明文邮箱或密码
	raw, err := os.ReadFile(credPath)
	if err != nil {
		t.Fatalf("read raw dpapi file: %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("expected non-empty encrypted blob")
	}
	if bytes.Contains(raw, []byte(want.Email)) || bytes.Contains(raw, []byte(want.Password)) {
		t.Fatal("encrypted DPAPI file unexpectedly contains plaintext credentials")
	}

	// 解密往返验证
	got, err := prov.Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got == nil || *got != want {
		t.Fatalf("credentials mismatch: got %+v, want %+v", got, want)
	}

	// 破坏密文时应返回错误
	corrupt := append([]byte(nil), raw...)
	corrupt[len(corrupt)/2] ^= 0xFF
	if err := os.WriteFile(credPath, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prov.Load(); err == nil {
		t.Fatal("expected error when loading corrupted DPAPI blob")
	}

	// Clear 后应恢复为空
	if err := prov.Clear(); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	if err := prov.Clear(); err != nil {
		t.Fatalf("second Clear should be idempotent, got: %v", err)
	}
	loaded, err = prov.Load()
	if err != nil || loaded != nil {
		t.Fatalf("expected (nil, nil) after Clear, got (%+v, %v)", loaded, err)
	}
}

func TestSetKeepAwakeAndValidateMediaURL(t *testing.T) {
	if err := SetKeepAwake(true); err != nil {
		t.Fatalf("SetKeepAwake(true) failed: %v", err)
	}
	if err := SetKeepAwake(false); err != nil {
		t.Fatalf("SetKeepAwake(false) failed: %v", err)
	}

	if err := OpenExternalPlayer(""); err == nil {
		t.Fatal("expected error for empty URL")
	}
	if err := OpenExternalPlayer("file:///C:/Windows/System32/calc.exe"); err == nil {
		t.Fatal("expected error for non-http scheme")
	}
	if err := OpenExternalPlayer("javascript:alert(1)"); err == nil {
		t.Fatal("expected error for javascript scheme")
	}
}
