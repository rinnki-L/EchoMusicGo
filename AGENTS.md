# AGENTS.md — echo-music-go 工作说明书

> 随仓库走（入库，新机器 clone 即得）；`docs/architecture/` 也随仓库走。`LESSON.md` 是踩坑账本，两者互补：通用工程纪律读 dev skill；本项目的具体坑读 `LESSON.md`。

## 这个仓库是什么

纯 Go + **MyGo**（`github.com/egoist/mygo v0.11.1`，native UI 用 `ui` 包自绘，无 cgo、无 webview）重写的第三方酷狗音乐播放器，自用。

- **唯一参考**：`/home/rinnki/项目/EchoMusicNext`（Rust 的 `crates/echo-api/`，commit `470c938`，只读副本，gitignored，不改不提交）。**禁止参考 `C:\da\lib\music`（mimao 的 Dart 实现）**——这次是照 EchoMusicNext 重写，不是照 mimao，也不是照原版 EchoMusic。
- 代码按 6 条并行线组织：M0 `domain`/`apierr` → M1 `apiutil` → M2 `api/search` ‖ M3 `api/playback` → M4 `player` → M5 `ui`。`main.go` 的最终接线由用户统一做，各线不得抢改。
- Go 1.27.4（`~/.local/go`），`GOPROXY=https://goproxy.cn,direct`。`go.mod` 的 module 名仍是脚手架默认的 `probe`，import 路径为 `probe/...`；改名需全仓同步，目前未改。

## 谁的判断优先

1. **当前源码、`go.mod`、上游 `EchoMusicNext` 470c938 的源码** —— 当前行为的唯一判据。
2. **`LESSON.md`** —— 具体踩过的坑，以及跨线复用的取舍纪律。
3. **仓库外的设计文档** —— `PROMPT.md` + `docs/00-SHARED-CONTRACT.md` + `M0~M5-*.md`，备份在 `/home/rinnki/项目/EchoMusicGo-devdocs-backup/`。它们由上游实测提取（`file:line`），与源码冲突时按源码做，并**指出差异**，绝不为迎合过期文档改代码。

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
`ui → player → api → (domain / apierr / apiutil)`。`api` 不 import `ui`/`player`；`domain` 不 import 任何上层。

### 逐字移植，不"顺手优化"
参数名、默认值、校验、回退链、错误码、签名盐、解码语义逐项对齐 EchoMusicNext。读不懂的 Rust trait / error 层次，只理解为"它怎么装请求、怎么解码、什么情况报什么错"，不照搬整套架构。契约有错或缺项 → 报告用户，附 `file:line`，不自行改代码去迁就文档。

### 错误与日志不写凭证
`ApiError` 与日志中**绝不嵌入 URL、签名 query、token**（上游 `error.rs:39` 明确此约束；签名 query 含凭证）。错误文本只给简要原因，堆栈进日志不进 UI。

### 签名盐随源码落库，不得展开、替换或猜测
`apiutil/signature.go` 的 `saltAndroid` / `saltWeb` / `saltAlbum`（32 / 32 / 26 字符）与 `apiutil/timestamp.go` 的 `timestampKeySecret`（41 字符）是**真实协议常量，已随源码入库**，与上游 `crates/echo-api/src/util/signature.rs:6/31/46`、`util/cloudlist.rs:51-56` 逐字节相同（`cmp` 实测；`timestampKeySecret` 恰好等于 `3116 + saltAndroid + 11440`）。clone 到新机器**不需要重新注入任何东西**；终端里看到 `{{SECRET_…}}` 形式是工具输出层的遮蔽，不是文件内容。这些常量不得展开成别的形式、不得替换、不得"猜一个更像真的"。
签名正确性用上游 `tests/protocol.rs:117-165` 的固定向量钉住（android `d3bf3b33…`、二进制 body `309f8f75…`、web `1e8faf77…`、tracker `8f19054f…`），已按 Go 常量重算逐一匹配。
`song_auth.rs:38` 的 `authorization` 直接绑定响应里的 `data.auth`（该行把 `authorization` 绑到响应 `data` 对象的 `auth` 字段；`grep -c SECRET crates/echo-api/src/module/song_auth.rs` 为 0，`grep -c 'data\.auth'` 为 2）。Go 侧 `api/playback/playback.go` 的 `Authorization: auth`（`auth` 来自 `obj["auth"]`）同源，**与上游一致**。这里没有占位符，也没有待注入的常量。
（依 `apiutil/signature.go:16-18`、`apiutil/timestamp.go:13`、上游 `util/signature.rs:6/31/46`、`tests/protocol.rs:117-165` 修正，原写"是 `{{SECRET_…}}` 形式的占位符，写入时由环境替换"；`song_auth.rs:38` 一句依上游该文件的 `grep -c` 计数修正，原误记为占位符）

### 不改 go.mod / 不动上游副本
新增依赖写明理由。`MyGo` 核心只注册 WAV；`player/player.go` 空导入 `mygo/audio/{aac,flac,mp3,mp4,vorbis}` 触发内置解码器的 `RegisterFormat`（v0.10.0 起自带，零新增解码库）。`../EchoMusicNext` 只读，它的 git 状态不要动。

### 提交
Conventional Commits + scope（`feat(api): …`、`fix(domain): …`），一个 commit 一个目标，body 写清**验证了什么、没验证什么**。阶段结束即提交。AI 协作如实署名，不冒充纯人工。

### 验证现状（重要）
`57e44fc` 曾移除全部 `_test.go`；架构阶段起已恢复。**数字口径的唯一来源是 `bash scripts/ci-stats.sh`**（CI 每次跑完写进 `$GITHUB_STEP_SUMMARY`），别在别处再抄一份。截至 2026-12-01 的盘点快照：**233 个 `_test.go`、1197 个测试函数、109 个 Go 包（108 个包有测试、1 个无测试文件：`tools/livecheck`）**，`api/registry_test.go` 机检 registration，各端点另有 `convert_test.go`/`op_test.go`；`go test -race ./...` 本地约 13–23s（视缓存冷热），已是 CI 门禁。（依 2026-12-01 `bash scripts/ci-stats.sh` 实测修正，原写"227 个 `_test.go`、1173 个测试函数、109 个 Go 包（108 个包有测试、1 个无测试文件：`tools/livecheck`）"，更早原写"197 个 `_test.go`、1007 个测试函数、102 个 Go 包（101 个包有测试、1 个无测试文件）"；口径仍以脚本为准，不抄死）

按包看，`api/` 161 个测试文件、`services/` 24、`ui/` 28、`store/` 5、`domain/` 6（含 `domain/jsonutil`）、`apiutil/` 5、`player/` 2、`apierr` 1，另有仓库根 `closepolicy_test.go` 1；测试函数数 `api` 610、`services` 198、`ui` 242、`store` 41、`domain` 36、`apiutil` 28、`player` 24、`apierr` 14、根包 4。`domain` 主体测试见 `domain/*_test.go`（discovery/identity/library/playback/search 五个文件已落），`api/search`、`api/playback`、`apierr` 现也均有测试，全仓仅 `tools/livecheck` 无测试文件——**这份清单会随并行开发变化，别写死**。（依 2026-12-01 按包 `find`/`grep` 实测修正，原写"`ui/` 22 个测试文件、218 个测试函数，其余包数字相同"；更早原写"`api/` 129、`services/` 7、`ui/` 5、`store/` 3、`domain/` 1、`apiutil/` 1；测试函数数 `ui` 45、`services` 50、`player` 24、`store` 24、`apiutil` 9，`domain` 只有 `jsonutil` 用例、`api/search`/`api/playback`/`apierr` 无测试文件"）

所以"全绿"不等于全面覆盖：改行为时补针对性测试，或在 commit body 明确"仅 build/vet 通过，未测试"。仓库**已有 CI**：`.github/workflows/build.yml` 的 `verify` job 跑 `go build ./...`、`go build -tags e2e ./...`（e2e 空导入文件 `main_e2e.go` 在默认 build 不覆盖，单独编译防坏；`plugins/automation` 在 MyGo 模块内，零新增依赖）、`go vet ./...`、`gofmt -l`（阻塞：全仓已统一格式化，提交前跑 `gofmt -w .`）、`go test -race ./...`、apiutil 协议向量（有测试文件才跑）、`go tool mygo vet .`，并把进度数字写进 step summary；多平台打包+Release 见 `d88931f`/`7dd4bd1`。**2026-12-01 起 `verify` job 另加四项机器门禁**：`go mod tidy -diff`（go.mod/go.sum 干净，有差异即失败）；`api/architecture_test.go`（go/parser 机检 `api/` 不 import `probe/ui`、`probe/player`，依赖方向不可反转，随 `go test ./...` 跑）；覆盖率门禁（`go test -race -coverprofile`，语句覆盖率阈值 = 当前实测 70.8% − 2pp = 68.8%，只防倒退）；`staticcheck`（最小集 `SA*`，pin `v0.8.2`，`go install` 临时装、不进 go.mod/go.sum）。`docs/architecture/` 为随仓库走的架构规范（`.gitignore` 已放行）。

## 命令

所有命令在仓库根 `/home/rinnki/项目/EchoMusicGo` 跑，Go 在 `~/.local/go/bin`（PATH 已在 `~/.bashrc` 配置）。

**本地 / CI 分工（2026-12-01 用户裁决）**：机器测试统一交给 GitHub——CI `verify` job 已机器执行全 build（含 e2e tag）、vet、gofmt、`go test -race`、apiutil 协议向量、`go tool mygo vet .`、`go mod tidy -diff`、覆盖率门禁、架构机检、`staticcheck`(SA*)。**本地提交前至少跑 `gofmt -w .`**（唯一阻塞项：未格式化 CI 直接失败），其余机器测试可省、交给 CI；本地只保留需要真机的项（真窗口视觉、拖标题栏、边缘缩放、出声/登录态、DPI、Windows/macOS 真机），见守卫表与 `docs/architecture/09-s5-manual-checklist.md`。下面的命令仍可本地手动跑，用于排查或复现 CI。

```bash
go build ./...                 # 编译全仓（当前通过）
go build -tags e2e ./...       # 链入 main_e2e.go 的 automation 空导入（CI 门禁，默认 build 不覆盖）
go vet ./...                   # Go 静态检查（当前通过）
go test ./...                  # 全量测试；文件数等数字以 scripts/ci-stats.sh 为准
go test -race ./...            # CI 门禁用的同一命令（本地约 13–23s）
go mod tidy -diff              # 检查 go.mod/go.sum 是否干净（CI 门禁；-diff 不写盘，有差异非 0 退出）
go test -race -coverprofile=/tmp/cover.out ./...   # 覆盖率（CI 门禁：go tool cover -func 取 total ≥ 68.8%）
GOBIN=/tmp/scbin go install honnef.co/go/tools/cmd/staticcheck@v0.8.2   # 装 staticcheck（临时，不进 go.mod）
/tmp/scbin/staticcheck ./...   # staticcheck（读 staticcheck.conf，最小集 SA*）
bash scripts/ci-stats.sh       # 打印测试文件/测试函数/包/operation 的实测数字（CI 写进 step summary）
go tool mygo vet .             # MyGo 专项：Go vet + native UI 生命周期检查（见下）
go tool mygo doctor            # 检查 MyGo 开发环境是否就绪
go tool mygo dev               # 开发构建 + live reload，起窗口手验搜索/播放
go run ./tools/livecheck -smoke   # 真机冒烟：设备注册 + 9 条关键链路（需先 -login 扫码）
go run ./tools/livecheck -full    # 追加 S4 只读端点（共 27 条）
go run ./tools/livecheck -write   # P2 写链路验收：新建临时歌单，跑完即删
go tool mygo version           # 打印 MyGo 版本（应为 v0.11.1 对应的版本）
```

- `go tool mygo` 由 `go.mod` 的 `tool github.com/egoist/mygo/cmd/mygo` 提供，无需单独安装。它的 `vet` 比 `go vet` 多一层 native UI build lifetime 检查——动 `ui/` 或窗口生命周期（`main.go`）时优先跑它。
- `go tool mygo dev` 起的是真窗口，能手动走"搜一首歌→点结果→取址→播放"闭环；出声需要酷狗登录态，没登录就如实记为"待验"，别冒充通过。
- `go build -tags e2e` 才链入 `main_e2e.go` 的 MyGo `plugins/automation`（真窗元素树/指针/键盘注入），用法与已知边界见 `tools/e2e/README.md`；默认 build/test/dev 不含该文件。
- 单测里的 HTTP 类端点走 loopback 代理，不代表线上响应形态；真网结论以 `tools/livecheck` 为准，复跑需登录态/签名。
  **2026-12-01 复跑实测**：`livecheck -full` **29/29** 通过（原 27 条 + 云盘
  `user_cloud` 20 个文件、`user_cloud_url` 主链 1 条/备份 1 条；Ricardo / uid 479969254，搜索 30 首、
  取址主链 2 条+备份 1 条、KRC 5592 字节、55 个榜单、rank_audio 100 首 total 500、
  personal_fm 5 首、user_history 100 条等）；`livecheck -write` 16/16 通过（新建 listid=14 →
  加歌 → 改名 revision=334 → 排序 → 删曲 → 删单，临时歌单已清理）。
  这轮修掉的 5 处 playlistsong/loginkit 语义改动**没有破坏线上协议**。
- **`playlist_update` 的 `total_ver` 语义已实测（2026-12-01）**：上游 body 里
  `total_ver` 就是 `Query.TotalRevision`；`user_playlist` 返回的 `list_ver` 对
  新建歌单是 **0**，所以「用 list_ver 还是用 0」在实测中**是同一个值**。
  另外实测 `TotalRevision` 传 0 或传 list_ver 服务端都接受（不改名失败），
  说明服务端不强校验乐观锁——子代理担心的「revision 冲突导致改名失败」不成立。
  排序 position 同理：整表重排时相对顺序正确即可。

## 改动 → 必须验证（守卫表）

**改了下列任一项，提交/合并前必须做对应的验证**（范式来自上游 `CLAUDE.md`）。按 2026-12-01 新分工：**机器项已全部由 CI `verify` job 执行**（build/vet/gofmt/`go test -race`/协议向量/`mygo vet`/tidy/覆盖率/架构机检/staticcheck），**本地提交前至少跑 `gofmt -w .`（阻塞项），其余机器测试可省**；下表只列**本地必须做**的项：

| 改动范围 | 本地必须验证 |
| --- | --- |
| 任意 Go 源码 | `gofmt -w .`（阻塞）；build/vet/test/覆盖率/架构/staticcheck 等机器测试交 CI（GitHub）执行。commit body 写明验证了什么/未验证什么 |
| `apiutil/`（签名/请求/crypto/verification） | 机器项（协议向量）已由 CI 执行；若改签名值/算法，仍需按上游 `tests/protocol.rs` 固定向量人工复核（android/web/tracker 三条），签名盐随源码落库，不改值 |
| `domain/jsonutil/` 或 DTO | 对照上游 `wire`/`domain.rs` 键名与 `Option` 语义；补表驱动测试后再说"全绿"（测试由 CI 跑） |
| `ui/` 或窗口生命周期（`main.go`） | 机器项 `go tool mygo vet .` 已由 CI 执行；**本地保留真机项**：`go tool mygo dev` 起窗口手验加载/空/错三态 |
| `player/` | 真机/真实链路项：验证 header 带达、主/备回退、取消、切歌 Close；出声标"待验（缺登录态）" |
| 新增/升级任何依赖 | 写明理由；`go.mod`/`go.sum` 单独成提交；CI 会跑 `go mod tidy -diff` 兜底 |
| `go.mod` / 工具链 / `../EchoMusicNext` | **别自行改**——报告用户（见「硬约束」） |

## 当前接线状态

- 已落地：M0 `domain`/`apierr`、M1 `apiutil`（request/signature/crypto/verification/SID-EDT 指纹）、M2 `api/search`、M3 `api/playback`、M4 `player`（WAV/mp3/flac/aac/mp4/vorbis）、M5 `ui`（五态搜索播放界面；S12–S15 起补主题/标题栏/卡片/页面骨架，见下）。`main.go` 已接入 `ui.ShellView`（S3 起；早期 `57c806e` 接的是 `ui.AppView`），后台回调经 `win.Update` 刷新。
- S0（2026-11-30）真机联调首次跑通：设备注册/凭证持久化/9 条关键链路全绿，工具 `go run ./tools/livecheck -smoke`（`-login` 扫码）。登录态在 `store`，不进 git、不进日志。
- S1（2026-11-30）播放内核：`player/stream.go` 用 Range 分块 `io.ReadSeeker`（256 KiB/块、16 块 LRU、Seek 不从头下），不支持 Range 才整首兜底；`Preload` 预取下一首、`SetNext` 自然播完自动续播；`Open` 的 ctx 贯穿读取期（见 LESSON §四）。
- S3（2026-11-30）UI 外壳：`ui/shell.go` 三段式（侧栏/内容/播放栏）+ 发现/搜索/我的/歌单详情/歌词/登录遮罩 + 队列抽屉；`main.go` 已接 `ShellView`（扫码→榜单→歌单→播放链路接线完成）。真窗口手验项见 `docs/architecture/09-s5-manual-checklist.md`（本机有图形环境但屏幕锁定，未能在锁屏上起窗口；解锁后可直接验收）。2026-12-01 已解锁并完成四阶段 UI 对齐真窗验收（见 S12–S16）。
- S4（2026-11-30）端点补齐：L1-P1 45/45 全部落地（含 dycover/images/发现卡/弹幕），并落地 P2 写操作 9 个（playlist_add/del/update/tracks_*/user_history/user_preference）；`apiutil` 新增 cloud/clear_defaults 传输变体与 `OriginAlbumCover`，真网 livecheck 27/27。
- P2 写链路（2026-11-30）真网验收通过：`livecheck -write` 走完建单/加歌/改名/排序/删曲/删单 7 步（临时歌单，跑完即删，账号歌单数不变）。
- S5（2026-11-30）收尾：设置页（音质/音量/存储信息）、窗口快捷键、迷你播放器、桌面歌词（`services/lyrics` KRC/LRC 解码，真机《晴天》63 行）、托盘与多窗口；手验清单见 `docs/architecture/09-s5-manual-checklist.md`。
- S2（2026-11-30）服务层：`services/{auth,library,discovery,playback}` + `store/library.go`（SQLite 主资料库，WAL/`user_version` 迁移）+ `store/preferences.go`（JSON 偏好）。自动续播（`p.SetNext`）与音量应用已在 `main.go` 接线。
- 端点：注册表累计 **85 个 operation**（= search/playback 2 + L1-P0 16 + L1-P1 45 +
  register_dev 1 + P2 写操作/历史/偏好 9 + 云盘 5 + 方向 B 账号安全 5 + sidedt 链路 2；
  `grep -rn 'SnakeName:' api/` 实测），L1 全部落地；剩余 49 个是 P2/P3 长尾，按需搬。
  进度与剩余项见 `docs/architecture/06-delivery-plan.md`。
- S7（2026-12-01）第三波：把「协议层有、界面没有」的最后一类缺口补上
  - 发现页新增「新歌」「新碟」两个区块（`top_song`/`top_album`，按 chn/eur/jpn/kor 分组），
    并修掉一个从 S3 起就存在的真 bug：每日推荐的行在 `ui.Scroll` 里用 `RowClicked`
    挂点击，而 Scroll 内 `RowClicked` 永为 false，所以「点每日推荐不播」一直是坏的。
  - 私人 FM（`ui/personal_fm.go`）：侧栏电台页，大封面 + 推荐理由/相似度 +
    上一首/不喜欢/下一首；songid 回退链对齐上游 `ApiClient::FmRequest`。
  - 歌单写操作（`services/playlist_write.go`）：新建/改名/删除/移出/上移下移，
    自建歌单才显示写入口，删除有二次确认，写操作期间禁用防重复提交。
    `Tracks()` 提供新鲜读取带 `file_id`（删曲/排序必须用新鲜 file_id）。
  - 云盘 5 端点（`api/user_cloud*`）+ 读侧界面（`ui/cloud.go`）：
    列表/取址/删除已接界面；上传的 BSS 四阶段明确返回 `KindUnsupported`
    （`apiutil` 还没有外部上传传输能力），不假装可用。
  - 云盘播放刻意不进 playback 队列（云盘 hash 不能走三段链），并在进入云盘播放时
    清空队列，避免播完 `SetNext` 从旧队列错误续播。
- S8（2026-12-01）接通 8 个「协议层已落地、`ui/`/`services/`/`main.go` 零调用」的端点（`a9e53de` 补服务层与界面、`da54b1f` 接 `main.go`）：账号资料
  (`user_detail`+`user_info`+`user_vip_detail`，「我的」页账号卡片)、云端历史
  (`user_history`，最近播放页「本机/云端」页签)、歌手分类
  (`artist_lists`，侧栏歌手分类页)、歌曲资料
  (`krm_audio`+`song_ranking`，播放栏「资料」页)、默认搜索词
  (`search_default`，搜索页「推荐搜索」区)。5 个 dep 已接进 `ShellDeps`，入口此前显示「未接入」，现真正可用。验证：`go build/vet`、`gofmt -l`、`go test -race ./...`（101 包）、`go tool mygo vet .` 全绿；真窗口手验（屏幕锁定）与线上真实响应（缺登录态，以 `tools/livecheck` 为准）待验。
- S9（2026-12-01）账号安全与资料管理 5 端点（`b4f8374` 补 api + `f60b967` 补 services +
  `8b0133d` 补设置页「账号与安全」+ `22a3d90` 接 `main.go`）：`login_device`（设备列表）、
  `login_device_kick`（踢下线）、`user_update`（资料编辑）、`user_avatar_upload`（头像上传）、
  `user_update_avatar`（用已上传文件名更新头像）全部落地并真正可用，operation 78→83。
  逐字移植上游 `login_device`/`login_device_kick`/`user_update`/`user_update_avatar`/
  `user_avatar_upload` 同名 module；上传 checksum 固定向量钉住。头像上传依赖 BSS 外部传输，
  `apiutil` 未接入，`user_avatar_upload` 校验通过后返回 `KindUnsupported`（同 `user_cloud_upload`
  先例），UI 显示「当前环境不支持图片上传」，绝不显示「已更新」；`user_update_avatar`
  用已上传文件名则可用。验证：`go build/vet`、`gofmt -l`、`go test -race ./...`（当时 106 包）、
  `go tool mygo vet .` 全绿；真窗口手验、线上真实响应（需登录态，踢线不可重放）与真实图片上传
  （传输未接入）待验。
- S10（2026-12-01）登录验证码确认链路（`fc39478` 补 apiutil SID/EDT 指纹 + `a24ea71` 补
  `verify_user_info`/`sidedt` 端点 + `b48b058` 补 services/verification.go）：`apiutil` 新增
  SID/EDT 指纹生成（AES-128-CBC + RSA-OAEP-SHA256，公钥 `verification-public-key.pem` 随源码
  落库、`//go:embed` 嵌入，逐字节核对上游 `generate_simulate.rs:1-123`），`api/verify_user_info`
  + `api/sidedt` 注册，operation 83→85。`verify_user_info` 在上游 `470c938` 没有独立 `Request`
  枚举，本次按任务注册（代码注释已说明）。属登录验证码确认链路、扫码登录不经过，**无界面入口**
  （`services.VerificationService` 仅协议层编排）；本层不做登录态校验，确认成功不等于登录。
  验证：`go build/vet`、`gofmt -l`、`go test -race ./api/...`、指纹黄金向量（上游
  `generate_simulate.rs:125-141`）全绿；线上真实响应待验（需人工 event id + 验证码）。
- S11（2026-12-01）待评估端点续接 4 个（`dd2899d` 补 services/discovery_extra.go +
  `96d539c` 补发现页三区块 + `38d72d8` 接 `main.go`）：`home_discover`（为你推荐）、
  `everyday_style_recommend`（风格推荐）、`top_ip`（编辑精选）进发现页，`rank_top` 经
  `MergedRanks` 合并进榜单顺序（对齐上游 `mergeRanks`，UI 零改动）；`main.go` 接 3 个 dep
  并把 `Ranks` 换成 `MergedRanks`。4 个均为已实现端点，operation 数不变（85）；待评估
  剩余 20→16（跳过 `ai_recommend_song`/`discovery_card_*`/`images_audio`/`album_dycover`/
  `kmr_audio_mv`/`song_ranking_filter`/`song_climax`/`login`/`login_cellphone`/`captcha_sent`/
  `user_preference*`/`user_cloud_match`/`user_cloud_upload`）。验证：`go build/vet`、
  `gofmt -l`、`go test -race ./...`、`go tool mygo vet .` 全绿；三新区块真实数据渲染与
  「换一批」在真实 `home_discover` 响应下的行为、线上协议形态待验。
- S12（2026-12-01）阶段一：配色与面板层级（`9b93c56`）。`ui/theme.go` 落上游深色语义
  （`ThemeStore.cpp:113-123`：shell/sidebar `#171718`、main/player/elevated `#29292b`、
  card `#343436`；hover/pressed/selected 与 accent `#0071e3` 的派生色按
  `ThemeColors.qml:16-33`/`AccentPalette.cpp:137-163`），设计 token
  `CardRadius 10`/`MediaRadius 6`/`PageInset 32`/`Title 24`…；`Shell.View` 每帧
  `c.SetTheme`（MyGo 每次构建前重置为系统外观，只在首帧设置会失效），三段面板加圆角与
  阴影，19 个 `ui` 文件只做 token 机械替换。验证：build/vet/gofmt/`go test -race ./...`/
  `mygo vet` 全绿 + 新增 `theme_test.go`（12 语义色、圆角/字号/留白、选中行）；真窗
  KDE Wayland 截图 `ui-phase1-final.png`（窗口底、侧栏比内容深、圆角面板带投影、选中淡蓝底）。
  待验：登录态下当前播放行真窗高亮（截图用临时 HOME 无登录态）、640×480/DPI/无边框窗口。
- S13（2026-12-01）阶段二：标题栏 / 侧栏 / 播放栏（`207c842` 标题栏与窗口装配 +
  `959552a` 侧栏 + `ace5f7b` 播放栏）。自绘 46px 标题栏（后退/前进/刷新 + 全局搜索 +
  最小化/最大化-还原/关闭，整条 Row 是 `DragWindow`，按钮与输入框按命中链优先接管），
  新增前进栈与刷新按页分发；侧栏固定 230px、8 项改「SVG 图标 + 文字」+ 3px accent
  指示条（`SidebarNavigation.qml:83-84`）；播放栏 88px 左/中/右三段（56 封面、accent
  圆形播放键、进度/时间、模式/队列/歌词/资料 + 音量）。
  **关键偏离（用户已裁决接受）**：Linux 用 `Frameless`——KDE/KWin 偏好服务端装饰，
  `TitleBarHiddenInset`+`HideWindowButtons` 实测叠出两条标题栏（`ui-phase2-duplicate.png`）；
  Windows/macOS 仍用 `TitleBarHiddenInset`+`HideWindowButtons`（公开 API，保留阴影、
  圆角与四边缩放）。全部只用公开字段，不碰 `internal/linux`。验证：build/vet/gofmt/
  `go test -race ./...`/`mygo vet` 全绿 + `titlebar_test.go`；e2e 实测双击标题栏最大化→
  还原、ASCII 与中文（IME 提交）输入后 Return 搜索拿到 30 条结果；截图 `ui-phase2.png`/
  `ui-phase2-maximized.png`。待验：拖标题栏移动、边缘缩放（automation 合成事件拿不到
  系统真实指针 grab，Wayland/X11 都不动，留真人手验）；Windows/macOS 真机与 X11。
- S14（2026-12-01）阶段三：卡片 / 封面 / 氛围（`6f8f73f` 卡片与取色 + `e1b2df0` 氛围 +
  `ba9aca2` 退避修复）。`ui/cards.go` 内容卡统一（封面主导 + 两行 13px 标题 + 12px
  副文本，hover 卡面上浮 4px；榜单卡从三行纯文字换成带封面缩略），`CoverShape` 三档
  语义（6/10/正圆，`EchoCover.qml:11`）；`ui/covercolor.go` 逐字移植
  `PlaybackArtwork.cpp:30-57` 的 18 色相桶加权采样与 `AccentPalette.cpp` 的 Oklab/
  atmosphere 色；`ui/atmosphere.go` 用五档 `LinearGradient` 近似上游
  `ThemeBackground.qml:78-133` 的 ShaderEffect（无 dithering，且合成进不透明面板，
  差异已写进 commit）。顺手修真缺陷：封面 403/网络失败没有退避，`coverElem` 每帧请求，
  一次浏览放大到 24781 条失败请求 → failed 表 + 5 分钟退避 + 容量上限。验证：build/vet/
  gofmt/`go test -race ./...`/`mygo vet` 全绿 + `covercolor_test`/`cards_test`/
  `atmosphere_test`/退避测试；真窗截图 `ui-phase3*.png`。待验：Windows/macOS 真窗；
  纯灰封面按设计不出氛围。
- S15（2026-12-01）阶段四：各页排版与图标（`8cb5bbf` 公共件 + `d422fef` 页面改造 +
  `5a037a1` 帧测试）。`ui/pagechrome.go` 页面骨架：`pageHeading`（标题 24 semibold，
  `HomePage.qml:139`）/`pageHeader`（副标题 12 secondary、间距 5）/`pageScroll`
  （标题在 Scroll 外固定）；13 个页面、13 处标题区收敛到同一骨架（发现/搜索/我的歌单/
  榜单曲目/歌单详情/专辑/歌手/歌手目录/云盘/私人 FM/最近播放/设置/歌曲资料），文字按钮换
  `ui/glyphs.go` 字形（`iconButton` 28×28 + Tooltip）。**`Label` 保留中文原文**，
  辅助技术与既有 Tester 点击路径不变，旧帧测试无需改。验证：build/vet/gofmt/
  `go test -race ./...`/`mygo vet` 全绿 + `pagechrome_test.go`（标题层级、Tooltip、
  滚动时标题不动、11 页表驱动）；真窗 1100×720@2x 逐页截图 `ui-phase4-01..14*.png`。
  待验：其他 DPI/窗口尺寸的逐像素观感；侧栏折叠动画与换肤不在本阶段。
- S16（2026-12-01）e2e 真窗验证工具（`171a2ad` + `3984fe0`）：`main_e2e.go` 带
  `//go:build e2e`，只空导入 `github.com/egoist/mygo/plugins/automation`（同一模块，
  零新增 go.mod/go.sum 依赖）；`tools/e2e/README.md` 记打开方式、常用调用与已知边界。
  默认 build/test/`mygo dev` 不含该文件，二进制里没有 automation；CI 另跑
  `go build -tags e2e ./...` 防其腐坏。KDE 双标题栏在 MyGo v0.10.0 是真限制，上游
  PR #2154（issue #2153）已修未发版——记进 `main.go` 窗口装配注释与 `LESSON.md` §五
  （发版后可重估 Linux 分支，改回 `TitleBarHiddenInset` + GTK 原生按钮）。验证：
  `go build -tags e2e ./...` 通过，注入实测见 S13；未验证：PR #2154 的修复版
  （当时 v0.10.0；2026-12-02 已升 v0.11.1，#2154 是否包含未核实）。
- **方向变更（2026-12-01）**：从「自用 + L3-P1 停止线」升级为「可分发、开源共享、尽量对齐上游功能面」，原停止线作废。后续按 A 基建 → B 高价值端点（会员资产/歌单补齐/登录方式/评论写 20 个）→ C 能力模块 → D MV/视频（MyGo `ui/video` 已解锁）→ G 分发打磨推进；**排除**插件（不能复用 QML/JS 生态）、社交关系 12 端点、投屏；**EQ 触发式**等上游 `audio.NewOutput`（PR #2114）。详见 `docs/architecture/06-delivery-plan.md` §6（本章为规划，任务尚未执行）。
- **UI 方向变更（2026-12-02，用户裁决）**：正式放弃「上游视觉像素级对齐」，只保留
  API/功能面/交互契约对齐。S12–S16 的配色与版式作为历史，不再作为后续 UI 的验收依据。
  新方向：**直接复用 Cloudy 的 UI/UX**，把 Cloudy 的设计系统、页面布局与交互接到我们的
  `services` / `domain` / `player`；不再做 Folia 风格的全屏播放页试点。
  **许可**：项目切到 AGPLv3；Cloudy 代码保留 AGPLv3 声明；EchoMusicNext 移植部分是
  GPLv3 衍生，保留 GPLv3 notice（GPLv3 §13 允许与 AGPLv3 组合；纯单许可证需重写或
  取得上游许可）。MyGo 本体与 Cloudy 的 MyGo fork 都是 MIT。审美/布局本身不受版权
  保护，抄具体代码/素材才触发。
  `AGENTS.md` 与 `LESSON.md` 已记下「只抄 token 不等于抄 UI」的教训。
- S18（2026-12-02）Cloudy UI 基础层（第一刀）：主题/壳/播放栏/歌曲行。
  - `ui/theme.go` 换成 Cloudy `ui_kit.go` 的 palette（AGPL-3.0）：亮/暗跟随系统，
    accent 默认 Cloudy 红、有封面主色时跟随封面；圆角 8/14/20/26，页标题 30/700，
    正文 13.5，页边距 40。
  - 壳：侧栏 232 从窗口顶到底、主区独立标题栏；全局搜索移到侧栏顶部；Nav 选中态
    改为 accent 文字 + hover 底，去掉 3px 竖条；内容区不再套圆角面板，播放栏改为
    浮在主区底部的 80 高玻璃胶囊（`plugins/glass`）；内容留出底部 96。
  - 歌曲行：`songRow` 统一 54 高、封面 40、圆角 14，标题 600 + 次要信息；每日
    推荐/曲目列表已接入；完整文本仍作为可见文字与 Label，旧测试点击路径不变。
  - 通用控件/卡片（第二刀）：`iconButton` 换成 Cloudy roundButton（32 命中圆、
    hover 150ms、按下 0.88）；新增 `cloudySegmented`（30 高轨道、3 内缩、选中
    600）；`contentCard` 去掉卡片底，改成封面主导 + hover 上浮 5px/1.015 + 阴影，
    艺人卡为正圆头像 + 名字。歌手分类/新碟/最近/登录/歌手 Tab 已换分段控件。
  - 通用表面/浮层（第三刀）：新增 `ui/cloudy_surface.go`（`pane`/`dialogPane`
    用 `glass.Glass` tint + 0.5 hairline，`scrollEdge` 用 `glass.ScrollEdge`
    软渐变；登录/歌单对话框、队列/歌词抽屉改用玻璃面板）；`ui/cloudy_menu.go`
    是 Cloudy 的短菜单（pane 表面、点外关闭、Esc 关闭），侧栏账号区改为
    avatar + 菜单（账号资料/退出登录）；`ui.notice` 改为底部 Cloudy toast
    （`ToastViewportBase` + pane），移除内联 `noticeBar`；播放栏主按钮换成
    `accentPlayButton`（播放/暂停图标交叉淡入 + 弹簧），搜索/登录/歌单等旧
    `ui.PrimaryButton`、`ui.Segmented` 全部换成 `primaryButton`/`cloudySegmented`。
    **滚动边缘不用自定义 `ui.Effect`**：Effect 会为滚动内容做离屏位图拷贝，
    `-race` 下单个 UI 测试 1.3s→19.5s、整包 5.6s→37.8s；改用 `glass.ScrollEdge`
    叠层（PassThrough）后回到 3.1s/6.2s（详见 `LESSON.md`）。
  - 验证：build/vet/gofmt/`go test -race ./...`/`mygo vet`；真窗 2200×1440 亮色
    截图（`/tmp/opencode/cloudy4.png`、`cloudy_edge.png`、`cloudy_menu2.png`、
    `cloudy_dialog3.png`、`cloudy_toast2.png`）确认侧栏/播放栏/歌曲行、菜单/
    对话框/toast/滚动边缘。
  - 未验证/未做：暗色主题真窗、玻璃在深色/彩色背景下的观感、搜索页行内链接、
    设置页、Now Playing、Cloudy 的日历首页与九种背景。页面仍逐页接。
 - S19（2026-12-02）「Cloudy UI/UX 全量移植」计划收口（步骤 0–22 全落）：
   - 在 S18 基础层之上补齐：页面骨架（`ui/cloudy_page.go` section/扫光骨架/空态/
     分页底）、Cloudy 设置（外观/播放/歌词/窗口/关于 + 行控件，主题与强调色落盘
     `store.Preferences.Theme/ThemeAccent`）、可拖宽/折叠侧栏与 Ctrl+K 命令面板
     （`SidebarWidth` 落盘）、发现页日历式首页与每日推荐头条卡、搜索/歌单/专辑/
     歌手/评论/账号/MV/云盘/最近等页面的 Cloudy 字形与胶囊按钮、Now Playing
     全屏层（九种背景/逐字歌词/控件）、动效三档（完整/简洁/关闭）、字体选择、
     窄窗侧栏与液态玻璃开关、全页亮暗 2x 冒烟测试（`ECHO_FRAMES` 导出截图）。
   - Cloudy 专属但后端无能力的模块**不搬、不列入可用清单**，见
     `docs/architecture/11-cloudy-only.md`。
   - 验证：`gofmt -l` / `go build ./...` / `go build -tags e2e ./...` / `go vet` /
     `go mod tidy -diff` / `go tool mygo vet .` / `go test -race ./...` / 覆盖率
     69.5%（门禁 68.8%）全绿；截图 `/tmp/opencode/cloudy-frames/`。
     未验证：真窗交互（拖栏手感、字体/玻璃观感、Now Playing 动效）、登录态下的
     真实数据渲染、线上协议形态。
- S23（2026-12-02）保真二轮（用户拿 Cloudy 宣传图复核后重规划）：
  - 首轮 S19 只做了字形/控件换皮，未达宣传图的沉浸式视觉。三个子代理逐文件读了
    Cloudy 源码（`/home/rinnki/项目/cloudy/internal/app/`），重规划后按优先级落地：
    默认深色（偏好为空时）、每日推荐卡按 `ui_daily.go` 源码比例（212 高/24 圆角/
    Oklab 封面取色/240px 日期水印/三首歌/156px 封套+146px 黑胶）、推荐区改多列
    正方形封面卡墙、Now Playing 改 Cloudy 舞台页（歌词/律动/待播清单页签 + 居中
    巨幕歌词 min(64,max(36,w*.045))/800/发光 + 八景场景菜单 + 律动效果菜单
    （流光/云阶/倾诉/火花）+ 火花粒子）。
  - 纠正首轮误读：宣传图里的「流光/云阶/倾诉/火花」是律动效果，不是背景场景；
    NP 页签没有评论（评论是右侧抽屉）。
  - 真窗截图：`/tmp/opencode/s23-home3.png`、`/tmp/opencode/s23-np.png`、
    `/tmp/opencode/s23-np-rhythm.png`（登录态、真实数据）。
  - 未做：ShaderEffect 八景（MyGo v0.11.1 自带 `ui/shader`，可搬但需逐项编译
    验证）；当前用静态渐层 + 星点近似。验收口径以真窗对照宣传图为准。
- S24（2026-12-02）Now Playing 按 Cloudy 1.4.2 源码复刻（AGPL-3.0）+ 两项底层能力：
  - **UI**：`ui/nowplaying.go`（五页签 歌词/律动/分析/待播清单/选歌 + 右侧评论抽屉 +
    顶部收起/背景/评论、滑动胶囊）、`ui/np_stage.go`（律动页巨幕歌词，流光/云阶/倾诉
    三风格 + 火花开关 + 底部细条）、`ui/np_analysis.go`（封面/唱片 + 正在播放卡 +
    双声道频谱 + 瀑布 + LUFS + 峰值/削波 + BPM + 调性 + 音源信息 + 当前歌词，暂停定格，
    只在分析页 `player.SetAnalyzing(true)`）、`ui/np_wall.go`（队列封面墙，滚动/点击/
    搜索过滤）、`ui/nowplaying.go` 内评论抽屉（读/发/回复/删 + 二次确认，与歌词/分析
    并存）。指针离开或静止 2.5s 后控件收拢（`npCalm`），整页从播放栏淡入展开。
  - **player PCM 旁路**：`player/analysis.go` 在解码器出口旁路 PCM——用
    `audio.NewDecoder(st)` 拿真实解码器、套一层 `tapDecoder`（Read 出口同步喂分析器）
    再 `audio.NewPlayer`。不改 MyGo、不加 cgo、不重复请求网络。测 AnBands=64 频段、
    双声道 RMS/峰值/相关度、低频、LUFS（ITU-R BS.1770）、调性（Krumhansl）、BPM。
  - **八景 shader**：`ui/backdrop.go` 用 MyGo v0.11.1 `ui/shader` 逐景移植
    烟雾/丝绸/光斑/极光/星空/深海/波纹/月夜 + 封面色静态背景；`backdrop_test.go`
    逐一编译（含星点/水网叠层）。GPU 不可用退回封面色渐层。场景/风格/火花落盘
    `store.Preferences.NpScene/NpStageStyle/NpSparks`。
  - **数据**：红心按上游 `likedRow` 语义（`UserPlaylistModel.cpp:134-152` 四轮：
    我喜欢的音乐 / 含「喜欢」/ is_def==1 / 默认收藏）选默认收藏歌单，用现有
    `playlist_tracks_add/del` 加/移（`services/favorite.go`）；「不喜欢」只在私人 FM
    曲目走现有 `PersonalFMGarbage`；收藏数/评论数用现有 `favorite_count`/`comment_count`，
    评论读写用现有 comment_* 端点。未新增 470c938 之外的协议。
  - **验证**：`gofmt -l` 干净；`go build ./...`、`go build -tags e2e ./...`、
    `go vet ./...`、`go mod tidy -diff`、`go tool mygo vet .`、`/tmp/scbin/staticcheck ./...`
    （SA*+U1000）全绿；`go test -race ./...` 全绿；覆盖率 69.1%（门禁 68.8%，新增
    `player/analysis_test.go` 合成 PCM、`ui/nowplaying_test.go` 五页签/律动菜单/评论抽屉/
    封面墙/红心/背景切换/分析暂停、`ui/backdrop_test.go` 八景编译、`services/favorite_test.go`
    likedRow+加/移）。**真窗 GPU 截图**：`ui/zz_gpuscreen_test.go`（`-tags gpuscreen`，
    不进 CI）在 KDE Wayland 真窗 1100×720 DIP（2x → **2200×1440**）逐状态 `CapturePage`，
    产出 `/tmp/opencode/np-gpu/np-{01..09,bg-0..8}.png`：五页签、评论抽屉、律动三风格+火花、
    九种背景（八景 shader 真 GPU 像素 + 封面色静态）、分析播放/暂停。Tester 软件帧在
    `/tmp/opencode/npframes/`（八景退回渐层）。
  - **未验证（需登录态/真机）**：登录态下红心**写**默认收藏歌单（加/移）与评论**发/回复/删**的
    真网手验——这些会改动真实账号数据，需用户在场确认；读侧已在真实账号上验证（见下）。
    与 Cloudy `docs/media/*.webp` / `backdrops.jpg` 的逐像素观感对照（八景已真 GPU 渲染，
    着色器为逐景移植，非像素级复刻）。
  - **登录态读侧真网实测（只读，未改账号）**：用本机 `~/.config/echo-music-go` 凭证对真实账号
    （uid 已登录）跑只读探针：`Playlists` 4 个、likedRow→列表 id 2、收藏歌单 213 首、
    `FavoriteState("泪流决堤")=true`、`favoriteCount=10204`、`commentCount=110`、
    `Comments(music, 743518222)` total=110 且返回真实评论。证明 likedRow 选默认收藏歌单、
    收藏数/评论数/评论读端点与真实响应形态一致。
- S25（2026-12-02）「为你推荐」首页 + 左侧栏按 Cloudy 结构复刻（AGPL-3.0；本次为**结构+视觉对齐，非像素级**）：
  - **默认页**改为 `pageHome`「为你推荐」（`NewShell` 的 `page: pageHome`；测试助手
    `newTestShell` 仍 pin `pageDiscover` 以保持既有测试语义）。
  - **左侧栏** `ui/sidebar_nav.go`：上半固定入口 为你推荐 / 每日推荐 / 私人 FM / 排行榜，
    搜索提交后动态出现「搜索结果」（`openLastSearch` 回到上次结果，不重搜）；下半
    「我的歌单」「收藏的歌单」两组可折叠（自建组带 刷新/导入/新建 工具栏）；底部头像+昵称
    菜单含 我的主页 / 设置 / 退出登录。旧侧栏入口（发现/歌手分类/歌单分类/导入歌单/MV/
    最近播放/云盘/设置）移出，设置进账户菜单、其余全部进 `Ctrl+K` 命令面板，功能不删。
  - **首页** `ui/home.go`：问候语+日期、每日推荐大卡、今日为你推荐（`home_discover` 歌曲卡墙）、
    官方榜单、推荐歌单，另加 新歌/新碟/风格推荐/编辑精选。**无端点的首页区块（私人雷达/听歌周报）
    省略、不造假数据**，见 `docs/architecture/12-home-sidebar.md` 与 `11-cloudy-only.md`。
  - **新页** `pageDaily`（每日推荐）/`pageCharts`（排行榜）/`pageProfile`（我的主页，账号 facts +
    创建/收藏歌单，仅用现有 Account/Playlist 端点）。全部复用现有端点，本次未新增协议。
  - **验证**：`gofmt -l` 干净；`go build ./...`、`go build -tags e2e ./...`、`go vet ./...`、
    `go mod tidy -diff`、`go tool mygo vet .`、`staticcheck`(SA*+U1000) 全绿；`go test -race ./...`
    全绿；覆盖率 **69.0%**（门禁 68.8%）。真窗截图：`ui/zz_home_gpuscreen_test.go`
    （`-tags gpuscreen_home`，不进 CI）在 KDE Wayland 1100×720 DIP（2x → **2200×1440**）产出
    `/tmp/opencode/home-gpu/home-{01-home,02-search-results,03-account-menu,04-daily,05-charts,06-profile}.png`
    （首页截图可见侧栏两组歌单、底部账号）。
  - **未验证/待验**：登录态真实数据渲染；与 Cloudy `docs/media` 的逐像素对照（本次只到结构+视觉，
    非像素级）。「为你推荐」页进一步做到**像素级 + 完整动效**复刻列为后续独立 Goal。
  - **既有测试的少量适配**：`shell_test`/`settings_test` 的旧侧栏点击改走命令面板；`discovery_test`
    的区块顺序改为按页面正文标签次序断言（侧栏复用了「为你推荐/每日推荐/排行榜」同名标签）。
- S26（2026-12-02）「为你推荐」保真二轮：台历 deck / 推荐歌单网格 / 榜单试听。
  - **台历 deck**（`ui/home_deck.go`，逐项移植 Cloudy `ui_deck.go:257-522` /
    `ui_deck_pages.go` / `ui_daily.go`）：四页（每日推荐 / 为你推荐 / 官方榜单 /
    私人 FM）叠放，露边 16 + 板 8，右侧书签（26/14/34/3），孔洞 y12/r3/gap18，
    脚下翻页条与页码，拉上拉手势（2/5 或甩速过阈翻页），翻走页 RotateX 到边缘
    淡出、回堆叠底部淡入，悬停抬 0.16、前三次自动抬 0.26 + 提示；Down/Up 键翻页。
    MyGo v0.11.1 的 ButtonBase 在页面 Scroll 里拿不到 Dragged，拉拽改由脚下一层
    透明 Draggable 把手读位移驱动同一 lift/RotateX（视觉/阈值不变）；模糊 backdrop
    无等价 API，用封面 + 白 Tint 近似；提示次数只记内存、不落盘；书签按源码在右侧。
  - **今日为你推荐**改为 Cloudy `recommendedGrid`（`ui_style_daily.go:97-109`）：
    复用 `top_playlists`，168 列、Gap20/28，最多两排，卡片是 `playlistCard` 形态
    （封面 14、右上角耳机 + 播放数、hover 上浮/播放按钮）；不再另列「推荐歌单」
    区块（同一份数据会重复，酷狗 470c938 没有 Cloudy featured 同义端点）。
  - **官方榜单**改为 Cloudy `chartCard`（`ui_pages.go:236-273`）：84×84 封面 +
    名字/更新频率 + 前 3 首真实试听。试听复用既有 `rank_audio`（470c938
    `rank_audio.rs:407-427`，取前 3 首），按 rankGen 每代拉一次；四态
    loading/empty/error/unavailable。未新增协议。
  - 区块顺序与间距：问候 → deck → 今日为你推荐 → 官方榜单 → 编辑精选/新歌/新碟/
    风格推荐；区块间距按 Cloudy `section` 的 34/14，页标题到 deck 用 heading 的 18；
    `homeContentWidth/homeColumns/homeCardWidth` 去掉侧栏后再算列数（修掉此前
    卡片按窗口宽算列、右侧被裁的 bug，只用于本页）。
  - **验证**：`gofmt -l` 空；`go build ./...`、`go build -tags e2e ./...`、
    `go vet ./...`、`go mod tidy -diff`、`go tool mygo vet .`、
    `/tmp/scbin/staticcheck ./...`（SA*+U1000）全绿；`go test -race ./...` 全绿；
    覆盖率 69.4%（门禁 68.8%）；`ui/home_deck_test.go` 覆盖 deck 四页/书签/翻页条/
    页码/上拉手势/单页/空台历、歌单网格两排上限与播放数、榜单四态/点试听播放、
    试听并发拉取与错误态。真窗 KDE Wayland 1100×720@2x（2200×1440）截图
    `/tmp/opencode/home-gpu-v8/`（含四页 deck、全页 2200×2800）。
  - **未验证**：登录态真实数据渲染（截图用本地位图封面）；与 Cloudy `docs/media/
    demo-calendar.webp` 的逐像素对照（结构/尺寸/动效对齐，平台模糊/字体不同）；
    台历编辑（拖动排序/增删页）未做。详见 `docs/architecture/12-home-sidebar.md` §六。
- `services` 已有 L0 搜索/取址桥接 + S0 设备身份编排（`identity.go`）+ S2 四个 service（auth/library/discovery/playback）+ S6 新增 album/artist/history/search + S8 新增 account/cloudHistory/artistDirectory/songInfo + S9 新增 accountSecurity + S10 新增 verification + S11 新增 discovery_extra；`store/` 分两套：JSON 存设备/凭证/偏好/搜索历史（凭证 0600），SQLite（modernc.org/sqlite，纯 Go）存主资料库（歌曲/歌单/曲目/播放历史）；S3 起接线到界面。UI 基础件（S12–S16）：`ui/theme.go`（上游语义 token）、`titlebar.go`（自绘标题栏）、`nav.go`、`playerbar.go`（S18 起 Cloudy 80px 浮动玻璃胶囊）、`account.go`、`cards.go`、`covercolor.go`、`atmosphere.go`、`pagechrome.go`、`glyphs.go`，以及 `main_e2e.go`（`//go:build e2e`）+ `tools/e2e/README.md`。
- S6（2026-12-01）界面补完（本轮并行 6 条线）：
  - 发现页榜单卡 / 推荐歌单卡接入曲目详情（`pageTracks`）；推荐歌单走
    `playlist_detail → creator_global_id → playlist_track_all` 两跳，
    对齐上游 `PlaylistDetailContext.cpp:417-430`；账号自有歌单提示去「我的」打开。
  - 专辑详情页与歌手详情页（`ui/pages_album_artist.go`），两页可互跳，
    返回栈 `Shell.back`（深度上限 16）；搜索结果里的歌手名/专辑名可点。
  - 搜索页补热搜 / 联想（250ms 防抖，走 UI 时钟）/ 搜索历史（`store/history.go`
    落盘，此前只有存储定义从未写入）。
  - 最近播放页（`ui/recent.go`）：`store.RecentPlays` 此前零调用，现在可读；
    播放前 `UpsertSongs` 缓存元数据，历史里的歌名/歌手才显示得出来。
  - 播放模式：顺序 / 列表循环 / 单曲循环 / 随机（`services.Queue` 四模式，
    随机注入 rand 源可复现），播放栏与迷你播放器各一个按钮，`Ctrl+M` 切换，
    持久化到 `preferences.play_mode`。
  - 歌词 KRC 逐字高亮：`services.LyricLine.Words` 保留 `<off,dur,flag>` 片段，
    主歌词面板与桌面歌词按已唱/未唱两段着色；纯 LRC 退化为整行高亮。
  - 关主窗留托盘（`closepolicy.go` + `main.go` 拦 `OnClose`），修掉
    「开着迷你窗关主窗后托盘/迷你窗的『主界面』全部失效」的真实缺陷。
- 曲目行渲染收敛为一处：`ui/pages.go` 的 `trackRows`（搜索/歌单详情/榜单/
  推荐歌单/专辑/歌手/最近播放共用），搜索结果因行内链接改走 `searchRows`。
- 发现页新增「新歌」「新碟」两个区块（`services/newmusic.go` + `ui/pages.go`）：
  `TopNewSongs` 复用 5 分钟 TTL 缓存、丢弃空 ID 并按首次出现去重；`TopNewAlbums`
  按 chn/eur/jpn/kor 固定顺序返回四个地区，界面用 `ui.Segmented` 本地筛选
  （对齐上游 `ExploreService.cpp:352-355` 的 `projectAlbums`，不重复请求）。
  新歌点行播放、新碟点卡进专辑详情页；两区块各有三态，失败互不影响，
  「刷新」一并重拉五个区块。`top_album.AlbumCard.id` 是十进制字符串，
  接线层 `parseUintID` 解析失败即按不可点处理。
- 本轮修掉 5 处与上游不一致的语义（见 `6b7de98`）：`playlistsong` 的
  payment/failure 优先级、相关资源回退、主资源来源、空 language、
  非对象 trans_param；以及 `loginkit` 数字字段因 float64 丢精度导致
  `userid`/`t_expire_time` 静默变 nil（会影响登录）。
- 剩余 8 处「Go 比上游宽松」的差异**保留现状**并用 `…DocumentsDeviation`
  测试钉住（缺键当零值、data 缺失当空页等）。
  **2026-12-01 已用真实响应验证**：实抓 `search` 响应形如
  `{"status":1,"error_code":0,"error_msg":"","data":{...}}`，三个信封键齐全，
  `data` 是对象，`lists` 是数组——这些「宽松」分支在正常响应下**不会触发**，
  只在服务端异常（缺键/`data:null`/`lists:null`）时才起作用，而那时宽容比报错
  更符合「能播就播」的产品预期。所以维持现状是正确取舍，不是欠账。
- 上游协议更新时，90% 的改动只落在 `api/`，UI 一行不碰。

## 本地文档在哪

提示词、共享契约、各线任务文档已移出仓库（`03dbbb8`），备份在 `/home/rinnki/项目/EchoMusicGo-devdocs-backup/`（`PROMPT.md` + `docs/00-SHARED-CONTRACT.md` + `M0~M5-*.md`）。`.gitignore` 挡住 `/docs/*` 但**放行 `/docs/architecture/`**；`AGENTS.md`、`LESSON.md`、`docs/architecture/01~12` 均随仓库走（含新增的 10 UI 评审 / 11 Cloudy-only / 12 首页与侧栏）。

## 新机器 / 构建

- Go 1.27.4 已装在 `~/.local/go`；GOPROXY=`https://goproxy.cn,direct`。
- 构建与验证：`go build ./...`、`go vet ./...`、`go test -race ./...`、`go tool mygo vet .`；数字（测试文件数、包数、operation 数）跑 `bash scripts/ci-stats.sh`，不在这里抄写。CI `verify` job 同此门禁。
- 图标：`resources/icon.webp`（由用户提供 logo 转 WebP，1.2MB PNG → 27KB），代码未引用旧文件名。

## 路由表（只读当前需要的那一份）

| 情形 | 读 |
| --- | --- |
| **架构、端点怎么写、怎么跟进上游、当前进度** | **`docs/architecture/01~12`（随仓库走，最高优先级）**：01 架构 / 02 端点模板 / 03 端点清单 / 04 上游同步 / 05 规范 / 06 交付与进度 / 07~08 L1 契约卡片 / 09 手验清单（S5 收尾 + S6 界面补完）/ 10 UI 评审 / 11 Cloudy-only / 12 首页与侧栏 |
| 要不要立规、两难取舍、判断值不值得加门禁 | dev skill（《决策规则》§六：观察 → 记录 → 三次晋升 → 机器固化） |
| 本次踩到或怀疑踩到的具体坑（解码 panic、签名、播放器、UI 状态） | `LESSON.md` 对应分节 |
| 类型 / 常量 / 错误码 / 依赖方向契约 | `/home/rinnki/项目/EchoMusicGo-devdocs-backup/docs/00-SHARED-CONTRACT.md`（源码优先） |
| 某段代码从上游哪里搬来 | 源码里的 `file:line` 注释 + 本文「唯一参考」 |
| 当前接线 / 哪些已落地 / 哪些没做 | 本文「当前接线状态」 |

## 这两份文档自己会改

`AGENTS.md` 和 `LESSON.md` 是活的，不是一次写死的。干活途中发现它们说错了、过时了，**当场改，不用等用户点头**：

- 某条约束与源码 / 上游不符 → 改文档（**不是改代码去迎合文档**）。
- `LESSON.md` 某条已被修复或写错了 → 标 `~~已失效~~（日期：原因）` 或直接删。
- 发现新的、会再犯的坑 → 补进 `LESSON.md` 对应分节，按「现象 / 为什么 / 怎么断」三行，末尾 ✕。
- 某条 ✕ 够三次 → 搬进本文件「硬约束」，并在 LESSON 那条标「已晋升」。

改的时候守三条：

1. **先核对再改**：依据只能是源码、`go.mod`、上游 `470c938`、或实际跑出来的结果。凭印象、或两份旧文档互相印证，都不算依据。
2. **只碰相关条目**：这次任务没涉及的部分不动；不顺手重排、不把 LESSON 改写成散文。
3. **留依据**：改动处附一行 `（依 <commit/源码 file:line> 修正，原写"…"）`。

两种例外：文档和源码**都解释得通**、自己判不了谁对 → 别猜，列出来问用户；改动会**放宽一条硬约束** → 先问，不自行放水。

## 铁律怎么产生

1. 出错先记进 `LESSON.md`：现象 → 为什么会这样 → 以后怎么断，条目末尾加一个 ✕。
2. **同一处错满 ✕✕✕**（不同日期或不同场景）就搬进本文件「硬约束」，并在 LESSON 里标「已晋升」。
3. 能机检的做成测试或构建期门禁（CI `verify` 已跑 build/vet/test/mygo vet；新增规则优先补测试）；不能机检的写进本文件，靠评审执行。
4. 不为一次事故立规，立规必须有真实事故依据。
