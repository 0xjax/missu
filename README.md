# missu

Missu 的跨端原生实现，面向 **Android**（Kotlin + Jetpack Compose）与 **Windows x64**（纯 Go + MyGo GPU 原生桌面端），两端共用同一套纯 Go 共享核心（`core-go/`）。
Expo / React Native 旧实现已归档到 [`legacy/expo/`](legacy/expo/)，仅作参照与设计规格，不再构建运行。

## 快速开始

```powershell
# Android（先按需编译 Go 核心，再通过 Android CLI 构建）
.\scripts\build-go-core.ps1         # 编译 16KB 对齐 libmissucore.so（arm64-v8a + x86_64；-Release 仅 arm64-v8a）
.\scripts\build.ps1 check           # app 测试 + lint + debug 构建
.\scripts\build.ps1 run             # 构建并启动到 Android 17.2 x86_64 模拟器（ANDROID_SERIAL 可指定真机）
.\scripts\build.ps1 release         # R8 + 资源压缩，归档到 .local/releases
.\scripts\build.ps1 preview         # 渲染 Compose Preview 到 .local/previews

# Windows x64 桌面端（纯 Go 1.27，CGO_ENABLED=0）
.\scripts\build-desktop.ps1         # 构建 .local/desktop/Missu.exe 并同步静态资产
.\scripts\build-desktop.ps1 check   # core-go 与 desktop 的 go vet / mygo vet / go test
.\scripts\build-desktop.ps1 -Install # 安装到 %LOCALAPPDATA%\Programs\Missu
```

首次或换机器时的工具链配置、版本矩阵、环境清单与已知构建坑，见 [`docs/android-native.md`](docs/android-native.md)。

## 目录

```
core-go/              纯 Go 1.27 共享核心：30 线上源、uTLS + CookieJar、本地回环 HTTP/媒体代理、零 CGO SQLite+FTS5、局域网 TLS 1.3 双向同步
bridge-android/       Android JNI 桥接：将 core-go/ 编译为 16KB 对齐 libmissucore.so 嵌入 :app
app/                  Android 应用模块（Kotlin + Jetpack Compose）→ 交付包 app.missu
desktop/              Windows x64 原生桌面端（Pure Go + MyGo Direct3D 11 / Mica）→ 交付 Missu.exe
baselineprofile/      独立启动 Profile 生成器（仅测试，不进入交付 APK）
journeys/             Android CLI Journey 关键路径用例
content/literature/   诗文可读内容源（原文、注释、意译、赏析与多语言元数据）
content/articles/     首页公开文章终稿与校验生成脚本
scripts/              Android / Go 核心 / 桌面端构建脚本，以及色板 / i18n / 诗文 / 文章生成脚本
gradle/libs.versions.toml      Android 依赖与插件版本唯一来源

legacy/expo/          归档：Expo SDK 58 的 React Native 实现（参照实现 + 设计规格，不构建）
DESIGN.md             设计语言、控件规格与体验约束
AGENTS.md             仓库规则（命令、依赖策略、验证方式）
docs/android-native.md        构建说明、版本矩阵、环境清单、已知坑
docs/android-debugging.md     真机调试：无线 ADB、截图、日志、ACL 排查
```

## 工具链

| 件 | 位置 / 版本 |
|---|---|
| Go / MyGo | Go 1.27.4（`core-go/`、`bridge-android/`、`desktop/` 共用）；MyGo `v1.0.0-beta.16` |
| Android CLI | `%USERPROFILE%\AppData\AndroidCLI\android.exe`（已加入用户 PATH；配置 `%USERPROFILE%\.androidrc`） |
| Android SDK & NDK | `D:\Android\Sdk`（编译 API 37.1 + Build-Tools 36 + Platform-Tools + NDK `27.3.13750724`） |
| Android Emulator | `medium_phone`：Android 17.2（API 37.2）、x86_64、16 KB 页大小 |
| JDK | `D:\Android\jdk-21`（Temurin 21，免安装；不依赖 Android Studio） |
| Gradle | wrapper 9.6.0（发行包走腾讯镜像） |

## 现状

当前版本 **4.0.0-beta.1**（`versionCode = 12`）：

- **双端统一共享核心**：30 个线上内容源、uTLS 指纹网络、Cookie 持久化、统一媒体代理（Referer、图块还原、解密、4096px 竖切、HLS 重写）与离线诗文 / 文章 / ECDICT 词典收敛至纯 Go `core-go/`；Android 与 Windows 桌面端共享同一套业务能力与色板/四语文案源
- **克制的三级架构**：一级导航固定为首页 / 探索 / 我的（宽屏与桌面端切为左侧可折叠导航轨 + 主从双栏）；首页仅呈现安静导语、压力出口、内置指南、公开文章与本地使用概览；「探索」安静收纳小说 / 漫画 / 诗文与影视 / 番剧 / 纪录与公开课入口，底部独立分隔成人影片；「我的」统一承载收藏、历史、使用统计与全局设置
- **局域网直连双向同步与离线备份**：零账号、零云盘配置，同一 Wi-Fi 或手机热点下经标准 mDNS 发现与 TLS 1.3 一次配对持久信任直连同步，支持按时间线无冲突合并、自动删除墓碑、设备专属参数隔离与 3 项同步范围开关
- **独立数据与主题体系**：完整诗文数据包按 `literature-pack.json` 的 `databaseVersion` 独立挂载至 `literature-v<N>` Release，与 App 版号解耦；「折境 · Luminous Ascent」全矢量自适应图标 + 五套 OKLCH M3E 主题色 + 四套界面语言

UI 在 Android 端采用 Material 3 Expressive（`material3 1.5.0-rc01`），在 Windows 端采用纯 Go MyGo 原生 GPU 渲染，设计口径见 [`DESIGN.md`](DESIGN.md)。

## 归档实现怎么用

`legacy/expo/` 仅用于对照历史行为与设计规格，不再构建或作为交付路径。
