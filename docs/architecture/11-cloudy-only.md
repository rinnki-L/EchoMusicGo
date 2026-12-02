# Cloudy 专属模块（不搬清单）

> 随仓库走。对应「Cloudy UI/UX 全量移植」计划第 22 步。

Cloudy（AGPL-3.0）有、但我们的 Kugou 后端没有对应能力的模块，**不搬页面、不列入
「可用」清单**。侧栏与设置里都不给假入口；等后端有端点再回来接。

| 模块 | Cloudy 依赖 | 我们的状态 |
| --- | --- | --- |
| 播客 | NetEase podcast / 节目接口 | 无端点，隐藏 |
| 电台 | NetEase radio | 无端点，隐藏（侧栏「私人 FM」是 Kugou 自己的取批链路，不是 Cloudy 电台） |
| 本地音乐 | 本地文件扫描 / 匹配 | 无扫描链路，隐藏 |
| 下载 | 下载队列 / 本地文件管理 | 无下载链路，隐藏 |
| EQ / 音效 | `audio.NewOutput` 的 EQ 与频谱 | 播放器无 EQ，隐藏 |
| 听歌识曲 | 音频指纹 / 第三方识别 | 无识别能力，隐藏 |
| 私信 | NetEase 私信 / 表情 / 贴纸 | 无端点，隐藏 |
| 周报 | NetEase 听歌报告 | 无端点，隐藏 |
| 字体导入（`file:` 前缀） | 用户自带字体文件 | 只列系统字体，不打包/导入字体文件 |

## 纪律

- 这些模块**不出现在**侧栏、命令面板、`docs/architecture/06-delivery-plan.md` 的
  「可用端点/功能」清单里。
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

## 动态特效背景（S24 起不再是渐层近似）

`ui/backdrop.go` 用 MyGo v0.11.1 的 `ui/shader` 逐景移植了八景
（烟雾/丝绸/光斑/极光/星空/深海/波纹/月夜）+ 封面色静态背景，`backdrop_test.go`
逐一编译。GPU 不可用时退回封面色两段渐层（测试与无 GPU 环境）。
真窗 GPU 截图由 `ui/zz_gpuscreen_test.go`（`-tags gpuscreen`）产出：1100×720 DIP
在 2x DPI 下即 2200×1440，逐页签/评论抽屉/三风格+火花/九背景/分析播放暂停都有真
GPU 像素（`/tmp/opencode/np-gpu/`）。登录态下收藏/评论的**读**侧已在真实账号上验
（likedRow→收藏歌单、收藏数、评论数、评论读）；**写**侧（红心加/移、评论发/删）
会改动真实账号，属人工确认项。
