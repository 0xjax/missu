//go:build !windows

package platform

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
)

// SetKeepAwake 在非 Windows 平台上为安全空操作。
func SetKeepAwake(enabled bool) error {
	_ = enabled
	return nil
}

// OpenExternalPlayer 尝试用 PATH 中的 mpv 或系统默认打开器打开媒体地址。
func OpenExternalPlayer(mediaURL string) error {
	return OpenExternalPlayerWithHeaders(mediaURL, "", "")
}

// OpenExternalPlayerWithHeaders 支持传递 Referer 与 User-Agent 给 mpv。
func OpenExternalPlayerWithHeaders(mediaURL, referer, userAgent string) error {
	trimmed := strings.TrimSpace(mediaURL)
	if trimmed == "" {
		return errors.New("platform/power: empty media URL")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("platform/power: invalid media URL %q", mediaURL)
	}
	if mpvPath, err := exec.LookPath("mpv"); err == nil && mpvPath != "" {
		args := []string{"--force-window=yes"}
		if r := strings.TrimSpace(referer); r != "" {
			args = append(args, "--referrer="+r)
		}
		if ua := strings.TrimSpace(userAgent); ua != "" {
			args = append(args, "--user-agent="+ua)
		}
		args = append(args, parsed.String())
		cmd := exec.Command(mpvPath, args...)
		if err := cmd.Start(); err == nil {
			go func() { _ = cmd.Wait() }()
			return nil
		}
	}
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	cmd := exec.Command(opener, parsed.String())
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
