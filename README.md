# echo-music-go

<p align="center">
  <strong>用 Go + MyGo 编写的第三方酷狗音乐桌面播放器</strong><br/>
  原生 UI、无 cgo、无 webview，面向 Linux / Windows / macOS 分发。
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27">
  <img src="https://img.shields.io/badge/UI-MyGo-5C6AC4" alt="MyGo">
  <img src="https://img.shields.io/badge/Platform-Linux%20%7C%20Windows%20%7C%20macOS-brightgreen" alt="Platform">
  <img src="https://img.shields.io/badge/License-AGPL--3.0-orange" alt="License">
</p>

> 当前版本见 [`internal/version/VERSION`](internal/version/VERSION)（与 `mygo.json`、安装包元数据同源）。项目仍在开发中，功能与平台适配持续完善。
>
> **非官方第三方客户端，与酷狗官方无关。** 仅供个人学习与技术研究；音乐、歌词、封面等内容的版权归原平台与版权方所有，请使用本人有权使用的账号并支持正版。

---

## ✨ 核心特性

- **发现**：排行榜、每日推荐、推荐歌单、新歌 / 新碟（按 chn/eur/jpn/kor 分组）、为你推荐、风格推荐、编辑精选。
- **搜索**：歌曲搜索、热搜、输入联想（防抖）、搜索历史（本地持久化）。
- **播放**：HTTP Range 流式播放、预取下一首、自然播完续播、顺序 / 列表循环 / 单曲循环 / 随机、进度滑杆与左右键跳转、切歌淡入淡出、启动恢复上次播放。
- **歌词**：KRC 逐字高亮 + 纯 LRC 整行高亮，主歌词面板与桌面歌词浮窗。
- **我的音乐**：自建与收藏歌单；歌单新建 / 改名 / 删除 / 移出 / 上下移排序；歌单分类标签；导入外部歌单；歌曲列表多选与批量操作。
- **评论**：歌曲资料页读取评论、发评论、楼层回复、删除（写操作成功后仅代表「已受理，待平台审核」）。
- **账号**：酷狗扫码登录；账号资料、会员 / 资产 / 已购、账号安全（登录设备列表 / 踢线 / 资料编辑）。
- **云盘 / 历史**：云盘文件浏览与取址播放；本机播放历史（SQLite）+ 云端播放历史。
- **其它**：私人 FM、歌手分类目录、托盘与迷你播放器、系统媒体控制（MPRIS / 媒体键 / SMTC / MPNowPlaying）、简繁转换、`Ctrl+K` 命令面板、可录制窗口键与全局键的快捷键。
- **设置**：默认音质、音量、简繁转换档位（内置 OpenCC 词典）、主题 / 强调色 / 液态玻璃透明度 / 动效、歌词皮肤、最小化到托盘、检查更新。

## 📊 完成度与后续

### 后端（协议层）
- 已注册 **73 个 operation**（每个端点四件套 + 注册机检），覆盖发现 / 搜索 / 播放 / 歌单写 / 评论写 / 登录 / 账号安全 / 云盘 / 简繁 / 听歌上报等。数字以 `bash scripts/ci-stats.sh` 的输出为准。
- **离线歌单缓存回退**：歌单 / 曲目在传输、HTTP、解码等非业务性失败时，回退到 SQLite 中上一次成功缓存的数据，断网仍能查看已缓存歌单；认证 / 业务 / 输入类错误原样上抛，缓存为空时不伪造空列表。
- 上游剩余模块的去向：
  - **明确不做**：社交关系 12（关注 / 粉丝 / 好友 / 访客 / 黑名单等）、投屏（AirPlay / UPnP）、插件系统、任务中心。
  - **暂缓 / 能力受阻**：一起听房间 3；听歌识曲 `audio_match`（需系统音频采集，搁置）。音效 / 耳机目录 5 端点已接（浏览/下载/文件管理）；已知限制：目录只有卷积 IR 与 VPF 参数包、无预览片段，故「试听」需实时卷积不可用、「应用」暂不支持实时应用（需播放器卷积 DSP，VPF 格式未知）。
  - **已补齐**：歌单封面上传、听歌事件上报（CSCC）。
- 仍未接入的传输：头像上传（`imgphp` multipart），对应 `user_avatar_upload` 会返回 `KindUnsupported`（歌单封面用的 `stream.php` 已接入）。

### UI
- 复用 Cloudy 设计系统并落地动效：计数滚动、内容卡入场、底色渐变、分段胶囊滑行、切页推入、条目错峰、播放页 morph 与歌词行聚焦。
- 默认页「为你推荐」：台历 deck + 今日推荐 + 官方榜单 + 新歌 / 新碟 / 风格 / 编辑精选；左侧栏固定入口 + 可折叠歌单 + 账号菜单。
- Now Playing 五页签：歌词 / 律动 / 分析 / 待播清单 / 选歌；分析页含旋转唱片、频谱与频率刻度、瀑布、响度、四路电平与十二项读数。
- 桌面歌词浮窗：五种背景（深 / 浅胶囊、白字描边、彩色描边、无背景），四边四角缩放并记住位置，锁定后整窗鼠标穿透，常驻小锁悬停显现、点击解锁；可从托盘 / `Ctrl+Alt+L` / 设置页解锁。
- 多选与批量操作条在歌单 / 专辑 / 搜索 / 每日推荐 / 榜单等列表共用；托盘 / 迷你窗；`Ctrl+K` 命令面板。
- 中文排序改用内嵌拼音首字母表（来自 Unihan），未收录字按 codepoint 兜底，不再依赖 `x/text/collate`。

## 🛠️ 技术栈

- **语言**：Go 1.27（`go.mod` 声明 `go 1.27.4`）。
- **界面 / 音频**：[MyGo](https://github.com/egoist/mygo) v0.11.1——原生 UI（无 cgo、无 webview）；播放器空导入 `mygo/audio/{aac,flac,mp3,mp4,vorbis}` 注册内置解码器，支持 AAC / FLAC / MP3 / MP4 / Vorbis / WAV。
- **存储**：SQLite（`modernc.org/sqlite`，纯 Go）+ JSON 偏好 / 凭证；凭证文件权限 `0600`、目录 `0700`。
- **简繁转换**：纯 Go 引擎 + 内置 OpenCC 词典（Apache-2.0，见 [`internal/opencc/dicts/LICENSE`](internal/opencc/dicts/LICENSE)）。
- **协议层**：`ui → player → api → (domain / apierr / apiutil)` 分层，`services` 承接业务编排，`store` 管本地数据；`api/architecture_test.go` 机检依赖方向。

## 💻 平台支持

- **Linux**：X11 / Wayland（适配目标，实际支持以真机验证为准）。桌面歌词 / 迷你窗在 Wayland 下真正置顶需要 `libgtk-layer-shell`；缺库时退化为普通窗口。
- **Windows / macOS**：通过 MyGo 的原生媒体与窗口能力构建，CI 产出对应安装包（真机验证以对应平台为准）。

## 🚀 快速开始

### 前置要求

- **Go 1.27+**。
- **MyGo 工具链**：`go.mod` 已声明 `tool github.com/egoist/mygo/cmd/mygo`，无需单独安装。
- Linux：可用的音频输出；Wayland 置顶可选 `libgtk-layer-shell`。

### 本地开发运行

```bash
git clone https://github.com/rinnki-L/EchoMusicGo.git
cd EchoMusicGo

# 开发构建 + live reload（起真窗口）
go tool mygo dev

# 构建本机安装包 / 可执行文件
go tool mygo build
```

### 构建与自检

```bash
go build ./...                 # 编译全仓
go build -tags e2e ./...       # 含 e2e automation 空导入的编译门禁
go test -race -timeout 15m ./...  # 全量测试（CI 同款；ui 包较慢）
go tool mygo vet .             # MyGo 专项（native UI 生命周期）
gofmt -w .                     # 提交前必跑
```

## 📦 下载与安装

从 [GitHub Releases](https://github.com/rinnki-L/EchoMusicGo/releases) 下载对应平台安装包：

| 平台 | 安装包 |
| --- | --- |
| Linux | `.deb` / `.rpm` / Arch `PKGBUILD`（CI 产出） |
| Windows | 发布资产中的安装程序（`.exe`） |
| macOS | 发布资产中的安装包（`.dmg`） |

> 具体资产与文件名以 Releases 页面为准；仓库不含预编译二进制。版本号由 CI 的 `scripts/ci-version.py` 统一写入 `VERSION` 与 `mygo.json`。

## 🔐 登录

- 主方式：酷狗扫码登录——打开登录遮罩后用「酷狗 App」扫描二维码授权。
- QQ / 微信扫码登录端点已移植、协议单测通过，但**需用 QQ / 微信 App 授权，尚未真机验证**；UI 可切换尝试，结果以待验为准。
- 登录凭证仅以 `0600` 权限保存在本地配置目录，不写入日志；错误信息不含 URL / token / 签名 query。

## 🔄 更新

- **后台检查**：启动 10 秒后与每 24 小时查询 GitHub Releases 的签名更新清单
  （`update-<platform>-<arch>.json`），发现新版本弹原生更新窗：发布说明、
  「安装更新 / 稍后提醒 / 跳过此版本」。
- **下载与安装**：按清单下载签名归档（有增量差分时优先），校验签名后替换
  应用并重启；签名公钥编在二进制里，只接受用对应私钥签出的更新。
- **设置页**：开关自动检查 / 自动下载，显示上次检查与可用版本；也可从
  托盘「检查更新…」手动检查。
- **由包管理器安装的副本**（deb / rpm / AUR）不自更新，跟随系统包管理器；
  开发构建与无签名构建同样不自更新，更新窗会说明原因。
- 发版前在 `CHANGELOG.md` 写 `## <version>` 一节，它会成为更新窗里的发布说明。

## 🙏 鸣谢

- [MyGo](https://github.com/egoist/mygo)：原生 UI / 音频框架（MIT）。
- [EchoMusicNext](https://github.com/hoowhoami/EchoMusicNext)：本项目仅作只读协议参考的上游项目（GPL-3.0）。
- [Cloudy](https://github.com/nya-owo/cloudy)：UI / UX 与部分代码复用（AGPL-3.0）。
- [OpenCC](https://github.com/BYVoid/OpenCC) / [opencc-fmmseg](https://crates.io/crates/opencc-fmmseg)：简繁转换词典（Apache-2.0）。
- [Unihan](https://www.unicode.org/charts/unihan.html)：内嵌拼音表来源（Unicode License V3）。
- 酷狗音乐：音乐数据与接口由对应平台提供。

## 📄 免责声明

本项目是基于公开接口开发的第三方客户端，非官方产品，面向个人学习与技术研究。

- **数据来源**：歌曲、歌单、歌手、专辑、歌词等由相关平台接口提供，可用性以平台实际返回为准。
- **版权**：音乐、歌词、封面等版权归原平台、创作者及版权方所有；开源不代表对这些内容拥有版权或再分发授权，请支持正版。
- **账号与权限**：需登录 / 会员 / 授权的服务仍受平台账号规则约束，请使用本人有权使用的账号与内容。
- **本地数据**：应用会按需在本机保存设置、账号资料、播放历史与媒体缓存，请自行管理与清理。
- **合规使用**：请遵守所在地区法律法规，不得利用本项目从事违法或侵权活动。
- **无担保**：软件按「现状」提供，不对持续可用性、特定用途适用性或外部服务兼容性作保证；详见 [`LICENSE`](LICENSE) 第 15–17 节。

## ⚖️ 开源协议

本项目整体以 **GNU AGPL-3.0** 发布（`mygo.json` 中 SPDX 标识为 `AGPL-3.0-only`），完整文本见 [`LICENSE`](LICENSE)。

- **协议层部分代码**移植自 EchoMusicNext（GPL-3.0）。这部分代码仍按 **GPL-3.0** 提供（完整文本见 [`LICENSES/GPL-3.0.txt`](LICENSES/GPL-3.0.txt)）；GPLv3 §13 允许将其与 AGPL-3.0 组合作品结合分发。若要「纯单许可证」分发，需重写这些部分或取得上游版权方授权。
- **MyGo** 与 Cloudy 的 MyGo fork 为 MIT。
- **Cloudy** 的 UI / UX 与部分代码为 AGPL-3.0，复用部分保留其声明。
- **内置简繁词典**来自 OpenCC（Apache-2.0）；**拼音表**来自 Unihan（Unicode License V3）。
- 其余 Go 依赖的许可证随各自版权方，见 `go.mod` / `go.sum`。完整第三方声明见 [`NOTICE`](NOTICE)。

> 协议由项目所有者最终决定；如需变更须确认与所有依赖及上游许可证兼容。
