# missu Native（纯 Go 共享核心 + Android Compose + Windows 桌面端）

`D:\missu` 下 Expo 版的原生重写与跨端演进。现役架构采用**单一纯 Go 共享后端（`core-go/`）**同时支撑 **Android 原生（`app/` + `bridge-android/`，Kotlin + Jetpack Compose）** 与 **Windows x64 原生桌面端（`desktop/`，Pure Go + MyGo）**。Expo 版不再构建 APK，仅作参照实现。

## 当前状态

- ✅ **纯 Go 共享后端（`core-go/`）**：已完整替代退役的 Kotlin JVM `:core` 模块（同步移除 `Jsoup` 与 Android 侧三枚 Kotlin 图片拦截器）。统一承载全部 30 个线上内容源（MissAV + 12 影片 + 10 漫画含 Comix VM 字节码静态解析 + 7 小说）、`uTLS` + `DiskCookieJar` + `ChallengeCoordinator`、本地回环 HTTP 服务（`127.0.0.1:0` + `X-Missu-Token`）与统一媒体代理（`/proxy/image`、`/proxy/image-meta`、`/proxy/media`：Referer、Asura 图块还原、搬山人 AES-128-CBC、4096px 竖切、HLS 重写）、零 CGO 的 SQLite+FTS5 诗文与 `PackManager`、公开文章、离线 ECDICT 词典、统一 `user.db`，以及全部 12 份真实结构 fixture（`core-go/testdata/fixtures/`）
- ✅ **Android JNI 桥接（`bridge-android/` + `app/`）**：`.\scripts\build-go-core.ps1` 使用全局 `D:\Android\Sdk\ndk\27.3.13750724`（经 `android sdk install` 干净安装，无 Low-IL/SAC 冲突）将 `core-go/` 编译为 16KB ELF 页对齐（`-Wl,-z,max-page-size=16384`）的 `libmissucore.so`（debug 含 `arm64-v8a` + `x86_64`，release 仅 `arm64-v8a`）。`:app` 保留精简 Kotlin DTO 与接口契约（`MissavApi` 等），嵌入 `GoCoreNative` / `GoCoreManager` / `GoProxyImageInterceptor`，`network_security_config.xml` 仅放行 `127.0.0.1` 明文回环，`proguard-rules.pro` 显式保留 JNI 入口与回调接口
- ✅ **Windows x64 原生桌面端（`desktop/`）**：纯 Go 1.27（`CGO_ENABLED=0`，`windows/amd64`）+ `github.com/egoist/mygo v1.0.0-beta.16` GPU 原生 UI（Direct3D 11、无标题栏 Mica、单实例锁、系统托盘、可折叠 `NavigationRail`、宽屏主从双栏、虚拟化 GridView/List、66 枚 Material Icons SVG、按需嵌入 `ui.WebView` 承担离线 `hls.js` 播放与静默探针 Cloudflare/WAF 验证、DPAPI 凭据、6 主题小说阅读器含离线 ECDICT 点词、3 模式 4096px 竖切漫画阅读器含 `ReleasePixelsWith` 显存回收）。通过 `.\scripts\build-desktop.ps1` 统一构建、安装、创建快捷方式、检查与自检；色板（`bun run theme:build`）与四语文案（`bun run i18n:build`）由单一源同步生成 Android 与桌面端产物
- ✅ 工程骨架可编译：`BUILD SUCCESSFUL`，产出 `app-debug.apk`（历史首版 25.6 MB，现含离线诗文库与 `libmissucore.so`）
- ✅ 工具链已收口：SDK/JDK 全局唯一，CMake/重复 SDK 已删（历史回收约 5.6 GB；2026-12 引入 Go JNI 桥接后通过 `android sdk install` 单独安装全局 NDK `27.3.13750724`）
- ✅ 数据层首块：`data/api` + `data/parse`，`getHome` 已用**真实抓取的首页**验证（4 个板块 / 56 条视频）
- ✅ **真机端到端**：vivo V2507A 上点按钮 → `getHome` 直接拿到 HTML 并解析出同样 4 板块 / 56 条（未触发人机验证）
- ✅ **首页 UI**：默认展示非露骨的探索首页，导语之后依次是压力出口、使用统计入口、一行三个等宽指南小卡与随机阅读卡；指南只保留图标和短标题，支持四种界面语言与离线完整阅读。导语由本地规则在冷启动时选择：4 个时间段为基础，近 7 天至少 3 个内容使用日且累计 30 分钟后参考内容构成，某类占比 60% 才进入对应文案，否则使用均衡回退；每情境 2 条人工翻译，同日同情境稳定，不联网、不评价或推断情绪。不请求站点首页、不展示成人封面，不重复提供「浏览影片」等底栏已有内容入口
- ✅ **公开文章集**：`content/articles/sources/` 只保存人工重写并复核的公开终稿，`bun run articles:build` 校验并生成内置 `articles.json` 与清单，运行时不访问私人目录或网络。随机卡展示标题、分类和摘要，点击打开普通 M3E 阅读页；「换一篇」在当前进程内避开近期项，全部看过后重置候选，不保存敏感文章阅读历史。具体事件、第三人私密内容与受保护原稿不直接收录，完整脱敏边界见 `content/articles/README.md`
- ✅ **使用统计**：首页轻量卡片展示今日总时长与近 7 天日均；二级页将今日总览与内容构成合并为一卡，以饼图 + 分类时长图例展示，分类使用独立明暗图表色板（影片蓝、小说青绿、漫画金），不再依赖容易碰撞的主题 `secondary/tertiary`；7/30 天柱状趋势可切换内容范围，范围选择使用透明中性文字下拉，不常驻 tonal 容器色，仅展开时文字与折角使用 `primary`；可确认清空。`ProcessLifecycleOwner` 前后台结算 + 每分钟检查点，路由变化先结算旧类别；按实际页面归属记录诗文 / 小说 / 影片 / 漫画 / 其他，首页、指南、设置、旧版按天总时长及此前未分类记录统一并入其他。按本地日期 × 类别在 `SharedPreferences` 保留最近 90 天，只计 Missu 前台时间，后台播放不计入，数据不上传，也不需要系统使用情况权限；不提供内容评价、评分、打卡或强制限制
- ✅ **详情 + 播放**：点卡片进详情（标题/时长/8 行信息/简介），ExoPlayer 播 HLS；已验证真机出画面
- ✅ **搜索**：关键词搜索 + 排序 / 过滤 + 分页（「加载更多」实测 12 → 24 条），结果网格与完整列表共用 `VideoGridCard` 与口径行；详情页番号可点击，复用 `SearchHost` 打开对应二级搜索页，返回详情
- ✅ **收藏**：详情页收藏/取消收藏，状态来自 `/api/items/{id}/view`；**实测**删掉会话后点收藏会先自动重登再重试（`/api/items/{id}/save` 401 → `withAuthRetry`）
- ✅ **收藏列表**：`/saved` 分页网格；**实测**游客态会被误报成「空收藏」，现用 `reloginWithRemembered()` 确认会话后重取
- ✅ **播放器控件**：**整套自绘**（不再用 media3 `PlayerDefaults`）——设置 / 播放暂停 / 时间胶囊 / YouTube 式进度条 / 全屏，全部黑底白图标圆底；点画面切换显隐，自动播放开启时初始隐藏、关闭时初始显示，播放中 3 秒自动隐藏；双击左右两侧 ∓10 秒；上滑进全屏、下滑退出（跟手）；设置是两级抽屉（倍速 + 画面：适应/填充）
- ✅ **设置 + 内容语言**：7 种语言（繁體/简体/英/日/韩/马来/泰），写进站点路径段；界面与内置指南使用英 / 简 / 繁 / 日四份资源，站点内容语言切换后保持到下次请求与重启
- ✅ **观看 / 列表历史**：本地存观看进度（每 5 秒 + 退出时上报），视频可续播；影片库分「收藏 / 视频 / 列表 / 片单」四个平级页签，列表按完整查询口径去重，另存最近 20 条，可分别清空。列表记录可本地置顶，置顶项排在最前、不被最近记录上限挤出，不影响首页请求
- ✅ **片单成员管理**：详情页「片单」底部面板，勾选即写入 `/api/playlists/add|remove`；重开面板读回服务端状态（实测 false → true → 重启后仍 true）
- ✅ **列表页**：`MissavApi.getVideos(path, page)` 通用列表 + 分页；详情页信息行里带路径的值（女优/类型/厂商…）可点，跳到对应列表（实测点「RARA」进入其作品页）；用户排序 / 过滤按列表类别持久化，女优、类型、厂商各自整类共享
- ✅ **视频单列/双列**：设置页全局切换，首页、热门、搜索、收藏、历史与片单共用 `LocalVideoListColumns`；只重组布局，不重取数据，偏好持久化
- ✅ **价值导向首页**：不禁止或羞辱成人内容选择，用本地短篇指南提供另一种默认入口；压力出口二级页提供身体放松、离开环境、联系他人与阅读四种选择，不拦截观看、不保存选择或行为。不加入观看评分、强制暂停或提醒，指南正文为应用资源，离线可读且无需新增内容接口
- ✅ **连续使用提醒**：默认关闭，可在影片内容库顶栏齿轮选择 15 / 25 / 45 / 60 分钟；默认仅统计「成人影片」流程的前台连续使用（不干扰影视、番剧、纪录片与公开课），离开或后台暂停，连续离开 15 分钟重置。提醒复用首页导语，提供回到首页、延后和本次不再提醒，不强制暂停、不评分、不打卡
- ✅ **三页签底部导航与探索整合入口页**：底部一级页签收敛为 `首页 / 探索 / 我的` 三项（312dp 上限圆角悬浮液态玻璃胶囊，220ms `EaseInOut` 原地交叉淡切）。「探索」（`ExploreScreen`）合并原阅读与影片两个静态大厅，保持 0 网络请求、无封面刺激与恒定位置：上方以 2+1 Bento 呈现阅读（小说 / 漫画带源数微标 + 诗文离线宽卡），中段以 `GroupSurface` 呈现公开影片（影视剧集 / 番剧动画 / 纪录与公开课），底部留白独立分隔中性克制的成人影片入口。任一入口点击推入独立全屏二级多源浏览页（顶栏左侧返回 + 源站下拉，L4 `CategoryFilterBar` 通过 `ScrollableCategoryHost` 置于 `PageStateTransition` 之外避免切态闪烁，随正文自然滚出视口，次级筛选留驻 `Tune`）。`:core` 新增 `core/data/video` 多源契约（暴风 / 量子 / 非凡 / 360 影视剧集、魔都 / 360 番剧动画、央视纪录与科教 / 精选纪录片 / NASA 地球与深空 / TED Talks GraphQL / Internet Archive 纪录与公开课、MissAV / Hanime1 成人影片），支持当前定位内多源聚合搜索、多集选集、按源持久化浏览筛选、按源传递 Referer、多画质切换（保留当前进度）、与 MissAV 共用 `VideoPlayerHero` 首帧衔接/手势全屏/固定决策区（含 ±1/±10 分钟调节与本地收藏 `VideoFavoriteStore`）、详情页可点击标签二级搜索与 `(sourceId, id)` 观看历史续播（含真实总时长与进度条），影片库设置中 MissAV 账号明确标注为源站专属；阅读同步补齐搬山人（默认热门即呈现真实分类）、Asura Novels、52书库、全本 qb5、小说狂人及拷贝漫画、卡拉漫画、Asura Scans、顶漫画、ManhwaDen、诗文的 L4 分类浏览
- ✅ **底部导航 + 阅读子页签 + 影片 + 我的**：`首页 / 阅读 / 影片 / 我的` 四个一级页签；阅读内部为小说 / 漫画 / 诗文，记住上次子页签、支持横滑并复用各内容页状态。新增源只进入对应源站选择，不增加底部页签；我的统一承载收藏、历史、使用统计和设置。底栏为 60dp 圆角悬浮液态玻璃，左右 16dp、底部 8dp 并避让手势区，采样真实页签内容，各滚动列表保留对应底部留白；从导航栏上沿之外 8dp 到底缘有与顶部镜像的渐隐保护层；选中指示器覆盖图标与文字，四个页签共享一块 48dp 高胶囊，底栏选中块使用 72% 不透明度的 `secondaryContainer`，选中图标使用同组 Filled 字形、未选中使用 Outlined；诗文选中态校正 `Filled.AutoStories` 外框，未选中态以书页顶端为锚点将 Outlined 纵向拉高 8%，按实际渲染像素对齐两种状态，其余三个导航图标保持原始矢量；漫画 `MenuBook` 两种字形同路径，因此切换不改变外观；选中图标与文字使用配套的 `onSecondaryContainer`，不再直接调和 `primary` 透明度，也不独立折射背景；按下放大至 1.06 倍，点击时在项间弹簧滑动并轻微拉伸，从当前项横向拖动可跟手形变，松手吸附最近项，取消回到原项，不叠加其他选中色块或整项点击变亮；再次点击当前页签会把当前滚动内容平滑带回顶部。首页工具行不再显示 Missu 文字或品牌字形，也不保留左侧占位，只在右侧放 52dp 设置圆形玻璃岛（48dp 按钮 + 四周各 2dp 玻璃内边距）；工具行、列表内容起点与渐隐层统一避让真实状态栏高度，直接进入全局设置；影片库顶栏的账号图标进入影片登录与资料页，未登录页不再承载设置入口。四个内容导航页均为搜索居左、`Tune` 与 48dp 内容库入口居右：影片库分「收藏 / 视频 / 列表 / 片单」，漫画记录与诗文记录都分「收藏 / 阅读历史」；漫画与诗文代码命名统一使用 `comic-library` / `literature` / `literature-library`。影片详情番号仍可直达对应搜索页
- ✅ **诗文阅读**：英语内容已弃用。诗文使用 Room + 独立 SQLite，规模与构成见 `content/literature/manifest.json`；FTS5 中文一元 / 二元索引支持篇名、作者与原文即时搜索，列表按 50 篇分页，不再显示固定价值说明；体裁筛选与收藏分属不同维度，搜索复用统一工具框形变。阅读历史记录最近打开的作品，收藏由本地稳定作品 ID 持久化。Debug / Release 默认内置 10011 篇核心库并离线预热；设置里可主动下载完整库，gzip 与解压数据库双重校验后整库切换，失败保留当前库，可删除完整库回退核心，收藏与历史不受影响。无打卡、评分或连续天数
- ✅ **小说七源与文字阅读**：「阅读 → 小说」子页签，源固定为搬山人 / cool18 / Asura Novels / 爱下电子书 / 全本小说 qb5 / 小说狂人 / 52书库。七源共用封面卡片、详情、目录与文字阅读器；两列 / 三列偏好严格复用漫画内容库齿轮规范，默认三列，主网格与阅读记录共用。真实封面加载中、缺失或失败时显示明确占位。阅读记录按源 + 作品 ID 保存最近章节和段落位置，最多 200 条。Asura 阅读器通过 `TextLayoutResult` 命中英文单词，非模态气泡展示 ML Kit 英译中结果；首次模型下载由用户确认，下载后离线翻译，不保存点词历史。Asura 只读免费连载 JSON 并过滤锁定章节；爱下电子书热门使用月榜 `/hot/month/`；qb5 使用武侠书库分页、带 `page` 的搜索与目录 JSONP；小说狂人使用武侠仙侠总榜 / 最新、搜索及完整目录；52书库使用男频 Top200 / 最新、全站分页搜索与任意作品分页正文，不锁书籍名单。小说收藏以源 + 作品 ID 保存最多 500 条，详情、阅读器、小说内容库与我的统一内容库共用；浏览/搜索筛选按真实站点能力展示。搜索支持当前源 / 全部源站，聚合页分源展示第一页、独立重试并查看全部，不跨源混排。站点契约与验证边界见「已知坑 · 站点契约」
- ✅ **女优筛选与排序**：身高 12 档 / 罩杯 A–Q / 年龄 6 档 / 出道年份（N 年以前），排序 `影片 / 出道`（实测 161–165cm 与按出道年排序都生效）
- ✅ **搜索历史**：影片与漫画分别保存成功搜索的关键词（各上限 20，重复置顶），空输入时展示为可点胶囊，可清空；漫画关键词跨源共用，不与阅读历史混合
- ✅ **我的片单**：`/playlists` 列表（名字 · 可见性 · 更新时间）+ 片单详情网格；真实页面 fixture 测试锁住解析规则
- ✅ **片单内移除影片（批量）**：右下角「整理」`ToggleFloatingActionButton` 进入多选 → M3E `HorizontalFloatingToolbar` 里「全选 / 移出 N 部」（连体 `ButtonGroup`），少见动作「取消选择 / 完成」放进 `AppBarRow` 溢出容器 → 二次确认 → 逐条 `DELETE /api/playlists/{片单id}/{影片id}`；实测 8→7 条且重进仍是 7 条（服务端生效），批量弹窗计数正确
- ✅ **我的片单操作**：`FloatingActionButtonMenu` 收纳「新建片单 / 刷新列表」，替代原来的顶栏「新建」按钮（M3E 里主操作用 FAB）
- ✅ **详情页动作条**：播放器正下方固定 `SplitButtonLayout`（收藏 / 片单）+ 可展开的 ±1/±10 分钟进度调节；动作与标题不随信息卡滚动
- ✅ **片单整理入口**：右下角 `ToggleFloatingActionButton`（编辑图标 ⇄ ×）；进整理模式后「取消选择 / 完成」走 `AppBarRow` 溢出容器（放不下自动收进菜单）
- ✅ **搜索栏**：`SearchBarState` + `ExpandedFullScreenSearchBar`，**就地展开**——影片导航页的 48×48dp `FilledTonalButton` 搜索按钮固定居左，`Tune` 与 48×48dp 内容库按钮固定居右；主选择项位于搜索右侧，全部控件同高、同圆角，默认透明；主选择项使用 `titleMedium`、`onSurface` 与 18dp 向下折角，展开时折角旋转 180°，文字与折角切为 `primary`，容器不变色；点击后由显式 `Animatable` 时间线驱动整个工具框从其真实位置扩展到全屏，提交与返回复用同一进度；使用 `defaultSpatialSpec` 弹簧并限制进度为 0…1，首帧继承工具框的圆角，展开容器沿用 `surfaceContainerHigh` 底色与轮廓；输入框按原生公式在工具框顶部与最终顶部间距之间插值，点击时冻结工具框边界，Dialog 不变暗背景且关闭窗口自身动画，展开态始终提供返回按钮；提交后同屏显示结果，结果页支持排序与过滤，所有视频搜索通过 `ListQueryStore` 的 `/search` 组共享同一套用户口径，不按关键词拆分；原位置的返回按钮先恢复原关键词输入，再次返回清空文字并退出搜索；输入框右侧按钮只清空文字、不退出。各一级页外框统一为透明 `LiquidToolbar`，通过相同 key 的 `sharedBounds` 在页签横滑时保持固定，正文继续横滑；左侧搜索使用独立 52dp 圆形 `LiquidGlassIsland`，主选项移出玻璃，右侧一或两个操作共用 52dp 高玻璃胶囊；玻璃岛由 48dp 按钮与四周各 2dp 内边距组成，按钮内图标仍为 24dp，单图标外缘留白 14dp；双图标按钮不额外增加间距，两个图标各向中线移动 1dp，中心距缩至 46dp，触摸区域仍为 48dp 且不重叠，各岛通过 Backdrop 2.0.1 `drawBackdrop` 共享采样实际滚动内容，不嵌套折射；工具行悬浮于滚动内容之上，顶部保留状态栏半透明底色，渐隐越过玻璃下沿 8dp，按钮不使用阴影；无采样环境的列表页保留胶囊 `Surface` 回退。详情番号搜索复用 `SearchHost` 的全宽 `SearchBar` 形态作为二级路由，以保留返回详情的导航语义
- ✅ **新建片单**：站点只有 Blade 表单（`/playlists/create`），先 GET 读 `_token` 与字段名再 urlencoded POST；实测建出 `test` 后列表自动刷新
- ✅ **编辑 / 删除片单**：详情页页头「编辑」→ 改名/描述/公开 + 删除（二次确认）；实测改名 `test→test2`、删除后列表只剩 `精选`
- ✅ **M3E 主题与组件**：`MaterialExpressiveTheme` + `MotionScheme.expressive()`；二级页统一 `PageTopBar`（up 图标 + Tooltip）；底栏导航项自绘并使用 `Role.Tab`；转圈换 `LoadingIndicator`；首页指南使用可点击 `Card`，影片页支持下拉刷新（`PullToRefreshBox`）；影片与漫画只保留高频主选项，排序、过滤与分类统一收进 48dp `Tune` + `MissuBottomSheet` 两列分组单选抽屉，打开时跳过部分展开，按内容自然高度完整展开，仅小屏或大字体时滚动，选择后立即生效并关闭
- ✅ **桌面图标**：收口为唯一原生 VectorDrawable 自适应图标「折境 · Luminous Ascent」（曜石暖黑微光底 + 左下深绯与右上暖白两枚斜升光学镜片 + 真实透明呼吸缝 `<monochrome>` 单色层），`MainActivity` 直接承载 `MAIN/LAUNCHER`，移除 15 个 `activity-alias` 与设置页图标换色/风格选项；Android 13+ 主题化图标由系统原生着色


## 版本矩阵（实测钉死）

| 组件 | 版本 | 备注 |
|---|---|---|
| Missu | **4.0.0-beta.1**（`versionCode = 12`） | 4.0 预发布：纯 Go 共享核心、Android Compose 与 Windows x64 MyGo 桌面端、局域网 TLS 1.3 直连同步 v2、独立 `literature-v<N>` 诗文包解耦与「折境」自适应图标 |
| Go 工具链 | **1.27.4** | `core-go/`、`bridge-android/` 与 `desktop/` 共用；桌面端固定 `CGO_ENABLED=0` 纯 Go 构建 |
| MyGo（桌面端 UI） | **v1.0.0-beta.16** | `github.com/egoist/mygo`（Windows x64 Direct3D 11 GPU 原生 UI，通过 `go tool mygo build/vet` 调用） |
| Android NDK | **27.3.13750724** | 全局安装于 `D:\Android\Sdk\ndk\27.3.13750724`（`android sdk install ndk/27.3.13750724`），专供 `bridge-android/` 编译 16KB 页对齐 `libmissucore.so` |
| Gradle | **9.6.0**（wrapper） | AGP 9.x 硬性要求 ≥ 9.6.0；发行包走腾讯镜像 |
| AGP | **9.5.1** | 9.x 起 **Kotlin 支持内置**，不要再加 `org.jetbrains.kotlin.android` 插件 |
| Kotlin | 2.4.21 | 只通过 `org.jetbrains.kotlin.plugin.compose` 参与 |
| Compose BOM | **alpha 2026.11.00** | 走 alpha 线：全套 M3E 组件只在 material3 **1.5.0-rc01**；稳定线 1.4.0 只有部分 Expressive（主题/动效/ShortNavigationBar 有，FloatingToolbar/ButtonGroup/LoadingIndicator/柔性顶栏没有） |
| activity / navigation / lifecycle-vm | 1.13.0 / 2.10.2 / 2.11.0 (compose 版) | |
| KSP / Room / bundled SQLite | 2.3.14 / 3.0.3 / 2.7.1 | Room 3 稳定版；Android 侧本地诗文库与 FTS5 索引，不依赖系统 SQLite 能力 |
| compileSdk | **37 + `compileSdkMinor = 1`** | Compose 1.13-rc 要求 ≥ 37.1；新 AndroidX 要求 ≥ 37 |
| targetSdk / minSdk | 36 / 26 | 编译用新 API、运行时行为按 36 走 |
| JDK | **独立 Temurin 21**（`D:\Android\jdk-21`）+ 回落 AS 自带 JBR | 目录名带版本；`scripts/build.ps1` **自动发现** `D:\Android\jdk-*` 并取 major 最高者，升级只需解压出 `jdk-25`，脚本不用改。版本信息见目录内 `MISSU-JDK-VERSION.txt` |
| Android CLI | **1.1.16919734** | 独立安装于 `%USERPROFILE%\AppData\AndroidCLI\android.exe` 并加入用户 PATH；不放在 SDK 或 Low IL 工作区 |
| Android SDK | 编译 API **37.1** + **Build-Tools 36.0.0** + Platform-Tools 37.0.1 | `D:\Android\Sdk`；另有 API 37.2 平台供模拟器使用（AGP 9.5.1 默认用 build-tools 36，与 compileSdk 37.1 无关） |
| Android Emulator | **37.3.10** / `medium_phone` | Android **17.2（API 37.2）**、`google_apis_ps16k/x86_64`；日常设备命令默认使用 |
| Android Studio | **已卸载**（曾用 2026.2.2 / `AI-262.10968.63.2622.16840690`） | **构建不需要它**：Android CLI、JDK、SDK、Gradle wrapper 都是独立的。装它只是为了 IDE，不装也能构建、装机、跑测试 |

**Android CLI、SDK 与 JDK 都是全局安装物**，不在项目里；项目只通过 `local.properties`（`sdk.dir=D:/Android/Sdk`，已 gitignore）和 `scripts/build.ps1` 引用它们。CLI 的默认配置在 `%USERPROFILE%\.androidrc`，当前固定 `--no-metrics` 与 `--sdk=D:\Android\Sdk`。

## 依赖清单

Android 依赖与插件坐标统一在 `gradle/libs.versions.toml`；Go 依赖分别声明于 `core-go/go.mod`、`bridge-android/go.mod` 与 `desktop/go.mod`。原 Kotlin JVM `:core` 模块及 `Jsoup` 依赖已退役并移除。

`core-go/`（纯 Go 1.27 共享后端）：

| 依赖 | 版本 | 用途 |
|---|---|---|
| `github.com/refraction-networking/utls` | 1.8.2 | 浏览器 TLS 指纹模拟（抗 Cloudflare/CDN 指纹拦截） |
| `github.com/PuerkitoBio/goquery` | 1.14.0 | HTML DOM 解析（替代原 JVM `Jsoup`） |
| `github.com/ncruces/go-sqlite3` | 0.39.0 | 零 CGO WASM SQLite + FTS5（诗文库、`PackManager` 与统一 `user.db`） |
| `github.com/andybalholm/brotli` / `klauspost/compress` | 1.0.6 / 1.17.4 | HTTP 内容解压与 gzip 诗文包处理 |
| `golang.org/x/{crypto,image,net,sys}` | 见 `core-go/go.mod` | 搬山人 AES-128-CBC 解密、Asura 图块还原 / 4096px 竖切编解码、HTML 与网络支撑 |

`desktop/`（Windows x64 原生桌面端，引用 `core-go/`）：

| 依赖 | 版本 | 用途 |
|---|---|---|
| `github.com/egoist/mygo` | `v1.0.0-beta.16` | GPU 原生 UI（Direct3D 11 / Mica / 托盘 / 按需 `ui.WebView`）与 `go tool mygo` 工具链 |
| `github.com/ebitengine/purego` | 0.11.1 | 无 CGO 调用 Windows 系统 API |

`:app`（Android，嵌入 `bridge-android/` 编译出的 `libmissucore.so`）：

| 依赖 | 版本 | 用途 |
|---|---|---|
| Compose BOM | **alpha 2026.11.00** | 统一 Compose 版本；material3 解析成 **1.5.0-rc01**、core 解析成 1.13.0-rc01（预发布栈） |
| material3 / ui / ui-tooling-preview / debug ui-tooling | 由 BOM 决定 | UI；M3E 组件（ShortNavigationBar / LoadingIndicator / ToggleButton 组）也在这里 |
| runtime-tracing | 由 BOM 决定 | Android CLI Profiler 的 Compose composition/recomposition trace |
| material-icons-extended | 由 BOM 决定 | 全界面统一 Outlined 图标；导航选中态与已收藏等明确状态用 Filled，release 由 R8 移除未使用字形 |
| Backdrop | 2.0.1 | 搜索工具框与底部导航的后方内容采样、模糊、边缘折射和色散；`layerBackdrop` 采集内容，玻璃通过兄弟节点 `drawBackdrop` 绘制；不提供 UI 控件，Android 13 以下由库自动降级 |
| activity-compose | 1.13.0 | `setContent` / `enableEdgeToEdge` |
| lifecycle-viewmodel-compose / lifecycle-runtime-compose / lifecycle-process | 2.11.0 | `viewModel()` / `collectAsStateWithLifecycle()` / `ProcessLifecycleOwner` 前后台统计与提醒 |
| navigation-compose | 2.10.2 | `NavHost` 单 Activity 路由 |
| media3-exoplayer + media3-exoplayer-hls | 1.11.1 | 播放；HLS 必须单独加（见已知坑） |
| media3-ui-compose + material3 | 1.11.1 | `ContentFrame` / `PlayerSurface` 与官方进度状态；错误层用 `PlayerDefaults.ErrorOverlay`，其余播放控件自绘 |
| media3-datasource-okhttp | 1.11.1 | ExoPlayer 走 OkHttp（默认 HttpURLConnection 被媒体主机 403） |
| Coil 3（coil-compose + coil-network-okhttp）+ avif-coder-coil | 3.6.3 / 3.0.0 | 封面图与漫画解码（专用解码器承接超长 AVIF） |
| coroutines-android / coroutines-play-services / mlkit-translate | 1.11.0 / 17.0.3 | 主线程调度与 Asura 小说离线英译中 |
| Room 3 / KSP / bundled SQLite | 3.0.3 / 2.3.14 / 2.7.1 | Android 侧预打包诗文库、分页与 FTS5 搜索 |
| OkHttp / kotlinx-serialization-json | 5.5.1 / 1.13.0 | 承担本地 `127.0.0.1` 回环调用、Coil 与 Media3 传输，以及与 `core-go` 的 JSON 契约反序列化 |

**镜像**：`settings.gradle.kts` 里把阿里云（gradle-plugin / google / central / public）放在 `google()`、`mavenCentral()` 之前，换机器也能用；Gradle 发行包走腾讯镜像（`gradle-wrapper.properties`）。本机 `GRADLE_USER_HOME/init.d/mirrors.gradle` 还会注入一次阿里云镜像，所以 `dependencyResolutionManagement` **不能**设 `FAIL_ON_PROJECT_REPOS`。

## 构建

```powershell
cd D:\missu
# Android + Go JNI 桥接
.\scripts\build-go-core.ps1         # 编译 libmissucore.so（arm64-v8a + x86_64；-Release 仅 arm64-v8a）
.\scripts\build.ps1                 # Android CLI 构建 debug APK
.\scripts\build.ps1 install         # 构建 + 装到设备，不启动
.\scripts\build.ps1 run             # 构建 + 装机 + 启动 MainActivity
.\scripts\build.ps1 release         # release（R8 + 资源压缩，沿用 debug 签名，仅自用侧载）
.\scripts\build.ps1 check           # app 测试 + lint + debug 构建
.\scripts\build.ps1 preview         # Compose Preview PNG + 组件树到 .local/previews
.\scripts\build.ps1 analyze         # 构建并分析 debug APK
.\scripts\build.ps1 analyze-release # 构建并分析 release APK
.\scripts\build.ps1 emulator        # 创建/启动 Android 17.2 x86_64 模拟器
.\scripts\build.ps1 layout          # 输出结构化 UI 布局
.\scripts\build.ps1 screen          # 标注截图到 .local/device
.\scripts\build.ps1 trace           # 10 秒启动 Perfetto trace 到 .local/profiler
.\scripts\build.ps1 heapdump        # 应用 HPROF 到 .local/profiler
.\scripts\build.ps1 hub             # Device Hub 实时镜像与控制
.\scripts\build.ps1 describe        # 输出 CLI 识别到的变体与产物路径

# Windows x64 桌面端（Pure Go + MyGo）
.\scripts\build-desktop.ps1          # 构建 .local/desktop/Missu.exe 并同步 data 资产（同 build）
.\scripts\build-desktop.ps1 dev      # MYGO_DEV=1 本地热运行
.\scripts\build-desktop.ps1 check    # core-go 与 desktop 的 go vet / mygo vet / go test
.\scripts\build-desktop.ps1 selftest # 按需构建并执行 Missu.exe --self-test
.\scripts\build-desktop.ps1 -Install # 安装到 %LOCALAPPDATA%\Programs\Missu（可组合 -Shortcut / -Run / -KillRunning）

# 内容与双端同源生成
bun run literature:import # 固定上游版本，导入诗文、典籍并计算收录范围、校验整书章数
bun run literature:build  # 生成核心 assets/literature-core.db、完整 Release 内容包与双侧哈希清单
bun run articles:build    # 校验并生成内置公开文章 articles.json 与清单
bun run theme:build       # 同步生成 Android Palettes.kt 与桌面端 palettes_gen.go
bun run i18n:build        # 从 Android 四语 strings.xml 同步生成桌面端 locales_gen.go
```

- 文库由 chinese-poetry、古诗文网与固定版本典籍存档按职责取并集：前者提供原文、排名、选本及结构化典籍，古诗文网补充原文及开放精读内容，殆知阁官方维护的 `daizhige-org/daizhigev20` Markdown 版与四大名著、史记分篇仓库提供整书。整书按篇卷回拆分并校验预期章数；《墨子》以子藏本为主、道藏本补入《尚贤下》《鲁问》。固定版本、构成与许可记录于 `manifest.json`；维基文库已弃用，不使用明确禁止抓取的 ctext。繁转简使用 OpenCC 1.4.2，相关许可文件随 APK 保留在 `assets/`。

- **产物与留档**：`release` 命令生成 `app/build/outputs/apk/release/app-release.apk`，自动归档为 `.local/releases/Missu-<versionName>-arm64-v8a.apk`（已 gitignore，与 GitHub Release 附件同名）并输出 SHA-256；版本号从 `app/build.gradle.kts` 读取。

- **release / 真机只打 `arm64-v8a`，debug 额外支持 `x86_64`**：见 `app/build.gradle.kts` 各 buildType 的 `ndk.abiFilters`。包内 native 库包含 `bridge-android/` 编译的 16KB ELF 页对齐 `libmissucore.so`（以及 AndroidX 的 `libandroidx.graphics.path.so` / `avif-coder` 编解码库）；`x86_64` 仅供本机模拟器，release 归档名和包内容继续保持 `-arm64-v8a`。
- **不要靠删文件或改文件名冒充架构**：签名覆盖整个包，删掉别的 `lib/<abi>/` 目录会让 v2/v3 签名失效、装不上；要换架构就改 `abiFilters` 重新构建。

自动化场景加 `MISSU_NO_DAEMON=1`，脚本会向 Gradle 透传 `--no-daemon`；Android CLI 把详细构建日志写入系统临时目录下的 `build-log-*.log`；安装前后诊断与每秒轮询另存 `.local/install-diagnostics/`。`install` / `run` 与性能分析的预装显式启用 `--use-delta-install=true`，优先通过补丁通道减少传输，不裁减 APK 内容；APK 未变化时 CLI 仍可能为重装发送较大补丁。ADB PackageManager 通道在部分设备与系统策略下可免点安装确认页，但并不保证静默安装；Delta Install 只是 Android CLI 的补丁优化，不能阻止系统弹出确认页。本机 OriginOS 6 的 shell 安装会话会进入 `PackageInterceptActivity`，系统偶尔会自动接受并结束该页，形成无感安装，随后重装仍可能逐次等待确认；`mPermissionsManuallyAccepted=true` 既可由用户确认也可由系统自动接受，不能作为手动点击的证据，因此当前链路仍应按可能需要用户确认来操作。

- **首次**构建要下载 Gradle 9.6.0（腾讯镜像）+ 全部依赖（阿里云），冷启动约几分钟；后续增量会复用配置与构建缓存，但代码变化仍需经过 KSP、编译、DEX 和 APK 打包，大型离线文库会增加打包与安装耗时。
- 默认命令只构建；测试统一用 `.\scripts\build.ps1 check`（见「测试」）。
- 如果 PowerShell 报「禁止运行脚本」（Restricted 执行策略）：用 `powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\build.ps1`，不要去改全局策略。
- **默认使用模拟器**：`install` / `run` 及其他设备命令按模板自动创建并以 **headless** 启动 `medium_phone`（Android 17.2 x86_64），需要完整窗口时用 `build.ps1 hub` 打开 Device Hub；设 `ANDROID_SERIAL=<serial>` 才指定真机或其他设备。
- **性能分析使用 release**：`trace` / `heapdump` 自动构建并安装 release；清单的 `<profileable android:shell="true">` 只允许 shell 分析，不把 release 变成 debuggable。

`scripts/build.ps1` 里固定了这些环境变量（**每次构建都自动设，不依赖系统环境**）：

| 变量 | 值 | 为什么 |
|---|---|---|
| `JAVA_HOME` | 自动选 `D:\Android\jdk-N`（N 最大） | 独立 JDK；AS 已卸载，构建不依赖它（脚本仍保留 AS `jbr` 作为回落，装回 AS 时可用） |
| `ANDROID_HOME` / `ANDROID_SDK_ROOT` | `D:\Android\Sdk` | 与 `local.properties` 的 `sdk.dir` 一致 |

`ANDROID_USER_HOME`、`GRADLE_USER_HOME`、`TMP` / `TEMP` 均使用用户默认位置；**不要把 Android CLI 或其运行包放进 Low IL 工作区**。WARNING: `ANDROID_USER_HOME` 也决定默认 debug 签名；2026-11-20 迁移时旧签名应用已在用户确认后卸载重装，之后统一使用 `%USERPROFILE%\.android\debug.keystore`，不要无提示地再换签名位置。`TMP` / `TEMP` **不再覆盖**。2026-11-14 实测：`gradlew :app:assembleDebug --rerun-tasks --no-build-cache` 在系统默认 `%TEMP%` 下 `BUILD SUCCESSFUL`，Gradle 不需要工作区临时目录。唯一还需要可写临时目录的是 `adb server`（见「已知坑」）。

**只在本地、不进 Git 的东西**（`.gitignore` 已覆盖）：`local.properties`（sdk.dir）、`.local/`（预览、截图、诊断输出）、`**/build/`、`.gradle/`、`.kotlin/`、`.idea/`。换机器时这些都要重新生成本地副本。

## 构建不依赖 Android Studio

命令行构建只需要三样东西：**JDK 21+**、**Android SDK**（`platform-tools` + `platforms/android-37.1` + `build-tools/36.0.0`）、以及项目自带的 **Gradle wrapper**（首次构建自动下载）。
`Android Studio` 只是 IDE。**本机已卸载 AS**：JDK 用 `D:\Android\jdk-21`，SDK 组件用独立 Android CLI 的 `android sdk` 安装，`licenses` 也是独立目录——卸载后 `assembleDebug` / `installDebug` / `:core:test` 全部实测通过。

### 从零装环境（无 AS，就是本机现在的样子）

只需要装两样东西，第三样由项目自带。

**1. JDK 21**（免安装 zip，不需要管理员）

```powershell
# 官方 API，直接给最新 21 GA 的 zip
$zip = 'D:\temp\temurin21.zip'
Invoke-WebRequest 'https://api.adoptium.net/v3/binary/latest/21/ga/windows/x64/jdk/hotspot/normal/eclipse' -OutFile $zip
Expand-Archive $zip -DestinationPath 'D:\Android'
# 解压出来的目录形如 jdk-21.0.13+9，重命名成 jdk-21（build.ps1 会自己找 jdk-*）
Rename-Item 'D:\Android\jdk-21.0.13+9' 'jdk-21'
D:\Android\jdk-21\bin\java.exe -version
```

**2. Android CLI + SDK**：使用独立 CLI，不需要 AS，也不再把 CLI 装进 SDK。

```powershell
# 官方 Windows 安装器：%USERPROFILE%\AppData\AndroidCLI，并加入用户 PATH
curl.exe -fsSL https://dl.google.com/android/cli/latest/windows_x86_64/install.cmd -o "$env:TEMP\android-cli-install.cmd"
& "$env:TEMP\android-cli-install.cmd"
Set-Content "$env:USERPROFILE\.androidrc" -Encoding Ascii -Value @(
    '--no-metrics',
    '--sdk=D:\Android\Sdk'
)

# 重开终端，让 PATH 生效；在仓库根安装项目级技能，不写用户级技能目录
# 位置：.agents\skills\android-cli（随仓库维护；显式选择 Kimi，避免其他代理副本）
android skills add --agent=kimi-code-cli --project=. android-cli jetpack-compose-performance r8-analyzer
android sdk install platform-tools platforms/android-37.1 build-tools/36.0.0  # 首次按提示接受许可
# 日常开发模拟器：Android 17.2、x86_64、16 KB 页大小
android sdk install emulator platforms/android-37.2 system-images/android-37.2/google_apis_ps16k/x86_64
.\scripts\build.ps1 emulator
```

`build.ps1` 用 `scripts/emulator/medium-phone.config.ini` 创建并启动 AVD。WARNING: x86_64 主机的 QEMU2 不支持 ARM64 系统镜像；不要用 `android emulator create` 的默认镜像选择，模板会固定上述 Android 17.2 x86_64 镜像。

模板固定 `hw.gpu.mode=host`，明确使用主机 GPU。2026-11-22 实测 `auto` 下界面明显卡顿，改 `host` 后恢复流畅；`hw.cpu.ncore=4` 与 `hw.ramSize=4096` 保持不变，不靠增加核心或内存掩盖图形瓶颈。WHPX 虚拟化也已用 `emulator -accel-check` 确认可用。

本机 `%USERPROFILE%\.androidrc` 固定 `--no-metrics` 与 `--sdk=D:\Android\Sdk`，日常命令无需重复这两个参数。

WARNING: **不要把 CLI 或其 `ANDROID_USER_HOME` 放在 `D:\missu` 下**。工作区是 Low IL，会导致 CLI 无法写系统临时目录和正常 IL 的 SDK；两者都使用上述官方默认位置。

只要这三个包（注意 **API 是 37.1**、**build-tools 是 36.0.0**，两者都是实测结论：Compose 1.13-rc 要求 compileSdk ≥ 37.1，而 AGP 9.5.1 默认只用 build-tools 36）：

| 包 | 本机版本 | 用途 |
|---|---|---|
| `platform-tools` | 37.0.1 | `adb` |
| `platforms;android-37.1` | rev 1 | `compileSdk = 37` + `compileSdkMinor = 1` 的编译目标 |
| `build-tools;36.0.0` | 36.0.0 | aapt2 / d8 / zipalign；**AGP 9.5.1 不写 `buildToolsVersion` 时的默认值**（依据：`builder-9.5.1.jar` 里 `com.android.builder.core.ToolsRevisionUtils` 的静态初始化加载字面量 `36.0.0`） |

> `platforms;android-37.0` 已在升到 37.1 后卸载（`sdkmanager --uninstall "platforms;android-37.0"`），
> 编译仍只用 **37.1**；另装的 **37.2** 平台仅供最新版 Android 17 模拟器使用。

**不要装**：CMake、LLDB、其他 system-image、旧 API。NDK 仅需单一版本 `ndk/27.3.13750724`（`android sdk install ndk/27.3.13750724`），用于 `bridge-android/` 编译 `libmissucore.so`（全局正常 IL 目录，无 Low-IL/SAC 冲突）；模拟器只保留下文指定的 Android 17.2 x86_64 镜像（见「精简安装」）。

**SDK 目录里每一项是什么**（回答「哪些能删」）：

| 路径 | 要否 | 谁创建的 | 说明 |
|---|---|---|---|
| `platforms\android-37.1` | **必需** | `android sdk install platforms/android-37.1` | `compileSdk = 37` + `compileSdkMinor = 1` 的编译目标，AGP 直接读它 |
| `build-tools\36.0.0` | **必需** | `android sdk install build-tools/36.0.0`（或 AGP 构建时自动装） | aapt2 / d8 / zipalign；AGP 9.5.1 默认选 36.0.0（删了它构建时会**自动装回**） |
| `platform-tools` | **必需** | `android sdk install platform-tools` | `adb`（也用于安装/调试） |
| `ndk\27.3.13750724` | **按需（编 `.so` 必需）** | `android sdk install ndk/27.3.13750724` | `bridge-android/` 交叉编译 `libmissucore.so` 所需的 Clang 工具链（仅改动 `core-go/`/`bridge-android/` 重编 `.so` 时使用） |
| `licenses` | **必需** | `android sdk install` 首次按提示接受（或 AGP 首次构建时自动接受） | 授权哈希；删了 AGP/SDK 工具会认为许可未接受 |
| `.knownPackages` | 可删 | SDK 工具自建 | 包清单缓存，下次运行 SDK 工具时自动重建 |
| `.temp` | 可删 | SDK 工具自建 | SDK 工具的临时目录，同样是自建 |

> 换句话说：**`platforms` 与 `licenses` 不是你手动建的**，是第一次运行 `android sdk install ...` 并接受许可时自动生成的；它们此前不存在。装第二个平台/工具时，会在这个目录里多出对应的子目录。

> NOTE: **build-tools 版本与 compileSdk 无关，由 AGP 钉死**。AGP 解析的是它自己那个精确 revision
> （9.5.1 与最新的 9.6.0-alpha03 都是 `36.0.0`），SDK 里没有就**自动下载装回**——不会因为装了 37 就改用 37。
> 想换必须显式 `buildToolsVersion = "37.0.0"`。另外 `aapt2` 其实不走 SDK：AGP 从 Maven 取
> `com.android.tools.build:aapt2:9.5.1-…`，SDK 的 build-tools 只剩 d8/zipalign/apksigner 等 + 版本下限校验。
> 本机实测：只留 `build-tools;36.0.0` 时 `.\.build.ps1` 正常；删 36 会被装回，删 37 毫无影响（省 ~137 MB）。

**3. 环境变量（用户级，一次性）**

| 变量 | 值 |
|---|---|
| `PATH` 追加 | `D:\Android\Sdk\platform-tools`（这样 `adb` 才能从 PATH 解析到） |
| `ANDROID_HOME` | `D:\Android\Sdk` |

**4. Gradle 不用装**：`gradlew.bat` 首次运行会自动下载 wrapper 指定的 9.6.0（腾讯镜像），之后走 `%USERPROFILE%\.gradle` 缓存。

**5. 验证**：`.\scripts\build.ps1 check` → `.\scripts\build.ps1 run` → App 装到手机并启动。

> NOTE: **本机已迁移到独立 Android CLI 1.1.16919734**（2026-11-20 实测）。
> 日常入口是 PATH 上的 `android`；SDK 内不再保留 cmdline-tools 副本。

```powershell
android sdk list
android sdk install build-tools/36.0.0
android sdk remove platforms/android-37.0
android create empty-activity --name="My App" --output=./my-app  # 移植/新建项目时从官方模板起步
```

> Android CLI 首次运行会下载 bundle（`main.jar` + 自带 JRE）到
> `$ANDROID_USER_HOME\cli\bundles\<hash>`。此前 SAC 强制（`VerifiedAndReputablePolicyState = 1`）时，未签名的
> `jvm.dll` 会被拦截；本机现在 SAC=0，CLI 启动与 `sdk list` 均已通过。
>
> **Low IL 是另一个独立问题**：把 CLI 解压到 `D:\missu\build`，或把 `ANDROID_USER_HOME` 指到
> `D:\missu\.local\android-home`，都会出现系统临时目录不可写、`D:\Android\Sdk\.sdk\lock` 拒绝访问。
> 改到正常 IL 目录并使用默认 `%USERPROFILE%\.android` 后，同一 CLI 不做其他修改即可正常工作。
> 不要为了绕过它去关闭安全功能或放宽 SDK 权限。

### 升级 SDK / JDK / Android CLI

```powershell
android update                    # 只更新 CLI
android sdk list                  # 已装包与可用更新
android sdk install <包>@<版本>    # SDK 按项目版本矩阵精确升级，不无差别 update 全部

# SAC=1 时，新 CLI bundle 的未签名 JRE 会被拦截
(Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\CI\Policy').VerifiedAndReputablePolicyState
```

判断口径：

| 情况 | 结论 |
|---|---|
| SAC=0，且 `android sdk list` 能列出本机 SDK | CLI 可用 |
| SAC=1 | 先验 bundle 的 `jre\bin\server\jvm.dll` 签名；`NotSigned` 时会被拦截 |
| 报临时目录或 `.sdk\lock` 不可写 | 检查 CLI 与 `ANDROID_USER_HOME` 是否位于 Low IL 目录，不要先改 SDK ACL |
| 仓库连接失败 | 先排除 Low IL，再检查网络 |

升级后跑 `.\scripts\build.ps1 check` 并回写本页版本矩阵。官方参考：[Android CLI 文档](https://developer.android.com/tools/agents/android-cli) 与 [命令参考](https://developer.android.com/tools/agents/android-cli/commands)。
日常缺失的 SDK 包也可由 AGP 在构建时自动补装。

**本机现状**：`D:\Android\jdk-21`（Temurin 21.0.13）已装好并被 `scripts/build.ps1` 自动选中；AS 已卸载（回收 3.3 GB）；`assembleDebug` / `installDebug` / `:core:test` 在无 AS 的状态下全部实测通过。

## Android Studio 设置（仅当你重新安装 AS 时）

1. **Open** → 选 `D:\missu`（仓库根就是 Gradle 根；`legacy/expo/` 是归档的 Expo 工程，不要当 Android 工程打开）。
2. Settings → Languages & Frameworks → **Android SDK** → Android SDK Location = `D:\Android\Sdk`
   - 只应有：编译用 Android API 37.1、模拟器用 API 37.2、Build-Tools 36、Platform-Tools、指定 ARM64 镜像
   - 不要装 NDK、CMake、其他 system-image、旧 API；Emulator 只保留 Android 17.2 x86_64 开发镜像
3. **Gradle JDK**：仍用 **Embedded JDK**（AS 自带的）即可——它与 `scripts/build.ps1` 用的不是同一个 JDK，不影响命令行构建；也可以指到 `D:\Android\jdk-21` 保持一致。
4. 缓存走标准位置 `%USERPROFILE%\.gradle`，不要自定义 Gradle 主目录。
5. **关掉「自动下载缺失的 SDK 组件」**（Settings → Build Tools → Gradle → 关闭 "Auto-install missing components"，或至少别在有 NDK/Emulator 的勾选下同步），
   否则打开工程时 AS 会自动拉回 NDK / system-image（各 1–2 GB）。

### 精简安装（省空间，实测）

历史纯 Kotlin 阶段没有原生代码时曾移除 NDK；2026-12 切至纯 Go 共享核心后仅保留单一全局 `ndk/27.3.13750724` 供 `bridge-android/` 编译 `libmissucore.so`，其余非必需组件仍一律不装：

| 组件 | 当前策略 |
|---|---|
| NDK `27.3.13750724` | 仅保留这一个版本（`android sdk install ndk/27.3.13750724`），供 `build-go-core.ps1` 编译 `libmissucore.so` |
| CMake / LLDB | 不需要（Go c-shared 直接调用 NDK Clang，不经 CMake） |
| 其他 Emulator system-image（每个 1–2 GB） | 只保留 Android 17.2 x86_64 开发镜像 |
| 旧 API level（< 37） | `compileSdk = 37` 固定 |
| 重复的 Android SDK 副本 | SDK Manager 里只能有一个 location（`D:\Android\Sdk`） |

清理时顺便删：Studio 安装包（~1.5 GB）、`%USERPROFILE%\.gradle\wrapper\dists` 里的旧 Gradle（~150 MB）、旧 JDK（~300 MB）、legacy Expo 的 `android/`（~1 GB）与 `node_modules`。历史实测累计回收约 **10 GB**（其中旧 NDK/CMake/重复 SDK 约 5.6 GB）。

**AS 本身也已卸载**（程序目录 3.32 GB）。卸载后只剩两处设置残留、共约 0.3 GB，可手动删：
`%LOCALAPPDATA%\Google\AndroidStudio2026.2.2`、`%APPDATA%\Google\AndroidStudio2026.2.2`。

## 模块结构

```
core-go/       纯 Go 1.27 共享后端（替代原 Kotlin JVM :core；被 bridge-android 与 desktop 共用）
  pkg/
    contract/     统一跨端模型、配置、错误与挑战契约（MissAV / Video / Comic / Novel / Offline）
    netx/         uTLS 浏览器指纹传输、DiskCookieJar、ChallengeCoordinator、MissavClient / SourceClient
    htmlx/        HTML / JSON / 混淆脚本解析辅助
    mediaproxy/   本地媒体代理（/proxy/image、/proxy/image-meta、/proxy/media：Referer、Asura 图块还原、
                  搬山人 AES-128-CBC、4096px 竖切、HLS 重写）
    server/       本地回环 HTTP 服务（127.0.0.1:0 + X-Missu-Token 鉴权）
    engine/       引擎生命周期与统一路由装配
    sources/
      missav/     MissAV 首页/详情（含 Dean Edwards 解包）/目录/搜索/收藏/片单与表单
      video/      12 个多源影片适配（暴风/量子/非凡/360/魔都/CCTV/精选纪录片/NASA/TED/Internet Archive/Hanime1）
      comic/      10 个漫画源适配（拷贝/WEBTOON/顶漫画/MyComic/卡拉/Comix 含 VM 字节码解析/Asura/Lagoon/Toonz/ManhwaDen）
      novel/      7 个小说源适配（搬山人/cool18/Asura Novels/爱下电子书/qb5/小说狂人/52书库）
    literature/   零 CGO SQLite+FTS5 诗文读取与 PackManager
    articles/     内置公开文章仓储
    ecdict/       离线 ECDICT 英文点词词典
    store/        统一 user.db（偏好、收藏、历史、使用统计）
  testdata/fixtures/  12 份真实抓取的页面/脚本/JSON fixture

bridge-android/  Android JNI 桥接模块（go build -buildmode=c-shared + 16KB 页对齐）
  core_bridge.go · cgo_android.go · jni_bridge.c
  输出：app/src/main/jniLibs/<abi>/libmissucore.so（arm64-v8a / x86_64）

desktop/       Windows x64 原生桌面端（纯 Go 1.27，CGO_ENABLED=0 + MyGo v1.0.0-beta.16）
  main.go · mygo.json
  internal/
    uiapp/        Direct3D 11 原生界面（无标题栏 Mica、可折叠 NavigationRail、主从双栏、虚拟化列表网格、
                  6 主题小说阅读器含离线 ECDICT、3 模式 4096px 竖切漫画阅读器含 ReleasePixelsWith）
    webviewhost/  按需嵌入 ui.WebView（离线 hls.js 播放 + 静默探针 Cloudflare/WAF 验证）
    media/        位图缓存与 4096px 漫画切片管理
    theme/        palettes_gen.go（由 bun run theme:build 同源生成）
    i18n/         locales_gen.go（由 bun run i18n:build 从 Android strings.xml 同源生成）
    icons/        66 枚内置 Material Icons SVG
    platform/     DPAPI 凭据加密、路径与电源管理
    selftest/     Missu.exe --self-test 端到端冒烟自检
  resources/      离线 hls.min.js、player.html 与应用图标

app/           Android 应用（Kotlin + Jetpack Compose UI + 平台适配）
  src/main/java/app/missu/
    MainActivity.kt        应用根：主题 / 语言 / 全局浮层 / NavHost 装配
    TabsHost.kt            首页 / 探索 / 我的三个一级页签（Medium+ 宽屏切左侧 WideNavigationRail）
    SecondaryDestinations.kt  二级多源浏览 / 详情 / 列表 / 设置 / 片单等路由
    NavMotion.kt           前进、返回与预测式返回转场
    ViewModelFactories.kt  Lifecycle initializer 工厂
    ui/home · ui/explore · ui/detail · ui/player · ui/search · ui/videos · ui/saved · ui/playlists ·
    ui/history · ui/settings · ui/account · ui/list · ui/components · ui/theme · ui/challenge ·
    ui/novels · ui/comics · ui/literature · ui/mine · ui/stats
    data/go/               GoCoreNative（JNI 入口）· GoCoreManager（回环服务与挑战桥接）·
                           GoProxyImageInterceptor（统一转交本地媒体代理）·
                           GoMissavApi · GoVideoSourceApi · GoComicSourceApi · GoNovelSourceApi · GoJson
    data/api/              AppDependencies（共享 OkHttp / 本地回环 / Coil / Media3）·
                           精简 Kotlin 接口与配置（MissavApi / SourceConfig / Challenge / Errors）·
                           AndroidCookieJar（CookieManager 适配）· AndroidApi
    data/model · data/comic · data/novel · data/video  精简 Kotlin DTO
    data/novel/            EnglishWordTranslator（ML Kit 英译中与模型生命周期）
    data/literature/       Android 侧 Room 3 + bundled SQLite 诗文库与 PackManager
    data/store/            ProfileStore · CredentialStore（Keystore AES-GCM）· SettingsStore ·
                           HistoryStore · VideoFavoriteStore · VideoSourceStore · ListSortStore ·
                           ListQueryStore · ListHistoryStore · SearchHistoryStore ·
                           NovelSourceStore · NovelHistoryStore · NovelFavoriteStore ·
                           ComicSourceStore · ComicHistoryStore · ComicFavoriteStore ·
                           LiteratureStore · LiteratureHistoryStore · UsageStatsStore
  src/main/res/xml/network_security_config.xml  仅放行 127.0.0.1 明文回环，外网维持全 HTTPS
  proguard-rules.pro       保留 GoCoreNative / GoCoreCallback JNI 反射入口
  src/test/                ViewModel 协程测试 + Store 测试 + Robolectric Compose 交互测试

baselineprofile/  独立 com.android.test 模块，只负责启动 Profile 采集；targetProjectPath = :app，
                  不进入交付 APK，也不与应用共享测试进程。
```

**边界规则**：全部 30 个站点取数、HTML/JSON/VM 解析、uTLS 指纹与媒体代理只写在 `core-go/`，Android 与桌面端禁止各写一套解析逻辑。Android `:app` 经 `bridge-android/`（`libmissucore.so`）在进程内启动 `127.0.0.1:0` 回环服务并凭随机 `X-Missu-Token` 通信；桌面端 `desktop/` 直接引用 `core-go/` 同进程运行。
Android 侧 ViewModel 用 `Job` 取消过期请求，正常 `CancellationException` 不转成界面错误；UI 用 `collectAsStateWithLifecycle()` 收集状态。
Android 的清 Cookie 操作等待 `CookieManager.removeAllCookies` 的完成回调后再继续登录，不能把 `flush()` 当成删除完成。

## 桌面图标

桌面图标采用单一原生 VectorDrawable 自适应图标 **「折境 · Luminous Ascent」**（`mipmap-anydpi-v26/ic_launcher.xml`），`MainActivity` 直接声明 `MAIN/LAUNCHER`，不再维护多 `activity-alias` 切换与设置页换色开关。

- **全矢量三层资源**：`drawable/ic_launcher_background.xml`（曜石暖黑渐变基底 + 柔暖绯晕）、`drawable/ic_launcher_foreground.xml`（左下深绯与右上暖白两枚光学镜片斜向交叠，`<clip-path>` 裁出中央柔暖折光区）、`drawable/ic_launcher_monochrome.xml`（纯单色轮廓，左下镜片沿真实透明 2.4dp 呼吸缝布尔减切，供 Android 13+ Material You 主题图标原生着色）。
  **CRITICAL：别把「画布百分比」当「显示百分比」。** 可见视口只有 108dp 画布的中心 72dp（再加桌面蒙版裁一圈），前景主体须严格收在安全区 `[21..87]` 内；`<monochrome>` 中不得用底色盖遮制造缝隙（系统只按透明通道着色），必须用真实透明通道留出间隔。
- **为什么移除多 `activity-alias` 换色**：历史方案用 15 个 alias 切换图标存在退后台才能生效、系统应用信息/权限弹窗永远不同步、以及 `COMPONENT_ENABLED_STATE_DEFAULT` 误判导致入口消失等平台硬伤；改用高完成度唯一默认图标 + 原生 `<monochrome>` 层后，桌面、启动画面与系统信息页完全一致且零副作用。

## 主题色板

五套静态色板（暮绯 / 烟紫 / 暮靛 / 松岚 / 暖陶）加系统壁纸取色，是同一条轴上的六个选项（`ColorSource`，保留原枚举名无缝迁移）。

- **`Palettes.kt` 与 `desktop/internal/theme/palettes_gen.go` 均为生成产物，不要手改**：由 `scripts/gen-theme.ts`（`bun run theme:build`）基于 OKLCH 稳色相 + 精确 CIE `L*`（= Material HCT Tone）一次写全双端五套色板与全部 47 个 M3E 色角色（含 12 个 `*Fixed` 槽位，避免 1.5 组件回落到内置紫色）。同类单源生成也用于四语文案：`bun run i18n:build` 从 Android `strings.xml` 生成 `desktop/internal/i18n/locales_gen.go`。
- **回归 M3E 标准 Tone 阶梯与对比度门禁**：深色 `primary` 取 Tone 80 配深色 `onPrimary`（Tone 20，对比度 ~7.7:1），深色容器与液态玻璃上 ≥ 8.4:1；浅色 `primary` 取 Tone 40 压白字 ~6.5:1；`secondaryContainer` 刻意收敛色度，避免首页导语卡与双列徽章撞色；脚本内置全配对对比度校验，不达标直接退出。
- **设置页色块标色（`swatchColor()`）**：因深色 `primary` 为 Tone 80 柔亮档，色块改取各色相固定的 Tone 46 标识色（暮绯 `#A95164`、烟紫 `#805EA2`、暮靛 `#496CAE`、松岚 `#2B7A64`、暖陶 `#A5583C`），明暗模式下观感一致且压白勾 ≥ 5.1:1。
- **纯黑背景不是第六套色板**：`withPureBlack()` 只覆盖表面八档近黑灰，跨色相不可分辨，五套共用一份覆写。
- 壁纸取色不是开关而是一个选项：Android 12+ 走 `dynamicColorScheme`，低版本设置页直接不出现这块。旧的 `dynamicColor` 布尔只在 `SettingsStore.colorSource()` 里做一次性迁移。

色板验证可直接通过 `adb shell screencap` 核对：设置页色块中心像素应等于 `swatchColor()`，页面深色底色等于对应 neutral Tone 6.2（暮绯 `#161313`、松岚 `#121413`）。

## 记住账号

- 第一次手动登录后，邮箱 + 密码用 **Android Keystore 里的密钥做 AES-GCM 加密**再落盘（`data/store/CredentialStore.kt`）。
- 启动时**乐观恢复**：本地有资料就直接显示已登录，不去猜服务端会话是否还有效。
- 会话失效的**真实信号只在受保护接口上**（401 / 302 回首页）。这些调用走 `MissavApi.withAuthRetry`：
  401 → 用记住的凭据重登一次 → 重试原请求；重登被拒（改过密码）则清掉凭据并抛原错误。
- **实测结论（重要）**：当前站点对游客访问 `/playlists` 返回 **200** 而不是 302 回首页，
  所以 legacy 那条「302 = 会话失效」的判据在这里不成立——启动时据此判断只会永远得到「会话有效」。
  `checkSession()` 保留但不再用于决定是否重登。
- **同类坑（实测）**：`/saved` 对游客返回 **200 + 空列表**。只显示「还没有收藏」会把「会话丢了」
  错报成「收藏没了」。所以列表为空时先用 `reloginWithRemembered()` 确认会话再重取。
  **未来任何「登录才可见」的列表页都要按这个模式处理**，不能只依赖 401/302。
- **自动重登已实测**：删掉设备上的 Cookie 后进详情点收藏 → `POST /api/items/{id}/save` 返回 401
  → 用记住的凭据重登（会话 Cookie 在 05:54 重建）→ 重试成功 → 按钮变「已收藏」。
- `AndroidManifest` 里 `allowBackup="false"`：密文不随云备份离开设备。
- 因此不再需要 `.env` / `scripts/dev-test-login.js` / `adb reverse` 那条传凭据的长链路，已整套删除。

## 现状（都经过真机验证）

- 内置指南首页、详情（无返回行、固定标题头、梗概完整展示、信息行里带路径的值可点进列表）、播放（全屏 / 倍速 / 画面适应·填充 / ±10 秒 / 进度 / 上下滑切换全屏）
- 搜索（分页）、收藏 + 收藏列表、片单成员、观看历史 + 继续播放、设置 + 7 种内容语言
- 底部导航：首页 / 影片（女优 · 类型 · 厂商）/ 我的；片单支持列表、详情、成员勾选、单条移除、新建、编辑（含删除）

## 测试

```powershell
cd D:\missu
.\scripts\build.ps1 check            # Android app JVM/Robolectric 测试 + lint + debug 构建
.\scripts\build-desktop.ps1 check    # core-go 与 desktop 的 go vet / mygo vet / go test
.\scripts\build-desktop.ps1 selftest # 桌面端 Missu.exe --self-test 端到端冒烟自检
```

共享后端 30 个源的契约测试、媒体代理测试、SQLite 诗文/文章/ECDICT/`user.db` 测试与全部 12 份真实结构 fixture 已迁移并收口于 `core-go/`（`core-go/pkg/.../*_test.go` 与 `core-go/testdata/fixtures/`）；Android `:app` 保留 ViewModel、Store 与 Robolectric Compose 交互测试：

| 测试模块 | 覆盖 |
|---|---|
| `core-go/pkg/sources/missav` | 真实首页（4 板块 56 条）、详情（标题/8 行信息/`internalId`/m3u8/seek 雪碧图）、搜索（12 条 + `nextPage`）、目录、片单列表与新建/修改/删除表单 fixture（**不打印 token**） |
| `core-go/pkg/sources/comic` | 十个漫画源的列表 / 详情 / 章节 / 阅读契约；Comix 跨混淆版本 VM 字节码解析（`d3e`/`s3e`/`x58`/`current` fixture）、加密阅读响应与签名；WEBTOON 游标章节、Lagoon 阅读器配置与 Asura Astro 数据及图块元数据 |
| `core-go/pkg/sources/novel` | 七个小说源离线真实结构契约：搬山人、cool18、Asura Novels、爱下电子书、qb5、小说狂人、52书库 |
| `core-go/pkg/sources/video` | 多源影片与 Hanime1 列表/筛选/多画质/选集契约 |
| `core-go/pkg/{netx,mediaproxy,server,engine,literature,articles,ecdict,store}` | uTLS/CookieJar/挑战协调、图片/媒体代理（Referer/Asura 还原/AES-128-CBC/4096px 竖切/HLS 重写）、回环鉴权、FTS5 诗文与 PackManager、公开文章、ECDICT、`user.db` |
| `desktop/internal/...` | 桌面端主题、图标、位图切片、DPAPI/路径、WebView 宿主与 UI 逻辑测试；`selftest` 校验实际启动与核心链路 |
| `:app` (`SearchViewModelTest` / `PageStatesTest` / `SettingsStoreTest` / `ListHistoryStoreTest` / `ArticleRepositoryTest`) | Android 侧 ViewModel 协程取消与去重、Robolectric + Compose v2 规则交互、Store 持久化与文章随机选择 |

`core-go/testdata/fixtures/` 存放全部 12 份真实抓取的页面/脚本/JSON fixture（`home-cn.html` / `detail.html` / `search.html` / `playlists.html` / `playlist-create.html` / `playlist-edit.html` / `directory-makers.html` / `comix-apicore-current.js` / `comix-apicore-x58.js` / `comix-chapter.json` / `comix-secure-d3e.js` / `comix-secure-s3e.js`）。

联网测试默认跳过，加 `MISSU_LIVE=1` 才会跑（`LiveHomeTest` / `LiveDiagnosticsTest`）。

启动 Profile：`:baselineprofile:connectedDebugAndroidTest` 使用独立测试进程采集，避免规则冷启动时终止测试自身。
本机 V2507A 当前会在 UiAutomation 信任检查处终止 Benchmark（`Calling from not trusted UID`），且没有 `cmd profile` 系统服务；
因此仓库只有生成器与 `profileinstaller` 依赖，**没有已生成的 `baseline-prof.txt`，不能声称启动 Profile 已启用**。
Compose UI 回归测试改在 Robolectric JVM 上执行，不依赖该设备的 ActivityScenario 启动行为。Windows Smart App Control 会拦截 Robolectric 解压的未签名 Conscrypt DLL；不涉及 TLS 的 Robolectric 测试用官方 `@ConscryptMode(ConscryptMode.Mode.OFF)` 改用 BouncyCastle，不关闭 SAC、不跳过测试。

## Expo 版对应关系

| Expo 版 | Kotlin 版 |
|---|---|
| `expo-router` | Navigation Compose（单 Activity） |
| `expo-video` | Media3 ExoPlayer（自绘控件 + `PlayerDefaults.ErrorOverlay`） |
| `react-native-webview` | 系统 `WebView` + `CookieManager` |
| `node-html-parser` | Jsoup |
| `expo-sqlite/kv-store` | SharedPreferences（`ProfileStore` / `SettingsStore` / `HistoryStore`） |
| `expo-image` | Coil 3 |
| `src/api/missav.ts` 的 22 个函数 | 同名 Kotlin 函数，签名对齐便于对照 |

## 已知坑（都踩过并已解决）

**RenderThread 渲染树栈溢出（2026-11-24，Backdrop 迁移验收中）**：漫画阅读连续翻页时，真机在 21:51、21:54、22:06 三次以 `SIGSEGV / SEGV_ACCERR` 退出；崩溃线程均为 `RenderThread`，`libhwui` 的 `RenderNode.prepareTreeImpl` / `SkiaDisplayList.prepareListAndChildren` 重复至 512 帧，系统判定 stack overflow。不是 Kotlin 异常、系统清理或低内存终止。首条同类记录出现在当日 Haze 液态玻璃接入之后，关闭全部 Haze source / glass 路径并回退普通表面后，用户按原路径阅读未再出现崩溃。随后按用户决定移除 Haze、迁移 Backdrop 2.0.1：`layerBackdrop` 只采集内容，玻璃以兄弟节点 `drawBackdrop` 绘制，不在自身采集子树内采样；嵌套玻璃须使用官方 `exportedBackdrop`，不能让采集层和读取层互相包含。换库本身不构成根因证明，仍需按漫画翻页、页签切换和底部抽屉路径验收。

**adb 只有一份**：在 SDK 里（`D:\Android\Sdk\platform-tools\adb.exe`），用户级 `ADB` 与 `ANDROID_HOME` 都指向 SDK。

**adb server 起不来，报 `cannot open ...\Temp\adb.log: Permission denied`** —— 原因是 **Windows 完整性级别（Mandatory Integrity Control），不是杀软**（2026-11-14 定案）：

- `adb.exe` 以 **Low IL** 运行（同一个 shell 里 `cmd /c whoami /groups` 是 **Medium**）；
- `%TEMP%` 是 Medium 标签，Low 写 Medium 属于 **write-up，一律拒绝**，所以连空文件都创建不出来；
- `D:\missu` 之所以能写，是因为 `scripts/fix-workspace-acl.ps1` 把整个工作区打成了 **Low** 标签（不是"杀软排除列表"）。

判定实验（都对得上）：`%TEMP%`、`C:\Users\user\Documents`、`D:\adb-tmp` 全部拒绝；`icacls <dir> /setintegritylevel L` 之后同一个目录立刻可写。所以早前「卡巴斯基拦 adb」的结论是误判，给 adb 加杀软例外没有效果。谁把 adb 降成 Low 没有继续追（杀软的应用控制规则最可疑），但不影响修法。

**修法（一次性，普通权限，不需要临时目录）**：在系统临时目录里预建这个日志文件并打 Low 标签——Low 写 Low 是允许的：

```powershell
New-Item -ItemType File -Force "$env:TEMP\adb.log" | Out-Null
icacls "$env:TEMP\adb.log" /setintegritylevel L
```

之后 `adb start-server` 直接用系统 `%TEMP%`，`TMP/TEMP` 不需要任何覆盖。**注意**：`%TEMP%\adb.log` 被清理掉（磁盘清理、Storage Sense）后 adb 会再次报同样的错，重跑上面两行即可。

**无线安装大文件卡住，`Sent` 不等于手机已收到**（2026-11-23 定案）：vivo V2507A 在原 Wi-Fi 下传输负载一出现就严重丢包，大 APK 实测只有 51–140 KiB/s，CLI 的 `Sent 67.94 MB` 只是电脑端写入本地 ADB 通道，随后仍会 `Unexpected end of channel` / `device offline`。重启只能暂时改善空闲 Ping，不能根治；换流式/非流式安装也无效。最终电脑改连手机热点（手机继续连上游 Wi-Fi），ADB 直连热点网关、不经过原路由器，安装期间 0% 丢包，同一 APK 约 18 秒成功。完整量化步骤与协议 trace 见 `docs/android-debugging.md`「无线安装大文件卡住」。不要把时间浪费在反复重配对或单纯增加安装超时上。

**构建环境**

- **JVM 写某个目录被拒，但 PowerShell 能写** → 这是安全软件按**可执行文件**拦截，不是文件权限。
  实测：当时 AS 自带 JBR 能写 `D:\gradle-home`，`D:\Android\jdk-17` 的 java 被拒，同一文件、同一用户。
  现在构建用独立 Temurin（`D:\Android\jdk-21`），写入正常；换任何 JDK 前都先验证它的 `java.exe` 能正常跑。
- **`native-platform.dll` 加载失败**（历史问题）→ 当时把 `GRADLE_USER_HOME` 挪出了用户目录；现在标准位置
  `%USERPROFILE%\.gradle` 实测可用（缓存已迁回，约 4.6 GB），不要再自定义 Gradle 主目录。
- **`AccessDeniedException: %TEMP%\global_synthetics_*`**（历史问题）→ 当时把 `TMP`/`TEMP` 指到 `.tmp-gradle`；2026-11-14 用默认 `%TEMP%` 全量重建通过，已不需要，`scripts/build.ps1` 里的覆盖也删了。
- **`FAIL_ON_PROJECT_REPOS` 冲突** → 本机 `GRADLE_USER_HOME/init.d/mirrors.gradle` 会注入阿里云镜像，`settings.gradle.kts` 不能设那个模式（镜像已同时写进工程，换机器也能用）。
- **AGP 9 内置 Kotlin** → 再加 `org.jetbrains.kotlin.android` 会直接报错。
- **compileSdk 必须是 37 + `compileSdkMinor = 1`** → `compose-bom-alpha:2026.11.00`（Compose 1.13-rc）要求 ≥ 37.1；只装 37.0 会解析失败。
- **`scripts/build.ps1` 必须是 UTF-8 带 BOM** → Windows PowerShell 5.1 对无 BOM 的 UTF-8 按 ANSI 解码，中文全角字符会吞掉行尾换行，把下一行代码并进注释（曾导致 `JAVA_HOME` 从未生效）。**用工具/AI 改这个文件后一定要重新写回 BOM**（`[System.Text.UTF8Encoding]::new($true)`），否则一改就坏。同一条坑对**任何**含中文的源文件都成立：2026-11-14 用 `Get-Content -Raw` + `File.WriteAllText` 给 `DetailScreen.kt` 补 BOM，整份中文注释变成乱码，且一个替换字符吞掉换行、把 `//` 注释与下一行的 `videoId` 参数并成一行，编译报的是「`DetailScreen` 没有 `videoId` 参数」。**补 BOM 要按字节前置 `EF BB BF`，不要过文本 cmdlet。**
- **Gradle daemon 占住 stdout** → 自动化采集输出时加 `MISSU_NO_DAEMON=1`，否则管道永远等不到 EOF。
- **Windows 11 Smart App Control 会拦新 exe，且报错像是杀毒软件**：`VerifiedAndReputablePolicyState = 1` 时，没有 Microsoft 信誉背书的新二进制会被拦，
  提示是「应用程序控制策略阻止了文件」。本机此前因此无法运行 cmdline-tools 23.0 的自带 JRE，卡巴斯基受信任/排除项也无效；
  2026-11-20 在 SAC=0 后已重新实测并升级，23.0 正常。关 SAC 不可逆（需重装 Windows 才能恢复），不要为了升级工具主动关闭它。
  若 SAC=0 时仍报临时目录或 SDK 锁文件不可写，先检查 CLI 和 `ANDROID_USER_HOME` 是否落在本工作区的 Low IL 下。
- **`libmissucore.so` 必须开启 16KB ELF 页对齐**：Android 16/17 16KB 页大小设备与模拟器要求 `LOAD` 段按 16384 字节对齐；`scripts/build-go-core.ps1` 固定注入 `CGO_LDFLAGS=-Wl,-z,max-page-size=16384`。Android 端仅通过 `res/xml/network_security_config.xml` 对 `127.0.0.1` 放行明文回环（外网维持全 HTTPS），并在 `proguard-rules.pro` 显式保留 `GoCoreNative` / `GoCoreCallback` 以免 R8 裁剪 JNI 反射入口。
- **桌面端构建在 `%TEMP%` Medium-IL 暂存再落盘**：工作区是 Low IL，`scripts/build-desktop.ps1` 在 `%TEMP%` 临时目录执行 `go tool mygo build -skip-installer`，产出后再移回 `.local\desktop\Missu.exe` 或安装到 Medium-IL 的 `%LOCALAPPDATA%\Programs\Missu\Missu.exe`（开始菜单快捷方式固定指向安装目录）。
- **KDoc 里不能出现 `/*` 序列**（例如写 `` `/api/playlists/*` ``）：Kotlin 支持嵌套块注释，这会开启一个
  新注释，把后面的代码整段吃掉，最后在**文件末尾**报 `Syntax error`——错误位置和真正原因完全无关，很难查。
  注释里引用路径通配时写 `…` 或 `/api/playlists/all` 代替。

**站点契约（最容易安静出错的地方）**

- **游客态不报错**：`/saved` 对游客返回 200 + 空列表，`/playlists` 对游客返回 200。所以「空结果」不能直接当成
  「真的没有」，登录可见的列表页必须先用 `reloginWithRemembered()` 确认会话（已实测）。
- **401 是会话失效、不是权限不足**：写接口（收藏 / 片单）用 401 表示需要重新登录，统一走 `withAuthRetry`。
  **例外**：登录接口自己的 401 表示账号密码错，要转成 `InvalidCredentialsException`，文案不能混。
- **`checkSession()` 的 302 判据失效**：本项已实测不成立，启动时不要据此判断登录态（详见「记住账号」）。
- **根路径接口**：片单与收藏挂在 `/api/...`，带 `/cn` 前缀会 404（`requestJson(rawPath = true)`）。
- **表单 `action` 可能是绝对 URL**：片单删除表单的 `action` 是 `https://missav.ai/cn/playlists/{id}`，
  再走「拼语言前缀」的构造函数会变成 `/cn/https://…` → **404**（实测踩过）。`postForm` 必须识别绝对 URL 原样使用。
- **更新与删除的表单形态不同**：更新是 POST 到编辑页自身（`action` 为空、没有 `_method`）；
  删除是 POST 到片单自身 URL 且带 `_method=delete`（Laravel 方法伪装）。两者都要先 GET 页面拿 `_token`。
- **片单有两种移除入口，别混用**：详情页面板是 `POST /api/playlists/remove`（body 要 `{dvdId, key}`，
  `key` 就是片单 id）；片单详情页是 `DELETE /api/playlists/{片单id}/{影片id}`（页面内联脚本
  `deletePlaylistItem()` 里的原始调用）。片单页只有片单 id，走前者需要先查一次 `key`，没必要。
- **站点首页 4 个板块来自同一次请求**：`GET /` 的 HTML 里就是 4 个兄弟 `<h2>`（新作上市 / 最近更新 / 無碼影片 / 隨機），不是 4 个接口——`getHome()` 只发一次请求。真正各自独立的是各板块「更多」指向的列表页（`/cn/new`、`/cn/release`、`/cn/uncensored-leak`、`/cn/random`），打开时才各发一次。当前 App 首页改用内置指南，不再调用 `getHome()` 或提供随机板块刷新；该解析器仅保留为 `:core` 的站点契约。
- **seek 画面预览不是 JSON 接口或 VTT**：详情页内联 Plyr `thumbnail` 配置直出 `pic_num`、单帧宽高、行列数与雪碧图 `urls`；`js/plyr-plugin-thumbnail.js` 用 `floor(目标时间 × pic_num / 视频时长)` 定位帧，再按行列裁切。只消费页面直出的 URL，不按番号或 UUID 推导；雪碧图 CDN 与媒体流一样要求站点 `Referer` 和 Android UA（缺省实测 403），Coil 请求必须显式携带。`DetailFixtureTest` 用真实 `detail.html` 锁住解析和帧定位。
- **筛选生效时 `sort=` 会挪到第二个参数、并被 HTML 实体化成 `&amp;sort=`**：`/today-hot?filters=chinese-subtitle` 的排序下拉
  链接是 `…?filters=chinese-subtitle&amp;sort=today_views`（2026-11-15 真机实测）。`parseListSort` 第一版只认 `?sort=` / `&sort=`，
  于是「一加筛选，排序名就退回默认」——正则与解析必须同时接受 `&amp;`。同一次实测也确认：`/today-hot`（热门那面列表）
  的 7 档排序、3 档过滤在站点上全都可用，所以它就该按普通列表页处理。
- **空结果页仍带 `.thumbnail.group` 外壳**：搜不到东西时页面残留一个没有 `<img>` 的卡片壳、外加一个指向域名/`#` 的锚点。按 `.thumbnail.group` 直接取卡片会解析出一张「标题是 missav.ai、没有封面」的幽灵卡片，UI 上就是一块空缩略图。规则：**id 必须含字母或数字，且必须有 `<img>`**，否则丢弃——这样空结果才会走到空态。
- **小说首批源与版本边界（2026-12-04 复核）**：七源为搬山人、cool18、Asura Novels、爱下电子书、全本小说 qb5、小说狂人、52书库。FoolYou 因首页列表价值不足且搜索 30 秒一次限制过严而移除；52书库按通用源接入，不能把用户给出的单书样本 URL 误解为单书适配范围。原作、精修版、改写版、同人与论坛讨论必须保留独立身份：《琼明神女录（新）》是持剑献钟改写，不是剑气长存原作续更；《六朝录》不属于弄玉六朝系列。纯文学网站的《金瓶梅》崇祯本一百回只作备用，不与词话本合并。`qishupu.com` 书页已变域名出售页；第一版主所测镜像有 2018 年旧目录与正文 404；`plwx99` 的 HTTP 200 只是混淆脚本跳转，均不可作为书源。
- **爱下电子书使用 HTML 发现 + JSON 目录**：搜索 `GET /bsearch?q=…&page=N`，热门明确使用月榜 `/hot/month/?page=N`，不使用日榜或总榜；最近更新 `/new/?page=N`，列表读取 `.u-list li`。作品链接必须先选有标题文字的 `/read/` 锚点，首张封面 `<a>` 可能没有 `title` 或文本，不能因此丢掉整条书目；详情 `/read/{bid}/`。完整目录优先 `POST /novel/clist/`，urlencoded `bid={bid}` 且带 `X-Requested-With: XMLHttpRequest`，`data` 中 `ctype=1` 是卷标题，普通条目用 `ordernum` 映射 `/read/{bid}/p{ordernum}.html`，空结果才回退详情真实章节链接。正文若直出 `token`，只对当前章追加一次 `?challenge={token}`，再读取 `section`，不把验证脚本当正文。封面读取真实 `img` 地址并过滤 `nopic`；本机直连首页和搜索返回 Tengine 403，但远程真实月榜、最近更新、搜索、详情与正文已确认有内容，仍需手机端完整验收，不能把本机 403 当成站点无此书。
- **qb5 搜索必须带 page，目录必须合并 JSONP**：浏览使用真实书库 `/shuku-{分类}-{page}.html`，分类选项解析 `.nav.w` 的实际 `/shuku-N.html` 链接，默认武侠分类 2，不是只有四个推荐位的首页；搜索为 `GET /?c=xs&a=sou&q=…&page=N`，不带 `page` 时实测 HTTP 200 空响应，带 `page=1` 才返回 `.hot > dd` 封面结果。作品详情 `/xs-{id}.html`，目录 `/xs-{id}/`，正文 `/xs-{id}/du-{chapterId}.html` 的 `#content` 已包含 `<!--PAGE N-->` 分隔的全部正文，不需逐页重取。目录首屏只有开头与末尾，中间列表由页面 `load_more()` 声明的 `/?c=xs&a=list.json&callback=…&book_id=…&b=…` JSONP 返回；`b` 按页面 `base64()` 的自定义字母表、循环位移 3 与随机夹字构造，解析回调中的 `content` HTML 后与现有章节合并、按真实数字 ID 排序。2026-12-04 实测《英雄志》首屏到 `du-24`、JSONP 从 `du-37` 开始，站点自身未返回 25–36，不虚构章题或猜补；其余真实条目保留。
- **小说狂人使用武侠仙侠真实榜单与直出目录**：最新 `/c/xianxia`、分页 `/c/xianxia/{page}`，总榜 `/c/xianxia/total`、分页 `/c/xianxia/total/{page}`；搜索 `/s/{关键词}/{page}`，统一读取 `ul.novel-list > li.novel-item-wrapper` 与 `ul.paginate`。分类选项来自 `.site-desktop-menu` 的真实 `/c/{category}` 链接，选择和分页替换路径中的分类段，默认 `xianxia`。详情 `/n/{id}` 的 `#chapter-list` 直出完整章节，正文 `/n/{id}/{chapterId}` 只取 `.chapter-detail .content`，`<br>` 是段落边界。封面读取真实 `img[src]`，过滤 `default_no_thumbnail/nocover`；页面明确 `referrerpolicy=no-referrer`，Coil 请求不带作品 Referer。
- **52书库按全站通用契约适配，不锁书籍名单**：热门读取真实男频点赞 Top200 `/nan/TuiJian.html`，最新读取 `/nan/` 的男频各栏目书目；搜索使用页面表单 `GET /so/search.php?q=…`，后续页按真实分页链接补 `m=no&f=_all&syn=no&p=N`，读取 `article.excerpt`，可返回 `wuxia/h5D4`、`yanqing/hxtY`、`chongsheng/04_b/bkgmj` 等不同栏目与层级。搜索 `.search-filter` 的栏目和排序真实链接映射为 `c` / `s` 筛选，与 `p` 分页共同保留；这些只作用于 52书库搜索。作品 ID 保存去掉 `.html` 的完整相对路径，不设置 `hqRn` 白名单或默认书名/作者；排除榜单、书单、作者、标签等非作品页面。任意作品详情为 `/{id}.html`，目录读取 `li.mulu` 中属于该 ID 的 `/{id}_{页码}.html`，正文只取对应 `article.article-content`。该站所有作品都以网站分页存储，模型统一使用 `PAGES`，不把页数伪称章节；移除分页控件、收藏推广和传送门。《娱乐春秋》只是其中一个样本，《山河英雄志》已用另一真实路径复核同一结构。
- **其余退出源保留调研边界**：维基文库词话本实际为十个卷页，MediaWiki API 已实测 429；8book《英雄志》目录虽含主线和《隆庆天下》，但本机正文被 Cloudflare 阻断且站点完结状态不可信。FoolYou 的真实目录、字体混淆与 30 秒搜索响应已完成过调研，但现阶段不交付该源；若未来重接任一退出源，仍须重新验证正文与使用价值。
- **Asura Novels 使用免费连载 JSON，不是付费电子书接口**：列表、热门与搜索为 `https://api.asurascans.com/api/novel-series`，参数 `sort=popular|latest`、`order=desc`、`limit=20`、`offset=(页码-1)*20`，搜索加 `search`；`meta.total` 决定下一页。`GET /api/novel-series/{slug}` 返回完整 `chapters`，`GET /api/novel-series/{slug}/chapter/{number}` 返回 `content_html` 与章题；`is_locked=true` 不生成可读章节，不解锁 shard/提前访问内容。作品元数据从列表精确匹配 `slug`，简介与正文 HTML 只解析不执行。`/api/novels` 实测是另一套付费电子书目录且忽略上述查询参数，禁止混用。API 与 CDN 本机可触发 Cloudflare，继续走共享 Cookie/验证层。
- **cool18 按论坛主帖建模**：最新首页直出 `const _PageData = [...]` JSON，只收 `rootid=0` 的主帖并清理 `subject` 内的分类 HTML；人气榜 `/index.php?app=forum&act=hot` 读取 `.rank-table`；搜索使用表单实际 GET `/bbs4/index.php?action=search&bbsdr=bbs4&act=threadsearch&app=forum&keywords=…`，读取 `section.section ul.thread-list`，不把精华热帖混入。详情与阅读为 `/bbs4/index.php?app=forum&act=threadview&tid=…`，只取 `h1.main-title` 和 `#content-section pre`，不抓广告、投票、跟帖或楼主推荐；`<br>` 与空 `<p>` 都是段落边界。所测第 133 帖把同一正文连续重复两遍，完全相同的左右两半需去重。书库藏文 `tid=14131297` 是多作品总目录，不能假装成单书章节；多帖长篇在确认合集结构前保留主帖级阅读，不按 tid 猜上一帖/下一帖。
- **搬山人优先真实 JSON 搜索**：页面 `static/js/novel/search.js` 实际调用 `GET /api/search?keyword=…&page=N`，响应 `model.data/totalPage`；作品使用稳定 `slug`，封面取 `coverUrl`。周榜 `/rank/week`、全部小说 `/all/0-0-0-0-0-0-1-N/`、详情 `/novel/{slug}` 与正文 `/novel/{slug}/{chapterId}` 是服务端直出 HTML。搜索页和详情页的热搜 `.search_hot_box.novel_list` 与真实结果复用类名，不能混入；正文 `.chapter_content_box > p` 内 `.z.count_*` 是评论计数，必须移除；目录保留序言、卷简介等真实条目，不凭“游客”或日期判断收费。站点自报完结状态与推荐分不可直接作为质量结论。全部小说 `/all/频道-分类-年龄-状态-字数-标签-排序-页码/` 是浏览目录而非关键词搜索；App 从 `.tag_box`、`.select_box` 与 `.tag_filter_box` 的真实链接解析七组选项，选择和分页都保留路径条件，不把参数塞进 `/api/search`。
- **漫画共用模型不等于统一传输协议**：`ComicSourceApi` 统一浏览（热门 / 最新或站点分类）、搜索、详情与章节图片，但每个站点只消费自己真实的契约。默认搜索当前源；「全部源站」通过 `ComicRepository.available` 并发取各源第一页，分源展示、独立重试，查看全部才进入单源分页，不做跨源混排。`ComicHistoryStore` 以源站 + 作品 ID 保存最近章节与页码，历史卡片直接续读；`ComicFavoriteStore` 用同一身份保存本地收藏，详情页或阅读页均可切换，收藏卡片有历史时续读、无历史时从第一章开始，不跨源合并。MyComic 的 `x-data` 章节 JSON 在 `chapters:`、数组 `[` 后及末尾 `}` 与 `]` 之间可能出现换行空白，解析必须接受这些空白，不能要求 `[{` 或 `}]` 紧邻。项目级 `reverse-api-engineer` 技能由 `skills-lock.json` 固定上游提交；本次只安装技能文档，没有安装或运行它的 CLI、浏览器与模型生成代码。
- **拷贝漫画优先 JSON**：真实可用主机是 `https://api.2024manga.com`，列表 `/api/v3/comics`（`ordering=-popular|-datetime_updated`）、搜索 `/api/v3/search/comic`、详情 `/api/v3/comic2/{path}`、章节组 `/api/v3/comic/{path}/group/{group}/chapters`、图片 `/api/v3/comic/{path}/chapter/{uuid}`，统一带 `platform=3`。2026-11-22 实测热门返回 `total=123985`，详情与阅读均有真实内容。`api.mangacopy.com` 同名列表虽然 HTTP 200，却返回 `total=0`，不能以状态码判断可用；`chapter2` 在该主机实测 404，阅读使用 `chapter`。详情默认读 `default` 章节组，超过 100 话按 offset 连续取完。
- **MyComic 使用直出 HTML**：简体前缀 `/cn`，列表 `/comics?sort=-views|-update&page=N`，搜索加 `q`；卡片为 `div.grid > div.group`，详情为 `div[data-flux-card]`；状态后的元数据容器按直接子元素分组，第一组链接是作者，第二组起才是标签，不能把全部链接都作为作者。章节位于 `x-data` 的 `chapters:` JSON 数组，站点按新到旧排列，适配时反转为正序；阅读页图片为 `img[x-ref]`。结构与当前 Keiyoushi MyComic 源一致；本机直接 HTTP 请求会遇 Cloudflare，应用内由共享验证层处理。封面与正文图片也必须走同一个 `CookieManager` 并携带 `/cn` Referer，不能只让 HTML 请求通过验证。实际封面图床是 `biccam.com`；2026-11-22 实测不带 Referer 返回 403，带 `Referer: https://mycomic.com/cn` 返回有效 JPEG。
- **Toonz 使用 Next.js 直出 HTML + 章节 JSON**：列表 `/manhwa/browse?sort=popular|latest&page=N`，搜索 `/search?q=…&page=N`；只接受带封面或 `h3` 标题结构的 `/manhwa/{slug}` 作品卡片，避免把 `Top Rated` / `Most Popular` / `Trending` / `Most Favorited` / `Browse` 五个栏目导航误当成作品，也避免评论与推荐误入。详情从 `[data-report-context][data-comic-id]` 读取数字作品 ID，完整章节使用页面组件实际调用的 `/api/comics/{id}/chapters`；响应 `slug` 自带 `chapter-` 前缀，拼阅读路径前必须去掉，`chapterNumber` 的尾零按站点显示去除。阅读页 HTML 只直出前几张 `<img>`，完整图片在 Next.js 水合数据的 `chapter.images[].filename` 中，需与直接图片合并去重，不能只读首屏 `<img>`。2026-11-25 已用真实详情、章节 JSON 与阅读页复核；本机其他请求曾触发 CF，应用仍走共享验证层。
- **ManhwaDen 使用 Madara HTML + 搜索 JSON**：列表 `/page/N/?m_orderby=views|latest`，只解析 `.page-item-detail`，下一页读取 `.wp-pagenavi a[rel=next]`。搜索优先按站点 `script.js` 调用 `POST /wp-admin/admin-ajax.php`，表单为 `action=wp-manga-search-manga&title=…`；2026-11-25 实测 HTML `/?s=jinx` 对部分直连请求返回 `no-results not-found`，而 JSON 返回 5 条真实结果，因此不再依赖 HTML 搜索页。该接口只给标题、URL 和类型，没有分页或封面字段，搜索结果按实际响应展示，不伪造分页；封面再按结果 URL 请求 `/manga/{slug}/` 详情页，只读取 `.summary_image img` 的真实 `data-src/src`，不额外请求章节。详情为 `/manga/{slug}/`；原始详情只有章节占位，必须再按页面 `manga.base_url + ajax/chapters/` 发空表单 POST，解析 `li.wp-manga-chapter` 并反转为正序。阅读图片只取 `.reading-content img` 的 `data-src/src`，过滤占位与空地址并携带章节 Referer。部分章节使用 `remanhwa.me` 的超长 AVIF；2026-11-25 真机复核《The Maid: Where Milk and Honey Flow》第一章，前 8 页（第 1 页为 720×14927）请求均返回 200，但系统 `HeifDecoderImpl` 对超长图返回空帧，较短的第 9 页（720×7955）可解码。全局 Coil 因此注册 `avif-coder-coil` 的 `HeifDecoder.Factory()`，按原始尺寸使用专用解码器，不能靠降低清晰度绕过。2026-11-25 已用真实列表、详情、章节响应和阅读页复核。
- **Comix 使用签名 JSON API**：`/api/v1/manga` 列表与搜索（热门 `order[views_total]=desc`、最新 `order[chapter_updated_at]=desc`、搜索 `order[relevance]=desc`），浏览默认只带 `safe` / `suggestive`，主动搜索带 `safe` / `suggestive` / `erotica` / `pornographic`；详情 `/api/v1/manga/{hid}`，章节 `/api/v1/manga/{hid}/chapters`（按官网章节面板使用 `limit=30`，首屏与详情元数据并发拉取后先呈现首批章节，再依 `meta.lastPage` 按 5 页并发分批流式补齐；因 Comix 为多汉化组/多语言聚合源、同一章节号存在多条不同 `id` 的版本，按归一化章节号去重并依英文/未标语言 > `isOfficial` > 非单行本 > `votes` > 带标题择优保留 1 条；同时复用 `ComicRepository` 短期内存详情缓存避免详情→阅读器重复全量拉取），阅读 `/api/v1/chapters/{id}`。`_` 是当前 `kid` + `.` + 对规范化路径和排序参数计算的 16 字符签名（`.` 分隔符下服务端仍返回 JSON `{ e }`，可用现有 1024 字节旋转异或直接解密；站点新版前端默认 `~` 分隔符对应 `application/octet-stream` 原始字节 + Raw Deflate）。2026-12-12 实测原域名 `comix.to` 改为域名迁移公告页，正式新域名迁移至 `https://comix.li`（官方发布页 `https://mycomix.info/` 列出 `comix.li` / `comix.st` / `comix.ws`），且前端将密钥构造移入 VM 混淆的 `secure-*.js`；2026-12-15（`X-Build-Id: tq0jd3`）实测签名密钥由 `ctp` 轮换为 `d3e`；2026-12-20（`build: tqblsl`）实测轮换为 `s3e`，且同款 VM 混淆器每次重新编译都会随机重排 VM 入口参数顺序、函数与 `prototype` 声明位置、紧凑指令读取顺序、以及将常量 tag / header 位掩码提取为模块级整型变量。同时实测章节图床（如 `blogofanna.site`）要求无 Referer（网页 `<img>` 声明 `referrerpolicy="no-referrer"`），携带 Referer 会返回 403，因此 `ComixApi` 图片统一不带 Referer。`ComixCrypto` 默认内置最新 `s3e` 材料，并在触发 `key_retired` / `Invalid token` 403 时优先从首页 `modulepreload` 直取 `secure-*.js`（回落 `main-*.js` / `apicore-*.js`）按 `failedKeyId` 单飞刷新，交由 `ComixMaterialParser` 在纯 JVM 内静态解码 VM 字节码函数（动态推导 VM 索引槽位、全文件定位 `prototype` 与 `navigator.*`、解析顶层整型常量、归一化交换律槽位与动态推导紧凑指令顺序）还原 `kid` 与 1088 字节材料后重试，同时保留 `mycomix.info` 域名自动发现；当接口返回 Comix 自研 JSON WAF（`HTTP 403 {"error":"captcha_required","challenge":"/@waf/challenge"}`）时，`ComicHttpClient` 以 `ChallengeKind.COMIX_WAF` 打开 `/@waf/challenge` 验证浮层，用户完成验证跳离验证路径后刷新系统 `CookieManager` 并重试原 API。
- **WEBTOON 使用排名 HTML + 官方页面脚本调用的 JSON**：热门 `/en/ranking/popular` 与第二榜单 `/en/ranking/trending` 均直出 30 条作品，分别兼容桌面 `_ranking_title_a` 与移动端 `_titleItem` 卡片，不伪造分页，也不再用搜索页仅 9 条的推荐接口或单日更新列表代替；搜索 `/en/search/result?keyword=…&searchType=WEBTOON&start=N`，只接入 ORIGINALS，不把 CANVAS 结果误拼成官方作品地址。作品 ID 保存完整 `/en/{genre}/{group}/list?title_no=…` 相对路径，详情元数据读取详情 HTML；章节使用 `/api/v1/webtoon/{titleNo}/episodes?pageSize=30`，按 `nextCursor` 连续取完并按 `episode_no` 正序排列，不能只读详情页的空章节容器。阅读页正文图片位于 `var imageList` 的对象数组，只读取其中的 `url`，不混入推荐与章节缩略图；`webtoon-phinf.pstatic.net` 图片由 `ComicImageInterceptor` 统一携带 WEBTOON Referer。
- **顶漫画使用直出 HTML + 阅读配置**：热门读取首页「本周热门」的 12 条 `.manga-card`，最新 `/new?page=N`，搜索 `/search?query=…&page=N`，不能使用未被表单声明的 `keyword`。详情 `/comic/{id}.html` 读取 `#mangaTitle`、`#mangaCover`、作者、状态、标签和 `#chaptersGrid`；首屏可能只有 24 条，出现 `#loadMoreBtn` 时必须按按钮脚本向 `/comic/{id}` 发 `POST application/json`、请求体 `{}`，读取 `data.chapters` 的 `id/chapterName` 一次补齐全部章节，不能只保留首屏。首屏和接口都按新到旧排列，适配时反转为正序；接口返回空列表时回退到已经解析的首屏章节。阅读 `/chapter/{漫画id}-{章节id}.html` 的 `.images` 初始只有加载占位，真实配置为脚本中的 `num=eval("N")` 与 `pasd` 基址，按页面自身循环生成 `1.webp…N.webp`；解析配置但不执行 JavaScript。
- **Lagoon Scans 使用 MangaReader HTML + 阅读器 JSON**：列表 `/manga/?order=popular|update&page=N`，搜索同路径使用 `s`；卡片只取 `.listupd .bs`，下一页读取 `.pagination a.next.page-numbers`。详情 `/manga/{slug}/` 的 `#chapterlist` 已包含完整章节，无需 Madara 的 `ajax/chapters`。阅读页 `#readerarea` 初始为空，图片在 `ts_reader.run({...})` 的 JSON 参数里；用括号与字符串状态提取对象，不执行脚本，并按 `defaultSource` 选择 `sources[].images`，而不是误用第一条线路。
- **Asura Scans 使用 series JSON + Astro props**：列表与搜索统一请求 `https://api.asurascans.com/api/series`，参数为 `sort=popular|latest`、`order=desc`、`limit=20`、`offset=(页码-1)*20`，搜索增加 `search`，下一页依据 `meta.has_more`。作品 ID 使用稳定 `slug`，详情 `/comics/{slug}` 由站点重定向到带随机后缀的当前地址，避免收藏因后缀轮换失效。完整详情与章节在 `astro-island props` 中，属性 HTML 解码后是 Astro 的 `[类型,值]` 包装 JSON，必须递归解包后读取 `title/description/chapters`；付费或仍在提前访问期的章节不伪装成可读章节。阅读同样从 props 的 `pages` 取图；普通项直接使用 `url`，带 `tiles/tile_cols/tile_rows` 的项把排序元数据放入 URL fragment，`AsuraImageInterceptor` 在应用层按源图块与目标图块映射还原后再交给 Coil，不能直接显示乱序原图，也不把 Bitmap 类型带进纯 JVM `:core`。`cdn.asurascans.com` 对空 UA 返回 403、对 OkHttp UA 会断连，封面与正文图片由 `ComicCover` / `ComicReaderImage` 通过 `comicImage` 扩展把 Android Chrome UA 和 `ComicImage.referer` 直接写入每次 Coil `ImageRequest`，`ComicImageInterceptor` 仅作主机兜底，不能再只依赖全局拦截器。
- **卡拉漫画使用 MacCMS 风格 HTML**：列表 `/list/{分类}/page/N.html`，分类为 `All`（全部，默认）、`Kc`（韩漫）、`Jc`（日漫）、`Cc`（中漫）、`Ec`（欧美）、`Oc`（其他），切换后从第一页加载；只解析 `ul.stui-vodlist` 内的卡片，不读取首页轮播、热播推荐或月榜。页面直出下一页地址，滚动到底自动加载，下一页与 Referer 均沿用当前分类。搜索 `/search/wd/{关键词}.html`，翻页 `/search/page/N/wd/{关键词}.html`；详情 `/comic/{id}.html`，章节 `/chapter/{id}-{线路}-{序号}.html`，只保留章节最多的线路并按 URL 尾号正序排列。部分页面把正文编码在 `rawHtml` JSON 字符串里，必须解析字符串而不是执行 JS；章节里的 `player_aaaa.url` 指向 `image.kalaimg.top` 阅读器，自动跳转令牌要追加 `cf_verify` 后重取。2026-11-22 已用真实 All 列表、详情、章节、阅读器配置和最终 WebP 图片复核。
- **Hanime1 使用直出 HTML（2026-12-21 真实浏览器 DOM 复核）**：站点无公开 JSON 接口。列表与筛选为 `GET /search?genre=…&sort=…&duration=…&page=N`，`genre` 支持 `裏番 / 泡麵番 / Motion Anime / 3DCG / 2.5D / 2D動畫 / AI生成 / MMD / Cosplay / 新番預告 / 全部`，`sort` 支持 9 档（含 `讚好比例 / 時長最長 / 他們在看`），`duration` 支持 9 档；「裏番」与「泡麵番」直出 `.home-rows-videos-div` 竖版 2:3 封面（268×394），其余类目与搜索直出 `.video-item-container` 横版 16:9 卡片（含 `.duration` 与 `.subtitle a` 发布方），解析层直接依据 DOM 是否包含 `.home-rows-videos-div` 声明 `VideoCardAspect`；服务端 `search?query=…` 原生兼容简繁互通，无需客户端简繁转换，而详情标签的精确筛选参数为 `tags[]={tag}`（标签文本末尾带 `(N)` 投票计数后缀，提取前须剥除），关键词、发布方与标签查询均与默认浏览页共用 `/search` 的 `genre / sort / duration / page` 组合筛选（默认 `genre` 取 `全部` 并置首，UI 与浏览页同构呈现 L4 分类条与右上 Tune 抽屉，偏好经 `VideoSourceStore` 按 `BROWSE / TAG / SEARCH` 作用域分组持久化，标签组与搜索组各自沿用上次偏好且不覆盖主浏览记忆）。详情 `/watch?v={id}` 直出多画质 `<source size="1080|720|480">` MP4 流、发布方 `a#video-artist-name`（等价厂商/作者，点击进单源搜索）、正文 `.video-description-panel .video-caption-text`、统计行 `.video-description-panel .hidden-xs`（含发布日期与观看次数）以及同系列播放清单 `.video-playlist-wrapper .video-title a[href*="/watch?v="]`（页面含桌面/移动双份且倒序排列，解析时按 id 去重并仅多集时反转为正序填入 `episodes`，切集走 `resolveEpisode` 拉目标分集流）；UI 控件全部在 `:app` 侧 `VideoSourceLabels` 映射到四语 `strings.xml`，片名与标签保留站点原文；契约由 `Hanime1VideoApiTest` 离线锁定。
- **漫画验证复用同一浮层**：`ChallengeRequest` 携带完整 URL 与 `CLOUDFLARE / ACCESS_BUTTON` 类型，OkHttp 与 WebView 继续共享系统 `CookieManager`。MyComic 走 CF；Kalamhw 的 `<title>安全验证</title>` + `#vb` 页面必须等用户点击站点按钮并离开验证页，不能把它当正常 HTML 交回，也不能把页面里的 `omo_token` 写死进应用。
- **漫画章节展示顺序可切换**：各源先归一为正序；详情页可切倒序并全局持久化，切换只重排现有列表。开始阅读不受展示顺序影响，始终打开原始第一章。
- **漫画阅读页需要真实宽高比，且必须显式处理 Coil 3 的位图上限**：Coil 3 的 `AsyncImage` 按最小约束测量，在 `LazyColumn` 里只有 `fillMaxWidth()` 会得到零高度；改用 `rememberAsyncImagePainter` 按真实宽高比布置。虽然该 API 默认请求原尺寸，Coil 3 仍用 `maxBitmapSize=4096×4096` 限制分配位图。2026-11-24 真机实测卡拉与拷贝源的同一长图原始为 534×14998，默认链路实际只解码到 146×4096，再铺满 1260px 屏宽导致严重模糊；阅读请求单独设置 `ImageRequest.Builder.maxBitmapSize(Size.ORIGINAL)` 后用户验收清晰。不要把全局上限关掉，封面与其他图片仍保留默认内存保护。
- **Cloudflare 挑战会真的落在手机上**（2026-11-14 真机实测，2026-11-15 又触发过几次）：那时是**独立 `ChallengeActivity`** 版本——
  冷启动加载首页被 403 挑战，验证页里 Cloudflare 的 JS 挑战 1–3 秒自动通过，`cf_clearance` 落进共享 `CookieManager`，
  重试原请求后首页正常加载，全程无需用户操作。PC 的 JVM 请求同样会被挑战（`cf-mitigated: challenge`），
  所以这条链路不是"未验证的兜底"：改任何 Cookie 相关代码都必须保证 OkHttp 与 WebView 共用系统 `CookieManager`，
  否则验证过了仍然 403。
- **浮层里的真实挑战已取证，含一次自然触发**：
  - 2026-11-15 05:02（临时 harness 强制抬起）：WebView 打开 `https://missav.ai/cn` 收到**真的挑战页**
    （标题 `Just a moment...`，最终地址 `https://missav.ai/dm247/cn`）——**`Dialog` 窗口里的 WebView 能正常渲染
    Cloudflare 挑战**。页面先显示 "Performing security verification / Ray ID …"，随后给出 **Turnstile 勾选框**。
  - 2026-11-15 06:11（**自然触发**，用户点「今日热门」）：`shown path=/today-hot?sort=today_views` →
    `page={"t":"Just a moment...","d":false,…}`（两次）→ `finish passed=true attempts=23 in 11963ms html=0`。
    即真 403 → 浮层淡入 → 挑战页渲染 → Turnstile 勾选 → clearance 到手 → 收工，全程约 12 秒。
    这一条把「入口从没自然触发过」划掉了。
  - 按此把**等待按「可能要几十秒」设计**，不要按「1–3 秒必过」假设；已显示的真实交互挑战不再受 60 秒硬超时限制，隐藏探针和无法识别页面仍保留失败上限。
  - **仍未验**：通过之后那次重试的完整链路（`:core` 既有逻辑，本次未改）。
- **只按 cookie 判「通过」会误判（已实测并修掉）**：那次 harness 在 10s 时塞了一个假 `cf_clearance`，旧逻辑立刻判定通过
  并去读 HTML，而页面仍停在挑战页（`html=44698` 正是挑战页本身）。真机上「cookie 还在但页面仍是挑战页」很容易发生——
  cookie 由别的出口 IP 签发、或刚被站点作废。现在判通过前会再用 `document.title` 确认页面已离开挑战页（`Just a moment` 不算过）。
- **两种页面、两套配色**（2026-11-15 05:35 与 06:11 两次实测——后者推翻了我先前「注入 `color-scheme` 就够」的判断）：
  - **站点自己的页面**：`html` / `body` 背景都是 `rgba(0, 0, 0, 0)`（透明），`body` 没有显式 `color`，所以底色一直是我们给的；
    默认文字颜色由 `color-scheme` 决定（探针实测：设 `dark` → `body.color = rgb(255,255,255)`，设 `light` → `rgb(0,0,0)`）。
    做法：WebView 背景 = `surfaceContainerLow`，注入 `document.documentElement.style.colorScheme`。
    暗色下是站点原生深色皮肤，浅色下深字浅底。之前「看起来固定亮」其实是我给 WebView 垫了白底。
  - **Cloudflare 挑战页是另一套 CSS，只认浅色**：浅色版连 `body` 背景都没有（下发源码里只有 `body{display:flex…}`，
    文字色来自 fallback 的 `html{color:#313131}`），**它假设画布是白的**。于是上一版「深色主题 + 注入 color-scheme」
    在 06:11 现场成了**深底深字**：实测 bg `#101010`、文字最亮 `#313131`，对比度 **2.15:1**。不是选错颜色，
    是这页默认拿白画布当底。
  - **CF 自带深色版**：从它下发的 `chl_page` 脚本里读得到
    `@media (prefers-color-scheme: dark){body{background-color:#000;color:#f2f2f2} body a{color:#82b6ff} …}`
    （还带页脚分隔线、提示框 `#313131` 一整套）。问题在于它挂在媒体查询上，而 **WebView 的 `prefers-color-scheme`
    恒为 `light`**。
  - **「让系统/应用变深色」这条路已证伪**：06:11 那次 `themeMode=SYSTEM`、系统深色、Activity 的 `uiMode` 本来就是 night，
    探针仍报 `d=false`。别再试第三次（覆写 WebView context 的 `uiMode`、`androidx.webkit` 的算法压暗都试过、已回退）。
  - **现在的做法（`applyPageTheme`）**：只在**深色主题 + 标题确实是挑战页**时，从 CSSOM 里把
    `prefers-color-scheme: dark` 那组规则「解包」成无条件规则重放——**配色仍是 CF 自己的**，只是不再受媒体查询限制；
    再把 `html,body` 背景设成 `transparent` 交回 Compose 的容器色，并留一条 `html{color:#F2F2F2!important}` 兜底。
    CF 的样式可能晚于 `onPageFinished` 注入：解包到 0 条就按轮询（500ms）重试，抓到即停（`dataset.rules` 记状态，不重复注入）。
    浅色主题**什么都不注入**——页面本来就是浅色皮肤，落在浅色容器上正好。
  - 已离线验证（Chrome 无头 + 真 DOM fixture）：解包成功（body/h1 → `#f2f2f2`、链接 → `#82b6ff`，重复调用不重复注入）；
    样式迟到的竞态也覆盖了（先返回 0、样式到了再解包能抓到）。
  - **挑战页的文案语言由 `Accept-Language` 决定，不是我们维护的**（2026-11-15 06:56 实测）：
    WebView 自己发的是 `en-US,en`（引擎/系统决定），OkHttp 那边写死 `zh-CN` —— 两个客户端对同一站点
    报不同语言。现在两处都改成由内容语言派生（`SourceConfig.acceptLanguage()`），
    同一出口下 `zh-CN` 会拿到中文挑战页（`请稍候…`）、`en-US` 拿到英文（`Just a moment...`）。
    所以「中文界面显示中文挑战页」不需要翻译维护，跟着这个头走就自动成立。
    WARNING: `loadUrl(url, extraHeaders)` 的额外头只保证作用于**主文档**，子资源不保证——
    挑战页文案在主文档里，够用。
  - **仍不完美**：Turnstile 勾选框是**跨域 iframe**，主题由 CF 页面决定，我们改不到——深色主题下它会是一块浅色小部件
    （05:02 / 06:11 两张现场图都能看到）。要连它一起变深，只能让引擎的 `prefers-color-scheme` 变 true，那条路上面已证伪。
  NOTE: 它的主题确实写在 iframe 的 URL 里（实测在无头 Chrome 上抓到
  `…/turnstile/f/av0/rch/…/dark/fbE/new/normal?lang=auto`），也就是说 CF **会**渲染深色小部件——
  只是它按页面的 `prefers-color-scheme` 取 `dark|light`，而我们的 WebView 恒报 light。
- **浮层先隐形，确认真挑战才立即淡入**（2026-11-15 05:52 实测）：窗口照常存在（Chromium 才认为它可见、
  挑战才跑得起来），但内容先保持 `alpha = 0`。已识别且有正文的正常页面直接走「代取 HTML」，全程不显形；
  已识别的非空普通页迟迟不 complete 时，到 `GIVE_UP_ATTEMPTS`（≈6 秒）交回 OkHttp 重取，也不显形。
  **空白或探针未返回只是正常导航也会经过的暂态**：2026-11-17 曾把它们设成立即显形，导致正常详情先闪出
  防护层、随后读到正常标题与完整 HTML；现在这两类必须持续到 `GIVE_UP_ATTEMPTS` 才显示等待状态。
  预览通道（debug 构建的 `challenge_preview`）不受这条限制，它本来就是把浮层抬出来看的。
  实测那次：`shown` → `page=<站点标题>` → `finish passed=true … in 1659ms`，而屏幕上是正常加载中的首页，全程没有浮层。
  WARNING: 静默期里窗口会吃掉触摸（应用本来就在等这次请求），所以能接受；但别把它当成「用户可继续操作」。
- **取证钩子（只对 debuggable 构建生效）**：浮层每次抬起都会写事件行 + 存截图，事后判读，不必守在设备边上：

  ```powershell
  adb logcat -s MissuChallenge
  adb pull /sdcard/Android/data/app.missu/files/challenge/   # events.log + PNG，只留最近 12 张
  ```

  事件：`shown path=…` / `page={"t":…,"c":…,"r":…,"d":…,"bg":…,"fg":…} url=…` /
  `finish passed=… attempts=… in …ms html=…` /
  `cancelled …`。`page` 里的 `t` 是标题（分辨挑战页与真页面）、`d` 是 `prefers-color-scheme`、`bg`/`fg` 是 `body` 的计算色
  （判读「页面为什么读不清」的直接证据）。
  截图：抬起后 0.4s、`onPageFinished` 时、结束时各一张；`page` 那张是判读「挑战页有没有真的渲染出来」的关键。
  挑战页的 DOM 会另存一份 `challenge-*.html`（每个请求只存一次）——不必再等一次现场就能看 CF 怎么写页面、
  Turnstile 带什么参数。
  **NOTE**：vivo 的 logcat 会把 URL 打成 `****`，完整 URL 只在 `events.log` 里——判读以文件为准。
- **两层判定（2026-11-15 06:52 收紧，都基于真机/真响应实测）**：
  - **层 1，`:core` 判"这个响应是不是挑战"**：只认 CF 自己的两个信号——`cf-mitigated: challenge` 头、
    正文里的挑战页标题正则。**裸 `403` 不再算挑战**（权限/风控/CF 的 block 也都是 403，抬一次浮层只会白等最多 60 秒）；
    真实挑战这两样一直都在（客户端 06:11 与 PC 侧抓包一致），裸 403 从未单独起过作用。
  - **层 2，`:app` 判"浮层里这一页是不是挑战页"**：`window._cf_chl_opt` 标记 **或** 标题匹配，任一即算。
    标记优先——因为**标题会被本地化**：同一站点，我们的 WebView 收到 `Just a moment...`，
    无头 Chrome 收到的是 `请稍候…`（06:52 实测）。旧代码只认英文，遇到后者会把挑战页当正常页、
    把它的 HTML 交回请求（05:02 那次 `html=44698` 就是这种翻版）。
  - 已识别且有正文的正常目标页保持 alpha 为 0；真挑战立即显示等待状态，空白外壳与暂时无法识别的页面持续约 6 秒才显形，避免把正常导航暂态误报成挑战。
  - **只用 `_cf_chl_opt` 一个标记**，两个方向都验过：
    正样本＝抓下来的英文 403 正文、以及无头 Chrome 上那张中文挑战页（`请稍候…`）；
    负样本＝**真机 WebView 里的站点正常页**（`t="MissAV | 免费高清AV在线看"`、`c=false`）、`example.com`、预览 fixture。
    没有再加「资源里出现 `/cdn-cgi/challenge-platform`」这条：它覆盖的资源面比一个标记宽，
    CF 正常页面是否也拉那套脚本我们**没验过**——已验证足够的信号不替换成面更大、未验证的信号。
- **「看到的是正常页面」不等于误触发**：命中后 `withChallengeRetry` 用 `handler.verify(/)` 抬起浮层，
  WebView 里通过后显示的就是**真实页面**（所以看起来"直接跳过了"）；页面请求优先把浏览器已经渲染完的
  那份**有正文**的目标页 HTML 直接交回（省掉一次可能再被 403 的重取），拿不到 HTML 才让 `cf_clearance` 落进共享
  Cookie、重试原请求。`readyState=complete` 也可能只有空 body 的 document 外壳（实测 outerHTML 仅 39 字符），
  它不能交给解析器，也不能走普通页面约 6 秒的「视为通过、交回重取」分支；显示等待并继续轮询，
  只有有效正文才直接交回，普通页面宽限期后可交回 OkHttp 重取，最终失败才提供手动重试。
  `cf_clearance` 本身不再视为通过信号：2026-11-22 实测旧 Cookie 让首次探针在 `attempts=1` 就以 `html=0` 误判通过，
  结束截图仍全黑，随后 OkHttp 重试继续被挡。因此已删除「有 clearance 且暂时没识别成挑战页就成功」的分支。
  同日另一现场中，页面已经变成正常「今日热门」（`c=false`、正文 1117 字），但整页 `outerHTML` 的 JS 回调未结束，
  浮层便一直停在等待文案。现在探针有 2 秒超时、整页读取有 10 秒超时；读取失败可以交回 OkHttp 重试，不能无限等待回调。
- **验证循环必须按域截断**：每个请求最多自动验证一次，验证后的重试仍被挡就返回可重试错误，不再自动抬下一轮。
  `ChallengeState` 以协议 + 域名 + 验证类型隔离队列；同域并发等待同一结果，完成后 15 秒内的重试共享通过状态，
  不同站点的 `cf_clearance` 绝不互相背书。旧版不区分域名、每个请求自动两轮，在多源并发下会连续甚至反复抬窗，
  这套行为已移除。已显示的真实交互挑战不按时长自动判负，用户可完成或取消。
  判读"真的通过"看三处：① 浮层自己消失；② 之后原请求返回了内容；③ `app_webview/Default/Cookies` 里出现 `cf_clearance`。
- **两个未处理的指纹矛盾（2026-11-15 06:56 实测，改之前先想清楚）**：
  - **UA 与 UA-CH 打架**：`SourceConfig.DEFAULT_USER_AGENT` 把 UA 钉在 `Chrome/131.0.0.0`，
    而引擎是 157、请求头里 `Sec-Ch-Ua: "Android WebView";v="157"`。站点看到的是「UA 说 131、
    客户端提示说 157」——典型的可疑客户端特征，可能是被挑战频率偏高的原因之一。
    WARNING: 改 UA 会作废现有 `cf_clearance`（CF 把 clearance 绑在 UA 上），要改得单独决策。
  - **`X-Requested-With: app.missu`**：WebView 实际发出的头里有它，而我们代码只给 OkHttp 设过
    `XMLHttpRequest`，**没给 WebView 设过**，来源未查明（怀疑是 vivo 的 WebView 加的）。同样是非标准信号。
  - 验证方法（不用等挑战）：预览通道加载 `https://httpbin.org/headers`，截图就能看到真实请求头——
    `adb shell am start -n app.missu/.MainActivity --es challenge_preview https://httpbin.org/headers`。
- **`cf_clearance` 还在 ≠ 不会再被挑战**：2026-11-14/15 的几次触发都发生在 cookie 有效期内（实测该 cookie 的 `expires_utc`
  到 2027-11-14，约一年），说明站点会**主动作废**它——挑战出现频率与 cookie 过期无关，别按"过期时间"做任何优化。
- **不要试图按需制造挑战（2026-11-15 全部试过，都不可靠）**：触发与否由站点按「出口 IP + 指纹 + 当时的风险分」
  实时判定，客户端没有开关。四次尝试的实测结果：

  | 手段 | 结果 |
  | --- | --- |
  | 删 `cf_clearance` 后冷启动（先后 3 次） | 只有 05:18 那次进了浮层；另两次无反应 |
  | 连 `__cf_bm` / `_cfuvid` 一起删 | 无反应——**那一刻 missav.ai 一个 CF cookie 都没有，站点照样放行** |
  | 把 UA 换成旧浏览器（Chrome/70） | 无反应，首页照常 |
  | 换代理节点 / 关 Clash 直连 | 前者无反应；后者报「网络连接中断」 |

  「删 cookie」的真实作用是**拿掉免检通行证**：站点当刻若在检查非浏览器客户端，OkHttp 才会被 403；
  站点不检查时删了也白删。所以它是必要非充分条件，不能当触发器用。
  WARNING: 关掉 Clash 直连那次失败是 **Clash 的 fake-ip DNS 缓存**（域名已解析成 `198.18.x.x`，Clash 一停就不可达），
  不是没网。真要重试这条杠杆，必须停 Clash 后**等 30–60 秒让 DNS 缓存过期**（或切飞行模式，但那会断 adb）再冷启动。
- **验收方式：等自然触发，用钩子判读**。日常使用（尤其是退出再登录这类操作）本来就会不定期撞上，
  触发后 `adb pull /sdcard/Android/data/app.missu/files/challenge/` 就能判读：
  ① `page={"c":true}` 是挑战页的标记（`t` 只作辅助——它可能是中文）；② 有没有 `finish passed=true`；
  ③ `page-*.html` 用来验证「代取的 HTML 能不能被解析器吃下去」；
  ④ `page={"d":…,"bg":…,"fg":…}`——深色主题下要看到 `bg` 是透明的、`fg` 是浅色（`applyPageTheme` 生效的证据）；
  `challenge-*.html` 则是挑战页自己的 DOM（每个请求只存一次）。
  判读重点：静默期（`alpha=0`）里 Turnstile 是否照常跑通——若出现浮层但勾选框不响应，就是 Chromium 对不可见窗口的处理差异，
  退路是把 `1473ec1` 一条 revert 掉（退回「先显示、再快速关闭」）。
- **预览防护层（不必等站点挑你）**：调试构建里留了一条不改数据、不发请求的预览通道——
  ```powershell
  adb shell am force-stop app.missu
  adb shell am start -n app.missu/.MainActivity `
    --es challenge_preview "file:///android_asset/challenge-preview.html#widget"
  ```
  hash 选状态：`#init`（只有 Ray ID 页脚）/ `#computing`（转圈）/ `#widget`（白色 Turnstile 条），
  正对应 06:11 现场看到的三个阶段。换明暗或色板后**重跑同一条命令**即可对比。
  - 页面是 `app/src/debug/assets/challenge-preview.html`，**只进 debug 构建**：结构按现场截图近似还原，
    配色则照抄 CF 下发的 `chl_page` 脚本（含那段 `@media (prefers-color-scheme: dark)`），
    所以深色主题下会真的走一遍「解包」逻辑。`-webkit-text-size-adjust:100%` 也要照抄，否则
    Android 会对窄视口做字体自动放大，字号凭空大 1.6 倍。
  - 预览只抬浮层：不判通过、不写 cookie、不碰 `cf_clearance`；进出用「取消」或返回键。
  - 这个 extra 只在 debuggable 构建里生效（`MainActivity` 用 `FLAG_DEBUGGABLE` 判断），
    预览占着浮层时真实验证**不抢槽位**（否则应用的请求会把预览顶掉）；真实验证之间不再互相取消，后到的跟着等。
  - **色板只影响外壳**：卡片、标题、暗底、按钮跟主题走；页面内部永远是 CF 自己的颜色（它的浅/深两套与我们无关）。
  - 想预览**真**挑战页：把钩子存下的 `challenge-*.html` 推到 `/sdcard/Android/data/app.missu/files/`，
    再用 `file:///sdcard/Android/data/app.missu/files/challenge-….html` 走同一条命令（debug 构建已放开 `allowFileAccess`）。
  - WARNING: fixture 的**版式与字号是近似的**，只能据此判断配色；判断「跟真页像不像」要等下一次自然触发。
  - 已知遗留：CF 的深色样式**没有**给转圈（`border-color:#313131`）换色，深色下那个环几乎看不见；
    它的类名是随包变化的哈希，没有稳定选择器可打，所以没改——这一段（`#computing`）只有我们自己的
    `等待站点放行…` 是看得清的。
- **手动删 cookie 只用于排障，不要当测试手段**：先 `am force-stop`，再
  `run-as app.missu /system/bin/sqlite3 app_webview/Default/Cookies` 执行 `delete from cookies where name='cf_clearance';`。
  会话 cookie（`missav_session` / `remember_web_*`）不要动，否则会退出登录。
- **验证浮层里的文案必须自带语言 context**：`Dialog` 会用自己的窗口 context 重新起一段组合，根部的
  `LocalContext` / `LocalConfiguration` / `LocalResources` 覆写在里面**不生效**（实测：界面简体中文，浮层显示
  `Verification` / `Waiting for the site…`）。做法是在进 `Dialog` 之前把三个 local 取出来，再用
  `CompositionLocalProvider` 显式提供进去（见 `ChallengeOverlayHost`）。

**多语言（i18n）**

- **英文是 base**（`res/values/`），简体 `values-zh/`、繁體 `values-b+zh+Hant/`（BCP-47 script 限定符，zh-TW/HK/MO 都命中）、日文 `values-ja/`。没匹配的语言自动回退英文——「自动检测系统语言 + 回退英语」不用写代码，是资源机制的默认行为。
- **繁體用 `b+zh+Hant` 而不是 `values-zh-rTW`**：后者只命中台湾，香港/澳门会掉回简体。条款文案按台湾用语（設定 / 登入 / 影片 / 片單 / 儲存 / 桌布 / 網路）。
- **一个设置项同时决定界面与内容语言**（`AppLanguage` + `uiLocale()` / `contentLanguage()`）。别拆成两个开关：详情页的信息行标签是站点按内容语言返回的，拆开会得到「中文界面 + 英文标签」的混排。选项只列**有 UI 翻译**的语言。
- **`:core` 不放界面文案**（纯 JVM 没有资源系统）：筛选项的**值**留在 `ActressFilterOptions`，文案在 app 侧按 `section.key` 组合（`optionLabel()`）；异常消息只当类型用，界面文案由 `UiMessage` 映射。
- **ViewModel 不存拼好的文案**：状态里放 `UiMessage`（类型 + 参数），显示时 `@Composable UiMessage.text()` 取字符串。否则切换语言后，屏幕上留着的还是旧语言的字符串。
- **切换语言不重建 Activity**：`MissuRoot` 用 `createConfigurationContext` 生成带目标 locale 的 Context，再用 `CompositionLocalProvider(LocalContext / LocalConfiguration / LocalResources)` 罩住整棵树——改设置即重组生效，`stringResource` 读的就是这个 Context。
- **`LocalResources` 必须一起覆写，否则弹层会掉回系统语言**：`stringResource` 读的是 compose-ui 的 `LocalResources`（一个由 `LocalContext`/`LocalConfiguration` 计算出来的 local）。`DropdownMenu` / `ModalBottomSheet` 这些**弹层**会以窗口自己的 context 重新起一段组合，只覆写 `LocalContext` 时弹层里的文案用的是系统语言（实测：界面简体中文 + 系统英文 = 弹层全英文）。把 `LocalResources provides localizedContext.resources` 一起给出去就好了。**`Dialog` 更彻底**：它连 `LocalContext` 本身都会换成窗口的（根部覆写在里面完全不生效），所以自带内容的自绘弹层（如 `ChallengeOverlayHost`）要在进 `Dialog` 之前取出这三个 local、再用 `CompositionLocalProvider` 显式传进去。
- 需要按内容语言重载的数据，用**内容语言**做 key：`LaunchedEffect(contentLanguage) { homeViewModel.load() }`。
- **不要用 PowerShell 的 `.Replace()` + `Set-Content` 改源码**：本仓库已经踩过两次，结果是文件里**字母被换成别的字母**（`import`→`impore`、`Experimental`→`rxperimental`、`compose`→`coepose`），编译器报一堆莫名其妙的"未解析引用"。改代码只用编辑工具；批量替换脚本一旦跑过，必须用 `git diff` 逐行确认。PS 5.1 的 `Set-Content -Encoding UTF8` 还会加 BOM。

**UI 与交互**

- **底部栏高度**：悬浮底栏用玻璃 `Box` + 等分 `Row` + 自绘导航项，系统 `navigationBars` 底部 inset 只在外层加一次；不要再叠一份组件级 inset，否则底栏高度翻倍（Expo 版踩过）。
- **系统栏内边距只在壳层处理一次**（`Scaffold` + `WindowInsets.safeDrawing`）；页面里各自加 `statusBarsPadding`
  会变成"每加一个页面都要记得加"，而且极易漏。需要贴边的页面单独 opt-out。
- **列表页的空/错状态要区分**：网络上失败不能显示成"内容为空"，否则用户以为数据丢了。
- **列表 key 必须在数据里唯一，跨页拼接时按 key 去重**：`LazyVerticalGrid(items, key = …)` 的 key 重复会直接抛 `IllegalArgumentException: Key "…" was already used`，崩掉整个页面（真机踩过：影片页女优目录翻页后重复了一个 `/actresses/…`，位置在 2026-11-14 的 `adb logcat -b crash`）。站点的分页会**重叠**（下一页开头又出现上一页的条目），所以 `current + page` 之后必须 `distinctBy { 与 key 相同的表达式 }`；单页来源（片单列表/片单详情）同理——站点可能把同一项列两次。
- **整屏页面的转场不能用 alpha**：交叉淡入 = 两页文字叠在一起；顺序淡出再淡入 = 中间整屏空底色（"闪一下"）。用 shared axis 整幅横滑（两页全程不透明），方向按底栏顺序定。选型判据见 `.agents/skills/md3e` 的运动系统（有无持续容器 → container transform / shared axis / fade through / fade），本工程各场景的落点与时长见 `DESIGN.md` 的「Motion」小节。
  **例外是卡片 → 详情**：那里有持续容器（封面 → 播放器框），所以走 container transform + fade through（`ui/components/HeroMotion.kt`），页面横滑只在其余路由用。
- **共享元素的三个硬条件**（缺一个就静默不播，看起来像"没做"）：
  ① 两个页面在转场期间必须同时在组合里——导航转场的时长不能是 0，否则退场页立刻被移除；
  ② 共享元素动画的时长必须**等于**导航转场时长（容器用 `tween` 而不是空间 spring），否则转场结束时动画会被硬切成终点；
  ③ 目标一侧的元素必须在**首帧**就存在（详情页 Loading 时也要有那个框），所以封面靠路由参数 `detail/{id}?img=` 传过去，等详情数据回来再换。
- **共享元素覆盖层默认按父布局裁剪**（`ParentClip`）：卡片那一格会把长大的元素切掉，必须显式给 `clipInOverlayDuringTransition = OverlayClip(shape)`。作用域用 `CompositionLocal` 传（`LocalSharedTransitionScope` + 目的地自己的 `AnimatedVisibilityScope`），不要一路加参数。**共享修饰符只挂静态封面层**：播放器 / 整个 `DetailHero` 不参与转场，返回时视频层直接隐去，否则同一趟返回会先做视频缩小、再做封面缩回。
- **静帧转动态画面的接缝**：容器长大到位时视频通常还没出画，所以**封面要留到 `Player.Listener.onRenderedFirstFrame`**才撤（提前撤就是"封面突然消失 + 黑框"），控件也只在出画后才显示（`PlayerOverlay(visible = ready && controlsVisible)`）——加载中把进度条和播放键摆出来，等于在还没东西可控的时候先给一堆控件。撤回用封面 200ms 淡出（封面画在播放器之上，所以是"画面显影"而不是"画面替换封面"）。等待中的指示器延迟 600ms 出现，秒开时不闪。
- **两种等待要用两套指示器**：页面取数用 `LoadingIndicator`（形变团块），视频缓冲用 `CircularWavyProgressIndicator`（波浪环）。官方选择表只按"等待时长 + 能否算进度"分，但同一屏上两种等待混用同一个团块，看起来就像"整个 App 都在转"；形状家族是成本最低的场景区分手段。
- **封面虚焦用两层静态图交叉淡入**，不要逐帧改 `Modifier.blur` 半径——后者每帧重建 RenderEffect，中端机会掉帧。清晰层 + 虚焦层各画一次，只动 alpha，成本恒定；`Modifier.blur` 在 API < 31 是空操作，那里只剩压暗也算降级。另外**封面画在播放器之上会把 `PlayerDefaults.ErrorOverlay` 挡住**，所以播放失败必须回调上层把封面撤掉，否则用户看到的是"虚焦封面 + 永远在转的环"。
- **`remember(key)` 的 key 不能是会中途变化的派生值**：曾经把虚化的 `Animatable` 按 `playbackUrl` 做 key，而它会在详情返回时从 `null` 变成真地址 → 状态被重建、正在跑的动画作用在旧实例上被丢弃，表现是"虚化一小段 → 弹回清晰封面 → 一直清晰"。按**稳定身份**（路由 id）做 key；视频/详情数据都是这个身份下的产物。
- **"要离开了"用 `isCurrent`（目的地还是不是栈顶）判断，不要拦截返回键**：`popBackStack` 是同步的，转场**第一帧** `currentBackStackEntry` 就已经变，比目的地被销毁（`onDispose`）早整整一个转场。拿它来停音频；共享封面的可见度直接由 `isCurrent` / 导航 transition 的 `PostExit` 派生，不再经过 `LaunchedEffect` 或返回淡入。视频层只隐去、不销毁，侧滑取消不会重建播放器；用 `BackHandler` 抢返回则会把这个预览吃掉。
- **窗口底色必须跟主题同步**：`res/values/themes.xml` 的 `windowBackground` 是静态值，浅色下任何透明帧都会露黑；`MainActivity.onCreate` 先按持久化主题设一次，`MissuTheme` 里继续同步。
- **页签级 ViewModel 放 Activity 作用域**：放在 `composable()` 里会随页签销毁，切回来变成「新建 VM → Loading → 重新请求」——用户看到先一帧旧画面再转圈。同理，`LaunchedEffect(语言)` 这类重载不要放在目的地里，否则每次切回都触发。详情虽由返回栈保留 ViewModel，但重新进入组合也会再跑 `LaunchedEffect(id)`，所以导航入口必须调用 `loadIfNeeded()`；已有内容、加载中与失败状态都不自动重取，只有显式重试调用 `load()`。

**M3E / Compose 1.13-rc（预发布栈）**

- **全套 M3E 只在 1.5.0 线**：稳定线 material3 1.4.0 只剩主题 + 动效 + `ShortNavigationBar`；`FloatingToolbar` /
  `ButtonGroup` / `LoadingIndicator` / `ToggleButton` / 柔性顶栏都要 1.5。换 BOM 时先看 `.agents/skills/md3e/references/version-baseline.md`。
- **`compose-bom-alpha:2026.11.00` 要求 `compileSdk ≥ 37.1`**：只装 `android-37.0` 会在解析依赖时失败，
  装 37.1 后可以把 37.0 卸掉（`sdkmanager --uninstall "platforms;android-37.0"`），本机已这么做。
- **实验 API 逐文件 opt-in**：`LoadingIndicator` 是 `@ExperimentalMaterial3ExpressiveApi`，`TopAppBar`/`Tooltip` 是
  `@ExperimentalMaterial3Api`；用文件级 `@file:OptIn(...)`，别在每处调用点写。
- **退役但还能编译**：`SegmentedButton` / `NavigationBar` / `Medium|LargeTopAppBar` 在 M3E 里已被替代
  （`ToggleButton` 连通组 / `ShortNavigationBar` / 柔性顶栏）。编译不报错，但写出来就是「M3 味」而不是「M3E 味」。
- **整页转圈统一 `LoadingIndicator`**：基线 `CircularProgressIndicator` 已经全换掉；极小尺寸（14–16dp）也用它，
  注意它**没有** `strokeWidth` 参数。
- **`ToggleFloatingActionButton` 会吞掉 `Modifier.align`**：直接给它挂 `align(BottomEnd)` 会被摆到左上角（实测），
  必须在外面包一层 `Box(Modifier.align(...))`。
- **`containerColor` 参数是普通 lambda**（`(进度) -> Color`，不是 `@Composable`）：主题色要先在组合作用域里读出来再捕获。
- **带 FAB 的 `HorizontalFloatingToolbar` 重载没有 `trailingContent`**：想要溢出容器就用普通重载，
  溢出项放进 `trailingContent = { AppBarRow { clickableItem(..., icon = ...) } }`——`clickableItem` 的 `icon` 是必填。
- **`TextFieldState` 在 foundation 1.13 只剩 `edit { }`**：`setTextAndPlaceCursorAtEnd` / `clearText` 都没了，
  改写成 `edit { replace(0, length, value) }`。
- **搜索的 `SearchBarState` 方法都是 suspend**：`animateToExpanded/Collapsed` 必须放进 `scope.launch`；
  输入框获得焦点会自动展开，不要手动调。

**播放器（Media3）**

- **播放器生命周期**：详情页留在回退栈里时 ExoPlayer 实例会一直挂着，离开必须 `release()`；离开栈顶或应用 `ON_STOP` 时暂停，只恢复由中断暂停的播放。内嵌进度条在控件隐藏后仍按 200ms 更新，全屏才随控件停止轮询。
- **Media3 1.x 不含 HLS**：只加 `media3-exoplayer` 会在 `setMediaItem` 时抛
  `ClassNotFoundException: HlsMediaSource$Factory`，必须同时加 `media3-exoplayer-hls`。
- **ExoPlayer 默认数据源会被媒体主机 403**：`HttpURLConnection`（JDK TLS 指纹）被 `surrit.com` 拒绝；
  换成 `media3-datasource-okhttp`（`OkHttpDataSource.Factory`）就能正常取流。这是本项目第二次踩到
  「同一个人在浏览器里能过，换 HTTP 栈就 403」。
- **画面输出不能用 SurfaceView**：`PlayerView` 默认的 SurfaceView 直接画在窗口最上层，
  Compose 自绘控件会被它整个盖住（实测：控件完全不显示）。用 `TextureView` + `player.setVideoTextureView`。
- **画面手势由独立 Compose 层接管**：`TextureView` 之上、控件之下放一层 `detectTapGestures`，单击显隐、左右双击 seek；不要依赖会被 interop View 吃掉的 `clickable`，也不再使用 `TextureView.setOnTouchListener`。
- **弹层不能放在会被自动隐藏的控件树里**：倍速菜单挂在控件层内时，3 秒自动隐藏会把整棵树销毁，
  菜单一闪就关。菜单本体要由播放器持有，并在菜单展开期间暂停自动隐藏。
- **连续长按预览不能新建 Dialog 窗口**：长按后仍要由原卡片接收移动与抬起，浮层必须挂在组合根部的同一窗口；否则按压序列会被窗口切换打断。原地松手只关闭，移动至少 24dp 后在预览片内松手才进入详情，避免预览图正好出现在手指下造成误入。预览退出为 200ms，待浮层移出组合后再启动现有卡片 → 详情共享动画，不与关闭重叠。
- **「等首帧再创建 view」是死锁**：长按预览第一版写成 `if (ready) AndroidView(...)`，`ready` 等
  `onRenderedFirstFrame`，而首帧要等一个 surface —— 没有 view 就没有首帧，没有首帧就永远不建 view。
  表现是浮层里一直停在封面上，logcat 只有一句 `ExoPlayerImpl: Init`，没有任何错误。正确做法：view
  一直在、先 `alpha(0f)`，首帧到了再 `alpha(1f)`（封面垫在下面，所以透明期看到的仍是封面）。
- **数据源工厂只写一次**：详情播放器与长按预览共用 `ui/player/MediaSource.kt` 的 `mediaDataSourceFactory()`
  ——`Referer` / `User-Agent` / OkHttp 这三件事缺一不可（预览片在站点自己的 CDN 上，同样被拒）。
  两个播放器各自拼一份配置，就会出现「详情能放、预览 403」这种只在一处复现的问题。

**调试**

- **vivo 只保留 W/E 级应用日志**：`Log.i` 完全看不到（实测），排查时用 `Log.w`，并且别把凭据写进日志。
- **`uiautomator dump` 是单行 XML**：用正则取 `text="…"` 与 `bounds`，不要指望 `Select-String` 按行筛。
- **Compose 的无障碍树只在控件可见时才有节点**：自动隐藏的控件 dump 不到，先点一下让它们出现。