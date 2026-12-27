package platform

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	// AppDirName 是本地应用数据根目录名（位于 %LOCALAPPDATA%\Missu）。
	AppDirName = "Missu"

	// LiteratureCoreDBName 是内置核心诗文 SQLite 文件名。
	LiteratureCoreDBName = "literature-core.db"

	// ArticlesJSONName 是首页公开文章内置 JSON 文件名。
	ArticlesJSONName = "articles.json"

	// CredentialsFileName 是 Windows DPAPI 加密凭据文件名。
	CredentialsFileName = "credentials.dpapi"
)

// Paths 管理桌面端运行时目录（data/cache/logs）以及内置静态资产定位。
type Paths struct {
	baseDir string
	exeDir  string
	cwd     string
}

// Resolve 按当前环境变量、可执行文件位置与工作目录解析 Missu 桌面端路径。
func Resolve() *Paths {
	baseDir := resolveBaseDir()
	exeDir := ""
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		exeDir = filepath.Dir(exePath)
	}
	cwd, _ := os.Getwd()
	return NewPaths(baseDir, exeDir, cwd)
}

// NewPaths 使用显式根目录、可执行文件目录与当前工作目录构造 Paths（便于单测隔离）。
func NewPaths(baseDir, exeDir, cwd string) *Paths {
	base := cleanDir(baseDir)
	if base == "" {
		base = "."
	}
	return &Paths{
		baseDir: base,
		exeDir:  cleanDir(exeDir),
		cwd:     cleanDir(cwd),
	}
}

func resolveBaseDir() string {
	if envDir := strings.TrimSpace(os.Getenv("MISSU_DATA_DIR")); envDir != "" {
		return filepath.Clean(envDir)
	}
	if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
		return filepath.Join(filepath.Clean(localAppData), AppDirName)
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" {
		return filepath.Join(filepath.Clean(cfgDir), AppDirName)
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && strings.TrimSpace(cacheDir) != "" {
		return filepath.Join(filepath.Clean(cacheDir), AppDirName)
	}
	return filepath.Join(".", ".missu")
}

func cleanDir(dir string) string {
	d := strings.TrimSpace(dir)
	if d == "" {
		return ""
	}
	return filepath.Clean(d)
}

// BaseDir 返回应用本地根目录（如 %LOCALAPPDATA%\Missu）。
func (p *Paths) BaseDir() string { return p.baseDir }

// DataDir 返回持久化数据目录（%LOCALAPPDATA%\Missu\data）。
func (p *Paths) DataDir() string { return filepath.Join(p.baseDir, "data") }

// CacheDir 返回缓存目录（%LOCALAPPDATA%\Missu\cache）。
func (p *Paths) CacheDir() string { return filepath.Join(p.baseDir, "cache") }

// LogsDir 返回日志目录（%LOCALAPPDATA%\Missu\logs）。
func (p *Paths) LogsDir() string { return filepath.Join(p.baseDir, "logs") }

// CredentialsPath 返回 DPAPI 凭据密文文件路径。
func (p *Paths) CredentialsPath() string {
	return filepath.Join(p.DataDir(), CredentialsFileName)
}

// GDriveTokenPath 返回 Google Drive OAuth DPAPI 令牌密文文件路径。
func (p *Paths) GDriveTokenPath() string {
	return filepath.Join(p.DataDir(), "gdrive-token.dpapi")
}

// SettingsPath 返回桌面端本地设置 JSON 路径。
func (p *Paths) SettingsPath() string {
	return filepath.Join(p.DataDir(), "settings.json")
}

// StorePath 返回位于 data/ 目录下的持久化文件路径。
func (p *Paths) StorePath(name string) string {
	return filepath.Join(p.DataDir(), name)
}

// LiteratureFullDBPath 返回用户主动下载的完整诗文库 SQLite 路径。
func (p *Paths) LiteratureFullDBPath() string {
	return filepath.Join(p.DataDir(), "literature-full.db")
}

// EnsureDirs 创建 data/、cache/、logs/ 三个运行目录。
func (p *Paths) EnsureDirs() error {
	for _, dir := range []string{p.DataDir(), p.CacheDir(), p.LogsDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// LiteratureCoreDBPath 按优先级定位内置核心诗文库（literature-core.db）。
func (p *Paths) LiteratureCoreDBPath() (string, bool) {
	return p.ResolveAsset(LiteratureCoreDBName)
}

// ArticlesJSONPath 按优先级定位首页内置公开文章库（articles.json）。
func (p *Paths) ArticlesJSONPath() (string, bool) {
	return p.ResolveAsset(ArticlesJSONName)
}

// ResolveAsset 按三级顺序定位静态数据资产：
//  1. 可执行文件同级 data/<filename>（发行包/便携部署优先）
//  2. %LOCALAPPDATA%\Missu\data\<filename>（用户本地安装目录）
//  3. 开发仓库回退路径 app/src/main/assets/<filename>（避免 go run . 复制 73MB 诗文库）
func (p *Paths) ResolveAsset(filename string) (string, bool) {
	name := strings.TrimSpace(filename)
	if name == "" {
		return "", false
	}

	candidates := make([]string, 0, 8)
	if p.exeDir != "" {
		candidates = append(candidates, filepath.Join(p.exeDir, "data", name))
	}
	candidates = append(candidates, filepath.Join(p.DataDir(), name))

	// NOTE: 开发期执行 `go run .`（cwd 通常为 D:\missu\desktop 或仓库根 D:\missu），
	// 向上最多回溯 4 层查找 `app/src/main/assets/<filename>`，直接复用 Android 资产而不重复拷贝。
	for _, start := range []string{p.cwd, p.exeDir} {
		if start == "" {
			continue
		}
		cur := start
		for range 5 {
			candidates = append(candidates, filepath.Join(cur, "app", "src", "main", "assets", name))
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
	}

	seen := make(map[string]struct{}, len(candidates))
	for _, cand := range candidates {
		cleaned := filepath.Clean(cand)
		if _, dup := seen[cleaned]; dup {
			continue
		}
		seen[cleaned] = struct{}{}
		if fileExists(cleaned) {
			return cleaned, true
		}
	}
	return "", false
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
