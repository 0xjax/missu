//go:build windows

package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"unsafe"

	"app.missu/core/pkg/contract"
	"golang.org/x/sys/windows"
)

var (
	dpapiEntropy = []byte("app.missu.desktop.credentials.v1")
	dpapiDesc    = windows.StringToUTF16Ptr("Missu Desktop Credentials")
)

var _ contract.CredentialsProvider = (*DPAPICredentialsProvider)(nil)

// DPAPICredentialsProvider 基于 Windows DPAPI（crypt32.dll，零 CGO）加密保存 MissAV 登录凭据。
type DPAPICredentialsProvider struct {
	mu   sync.Mutex
	path string
}

// NewDPAPICredentialsProvider 构造指定密文文件路径的 DPAPI 凭据提供器。
func NewDPAPICredentialsProvider(filePath string) *DPAPICredentialsProvider {
	return &DPAPICredentialsProvider{path: filepath.Clean(filePath)}
}

// NewCredentialsProvider 使用默认路径（%LOCALAPPDATA%\Missu\data\credentials.dpapi）构造凭据提供器。
func NewCredentialsProvider(paths *Paths) contract.CredentialsProvider {
	if paths == nil {
		paths = Resolve()
	}
	return NewDPAPICredentialsProvider(paths.CredentialsPath())
}

// Path 返回密文文件落盘路径。
func (p *DPAPICredentialsProvider) Path() string { return p.path }

// Save 将凭据序列化并使用当前 Windows 用户 DPAPI 加密后原子写入磁盘。
func (p *DPAPICredentialsProvider) Save(creds contract.Credentials) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	plain, err := json.Marshal(creds)
	if err != nil {
		return fmt.Errorf("platform/dpapi: marshal credentials: %w", err)
	}
	defer clearBytes(plain)

	cipher, err := dpapiProtect(plain)
	if err != nil {
		return fmt.Errorf("platform/dpapi: protect credentials: %w", err)
	}

	dir := filepath.Dir(p.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("platform/dpapi: create credentials dir: %w", err)
	}

	tmpPath := p.path + ".tmp"
	if err := os.WriteFile(tmpPath, cipher, 0o600); err != nil {
		return fmt.Errorf("platform/dpapi: write temp file: %w", err)
	}
	if err := os.Rename(tmpPath, p.path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("platform/dpapi: replace credentials file: %w", err)
	}
	return nil
}

// Load 读取并解密磁盘凭据；若凭据文件不存在，返回 (nil, nil)。
func (p *DPAPICredentialsProvider) Load() (*contract.Credentials, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	cipher, err := os.ReadFile(p.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("platform/dpapi: read credentials file: %w", err)
	}
	if len(cipher) == 0 {
		return nil, nil
	}

	plain, err := dpapiUnprotect(cipher)
	if err != nil {
		return nil, fmt.Errorf("platform/dpapi: unprotect credentials: %w", err)
	}
	defer clearBytes(plain)

	var creds contract.Credentials
	if err := json.Unmarshal(plain, &creds); err != nil {
		return nil, fmt.Errorf("platform/dpapi: unmarshal credentials: %w", err)
	}
	return &creds, nil
}

// Clear 删除已保存的加密凭据文件。
func (p *DPAPICredentialsProvider) Clear() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if err := os.Remove(p.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("platform/dpapi: remove credentials file: %w", err)
	}
	return nil
}

func dpapiProtect(plain []byte) ([]byte, error) {
	inBlob := bytesToDataBlob(plain)
	entropyBlob := bytesToDataBlob(dpapiEntropy)
	var outBlob windows.DataBlob
	if err := windows.CryptProtectData(
		&inBlob,
		dpapiDesc,
		&entropyBlob,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&outBlob,
	); err != nil {
		return nil, err
	}
	defer localFreeBlob(&outBlob)
	return dataBlobToBytes(&outBlob), nil
}

func dpapiUnprotect(cipher []byte) ([]byte, error) {
	inBlob := bytesToDataBlob(cipher)
	entropyBlob := bytesToDataBlob(dpapiEntropy)
	var outBlob windows.DataBlob
	if err := windows.CryptUnprotectData(
		&inBlob,
		nil,
		&entropyBlob,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&outBlob,
	); err != nil {
		return nil, err
	}
	defer func() {
		if outBlob.Data != nil && outBlob.Size > 0 {
			clearBytes(unsafe.Slice(outBlob.Data, outBlob.Size))
		}
		localFreeBlob(&outBlob)
	}()
	return dataBlobToBytes(&outBlob), nil
}

func bytesToDataBlob(b []byte) windows.DataBlob {
	if len(b) == 0 {
		return windows.DataBlob{}
	}
	return windows.DataBlob{
		Size: uint32(len(b)),
		Data: &b[0],
	}
}

func dataBlobToBytes(blob *windows.DataBlob) []byte {
	if blob == nil || blob.Data == nil || blob.Size == 0 {
		return nil
	}
	out := make([]byte, blob.Size)
	copy(out, unsafe.Slice(blob.Data, blob.Size))
	return out
}

func localFreeBlob(blob *windows.DataBlob) {
	if blob != nil && blob.Data != nil {
		_, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(blob.Data)))
		blob.Data = nil
		blob.Size = 0
	}
}

func clearBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
