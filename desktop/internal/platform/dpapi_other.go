//go:build !windows

package platform

import "app.missu/core/pkg/contract"

// DPAPICredentialsProvider 在非 Windows 平台上仅作为编译占位。
type DPAPICredentialsProvider struct {
	path string
}

// NewDPAPICredentialsProvider 构造非 Windows 平台的占位凭据提供器。
func NewDPAPICredentialsProvider(filePath string) *DPAPICredentialsProvider {
	return &DPAPICredentialsProvider{path: filePath}
}

// NewCredentialsProvider 返回非 Windows 平台的占位凭据提供器。
func NewCredentialsProvider(paths *Paths) contract.CredentialsProvider {
	if paths == nil {
		paths = Resolve()
	}
	return NewDPAPICredentialsProvider(paths.CredentialsPath())
}

func (p *DPAPICredentialsProvider) Path() string { return p.path }

func (p *DPAPICredentialsProvider) Load() (*contract.Credentials, error) {
	return nil, &contract.APIError{Code: contract.ErrUnsupported, Detail: "DPAPI is only supported on Windows"}
}

func (p *DPAPICredentialsProvider) Save(contract.Credentials) error {
	return &contract.APIError{Code: contract.ErrUnsupported, Detail: "DPAPI is only supported on Windows"}
}

func (p *DPAPICredentialsProvider) Clear() error {
	return &contract.APIError{Code: contract.ErrUnsupported, Detail: "DPAPI is only supported on Windows"}
}
