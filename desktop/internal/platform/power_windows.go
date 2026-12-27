//go:build windows

package platform

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/sys/windows"
)

const (
	esContinuous      uintptr = 0x80000000
	esSystemRequired  uintptr = 0x00000001
	esDisplayRequired uintptr = 0x00000002
)

var (
	kernel32DLL             = windows.NewLazySystemDLL("kernel32.dll")
	procSetThreadExecState  = kernel32DLL.NewProc("SetThreadExecutionState")
	keepAwakeOnce           sync.Once
	keepAwakeReqCh          chan keepAwakeReq
)

type keepAwakeReq struct {
	enabled bool
	resp    chan error
}

func ensureKeepAwakeWorker() {
	keepAwakeOnce.Do(func() {
		keepAwakeReqCh = make(chan keepAwakeReq)
		// NOTE: SetThreadExecutionState 绑定在调用它的 OS 线程上；使用独立 LockOSThread
		// 协程保证跨 goroutine 调用 SetKeepAwake(true/false) 始终作用在同一系统线程。
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			for req := range keepAwakeReqCh {
				flags := esContinuous
				if req.enabled {
					flags |= esSystemRequired | esDisplayRequired
				}
				r1, _, callErr := procSetThreadExecState.Call(flags)
				if r1 == 0 {
					if callErr != nil && !errors.Is(callErr, windows.ERROR_SUCCESS) {
						req.resp <- fmt.Errorf("platform/power: SetThreadExecutionState: %w", callErr)
					} else {
						req.resp <- errors.New("platform/power: SetThreadExecutionState returned 0")
					}
				} else {
					req.resp <- nil
				}
			}
		}()
	})
}

// SetKeepAwake 控制是否阻止系统息屏与休眠（用于视频播放、沉浸式阅读器等场景）。
func SetKeepAwake(enabled bool) error {
	ensureKeepAwakeWorker()
	resp := make(chan error, 1)
	keepAwakeReqCh <- keepAwakeReq{enabled: enabled, resp: resp}
	return <-resp
}

// OpenExternalPlayer 使用外部播放器打开媒体地址（主要用于 H.265/HEVC 硬解回退）。
// 优先检测 PATH 中的 mpv；若未安装 mpv，则交由系统默认关联程序（ShellExecuteW）打开。
func OpenExternalPlayer(mediaURL string) error {
	return OpenExternalPlayerWithHeaders(mediaURL, "", "")
}

// OpenExternalPlayerWithHeaders 在 OpenExternalPlayer 基础上支持向 mpv 传递 Referer 与 User-Agent。
func OpenExternalPlayerWithHeaders(mediaURL, referer, userAgent string) error {
	cleaned, err := validateExternalMediaURL(mediaURL)
	if err != nil {
		return err
	}

	if mpvPath, err := lookPathMPV(); err == nil && mpvPath != "" {
		args := make([]string, 0, 4)
		args = append(args, "--force-window=yes")
		if r := strings.TrimSpace(referer); r != "" {
			args = append(args, "--referrer="+r)
		}
		if ua := strings.TrimSpace(userAgent); ua != "" {
			args = append(args, "--user-agent="+ua)
		}
		args = append(args, cleaned)
		cmd := exec.Command(mpvPath, args...)
		if startErr := cmd.Start(); startErr == nil {
			go func() { _ = cmd.Wait() }()
			return nil
		}
	}

	verbPtr, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	targetPtr, err := windows.UTF16PtrFromString(cleaned)
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verbPtr, targetPtr, nil, nil, windows.SW_SHOWNORMAL); err != nil {
		return fmt.Errorf("platform/power: open external player: %w", err)
	}
	return nil
}

func lookPathMPV() (string, error) {
	if p, err := exec.LookPath("mpv"); err == nil {
		return p, nil
	}
	return exec.LookPath("mpv.exe")
}

func validateExternalMediaURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("platform/power: empty media URL")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("platform/power: invalid media URL: %w", err)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("platform/power: unsupported media URL scheme %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return "", errors.New("platform/power: media URL missing host")
	}
	return parsed.String(), nil
}
