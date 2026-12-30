# missu

| 目录 | 状态 | 说明 |
|---|---|---|
| `core-go/` | **现役 / 共享后端** | 纯 Go 1.27 共享核心：29 个线上内容源、`uTLS` + `DiskCookieJar` + `ChallengeCoordinator`、本地回环 HTTP（`127.0.0.1:0` + `X-Missu-Token`）与媒体代理、零 CGO SQLite+FTS5 诗文/文章/离线 ECDICT/`user.db` |
| `app/` + `bridge-android/` | **现役 / Android** | Kotlin + Jetpack Compose（Gradle 根 = 仓库根）；`bridge-android/` 将 `core-go/` 编译为 16KB 对齐 `libmissucore.so` 嵌入 `:app` |
| `desktop/` | **现役 / Windows x64** | 纯 Go 1.27（`CGO_ENABLED=0`）+ MyGo（`v1.0.0-beta.16`）GPU 原生桌面端（Direct3D 11 / Mica / 按需 `ui.WebView`） |
| `legacy/expo/` | **legacy** | Expo SDK 58 参照实现与设计规格；不构建、不运行，需要对照时先 `bun install` |

Android 交付包名 `app.missu`，应用名 `Missu`；Windows x64 桌面端输出 `Missu.exe`（仅交付 Android 与 Windows x64，不做 iOS/Web）。设计语言见 `DESIGN.md`，构建与调试见 `docs/`。

## 命令

```powershell
# Android
.\scripts\build.ps1              # Android CLI 构建 debug APK
.\scripts\build.ps1 install      # 构建 + 装到设备
.\scripts\build.ps1 run          # 构建 + 装机 + 启动
.\scripts\build.ps1 release      # R8 + 资源压缩，归档到 .local/releases，沿用 debug 签名
.\scripts\build.ps1 check        # app 测试 + lint + debug 构建
.\scripts\build.ps1 emulator     # 按模板创建/启动 Android 17.2 x86_64 模拟器
.\scripts\build.ps1 preview      # 常驻渲染 Compose Preview 到 .local/previews
.\scripts\build.ps1 analyze      # 构建并分析 debug APK
.\scripts\build.ps1 analyze-release # 构建并分析 release APK
.\scripts\build-go-core.ps1      # 编译 libmissucore.so（arm64-v8a + x86_64，-Release 仅 arm64-v8a）

# Windows x64 Desktop
.\scripts\build-desktop.ps1          # 构建 .local/desktop/Missu.exe 并同步静态资产（同 build）
.\scripts\build-desktop.ps1 dev      # MYGO_DEV=1 本地热运行
.\scripts\build-desktop.ps1 check    # core-go 与 desktop 的 go vet / mygo vet / go test
.\scripts\build-desktop.ps1 selftest # 按需构建并执行 Missu.exe --self-test
.\scripts\build-desktop.ps1 -Install # 安装 Medium-IL 二进制到 %LOCALAPPDATA%\Programs\Missu（可配 -Shortcut / -Run）
```

`scripts/build.ps1` 经独立 Android CLI（`android`）调用 Gradle，自动配置 JDK（`D:\Android\jdk-*` 取最高版本）与 `ANDROID_HOME=D:\Android\Sdk`；`scripts/build-go-core.ps1` 使用全局 `D:\Android\Sdk\ndk\27.3.13750724`（经 `android sdk install` 安装，无 Low-IL/SAC 冲突）。`ANDROID_USER_HOME` 不得指向 Low IL 工作区。自动化采集输出加 `MISSU_NO_DAEMON=1`。Gradle wrapper 9.6.0；Android Studio 不是构建依赖。所有 `scripts/*.ps1` 须保存为 UTF-8 带 BOM（`EF BB BF`）。

## 开发流程

- 业务模块：共享取数、解析、模型、媒体代理与离线数据统一收敛至纯 Go `core-go/`（替代原 Kotlin JVM `:core`、`Jsoup` 与 Android 三枚图片拦截器）；`bridge-android/` 编译 16KB 页对齐（`-Wl,-z,max-page-size=16384`）`libmissucore.so` 供 Android `:app` 嵌入，`:app` 保留精简 Kotlin 接口/DTO、`GoCoreNative` / `GoCoreManager` / `GoProxyImageInterceptor` 与 UI/平台适配（`network_security_config.xml` 仅对 `127.0.0.1` 放行明文回环，JNI 入口固定于 `proguard-rules.pro`）；`desktop/` 直接引用 `core-go/`。两端一级导航固定为首页 / 探索 / 我的（Android Medium 及以上宽屏/折叠屏展开态切为左侧 M3E `WideNavigationRail`，桌面端为左侧可折叠 `NavigationRail`，并在首页、我的、诗文、视频与小说/漫画详情启用主从双栏、网格按可用视口自适应列数）；「探索」整合呈现安静无封面的阅读（小说 / 漫画 / 诗文）与影片（影视剧集 / 番剧动画 / 纪录与公开课，底部独立分隔成人影片）入口，主动点入推入独立全屏二级多源浏览页（顶栏下拉切源 + 随滚单行 L4 主分类/目录条 + Tune 细粒度筛选），不预拉封面，新增源不得增加一级导航项；收藏与历史由我的统一承载，内容页保留对应内容库快捷入口。29 个线上内容源统一在 `core-go/pkg/sources/` 实现（MissAV + 12 影片 + 9 漫画 + 7 小说），小说首批七源固定为搬山人 / cool18 / Asura Novels / 爱下电子书 / 全本小说 qb5 / 小说狂人 / 52书库；影片多源共用 `core-go/pkg/contract` 模型（MissAV 保留专属目录、账号与片单扩展）；跨源作品不得合并。`:baselineprofile` 仅生成启动 Profile，不进交付 APK。
- 修改后先按受影响端构建：改动 `core-go/` 且涉及 Android 先执行 `build-go-core.ps1` 再执行 `build.ps1`；涉及桌面端时，无 `Missu.exe` 进程占用则直接 `build-desktop.ps1 -Install`（无需询问，不得自动 `-Run`），占用时仅执行 `build-desktop.ps1` 并提示。Android 未指定安装目标时，构建后询问模拟器还是手机，禁止自动启动模拟器；明确目标后再 `install/run`（真机设 `ANDROID_SERIAL`），装机后交用户验收；未经明确要求，禁止运行测试、`check`、`selftest` 或自动化实测。
- `check` 与提交解耦：仅在用户要求完整验证或发布前执行一次；普通 UI 调整、局部修复和连续修正不执行。
- 未经用户明确要求，构建装机后**禁止点击、截屏、dump UI 或抓日志**。用户指定的 `journeys/*.xml` 验证按 `android-cli` 技能逐步执行，不改写成坐标脚本。
- Windows 桌面端 UI 视觉自审一律走 `ui.NewTester` + `(*ui.Tester).Image()` 纯进程内离屏光栅化渲染（零系统窗口、零端口监听、零工作区外临时文件）；**未经用户明确同意，禁止拉起真实桌面窗口或通过 `mygo-automation` 抢占用户桌面**。桌面端不默认驻留系统托盘，关闭主窗口即退出。
- 观感缺陷先量化并定位到窗口底色 / 转场 / 状态机 / 组合生命周期；同层连续两次调参仍复现 → 换层排查。
- 真机纯操作长链路交给用户；需要读屏判断的操作才由 agent 明确驱动。调试细节见 `docs/android-debugging.md`。
- `adb devices` 无条目 → 先查 `adb mdns services`；不得据此声称设备离线或无线调试未开启。发现服务后按当前广播地址连接，禁止复用旧端口。
- adb 的 `%TEMP%\adb.log` 拒写 → 预建文件并 `icacls <file> /setintegritylevel L`，不要覆盖 `TMP/TEMP`。

## 真机权限边界

无线 adb 默认禁止，仅放行：

- `build.ps1 install/run`；启动/停止本应用；本应用内的 `android input` / `adb shell input` 与留在本应用的 `keyevent`；只读 `android screen/layout` / `screencap` / `uiautomator` / `dumpsys` / `logcat`（尽量 `--pid`）。
- 操作前 `dumpsys window | grep mCurrentFocus` 必须指向 `app.missu`；误落别处可直接启动本应用返回。
- 其他操作先说明目的与恢复方式：系统设置、`cmd`、指向别处的 `pm/am`、`pm clear` / `uninstall`、HOME/RECENTS/POWER、系统弹窗、桌面、通知栏。
- 解锁、授权、连网、点系统弹窗交给用户。禁止 `reboot`、`fastboot`、`su`、`pm disable-user`、分区或格式化。

## 工程约束

- 默认首页只呈现非露骨、有实际价值的内容；禁止用成人封面、热度或连续刺激争夺默认注意力。
- 成人内容入口必须清晰且由用户主动触发；禁止暗中限制、羞辱或制造罪恶感。
- 禁止惩罚性障碍、观看/自控力评分和强迫打卡；提醒、专注功能须可选。
- 新内容、推荐和增长功能不得绕开以上原则；实现细节只记 `DESIGN.md`。
- UI：Android 使用 **Material 3 Expressive + 自己的 Compose**，不引第三方 UI 组件库；行为不可配置的组件宁自绘或换库。Windows x64 桌面端使用纯 Go `github.com/egoist/mygo v1.0.0-beta.16`（`CGO_ENABLED=0`、Direct3D 11），按需嵌入 `ui.WebView` 仅用于离线 `hls.js` 播放与人机验证。
- Android API/工具用法先用 `android docs search/fetch`；性能与 R8 分析分别使用项目级 `jetpack-compose-performance` / `r8-analyzer` 技能。
- M3E 选型先查 `.agents/skills/md3e`；当前 material3 `1.5.0-rc01`，不用 `SegmentedButton` / `NavigationBar` / `Medium|LargeTopAppBar`。图标统一 `material-icons-extended` Outlined（桌面端同步内置 66 枚 Material Icons SVG），仅明确状态语义用 Filled，不自绘或混入其他图标源。
- 不做无实测需求的状态管理、查询缓存、绘图库或抽象；优先简单实现，不顺手改相邻代码。
- 版本与插件坐标统一在 `gradle/libs.versions.toml`（Go 依赖在各模块 `go.mod`）；Android 端 `AppDependencies` 共享 OkHttp 承担本地回环、Media3 与 Coil 传输，站点 `uTLS` 取数、Cookie 持久化与统一媒体代理（`/proxy/image`、`/proxy/image-meta`、`/proxy/media`：Referer、Asura 图块还原、搬山人 AES-128-CBC、4096px 竖切、HLS 重写）集中在 `core-go/`。
- 色板（`bun run theme:build`）与四语文案（`bun run i18n:build`）由单一源同步生成 Android（`Palettes.kt`）与桌面端（`palettes_gen.go` / `locales_gen.go`），不得手改生成产物。
- 诗文精读与补充源在 `content/literature/`；语料变更执行 `bun run literature:import`，内容变更执行 `bun run literature:build`。构建同时生成内置 `literature-core.db` 与 Release 附件 `literature-full.db.gz` / `literature-manifest.json`。不得手改数据库、`literature-pack.json` / `manifest.json` 或把正文迁回界面资源。
- 首页公开文章终稿在 `content/articles/sources/`，变更后执行 `bun run articles:build`，不得手改生成的 `articles.json` 与 `manifest.json`。私人笔记目录只能作为人工改写素材，禁止遍历、复制、提交或作为构建输入；具体事件、第三人私密内容及带 `protected` 标记的原稿不得直接收录。公开稿须独立重写并人工脱敏复核，不保留原文件名、日期、Frontmatter、双链、附件、原始路径或外链；自动扫描不能代替审阅，完整边界见 `content/articles/README.md`。
- Android 播放画面和进度状态优先 Media3 Compose 原生 API，控件外观与手势按 `DESIGN.md` 自绘；桌面端播放由按需 `ui.WebView` 载入离线 `hls.js` 经本地媒体代理流式播放。
- 仅适配 Android 与 Windows x64；注释用中文，提交信息用英文 Conventional Commits；注释标签只用 `CRITICAL` / `WARNING` / `TODO` / `NOTE`。
- 浮点比较、累计或链式计算前先按业务精度舍入，禁止原始 `==`。
- 界面文案走 `app/src/main/res/values/strings.xml` 及三个翻译目录，修改后执行 `bun run i18n:build` 同步桌面端；`core-go/` 只放值与错误类型，Android ViewModel 存 `UiMessage`，不存拼好的字符串。
- Kotlin 包名 `app.missu`，源码在 `app/src/main/java/app/missu/`；Go 模块分别位于 `core-go/`、`bridge-android/`、`desktop/`。

## 站点取数

优先级：**站点 JSON 接口 → HTML 解析 → Blade 表单 POST**，不得跳级。

- 端点、参数与取值只能来自站点脚本/表单、legacy 请求构造或真实响应；无法确认就不实现。不得靠页面链接猜测前端脚本能力。
- 使用 HTML / 表单时：代码 `NOTE` 或 `WARNING` 写明无 JSON 接口及依据；真实结构 fixture（`core-go/testdata/fixtures/`）离线测试锁定；结论记入 `docs/android-native.md`「已知坑 · 站点契约」。
- 按“脆弱面 × 使用频率”决定是否实现，不因其他功能高效就引入解析。
- WebView 仅用于人机验证（桌面端另承载离线 `hls.js` 播放）：Android 根部 `ChallengeOverlayHost` 与系统 `CookieManager` 共享，桌面端 `webviewhost` 静默探针并在确认挑战时显形后同步回 `DiskCookieJar`，均在拿到 `cf_clearance` 后重试原请求；不做通用浏览或表单兜底。

## Git / Secrets / Tools

- 当前分支提交，不建 PR 或 worktree。单任务完成并按受影响端构建通过后，自动在当前分支执行本地 `git add` + `git commit`（不自动 `push`，后续验收若需调整继续追加新提交）；新任务开工改代码前若发现工作区存在上一任务的未提交改动，先提醒并确认是否先提交隔离。push、merge、rebase、reset、分支/标签删除及历史改写逐操作确认，force push / 历史改写必须明确精确命令与范围。不得把一个文件的改动拆进两个提交。
- 禁止读取 `.env*`、SSH 私钥等秘密文件；禁止在日志、注释、提交、工具输出或命令参数中暴露秘密。需要环境变量值时直接向用户索取。
- 内容搜索用 Grep，文件定位用 Glob，读写编辑用 Read / Edit / Write；长文件分批处理。
- `legacy/expo/` 不参与验证。结构变化后同步 `AGENTS.md` / `DESIGN.md` / `docs/android-native.md`。
- 升级 SDK / JDK 前按 `docs/android-native.md` 检查 Android CLI 与 Smart App Control 兼容性，并回写结论。
