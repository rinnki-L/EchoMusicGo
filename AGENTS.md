# AGENTS.md — echo-music-go 工作说明书

> 随仓库走（入库，新机器 clone 即得）；`docs/architecture/` 也随仓库走。`LESSON.md` 是踩坑账本，两者互补：通用工程纪律读 dev skill；本项目的具体坑读 `LESSON.md`。

## 这个仓库是什么

纯 Go + **MyGo**（`github.com/egoist/mygo v0.11.1`，native UI 用 `ui` 包自绘，无 cgo、无 webview）重写的第三方酷狗音乐播放器，自用并对外分发。

- **唯一参考**：`/home/rinnki/项目/EchoMusicNext`（Rust 的 `crates/echo-api/`，commit `470c938`，只读副本，gitignored，不改不提交）。**禁止参考 `C:\da\lib\music`（mimao 的 Dart 实现）**——这次是照 EchoMusicNext 重写，不是照 mimao，也不是照原版 EchoMusic。
- 分层：`ui → player → api → (domain / apierr / apiutil)`；`services` 承接 `api` 之上的业务编排，`store` 管本地 JSON/SQLite 持久化。`main.go` 是最终组装点，改接线时先确认 `wiredeps.go` / `services_setup.go` 的依赖方向。
- Go 1.27.4（`~/.local/go`），`GOPROXY=https://goproxy.cn,direct`。`go.mod` 的 module 名仍是脚手架默认的 `probe`，import 路径为 `probe/...`；改名需全仓同步，目前未改。

## 谁的判断优先

1. **当前源码、`go.mod`、上游 `EchoMusicNext` 470c938 的源码** —— 当前行为的唯一判据。
2. **`docs/architecture/01~14`** —— 随仓库走的架构、端点、测试与 UI 规范。
3. **`LESSON.md`** —— 具体踩过的坑，以及跨线复用的取舍纪律。
4. **仓库外的设计文档备份**（`/home/rinnki/项目/EchoMusicGo-devdocs-backup/`）—— 仅作历史参考；与当前源码冲突时按源码做，并指出差异。

## 硬约束

### 许可
项目自 2026-12-02 起以 **AGPL-3.0** 发布（`LICENSE`），第三方声明见 `NOTICE`。
- Cloudy 的 UI/UX 与代码（AGPL-3.0）可直接复用，保留其声明与源码义务。
- 迁移自 EchoMusicNext（GPL-3.0）的协议代码保留 GPL-3.0 权利
  （全文 `LICENSES/GPL-3.0.txt`）；GPLv3 §13 允许与 AGPLv3 组合。要「纯单许可证」
  需重写这些部分或取得上游授权，不能只改顶层 LICENSE 抹掉 GPLv3 权利。
- MyGo 本体与 Cloudy 的 MyGo fork 均为 MIT，框架层可放心复用。
- 审美/布局本身不受版权保护；触发许可的是具体代码、图片、字体等素材。

### 依赖方向不可反转
`ui → player → api → (domain / apierr / apiutil)`。`api` 不 import `ui`/`player`；`domain` 不 import 任何上层。`api/architecture_test.go` 机检这条方向。

### 逐字移植，不“顺手优化”
参数名、默认值、校验、回退链、错误码、签名盐、解码语义逐项对齐 EchoMusicNext。读不懂的 Rust trait / error 层次，只理解为“它怎么装请求、怎么解码、什么情况报什么错”，不照搬整套架构。契约有错或缺项 → 报告用户，附 `file:line`，不自行改代码去迁就文档。

### 错误与日志不写凭证
`ApiError` 与日志中**绝不嵌入 URL、签名 query、token**（上游 `error.rs:39` 明确此约束；签名 query 含凭证）。错误文本只给简要原因，堆栈进日志不进 UI。非 `*ApiError` 的错误经 `apierr.Coerce` 归一时只保留固定文案。

### 签名盐随源码落库，不得展开、替换或猜测
`apiutil/signature.go` 的 `saltAndroid` / `saltWeb` / `saltAlbum`（32 / 32 / 26 字符）与 `apiutil/timestamp.go` 的 `timestampKeySecret`（41 字符）是**真实协议常量，已随源码入库**，与上游 `crates/echo-api/src/util/signature.rs:6/31/46`、`util/cloudlist.rs:51-56` 逐字节相同（`cmp` 实测；`timestampKeySecret` 恰好等于 `3116 + saltAndroid + 11440`）。clone 到新机器**不需要重新注入任何东西**；终端里看到 `{{SECRET_…}}` 形式是工具输出层的遮蔽，不是文件内容。这些常量不得展开成别的形式、不得替换、不得“猜一个更像真的”。

签名正确性用上游 `tests/protocol.rs:117-165` 的固定向量钉住（android `d3bf3b33…`、二进制 body `309f8f75…`、web `1e8faf77…`、tracker `8f19054f…`），已按 Go 常量重算逐一匹配。`song_auth.rs:38` 的 `authorization` 直接绑定响应里的 `data.auth`；Go 侧 `api/playback/playback.go` 同源，**与上游一致**。

### 不改 go.mod / 不动上游副本
新增依赖写明理由。`MyGo` 核心只注册 WAV；`player/player.go` 空导入 `mygo/audio/{aac,flac,mp3,mp4,vorbis}` 触发内置解码器的 `RegisterFormat`（v0.11.1 自带，零新增解码库）。`../EchoMusicNext` 只读，它的 git 状态不要动。

### 提交
Conventional Commits + scope（`feat(api): …`、`fix(domain): …`），一个 commit 一个目标，body 写清**验证了什么、没验证什么**。阶段结束即提交。AI 协作如实署名，不冒充纯人工。

### 数字只引用脚本，不抄快照（重要）
**测试文件数、测试函数数、包数、operation 数的唯一口径是 `bash scripts/ci-stats.sh`**（CI 每次跑完写进 `$GITHUB_STEP_SUMMARY`）。文档、commit body、PR 描述里需要这些数字时，写“见 `bash scripts/ci-stats.sh` 实测”或只引用当次脚本输出，**不再把快照抄进文档**。历史上 AGENTS / 架构文档各抄一份，出现过多个过期数字并存；以后只认脚本。

2026-12-03 任务开始时实测（只用于本轮校准，不作为长期快照）：**113 个 operation、320 个 `_test.go`、1495 个测试函数、143 个 Go 包**。本轮补了契约/基准/安全测试，最终数字会更高；以后一律重新跑脚本，不沿用这组数。

### 覆盖率与测试门禁
- CI `verify` 跑全量 `go test -race`（含架构机检）；覆盖率按包分层守门，阈值在 `scripts/coverage-thresholds.txt`，由 `bash scripts/coverage-gate.sh <go test 输出>` 校验。
- 阈值由实测推导并留余量：协议/解析/加密/存储层 2pp，业务层 3pp，UI/装配层 8pp；只防倒退，不为凑数写无意义测试。
- 新增有测试的包必须登记阈值；无测试文件的包必须在 `docs/architecture/14-testing.md` 写明豁免理由。
- **已知风险（不在本轮修复范围）**：`ui` 包的 `TestDeckBookmarkClicksDoNotJump` 单跑约 54s，`go test -race ./ui` 本机实测约 599s，距 Go 默认 10m 上限不到 11s；CI 已把测试步 `-timeout` 放宽到 15m 防偶发超时。若 `ui` 覆盖丢失，全仓总覆盖率可能跌破总门禁。CI 记录每包耗时，但本轮不改 `ui` 测试逻辑。

## 命令

所有命令在仓库根 `/home/rinnki/项目/EchoMusicGo` 跑，Go 在 `~/.local/go/bin`（PATH 已在 `~/.bashrc` 配置）。

**本地 / CI 分工**：机器测试统一交给 GitHub——CI `verify` job 已机器执行全 build（含 e2e tag）、vet、gofmt、`go test -race`、apiutil 协议向量、`go tool mygo vet .`、`go mod tidy -diff`、按包覆盖率门禁、架构机检、`staticcheck`(SA*)、基准冒烟与耗时记录。**本地提交前至少跑 `gofmt -w .`**（唯一阻塞项），其余机器测试可省、交给 CI；本地只保留需要真机的项（真窗口视觉、拖标题栏、边缘缩放、出声/登录态、DPI、Windows/macOS 真机），见 `docs/architecture/09-manual-checklist.md`。

```bash
go build ./...                 # 编译全仓
go build -tags e2e ./...       # 链入 main_e2e.go 的 automation 空导入（CI 门禁）
go vet ./...                   # Go 静态检查
go test ./...                  # 全量测试（数字以 scripts/ci-stats.sh 为准）
go test -race ./...            # CI 门禁用的同一命令
go mod tidy -diff              # 检查 go.mod/go.sum 是否干净（CI 门禁；-diff 不写盘）
go test -race -coverprofile=/tmp/cover.out ./...   # 覆盖率（CI 用输出喂 coverage-gate）
bash scripts/coverage-gate.sh /tmp/test.out        # 按包覆盖率门禁（先 tee 测试输出）
bash scripts/coverage-gate.sh --suggest /tmp/test.out  # 按实测打印建议阈值（只打印）
GOBIN=/tmp/scbin go install honnef.co/go/tools/cmd/staticcheck@v0.8.2
/tmp/scbin/staticcheck ./...   # staticcheck（读 staticcheck.conf，最小集 SA*）
bash scripts/ci-stats.sh       # 打印测试文件/测试函数/包/operation 的实测数字
go tool mygo vet .             # MyGo 专项：Go vet + native UI 生命周期检查
go tool mygo doctor            # 检查 MyGo 开发环境是否就绪
go tool mygo dev               # 开发构建 + live reload，起窗口手验搜索/播放
go run ./tools/livecheck -smoke   # 真机冒烟（需先 -login 扫码）
go run ./tools/livecheck -full    # 追加只读端点
go run ./tools/livecheck -write   # 写链路验收：新建临时歌单，跑完即删
go tool mygo version           # 打印 MyGo 版本（应为 v0.11.1 对应的版本）
```

- `go tool mygo` 由 `go.mod` 的 `tool github.com/egoist/mygo/cmd/mygo` 提供，无需单独安装。它的 `vet` 比 `go vet` 多一层 native UI build lifetime 检查——动 `ui/` 或窗口生命周期（`main.go`）时优先跑它。
- `go tool mygo dev` 起的是真窗口，能手动走“搜一首歌→点结果→取址→播放”闭环；出声需要酷狗登录态，没登录就如实记为“待验”，别冒充通过。
- `go build -tags e2e` 才链入 `main_e2e.go` 的 MyGo `plugins/automation`，用法与已知边界见 `tools/e2e/README.md`；默认 build/test/dev 不含该文件。
- 单测里的 HTTP 类端点走 loopback 代理，不代表线上响应形态；真网结论以 `tools/livecheck` 为准，复跑需登录态/签名。`tools/livecheck` 是对真实账号/网络的探测工具，没有确定性离线断言，测试豁免理由见 `docs/architecture/14-testing.md`。

## 改动 → 必须验证（守卫表）

**改了下列任一项，提交/合并前必须做对应的验证**。机器项由 CI `verify` job 执行，本地提交前至少跑 `gofmt -w .`（阻塞项）；下表只列**本地必须做**的项：

| 改动范围 | 本地必须验证 |
| --- | --- |
| 任意 Go 源码 | `gofmt -w .`（阻塞）；build/vet/test/覆盖率/架构/staticcheck 等机器测试交 CI。commit body 写明验证了什么/未验证什么 |
| `apiutil/`（签名/请求/crypto/verification） | 机器项（协议向量）由 CI 执行；若改签名值/算法，按上游 `tests/protocol.rs` 固定向量人工复核（android/web/tracker 三条），签名盐随源码落库，不改值 |
| `domain/jsonutil/` 或 DTO | 对照上游 `wire`/`domain.rs` 键名与 `Option` 语义；补表驱动测试后再说“全绿”（测试由 CI 跑） |
| `ui/` 或窗口生命周期（`main.go`） | 机器项 `go tool mygo vet .` 由 CI 执行；**本地保留真机项**：`go tool mygo dev` 起窗口手验加载/空/错三态 |
| `player/` | 真机/真实链路项：验证 header 带达、主/备回退、取消、切歌 Close；出声标“待验（缺登录态）” |
| 新增/升级任何依赖 | 写明理由；`go.mod`/`go.sum` 单独成提交；CI 会跑 `go mod tidy -diff` 兜底 |
| 新增有测试的包 | 跑 `scripts/coverage-gate.sh --suggest`，人工确认后更新 `scripts/coverage-thresholds.txt` |
| 无测试文件的包 | 在 `docs/architecture/14-testing.md` 写明“补契约测试”或“书面豁免理由”，不得默认放行 |
| `go.mod` / 工具链 / `../EchoMusicNext` | **别自行改**——报告用户（见「硬约束」） |

## 当前状态

> 历史 S0–S27 的流水账已压缩；下面只描述**现在代码里有什么、哪些已验证、哪些仍待验**。

- **协议层**：注册表累计 113 个 operation（数量以 `bash scripts/ci-stats.sh` 为准），覆盖搜索/取址、登录、用户资料、歌单读写、评论读写、发现/榜单、云盘、MV/视频、账号安全、听歌上报等；端点为 `api/*` 一 operation 一包，共享 helper 在 `api/{catalog,comment,commentwrite,playlistsong,recommend,cloudlist,...}`。`api/registry_test.go` 机检注册完整性，`api/architecture_test.go` 机检依赖方向。
- **传输/解码**：`apiutil` 负责 Origin/Endpoint/签名/加密/验证/SID-EDT 指纹；`domain/jsonutil` 是容错解码统一入口。协议常量与固定向量已随源码落库，不需要注入。
- **业务层**：`services` 已有 auth/library/discovery/playback/search/album/artist/history/account/cloud/comment/favorite/playlist write 等编排；`store` 用 JSON 存设备/凭证/偏好/搜索历史（凭证 0600、目录 0700），SQLite（modernc.org/sqlite，纯 Go）存歌曲/歌单/曲目/播放历史。
- **播放器**：`player` 支持 WAV/mp3/flac/aac/mp4/vorbis；HTTP Range 分块 `io.ReadSeeker`（256 KiB 块、LRU、Seek 不从头下），`Preload`/`SetNext` 自动续播；`player/analysis.go` 在解码器出口旁路 PCM，供 Now Playing 的频谱/LUFS/BPM/调性分析。
- **UI**：直接复用 Cloudy 的设计系统与交互（AGPL-3.0），不再追求 EchoMusicNext QML 的像素级对齐。当前默认页是「为你推荐」（台历 deck + 今日推荐 + 官方榜单 + 新歌/新碟/风格/编辑精选），左侧栏按 Cloudy 结构（固定入口 + 可折叠「我的歌单/收藏的歌单」+ 底部账号菜单），`Ctrl+K` 命令面板承接旧入口；Now Playing 是五页签舞台（歌词/律动/分析/待播清单/选歌 + 评论抽屉 + 八景 shader）；另有设置、搜索、歌单/专辑/歌手、云盘、最近播放、MV、评论、桌面歌词、托盘/迷你窗。Cloudy 专属但本仓库无后端能力的模块不搬，见 `docs/architecture/11-cloudy-only.md`；首页/侧栏结构见 `12-home-sidebar.md`。
- **已用真机验证**：KDE Wayland 下 Cloudy 首页/侧栏/播放栏/歌曲行/菜单/对话框/toast、Now Playing 五页签/八景 GPU 截图、分析页暂停定格；`tools/livecheck` 的只读链路曾用真实登录态跑通（登录态不写日志、不进 git）。
- **仍待验 / 已知缺口**：登录态下红心写默认收藏歌单、评论发/回复/删等**会改账号数据**的操作需用户在场真网手验；头像上传依赖的外部 BSS 传输未接入，返回 `KindUnsupported`；MV 画质切换/相关推荐、歌单多选/拖拽排序、歌词皮肤等未做；Windows/macOS 真机与 X11 未验。UI 的 `ui` 包 `-race` 超时风险见「覆盖率与测试门禁」。
- **上游更新**：90% 的协议改动只落在 `api/`，UI 一行不碰；逐字移植纪律见 `docs/architecture/04-upstream-sync.md`。

## 本地文档在哪

- 随仓库走：`AGENTS.md`、`LESSON.md`、`docs/architecture/01~14`、`scripts/`、`tools/e2e/README.md`。
- `docs/architecture/` 路由：01 架构 / 02 端点模板 / 03 端点清单 / 04 上游同步 / 05 规范 / 06 交付与进度 / 09 真机手验清单 / 11 Cloudy-only / 12 首页与侧栏 / 13 api 耦合审计 / 14 测试与覆盖率。
- 提示词、共享契约、各线任务文档已移出仓库（`03dbbb8`），备份在 `/home/rinnki/项目/EchoMusicGo-devdocs-backup/`；`.gitignore` 挡住 `/docs/*` 但放行 `/docs/architecture/`。

## 新机器 / 构建

- Go 1.27.4 已装在 `~/.local/go`；GOPROXY=`https://goproxy.cn,direct`。
- 构建与验证：`go build ./...`、`go vet ./...`、`go test -race ./...`、`go tool mygo vet .`；数字跑 `bash scripts/ci-stats.sh`，不在这里抄写。CI `verify` job 同此门禁。
- 图标：`resources/icon.webp`（由用户提供 logo 转 WebP，1.2MB PNG → 27KB），代码未引用旧文件名。

## 路由表（只读当前需要的那一份）

| 情形 | 读 |
| --- | --- |
| **架构、端点怎么写、怎么跟进上游、当前进度** | **`docs/architecture/01~06`**：01 架构 / 02 端点模板 / 03 端点清单 / 04 上游同步 / 05 规范 / 06 交付与进度 |
| 测试分层、覆盖率阈值、基准与安全测试、无测试包豁免 | `docs/architecture/14-testing.md` + `scripts/coverage-gate.sh` + `scripts/coverage-thresholds.txt` |
| 真机手验（窗口/播放/登录/托盘/Now Playing） | `docs/architecture/09-manual-checklist.md` |
| Cloudy UI 哪些搬了、哪些没搬 | `docs/architecture/11-cloudy-only.md`、`12-home-sidebar.md` |
| 要不要立规、两难取舍、判断值不值得加门禁 | dev skill（《决策规则》§六：观察 → 记录 → 三次晋升 → 机器固化） |
| 本次踩到或怀疑踩到的具体坑（解码 panic、签名、播放器、UI 状态） | `LESSON.md` 对应分节 |
| 类型 / 常量 / 错误码 / 依赖方向契约 | `docs/architecture/01-architecture.md` + 当前源码（源码优先） |
| 某段代码从上游哪里搬来 | 源码里的 `file:line` 注释 + 本文「唯一参考」 |
| 当前接线 / 哪些已落地 / 哪些没做 | 本文「当前状态」 |

## 这两份文档自己会改

`AGENTS.md` 和 `LESSON.md` 是活的，不是一次写死的。干活途中发现它们说错了、过时了，**当场改，不用等用户点头**：

- 某条约束与源码 / 上游不符 → 改文档（**不是改代码去迎合文档**）。
- `LESSON.md` 某条已被修复或写错了 → 标 `~~已失效~~（日期：原因）` 或直接删除。
- 发现新的、会再犯的坑 → 补进 `LESSON.md` 对应分节，按「现象 / 为什么 / 怎么断」三行，末尾 ✕。
- 某条 ✕ 够三次 → 搬进本文件「硬约束」，并在 LESSON 那条标「已晋升」。

改的时候守三条：

1. **先核对再改**：依据只能是源码、`go.mod`、上游 `470c938`、或实际跑出来的结果。凭印象、或两份旧文档互相印证，都不算依据。
2. **只碰相关条目**：这次任务没涉及的部分不动；不顺手重排、不把 LESSON 改写成散文。
3. **留依据**：改动处附一行 `（依 <commit/源码 file:line> 修正，原写“…”）`。

两种例外：文档和源码**都解释得通**、自己判不了谁对 → 别猜，列出来问用户；改动会**放宽一条硬约束** → 先问，不自行放水。

## 铁律怎么产生

1. 出错先记进 `LESSON.md`：现象 → 为什么会这样 → 以后怎么断，条目末尾加一个 ✕。
2. **同一处错满 ✕✕✕**（不同日期或不同场景）就搬进本文件「硬约束」，并在 LESSON 里标「已晋升」。
3. 能机检的做成测试或构建期门禁（CI `verify` 已跑 build/vet/test/mygo vet；新增规则优先补测试）；不能机检的写进本文件，靠评审执行。
4. 不为一次事故立规，立规必须有真实事故依据。
