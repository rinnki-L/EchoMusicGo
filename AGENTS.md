# AGENTS.md — echo-music-go 工作说明书

> 随仓库走（入库，clone 即得）。`LESSON.md` 是具体踩坑账本；`docs/architecture/` 是长期架构契约。本文件与源码/上游冲突时**按源码做**，并顺手修正本文件。

## 这个仓库是什么

纯 Go + **MyGo**（`github.com/egoist/mygo v0.11.1`，`ui` 包自绘，无 cgo、无 webview）重写的第三方酷狗音乐播放器，自用并对外分发。

- **唯一参考**：`EchoMusicNext` 的 `crates/echo-api/`（当前只读副本 commit `b46fd2f`，2026-12-26；`470c938` 的旧批次映射保留在 `03-api-catalog.md` §6）。约定只读副本放 `../EchoMusicNext`，但本机当前**没有**这份副本：不存在时不要凭记忆补协议，先看源码注释或问用户。
- **禁止参考** `C:\da\lib\music`（mimao 的 Dart 实现）。
- 分层：`ui → player → api → (domain / apierr / apiutil)`；`services` 承接 api 之上的业务编排，`store` 管本地 JSON/SQLite。`main.go` 是唯一组装点；改接线先看 `wiredeps.go` / `services_setup.go`。
- Go 1.27.4（`~/.local/go`），`GOPROXY=https://goproxy.cn,direct`。`go.mod` module 名仍是脚手架默认的 `probe`，import 路径 `probe/...`；改名需全仓同步（含 `scripts/coverage-thresholds.txt` 的包名）。
- `main_e2e.go` 只在 `-tags e2e` 下编入 MyGo automation 插件，默认 build/test/dev 不含它。

## 谁的判断优先

1. 当前源码、`go.mod`、上游 `b46fd2f`。
2. `docs/architecture/`（01 架构 / 02 端点模板 / 03 清单 / 05 规范 / 09 手验 / 11 Cloudy 取舍 / 14 测试 / 15 插件 / 16 AirPlay）。
3. `LESSON.md`。
4. 仓库外备份 `/home/rinnki/项目/EchoMusicGo-devdocs-backup/`（历史参考；与源码冲突按源码）。

## 硬约束

### 许可
`LICENSE`/`NOTICE`/`mygo.json` 统一为 **AGPL-3.0**（`mygo.json` 用 SPDX `AGPL-3.0-only`，会写进 RPM/PKGBUILD）。改许可时三处一起改。

- Cloudy 的 UI/UX 与代码（AGPL-3.0）可直接复用，保留声明。
- 迁移自 EchoMusicNext（GPL-3.0）的协议代码保留 GPL-3.0 权利（`LICENSES/GPL-3.0.txt`）；GPLv3 §13 允许与 AGPLv3 组合。要「纯单许可证」需重写这些部分或取得上游授权，不能只改顶层 LICENSE。
- MyGo 本体与 Cloudy 的 MyGo fork 均为 MIT。

### 依赖方向不可反转
`ui → player → api → (domain / apierr / apiutil)`。`api` 不 import `ui`/`player`；`domain` 不 import 上层。`api/architecture_test.go` 机检这条。

### 逐字移植，不「顺手优化」
参数名、默认值、校验、回退链、错误码、签名盐、解码语义逐项对齐上游。读不懂的 Rust 架构只理解「它怎么装请求、怎么解码、什么情况报什么错」，不照搬整套设计。契约有错/缺项 → 报告用户并附 `file:line`，不自行改代码迁就文档。

### 错误与日志不写凭证
`ApiError` 与日志绝不嵌入 URL、签名 query、token（签名 query 含凭证）。UI 只给简要原因，堆栈进日志。非 `*ApiError` 经 `apierr.Coerce` 归一后只保留固定文案。

### 签名盐随源码落库
`apiutil/signature.go` 的 `saltAndroid` / `saltWeb` / `saltAlbum` 与 `apiutil/timestamp.go` 的 `timestampKeySecret` 是真实协议常量，已入库，clone 新机器不需要注入。终端里看到 `{{SECRET_…}}` 是工具输出层遮蔽，不是文件内容。不得展开、替换或猜值。

正确性由 `apiutil` 的固定向量测试钉住（上游 `tests/protocol.rs:117-165`：android / 二进制 body / web / tracker）。`authorization` 直接绑定响应 `data.auth`，与上游 `song_auth.rs:38` 同源。

### 不改 go.mod / 不动上游副本
新增依赖写明理由，`go.mod`/`go.sum` 单独成提交。`MyGo` 核心只注册 WAV；`player/player.go` 空导入 `mygo/audio/{aac,flac,mp3,mp4,vorbis}` 触发内置解码器注册，零新增解码库。

### 提交
Conventional Commits + scope（`feat(api): …`）。一个 commit 一个目标；body 写清**验证了什么、没验证什么**。阶段结束即提交。AI 协作如实署名。

### 数字只引用脚本
测试文件数/函数数/包数/operation 数的唯一口径是 `bash scripts/ci-stats.sh`。文档、commit、PR 里需要数字时引用当次输出，**不要抄快照**（历史多次因快照过期互相打架）。

### 覆盖率与测试门禁
- CI `verify` 跑全量 `go test -race`（含架构机检），并按包校验覆盖率；阈值在 `scripts/coverage-thresholds.txt`。
- 总覆盖率另有 68.8% 兜底门禁（只防整体倒退）。
- 新增有测试的包必须登记阈值（用 `bash scripts/coverage-gate.sh --suggest <go test 输出>` 打印，人工确认后写入）；无测试文件的包必须在 `docs/architecture/14-testing.md` 写明豁免理由。
- **已知风险**：`ui` 的 `TestDeckBookmarkClicksDoNotJump` 单跑约 54s，本机 `go test -race ./ui` 约 599s，已接近 Go 默认 10m；CI 把测试步 `-timeout` 放宽到 15m、verify job 30m。别把「ui 测试超时」当新问题，也别在本地反复跑全仓 `-race`。

## 命令

在仓库根跑；Go 在 `~/.local/go/bin`（PATH 已配）。**本地唯一阻塞项是 `gofmt -w .`**；其余机器测试交 CI，本地只保留真机项。

```bash
gofmt -w .                    # 提交前必跑
go build ./...                # 全仓编译
go build -tags e2e ./...      # CI 也跑，防 e2e 构建腐坏
go vet ./...
go test ./...                 # 全量测试
go test -race -timeout 15m ./...        # CI 同款；ui 很慢
go test ./ui -run TestDailyPageLayout   # 单包/单测
go mod tidy -diff             # CI 门禁；有差异即失败
go test -race -coverprofile=/tmp/cover.out ./... | tee /tmp/test.out
bash scripts/coverage-gate.sh /tmp/test.out
bash scripts/coverage-gate.sh --suggest /tmp/test.out   # 只打印建议
bash scripts/ci-stats.sh
go tool mygo vet .            # 比 go vet 多 native UI 生命周期检查
go tool mygo build -platform linux/amd64   # 产物在 build/；正式 tag 由 CI 注入签名私钥
go tool mygo dev              # 真窗口 + live reload
go run ./tools/livecheck -smoke   # 真机冒烟，需登录态
```

- `go tool mygo vet` 只接受一个 app 目录（`.`），不能传 `./...`。
- `staticcheck` 不在本地装、不当提交前必跑项：CI `verify` 的 staticcheck 步负责（`SA*` + `U1000`，版本见 `.github/workflows/build.yml` 的 `STATICCHECK_VERSION`）。所以本地自查看不到 staticcheck 告警，靠 CI 兜底；确需本地复现时临时 `GOBIN=/tmp/scbin go install honnef.co/go/tools/cmd/staticcheck@v0.8.2`，用完即可丢弃。
- 正式发版的签名更新：`mygo.json` 的 `updates` 存签名公钥与仓库，私钥只放 CI secret `MYGO_UPDATER_PRIVATE_KEY`（`startsWith(github.ref, 'refs/tags/v')` 才注入）；本地无 key 只出 Linux 归档。发 tag 前必须在 `CHANGELOG.md` 写 `## <version>` 一节，否则该 tag 的发版构建失败。
- `go build -tags e2e` 才链入 `main_e2e.go` 的 automation 插件，用法/边界见 `tools/e2e/README.md`。
- 单测 HTTP 端点走 loopback 代理，不等于线上形态；真网结论以 `tools/livecheck` 为准（需登录态/签名）。`tools/livecheck` 无确定性离线断言，豁免理由见 `docs/architecture/14-testing.md`。

## 改动 → 必须验证

机器项由 CI `verify` 执行；**本地提交前至少 `gofmt -w .`**。下表只列本地必须做的项：

| 改动范围 | 本地必须验证 |
| --- | --- |
| 任意 Go 源码 | `gofmt -w .`（阻塞）；commit body 写明验证/未验证 |
| `apiutil/`（签名/请求/crypto/verification） | 若改签名值/算法，按上游固定向量人工复核 android/web/tracker；盐不改值 |
| `domain/jsonutil/` 或 DTO | 对照上游 `wire`/`domain.rs` 的键名与 `Option` 语义，补表驱动测试 |
| `ui/` 或窗口生命周期（`main.go`） | `go tool mygo dev` 起窗口手验加载/空/错三态 |
| `player/` | 真机/真实链路：header 带达、主/备回退、取消、切歌 Close；出声缺登录态就标「待验」 |
| 新增/升级依赖 | 写明理由；`go.mod`/`go.sum` 单独成提交 |
| 新增有测试的包 | `coverage-gate.sh --suggest` 后更新阈值 |
| 无测试文件的包 | 在 `docs/architecture/14-testing.md` 写豁免理由 |
| `go.mod` / 工具链 / 上游副本 | **别自行改**，报告用户 |

## 当前状态

> 只写「现在有什么、验过什么」；operation 数等以 `bash scripts/ci-stats.sh` 为准。

- **协议层**：`api/registry.go` 单注册表，一个 operation 一包；共享 helper 在 `api/{catalog,comment,commentwrite,playlistsong,recommend,cloudlist,...}`。`api/registry_test.go` 机检注册完整性。2026-12-08 死代码清理删掉 33 个未进生产闭包的 `api/` 包（31 operation + 2 helper `barrage`/`discoverycards`），已注册 operation **104→73**（新数字以 `bash scripts/ci-stats.sh` 为准）；当日生产依赖闭包内 `api/` 包数为 88（**历史快照，非现值**），此后持续增长，当前包数以 `bash scripts/ci-stats.sh` 与 `go list -deps . | grep '^probe/api'` 实测为准，本文不抄。
- **社交关系**（feat/t7-social，2026-12-27）：12 个社交端点已移植并注册（`artist_follow/unfollow`、`user_follow`、`user_follow_add/del/chat/message`、`user_fans/friends/visitors`、`blacklist/blacklist_list`），共享协议 helper 在 `api/socialkit`；服务层 `services/social.go`（`SocialService`）。传输复用现有 `OriginRelationUser` 与 `ModeComment`（=request_relation/request_grade）及 `apiutil.ArtistFollowEnvelope`，未新增 Origin/签名分支。UI：`ui/social.go` 在「我的主页」内加社交区（关注/粉丝/好友/访客/黑名单五页签 + 黑名单歌曲/歌手子切换）+ 用户主页浮层（关注/取关/私信）+ 私信抽屉，三态与空态齐全；依赖经 `ShellDeps.Social`（`social_wiring.go` 从 `services.SocialService` 适配）。
- **免费听 / 概念推荐卡**（fix/w3-discovery，2026-12-27）：`api/ai_recommend_song`（免费听分页歌曲流 `/concepts/v1/ai/recommend_song`，数字 body 分页，复用 `api/aifree` 固定身份参数与精确 body 签名）+ `api/discovery_card_{single,recommend,tag}`（概念卡，共享 `api/discoverycards`：11 卡 3001-3107、单卡直连、多卡批处理代理、3103 tag 预览/风格两路、3107→ai_recommend_song）。`ConvertSong` 归位到 `ai_recommend_song`（对齐上游 `convert_song`），`ai_free_scene_recommend` 改复用。服务：`FreeListenService.FreeListenSongPage`、`DiscoveryCardService`（Single/Tag/Recommend/RecommendCards）。UI：侧栏「免费听」页（`ui/w3_discovery.go`，无限滚动接 `player.Queue`）+ 首页「概念推荐」区块（多类卡渲染，点卡/分组进曲目列表）。真机/真网项见 `docs/architecture/09-manual-checklist.md` §10.17。
- **传输/解码**：`apiutil` 负责 Origin/Endpoint/签名/加密/验证/SID-EDT 指纹；`domain/jsonutil` 是容错解码统一入口。
- **业务/存储**：`services` 有 auth/library/discovery/playback/search/album/artist/history/account/cloud/comment/favorite/playlist write 等编排；`store` 用 JSON 存设备/凭证/偏好/搜索历史（凭证 0600、目录 0700），SQLite（`modernc.org/sqlite`，纯 Go）存歌曲/歌单/曲目/播放历史。歌单/曲目（`Playlists`/`PlaylistTracks`）在**非业务性失败**（transport / http / decode / provider / limit / resource_limit / internal / numeric_overflow / clock）时回退 SQLite 缓存，authentication / business / input 等原样上抛，缓存为空不伪造空列表；`PlaylistTracksDetailed` 与收藏歌单曲目**未接**（写路径会带 `file_id=0`，已知缺口）。偏好写入走 `store.UpdatePreferences`（实例锁内读改写，内容未变不写），`SavePreferences` 只保留整份覆盖入口，生产代码裸调 `SavePreferences(` 由 `store/preferences_update_test.go` 遍历生产 `.go` 机检禁止；设备身份 `EnsureDevice` 比对读到的快照，只有首次创建或被 normalize 修正时才落盘。
- **播放器**：WAV/mp3/flac/aac/mp4/vorbis；HTTP Range 分块 `io.ReadSeeker`（256 KiB 块、LRU、Seek 不从头下），`Preload`/`SetNext` 自动续播；`player/analysis.go` 旁路 PCM 供频谱/LUFS/BPM/调性分析。队列单一实现在 `player/queue.go`，`ui/queue.go` 与 `services/playback.go` 都只依赖 `player.Queue`（`ui → player`、`services → player`，无人反向 import）；三文件 `ui/queue.go` 716→106、`services/playback.go` 1083→368、新增 `player/queue.go` 749 行，合计 −576 行。模式归一差异（UI 严格四值 / services `TrimSpace`+`ToLower`）是**有意保留**，不是「已统一」。
- **投屏（DLNA/UPnP + AirPlay 1）**：`cast` 包（纯标准库、无 cgo）实现 SSDP 发现（M-SEARCH 239.255.255.250:1900，按 USN 去重、TTL 缓存、容量上限）、设备描述解析（AVTransport / RenderingControl / ConnectionManager，嵌套设备与服务 URL 绝对化）、SOAP action 与轮询同步（GetPositionInfo / GetTransportInfo / GetVolume / SetVolume / Seek），以及 `cast.Relay`——把当前音源以带随机 token 的局域网 HTTP 地址交给渲染器，按 Range 转发上游以支持拖动（签名 query 不入日志）。`services.CastService` 用单 worker 串行执行所有网络动作（UI 线程只入队，不阻塞帧），`castRouter`（`castwire.go`）在 DLNA 投放激活时把播放/暂停/停止/定位/音量/进度改道到设备、否则原路走本机；自然播完按队列续播。播放栏新增投屏按钮 + 三态面板（搜索中/无设备/错误 + 设备列表 + 断开），实现在 `ui/cast.go`。**W6 AirPlay Phase 1**（2026-12-28，fix/w6-airplay）：`cast/airplay` 纯 Go 实现 mDNS `_airplay._tcp`/`_raop._tcp` 发现（PTR/SRV/TXT/A/AAAA、按 deviceid 合并）、RAOP RTSP 状态机（OPTIONS/ANNOUNCE/SETUP/RECORD/FLUSH/TEARDOWN + Apple-Challenge + 401 Digest）、NTP timing server、RTP/ALAC 发送（uncompressed 帧，44.1k/16/stereo）、et=1 的 RSA-OAEP/AES-CBC 与 PT=85 重传；AirPlay 是「本机解码 → PCM tap → 远端放声」的输出路由（本机 SetOutputMute 静音），DLNA 仍是远端播放。**明确不做**：AirPlay 2 配对/FairPlay/PTP/buffered、ALAC 压缩、元数据回传；只 AirPlay 2 或 FairPlay 的设备列入但标「不支持」。真机项见 09 §10.26，契约见 `docs/architecture/16-airplay.md`。
- **本轮新增模块（t5 EQ / t6a 资料推荐 / t6b 传输多账号 / t7 音效·一起听·识曲·插件·视觉皮肤·MV·任务中心，2026-12-27）**：真机待验项统一记入 `docs/architecture/09-manual-checklist.md` §10，未验不冒充。要点：
  - EQ 均衡器（t5）：`player` 10 段 biquad（31–16k Hz），`ui/settings_eq.go` 设置页（7 预设 / 启用开关 / 恢复默认 / 持久化）。
  - 律动效果（t7 / Folia）：`ui/np_rhythm.go` 注册十种律动效果——流光/云阶/倾诉（Cloudy ui_stage 逐句大字）+ 米偌/回环/心象/群唱/浮名/时计/镜台（移植自 Folia 0.8.6 visualizer，AGPL-3.0），在「律动」页签右侧「律动效果」菜单并列选择，落 `Preferences.NpStageStyle`（下标，0/1/2 沿用旧值）。米偌 `ui/np_miro.go`、回环 `ui/np_claddagh.go`（纯布局 `ui/np_claddagh_layout.go`）、心象 `ui/np_cadenza.go`（拼贴字块）、群唱 `ui/np_cappella.go`（纯布局 `ui/np_cappella_layout.go`）、浮名 `ui/np_fume.go`（纯布局 `ui/np_fume_layout.go`）、时计 `ui/np_pendolo.go`（纯几何 `ui/np_pendolo_geometry.go`，高负载样式，小窗/减弱动效降级）、镜台 `ui/np_diorama.go` + `ui/np_diorama_geom.go`（纯 Go 2.5D 点云/相机投影/歌词字块，小窗与 ReduceMotion 降级）。Folia 七种是整首歌的满屏构图、自带底部控件，选中即接管整个律动页区域。原先误做到「歌词」页签的「播放页皮肤」系统（含封面歌词/照片墙/KTV 三款及动态封面、KTV 背景视频两端点）已整体移除；歌词配色另有设置页「歌词皮肤」。
  - 音效广场（t7）：5 端点（`api/audioeffect` + `effects_*`）、`services` 编排与文件下载、`ui/effects.go` 三分类浏览 / 下载 / 文件管理；W3 起已接播放器纯 Go FFT 卷积试听（`.irs/.wav` IR + 干湿比，见下方 W3 音频条），**VPF 闭源参数包显式不支持**，不假装生效。
  - 一起听（t7）：3 端点（room / music / chat + `api/listentogetherkit`）、`services` 断线重连轮询、`ui/lisentogether.go`（房间 / 队列同步 / 聊天 / 重连）。
  - 听歌识曲（t7）：`api/audio_match`（原始 PCM 指纹）、`services` 录制 / 文件回退编排、`ui/audiomatch.go`（录 8 秒 / 选文件）。
  - 插件（t7）：`plugin/` 模型（清单校验 / 生命周期 / 权限 / 扩展点 / 受控子进程）、`ui/plugin.go` 管理页 + 侧栏「插件」入口 + 示例插件。
  - 传输 / 多账号（t6b，资料库 schema v4）：多账号切换 / 删除（`ui/accounts_multi.go`）、备份导出 / 导入（`ui/backup.go`）、听歌偏好 / 去重（`ui/preference.go`）、听歌排行 / 云历史（`ui/youth_history.go` / `cloudhistory.go`）、分块音频磁盘缓存（`player/diskcache.go`）、播放地址域名亲和优选；云盘上传已接 `apiutil.RequestCloudUpload` BSS 五阶段真传输，`ui/cloud_upload.go` 对话框支持多选/阶段进度/取消/秒传；W7 补 `user_cloud_match`（`api/user_cloud_match`）并在 `CloudUploadService.Upload` 的 auth 前按文件 MD5 查重——匹配到已有歌曲**不跳过上传**，只按上游 `CloudUploadService.cpp` 用首条可用结果补 `hash_std`/`audio_id`/`album_audio_id`，云端已有同 hash 文件仍走 initiate 秒传。
  - 资料推荐增强（t6a）：artist_info/author/memory(+listened)/song_hotword(+songs)、song_exponent(+rank/trend)/play_page_related、album_audios/longaudio_album_detail、everyday_history/more；UI 歌手页资料章节 / 合作歌手 / 听歌足迹 / 热词找歌、歌曲资料页音乐指数与趋势、首页概念场景切换与推荐流。
  - MV / 视频、任务中心、社交、投屏的现状见「仍待验 / 已知缺口」及上文相关条（MV 7 端点 + `ui/mv.go`）。
- **修复波次 W1/W2（2026-12-27，均已并入 main）**：① W1 协议/运行时：搜索 `<em>` 清洗 + SearchPresentation、补 `tag=em` 请求参数、MV 封面 `CoverURL`、top_playlist `type/from`、Option 空串保真、`song_url_auth_merge` 的 `omit_ogg`；重接 `privilege_lite` / `images_audio` / `song_climax` / `song_ranking_filter` 四端点（`services.SongExtrasService`）；`store` library.db 损坏自愈（quick_check → 隔离 `.corrupt-<ts>` 重建 + 界面提示）；`services/mediacontrol.go` MPRIS/SMTC/MPNowPlaying 状态/进度/封面同步；歌词简繁转换接设置档位。② W2 详情/集合页：分享（深链/落地页/文案 + 解析）、已购音乐页、歌曲右键菜单补项、我喜爱多页签、MV 评论、SongExtras UI（音质徽标/高潮标记/照片墙图源）。③ W2 播放/设置/搜索：音量增强 150%（软件增益 + 软限幅）、搜索「用户」页签诚实提示、登录过期复登 + 首次用户协议、播放栏/侧栏布局自定义。④ W2 服务/本地：歌词 YRC + 内嵌双语、内嵌封面缓存、备份含插件、账号粘贴导入、致命信号 crash 记录、单实例 + `echomusic://` + 开机自启、可选 DoH / 系统代理。真机项见 09 §10.13–10.16，未验不冒充。
- **W4 插件生态（fix/w4-plugin，2026-12-27）**：清单新增 `dependencies` / `optionalDependencies` / `conflicts` / `loadAfter` / `loadBefore` / `capabilities` / `platforms`（版本约束空格分隔、fail closed）；`plugin/dependency.go` 依赖图解析 + `ActiveEntries()` 拓扑排序，安装预检必需依赖/版本/冲突/环，被依赖插件禁止停用/卸载；`plugin/install.go` 安装事务（暂存 → 源/副本 SHA-256 比对 + 严格重读清单 → 同文件系统 `os.Rename` 原子发布，失败只清暂存，启动清理 `.install-*` 与更新遗留的 `.update-*` 备份：目标缺失则恢复、已发布则删除）；`plugin/storage.go` 每插件 `.data/<id>/values.json` KV（单值 64 KiB / 总量 1 MiB，0600 原子写），`Manager.Data` 要求启用且授权 `storage`。**插件仍是声明式扩展，不提供 QML 级自绘 SDK**；W5 已接官方公开市场（只读索引 + 热度统计，仅兼容 schema 1 `plugin.json` 的插件可安装，见下）；真机项见 09 §10.19/§10.25，契约见 `docs/architecture/15-plugins.md`。
- **W5 杂项（fix/w5-misc，2026-12-28）**：① 伴奏/原唱切换：`SongSummary.HasAccompaniment`（提升自曲目元数据）+ `PlaybackService.PlayEffect`（`EffectAccompaniment`→`magic_acappella`，保留进度/暂停态、不重写历史；代际/context 绑定，按请求开始时的队列索引/当前曲快照校验，切歌或自动续播后迟到的取址结果不再 Open；`player.Open` 以 openSeq 在 adoptInner 前复核，阻塞返回的旧请求不能覆盖新音源），播放栏/播放页仅在明确支持时显示入口；② SSDP NOTIFY 被动发现：按网卡 join 1900 组播组，`ssdp:alive/update` 增改、`byebye` 移除，与主动 M-SEARCH 并存，监听不可用静默退化；③ 音频输出设备：`audiooutput` 包用 pactl（`--` 终止选项解析；本进程 sink-input 精确匹配）或 wpctl 枚举/切换，选择持久化并启动恢复，无后端/设备断开回退系统默认并提示；④ 双轨交叠淡变：`Preload` 预解码下一首，`StartCrossfade` 等功率/线性交叠后关旧轨，暂停/停止/改音量/切歌/`Play` 提前收束，随机模式与取源失败保留单解码边界淡变；⑤ 插件市场：官方 `echo-plugins.json` + 公开热度统计（文档现行 stats 域名；旧 `echomusic-plugins.onedayx.com` 已 404），市场页支持浏览/安装/更新，仅 schema 1 `plugin.json` 可安装，EchoMusicNext QML/JS `.echomod` 标不兼容；`Manager.UpdateDir` 保留启停/授权/设置。真机/真网项见 09 §10.18.2/10.18.7/10.25。

- **W4 主题与杂项 UI（fix/w4-theme，2026-12-27）**：真机待验项记入 09 §10.20（未验不冒充）。① 主题中心 `ui/theme_center.go`：6 个纯客户端预设（亮暗 + 强调色），设置页末尾卡片选择；自定义背景走系统文件选择、`DecodeBitmapScaled` 限 2560 边长、`ui.Cover` 铺满并按亮/暗加遮罩，路径持久化 `Preferences.ThemeBackground`，**未做裁剪编辑器**（界面已标注）；② 歌手页热词改词云 `ui/wordcloud.go`：频次分级字号 + 确定性螺旋布局不重叠，点击词条仍按词找歌，极窄退化文字流；③ 听歌统计 `ui/stats_share.go`：保存 PNG / 复制图片 / 复制文本，PNG 由 `ui.Render` 离屏渲染（720×1000@2x，`ShellDeps.CopyImage` 走 `mygo.Clipboard` PNG）；④ 轻量 i18n `ui/i18n.go`：中文原文即资源键，英文表覆盖设置页/侧栏/菜单/主要播放按钮，缺失回退中文，`Preferences.Language` 持久化，设置页末尾语言分段。
- **W3 音频/投屏细化（fix/w3-audio，2026-12-27）**：真机待验项记入 09 §10.18（未验不冒充）。要点：① 淡变引擎 `player/transition.go`（等功率 sin/线性 + 可配置 0–12s，`SetCrossfade`）——W5 已升级为 **Preload 预解码下一首 + StartCrossfade 双轨交叠混音**，随机模式/取源失败退回单解码边界淡变；设置页「播放」组加时长/曲线；② 音量归一化 `player/normalize.go`（`loudMeter` 实时测 LUFS，积累约 3s 定一次增益；整链 d→eq→tap→norm→impulse→gain，`SetNormalization`），仅前 3 秒估算非离线 ReplayGain，设置页末尾「音量归一化」；③ 音效卷积 `player/impulse.go`（RIFF/WAVE IR + 均匀分块 OLA 纯 Go FFT，卷积正确性由与朴素时域卷积逐样本比对钉住；`SetImpulse/LoadImpulse`，同一条 d→eq→tap→norm→impulse→gain 链），音效广场「试听/应用↔关闭」+ 干湿比，**VPF 闭源参数包显式不支持**；④ 投屏边缘 `cast`（pollOnce `detectLoopRestart` 回卷续播、连接时 best-effort `GetProtocolInfo`、`CastService` 音量 60ms 去抖、relay 401/403/410 触发 `doReload` 重新取址+Load）；⑤ 音频输出设备：W5 用 `audiooutput`（pactl/wpctl）在应用内枚举/切换默认 sink；无 PulseAudio/PipeWire 时回退系统默认并诚实提示，见 09 §10.18.7。
- **W5 弹幕（fix/w5-barrage，2026-12-28）**：4 个端点 `song_barrage` / `song_barrage_send` / `video_barrage` / `video_barrage_send`（一 op 一包，读复用 `api/comment.Convert`，发送复用 `commentwrite.SubmitResolved` / 视频独立 comments/addcomment 协议），`services.BarrageService` 固定 1/100 读取、过滤空文本并标 Mine。UI：播放页与 MV 页弹幕层（4 轨、密度 4.5/2.8/1.4s、区域 25/50/100%、透明度/速度/字号）+ 弹幕面板（开关/输入 1–100 字/发送、失败显式重试），**默认关闭**，开关与外观参数持久化到 `preferences`；失败态不在每帧自动重试，按 user_id+文本 20s 去重（本人待飞同样记录 user_id），关闭播放页/MV 清空飞行弹幕。真机/真网待验项记入 09 §10.22（未验不冒充）。
- **W6 插件声明式渲染 Phase 1（fix/w6-pluginsdk，2026-12-28）**：清单新增 `render.pages`（`plugin/render.go`），组件仅 Stack/Row/Text/Image/Rect/Button/Scroll，按 type 逐层白名单解码、未知字段直接拒绝；尺寸/间距/圆角/边框/字号/颜色/文本长度/图片路径/动作 id 全部带上下限校验，单页 ≤256 节点、深度 ≤12、容器子节点 ≤32。`plugin.Manager.RenderPages()` 只聚合活动插件；`ResolveAsset` 只允许插件目录内相对图片（EvalSymlinks 后仍须位于插件目录内，拒越界符号链接/非普通文件/超 5 MiB）。`ui/plugin_render.go` 用 MyGo 原生控件渲染（`pluginRenderNode`），图片解码前再查 ≤8 MiB/单边 ≤2048/≤4MP 并缩到 ≤768；按钮触发声明 command 动作（仍需 `process.execute`）或 builtin（`open_plugins`/`open_settings`/`none`）。活动插件页面进侧栏主导航与 `Ctrl+K`，停用即消失，插件卡片也可打开。**明确不是 QML/JS SDK**；JS 运行时/point-mesh/shader 未做。真机项见 09 §10.27（未验不冒充）。
- **UI**：复用 Cloudy 设计系统，不再追求 EchoMusicNext QML 像素级对齐。默认页「为你推荐」（台历 deck + 今日推荐 + 官方榜单 + 新歌/新碟/风格/编辑精选）；左侧栏固定入口 + 可折叠歌单 + 账号菜单；`Ctrl+K` 命令面板；Now Playing 五页签（歌词/律动/分析/待播清单/选歌；分析页按 Cloudy 固定构图：旋转唱片、频谱+频率刻度、瀑布、响度、四路电平、十二项读数、悬停提示；待播清单按 Cloudy ui_queue.go：计数表头/添加歌单/空队列歌单/两行歌曲行；选歌页按 Cloudy ui_wall.go：任意方向拖动/滑行、搜索变暗、行摇摆、播放卡）+ 评论抽屉 + 八景 shader；Cloudy 动效 7 项：计数滚动、内容卡入场、底色渐变、分段胶囊滑行、切页推入、条目错峰、播放页 morph + 歌词行聚焦；另有设置、搜索、歌单/专辑/歌手、云盘、最近播放、评论、桌面歌词（Cloudy 五种背景：深/浅胶囊、白字/彩色描边、无背景；胶囊底/描边透明度跟随设置页「液态玻璃透明度」滑杆；悬停工具胶囊按屏幕上下半区朝中间换边，样式/配色/字号/粗体/对齐/下一行收进「更多」弹层；四边四角缩放并记住位置；锁定后歌词窗整窗鼠标穿透，唯一解锁热点是常驻的 44×44 小锁窗——本身不穿透、靠自身 `Hovered()` 悬停显现、点它解锁，另可从托盘/`Ctrl+Alt+L`/设置页解锁；对齐含 EchoMusicNext 的「交替」偶数行左/奇数行右；账户菜单等应用级弹层只在主窗画一份，不泄漏到歌词窗）、托盘/迷你窗；快捷键可分别录制窗口键与全局键。全部歌曲列表（歌单/专辑/搜索/每日推荐/榜单与推荐歌单曲目/最近播放本机与云端/歌手热门歌曲）共用多选与批量操作条。Cloudy 专属但本仓库无后端的模块不搬，见 `docs/architecture/11-cloudy-only.md`。
- **中文排序**：已不用 `x/text/collate`，改为 55KB 内嵌拼音首字母表（来自 Unihan 18.0.0 `kMandarin`，覆盖基本区 99.7%、ExtA 87.8%，未收录字按 codepoint 兜底）；二进制 **−1,368,608 字节（−5.53%）**；与原 collate 排序一致率 99.82%，残差为同音不同调。
- **文档与注释**：`docs/architecture/` 现存 01/02/03/05/09/11/14/15/16/17；`04` 的「最小对照面 + API_BASELINE 机制」已并入 `01 §8`，`06`/`12`/`13` 删除（一次性计划 / UI 规格流水 / 审计报告）。纯溯源注释收敛到「每包只留一行上游出处」，带行号的 A 档出处（135 行）未动。
- **性能方向**（数字见对应 commit body，本文不抄微秒数）：`jsonutil` 字段表按 `reflect.Type` 缓存；分析页标签/chips 缓存与提示框惰性构建；歌词热点窗脏检查 + 交替动画行宽缓存；存档（偏好/队列等）紧凑化并在内容未变时跳过写；封面小图用 `DecodeBitmap` 建、首帧后释放 CPU 像素只留纹理（`ui/cover.go`），一波封面全部释放完时归还空闲页，下载/解码并发限 6，GC 目标 50% + 96 MiB 软上限 + 最小化/藏托盘时 `FreeOSMemory`（`main.go`、`window.go`），资料库页缓存 1 MiB 且单连接（`store/library.go`）。
- **已真机验证**（KDE Wayland）：Cloudy 首页/侧栏/播放栏/歌曲行/菜单/对话框/toast；Cloudy 动效 7 项（计数滚动、内容卡入场、底色渐变、分段胶囊滑行、切页推入、条目错峰、播放页 morph + 歌词行聚焦）真窗截图；Now Playing 五页签/八景 GPU 截图；列表多选（歌单/专辑/搜索/每日推荐/曲目详情/最近播放/歌手歌曲）、歌单选择、自建歌单拖拽；队列抽屉/待播清单/清空/下一首插入；桌面歌词 layer-shell 置顶（主窗最小化后仍在全屏窗口上方）、静止/悬停两态工具条、四边四角缩放并落盘（真拖右/左边缘与左上角，左/上边同时改位置）、锁定后歌词窗整窗 OS 指针穿透到下层窗口（隐藏态点歌词仍穿透）、常驻 44×44 小锁悬停显现并点击解锁、液态玻璃透明度滑杆 0/100 深浅实测跟随、托盘/`Ctrl+Alt+L`/设置页三处解锁、账户菜单只在主窗一份（歌词窗不泄漏）、启动恢复后按空格/播放键起播、设置页尺寸重置（Wayland 走落盘重建）、应用内首次关窗询问框、后台全局快捷键（2026-12-03 在 KDE Wayland 曾用虚拟键盘实际按键触发并恢复主窗；现这台机器上 Portal 不分配按键，日志出现 `the desktop bound no keys to …`，见下条「仍待验」）。只读 livecheck 链路曾用真实登录态跑通（登录态不进 git/日志）。
- **更新**：MyGo updater 插件（native UI 更新窗）接管后台检查/下载/签名校验/安装/重启；`mygo.json` 的 `updates` 带公钥与 GitHub 仓库，私钥只在 CI。设置页与托盘给手动检查、自动检查/自动下载开关、可用版本与上次检查；包管理器安装的副本 `Enabled=false`。0.x release 不再标 prerelease（否则已装副本跳过）。**完整跨版本链路待真机验。**
- **仍待验 / 已知缺口**：会改账号数据的操作（红心写默认收藏歌单、评论发/回复/删、批量收藏/移出/加入歌单）需用户在场真网手验；头像上传已接 `apiutil.UploadAvatar`（设置页头像入口按用户要求未暴露，仅 API/service）；评论配图已接 BSS 两步上传；任务中心已做（后台任务模型 + 面板/入口，歌单导入接入并轮询进度、失败重试、取消、完成四态；云盘上传未接任务中心（上传对话框自有进度）、插件安装后端未接入，未伪造任务），歌词皮肤已做（设置页「歌词皮肤」五档，只改歌词高亮与桌面歌词配色）；MV/视频已重新接入（2026-12-27：video_detail/video_url/video_privilege/kmr_audio_mv/mv_collect±del/user_video_collect 七个端点；W5 又接 MV 弹幕 video_barrage/video_barrage_send；MV 详情/播放页用 MyGo `ui/video`（Linux GStreamer / macOS AVFoundation / Windows Media Foundation），缺解码能力时降级为展示直链）；常驻 44×44 小锁窗在 X11/Windows/macOS 未真验（只验 Linux KDE Wayland）；托盘菜单解锁项只有 DBusMenu 数据与点击实测，没有系统托盘菜单截图（全屏窗口下托盘面板自动隐藏）；桌面歌词副行规则已就位，但酷狗歌词服务未提供译文，「有翻译也显示下一行」目前没有真实数据可验；KDE Wayland 下全局快捷键可能绑不上（日志会出 `the desktop bound no keys to …`），锁定桌面歌词等操作有托盘/设置页兜底；Windows/macOS/X11 的全局键本机未验证，代码路径不依赖 Wayland 专有特性；只验 Linux（KDE Wayland），Windows/macOS 与 X11 不主动验证，按 issue 修。投屏 DLNA 只做 UPnP/DLNA；AirPlay Phase 1 只做 RAOP/AirPlay 1（AirPlay 2/FairPlay/PTP 未做）；两者的真实设备/真网同步均待真机手验（单测只用 httptest/假 RTSP/UDP 覆盖协议与状态机）。DLNA 投放时不参与 CSCC 听歌事件上报，且退出时若正在 DLNA 投放，本机播放器未在跑，恢复进度会归零——记为已知缺口。W4 待真机/真网：`comment_music_main` 歌曲评论主路径（真网列表/分页）、插件依赖图/安装事务/私有数据（多插件与崩溃恢复）、主题中心/自定义背景/词云/听歌统计截图/i18n（真窗与持久化）——见 09 §10.19–10.21。W5 待真机/真网：歌曲/MV 弹幕池读取与发送（需登录态）、弹幕层动画/面板滑杆持久化——见 09 §10.22；云盘五阶段/哈希匹配查重/评论配图/头像 API 上传——见 09 §10.23；密码/短信验证码登录与 34175 多账号选择——见 09 §10.24；伴奏切换/SSDP NOTIFY/音频输出设备/双轨交叠淡变/插件市场——见 09 §10.25。W6 AirPlay Phase 1（mDNS/RAOP/RTP/ALAC 未压缩/AES-RSA/UI）全部待真机，见 09 §10.26。

## 本地文档

- 随仓库走：`AGENTS.md`、`LESSON.md`、`docs/architecture/`（01/02/03/05/09/11/14/15/16/17）、`scripts/`、`tools/e2e/README.md`。
- 仓库外历史备份：`/home/rinnki/项目/EchoMusicGo-devdocs-backup/`。

| 情形 | 读 |
| --- | --- |
| 架构 / 端点怎么写 / 跟进上游 | `docs/architecture/01-architecture.md`（含 §8 上游对照与基线）、`02-endpoint-template.md` |
| 端点清单与去向 | `docs/architecture/03-api-catalog.md` |
| 命名与工程规范 | `docs/architecture/05-conventions.md` |
| 测试分层、覆盖率、基准、无测试包豁免 | `docs/architecture/14-testing.md` + `scripts/coverage-gate.sh` + `scripts/coverage-thresholds.txt` |
| 插件模型 / 依赖 / 安装事务 / 数据 / 声明式边界 | `docs/architecture/15-plugins.md` |
| AirPlay 能力边界 / RAOP 协议 / 未实现项 | `docs/architecture/16-airplay.md` |
| 真机手验（窗口/播放/登录/托盘/Now Playing） | `docs/architecture/09-manual-checklist.md` |
| Cloudy UI 哪些搬了/没搬 | `docs/architecture/11-cloudy-only.md` |
| 具体踩过的坑（解码 panic、签名、播放器、UI 状态） | `LESSON.md` 对应分节 |
| 要不要立规 / 两难取舍 | dev skill《决策规则》§六（观察 → 记录 → 三次晋升 → 机器固化） |

## 这两份文档自己会改

`AGENTS.md` 和 `LESSON.md` 是活的，发现说错/过时**当场改**，不用等用户点头：

- 约束与源码/上游不符 → 改文档，不改代码迁就。
- `LESSON.md` 某条已修复/写错 → 标 `~~已失效~~（日期：原因）` 或删除。
- 新坑 → 按「现象 / 为什么 / 怎么断」补进 `LESSON.md`，末尾 ✕；同一错满 ✕✕✕ 晋升到本文件「硬约束」。
- **先核对再改**：依据只能是源码、`go.mod`、上游 `b46fd2f`、实际跑出的结果。只碰相关条目，留依据（`（依 <commit/源码 file:line> 修正，原写“…”）`）。
- 两种例外：两边都解释得通且自己判不了 → 列出来问用户；改动会**放宽硬约束** → 先问。