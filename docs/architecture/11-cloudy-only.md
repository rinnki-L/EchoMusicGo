# Cloudy 专属模块（不搬 / 已实装对照）

> 随仓库走。对应「Cloudy UI/UX 全量移植」计划第 22 步。
> 2026-12-27 W4 校正：EQ、音效广场、听歌识曲已实装，不再属于「不搬」。

Cloudy（AGPL-3.0）有、但我们的 Kugou 后端没有对应能力的模块，**不搬页面、不列入
「可用」清单**。侧栏与设置里都不给假入口；等后端有端点再回来接。已经用 Kugou
自有端点实装的模块在表中直接标「已实装」，避免与旧版「隐藏」结论打架。

| 模块 | Cloudy 依赖 | 我们的状态 |
| --- | --- | --- |
| 播客 | NetEase podcast / 节目接口 | 无端点，隐藏 |
| 电台 | NetEase radio | 无端点，隐藏（侧栏「私人 FM」是 Kugou 自己的取批链路，不是 Cloudy 电台） |
| 本地音乐 | 本地文件扫描 / 匹配 | 无扫描链路，隐藏 |
| 下载 | 下载队列 / 本地文件管理 | 无下载链路，隐藏 |
| EQ 均衡器 | `audio.NewOutput` 的 EQ | **已实装**（非 Cloudy 移植）：`player` 10 段 biquad（31–16k Hz）+ `ui/settings_eq.go`（7 预设 / 启用开关 / 恢复默认 / 持久化）；听感见 `09-manual-checklist.md` §10.1 |
| 音效广场 | Cloudy 音效目录/试听 | **已实装**：`api/effects_*` + `api/get_model` + `services` + `ui/effects.go`（三分类浏览 / 下载 / 文件管理）；`.irs/.wav` 脉冲响应实时卷积试听 + 干湿比，VPF 闭源参数包显式不支持；手验见 09 §10.7.3 / §10.18.5 |
| 听歌识曲 | 音频指纹 / 第三方识别 | **已实装**：`api/audio_match` + `services` + `ui/audiomatch.go`（录 8 秒 / 选音频文件识别；系统录音工具兜底，缺失时退化为文件识别）；真机采集见 09 §10.10 |
| 私信 | NetEase 私信 / 表情 / 贴纸 | **已实装（Kugou 站内）**：关注用户的 `user_follow_chat` / `user_follow_message` → `ui/social.go` 私信抽屉；NetEase 表情/贴纸不搬 |
| 周报 | NetEase 听歌报告 | 无端点，隐藏 |
| 字体导入（`file:` 前缀） | 用户自带字体文件 | 只列系统字体，不打包/导入字体文件 |

## 插件能力边界（W4，2026-12-27）

- **插件市场**：不做。没有目录/托管/签名/撤销/审核的服务端，界面不提供「市场」入口，
  也不伪造在线安装。
- **QML 级插件自绘 SDK**：不提供。本仓库是 MyGo 原生 UI（无 QML/webview/JS），
  进程内 Go 插件不可行，受控子进程无法触碰宿主窗口；插件是**声明式扩展**（设置项 /
  播放栏按钮 / 帮助页 / 动作），没有任意绘制或自定义窗口能力。详见
  `docs/architecture/15-plugins.md` §2.1。
- 插件清单可声明 `dependencies` / `optionalDependencies` / `conflicts` / `loadAfter` /
  `loadBefore` / `capabilities` / `platforms`，由宿主的依赖图与安装事务解析；这仍是
  清单数据，不是插件代码。

## 私人 FM 页（2026-12-04）

按 Cloudy 1.4.2 `ui_radio.go:285-407` 的 `fmPage`/`fmCard`/`fmCovers` 重做了
「私人 FM」页：320 高的大卡、封面虚化铺底、232 封面叠着右后方探出的下一首、
「私人 FM」小标 + 30/800 歌名 + 歌手 + 推荐理由（`recommendation.headline`）+
相似度（`personal_fm.similarity`）、白色圆播放钮与不喜欢/上一首/下一首。

不搬的部分（酷狗 b46fd2f 无对应端点，不摆空壳）：

- **FM 模式分段**（推荐 / 熟悉 / 探索，Cloudy `fmModes`）：`personal_fm` 没有 mode 参数。
- **心动模式**（`heartRadio` / `HeartMode`）：没有「按红心歌曲取相似推荐」的端点。
- **风格漫游**（`stylePrefix` / `roamer`）：没有对应端点。
- **当前曲的红心按钮**：红心写默认收藏歌单那类会改账号数据的操作仍待真网手验，
  暂不放进 FM 卡。

## 纪律

- 这些模块**不出现在**侧栏与命令面板里。
- 若将来后端补上对应端点，按「先协议层、再服务层、最后 UI」的顺序接；不要为了
  UI 好看先摆空壳。
- 已接的 Cloudy 功能（外观/播放/歌词/窗口设置、命令面板、Now Playing 五页签与
  评论抽屉、八景 shader 背景 + 封面色静态背景、音乐分析、全页 Cloudy 字形与控件）
  不在此清单。

## 音乐分析（S24 起不再隐藏）

S24 把「音乐分析」从隐藏清单移出：`player/analysis.go` 在解码器出口旁路 PCM
（`audio.NewDecoder` + 包装 Decoder + `audio.NewPlayer`，不改 MyGo、不加 cgo、
不重复请求网络），测频谱/双声道/响度(LUFS)/峰值/相关度/调性/BPM；`ui/np_analysis.go`
是分析页（暂停定格、只在分析页 `SetAnalyzing(true)`）。合成 PCM 的频段/BPM/响度/定格
由 `player/analysis_test.go` 与 `ui/nowplaying_test.go` 钉住。

2026-12-04 按 Cloudy 1.4.2 `ui_analysis.go` 重做了分析页（固定 1280×1036 构图
整幅缩放）：封面/半出唱片（唱片旋转、封面作标签）+ 正在播放卡（标题/歌手/专辑、
上一首/播放/下一首 + 播放模式、进度、音源 chips、小频谱）、立体声频谱（频率刻度、
峰值标记）、频谱瀑布（低音在下、近 6 秒）、响度曲线（短期 LUFS + 已测平均虚线）、
速度（BPM + 节拍点）/调性（把握低/中/高）、四路电平（左/右/平衡/宽度）、
三行十二项读数（短期/瞬时响度、峰值、削波、低/中/高频、亮度、动态、相关、主频、
剩余），以及卡片悬停提示、暂停灰化胶囊、窗口过矮时自动省略歌词。

与参考的两处刻意差异：

- **整段响度**：Cloudy 从流媒体元数据或离线扫全曲取；本项目没有该元数据，也不为
  一页 UI 离线扫全曲，改成 `AnalysisIntegratedLoudness` 统计「分析开启期间已测部分」
  （`analyzer` 累计 100 ms 步长，EBU R128 门限），界面写「已测」而不是「整首」。
- **界面玻璃**：参考有 `glass` 材质与设置项；本页用 `anCard` 自绘磨砂底（无玻璃时
  的回退），不新增设置项。

频谱瀑布不再用 `ui.Canvas`：画布嵌在元素 `Draw` 里在真窗 GPU 下取不到本帧纹理，
改为 220 列环形历史 + 直接按列画；`TestAnalysisGramAccumulates` 用 Tester 连续
出帧钉住。

## 动态特效背景（S24 起不再是渐层近似）

`ui/backdrop.go` 用 MyGo v0.11.1 的 `ui/shader` 逐景移植了八景
（烟雾/丝绸/光斑/极光/星空/深海/波纹/月夜）+ 封面色静态背景，`backdrop_test.go`
逐一编译。GPU 不可用时退回封面色两段渐层（测试与无 GPU 环境）。
真窗 GPU 截图由 `ui/zz_gpuscreen_test.go`（`-tags gpuscreen`）产出：1100×720 DIP
在 2x DPI 下即 2200×1440，逐页签/评论抽屉/三风格+火花/九背景/分析播放暂停都有真
GPU 像素（`/tmp/opencode/np-gpu/`）。登录态下收藏/评论的**读**侧已在真实账号上验
（likedRow→收藏歌单、收藏数、评论数、评论读）；**写**侧（红心加/移、评论发/删）
会改动真实账号，属人工确认项。

## 首页「私人雷达 / 听歌周报」等（2026-12-02 首页复刻时省略）

新版「为你推荐」首页按 Cloudy `ui_pages.go:homePage` 结构复刻，但以下首页区块依赖网易云专属接口、本项目 b46fd2f 协议里
没有对应端点，按「无后端能力模块不搬、不造假数据」的原则省略：

- **私人雷达**：Cloudy 的 radar 区块（`ui_radar.go`）依赖网易云专属推荐接口。
- **听歌周报**：同上，无端点。
- 网易云专属的播客、云村等首页区块同样不搬。

已有端点对应的首页区块（每日推荐 / 今日为你推荐 / 官方榜单 / 新歌 / 新碟 /
风格推荐 / 编辑精选）全部保留。

S26 起首页台历 deck 也按同一原则选页：每日推荐 / 为你推荐 / 官方榜单 /
私人 FM 有真实数据；**风格推荐不进 deck**（虽有 `everyday_style_recommend`，
但它不是 Cloudy `DailyStyleSongs` 的「按标签每日一批」语义，已作为独立区块保留）；
私人雷达、听歌周报没有端点，不进 deck。

## 每日推荐页「历史日推」（2026-12-02 每日推荐页复刻时省略）

Cloudy `ui_daily.go:540-603 dailyPage` 头部有一个「历史日推」按钮，跳到
`pageHistoryDaily`（看过去某天的推荐）。酷狗 b46fd2f 协议里没有
「按日期取历史每日推荐」的同义端点（`everyday_recommend` 只给当天一批），
所以本项目的「每日推荐」页只做「播放全部 / 随机播放」，**不放置「历史日推」
按钮、不造历史数据**。这是数据能力所限，不是漏做。

