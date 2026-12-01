# 06 · 交付规划与质量门禁

> 本文定义长程开发的执行方式：**分阶段 → 子代理并行 → 逐模块审查 → 测试不过打回 →
> 测试通过后瘦身与性能优化（业务逻辑不变）**。做到 **L3-P1** 即停。
> 配套：`01-architecture.md`（架构）、`02-endpoint-template.md`（端点模板）、
> `03-api-catalog.md`（134 端点清单）、`04-upstream-sync.md`（跟进上游）、`05-conventions.md`（规范）。

---

## 1. 阶段总览（做到 L3-P1 停）

| 阶段 | 内容 | 负责 | 门禁 |
| --- | --- | --- | --- |
| **L0** | 解码空导入、player 完善、main.go 接线、恢复测试 | 子代理 | 端到端"搜得出、放得出"可编译可测 |
| **L1-P0** | 登录/用户信息/歌词/歌单链路 ~16 端点 | 子代理并行 | 每端点四件套 + 审查 + 测试 + 优化 |
| **L1-P1** | 发现/专辑歌手/评论/搜索完善 ~45 端点 | 子代理并行 | 同上 |
| **L1-P2/P3** | 歌单写/云盘/社交/MV/一起听等 71 端点（P2 49 + P3 22，见 `03-api-catalog.md` §4/§5；其中 22 个已落地：S0 的 `RegisterDev` 1 + S4 写/历史/偏好 9 + S7 云盘 5 + 方向 B 账号安全 5 + sidedt 2，剩 49） | 子代理并行 | 同上 |
| **L2** | services 业务编排 + store SQLite | 子代理 | 编排层可测、不碰 api 纯净性 |
| **L3-P0** | UI 三段式布局/播放栏/侧栏/播放页/主题/搜索/托盘 | 子代理 | mygo vet + 界面三态可验 |
| **L3-P1** | UI 设置/右键菜单/队列抽屉/桌面歌词+Mini/详情页/登录遮罩 | 子代理 | mygo vet + 窗口手验 |
| **停止线** | 完成 L3-P1 即停，不进入 L3-P2/插件/投屏/长尾 | — | — |

---

## 1.5 执行顺序调整：垂直切片优先（2026-11-30 用户确认）

原顺序是「端点搬完 → 服务层 → UI」。实际做到 41 个端点后量出的体量是：
`api/` 9592 行（含 5587 行测试），而 `services` 96 + `player` 234 + `ui` 270 + `main` 58 = **658 行**；
同时 41 个端点**全部只有 loopback 验证，没有一次真网请求**（登录态始终缺席）。
按原顺序再搬 22 + 71 个端点（134 − 当时已落地的 41），只会得到更大的未验证协议层，而不是能听歌的软件。

调整后的顺序（L0/L1 的成果全部保留，只是把 L2/L3 提到 L1 剩余端点之前）：

| 冲刺 | 目标 | 负责 | 完成定义（DoD） |
| --- | --- | --- | --- |
| **S0 验证底座** | 真机设备身份（`register_dev`）+ 凭证/设置持久化（JSON）+ live 冒烟脚本 | 主代理 | 9 条关键链路真网跑通或给出明确错误分类；结论写进 commit body |
| **S1 播放内核** | `player` Range 流式读取、预取下一首、`OnEnd` 自动续播、进度拖拽 | 子代理 A（只写 `player/`） | 真网播 flac 能即时拖进度；`httptest` 假源验证 seek/取消/回退 |
| **S2 服务层** | `services/{auth,library,discovery,playback}` 编排 + `store/`（JSON 偏好 + SQLite 资料库） | 子代理 B（只写 `services/`、`store/`） | 每个 service 有 fake client 单测；不 import `ui`；库迁移幂等 |
| **S3 UI 外壳** | 三段式布局 + 播放栏 + 队列抽屉 + 搜索/发现/歌单/歌词/登录遮罩 | 子代理 C（只写 `ui/`） | `go tool mygo vet .` + dev 窗口走完「扫码登录 → 榜单 → 歌单 → 播第 3 首」 |
| **S4 端点补齐** | 剩余 22 个 L1-P1 + 界面用到的 P2 写操作 | 子代理 D（只写 `api/`） | 注册机检 + 四件套测试 + live 冒烟 |
| **S5 收尾** | 设置页 / 托盘 / 快捷键 / 迷你播放器 / 桌面歌词 | 主代理 | `mygo vet` + `09-s5-manual-checklist.md` |

顺序约束：

1. **S0 先跑**：没有真网结论，S1–S3 都是在猜签名/参数对不对。
2. S1 与 S2 可并行调研，但按 §3 纪律**一次只有一个写手提交**。
3. S3 需要 S2 的导出签名，由主代理先定 `services` 接口再派 UI。
4. S4 可与 S3 并行，但子代理只碰 `api/`，`api/registry.go` 与注册机检表仍由主代理改。

S4 内部端点优先级（按界面需要排序）：
`album_songs` `artist_audios_new` `artist_albums` `rank_audio` `home_discover` `top_song` `top_album`
`personal_fm` `krm_audio` `privilege_lite` → 再 `discovery_card_*` `ai_recommend_song`
`song_barrage*` `video_barrage*` `album_dycover` `artist_lists` `images_audio` `kmr_audio_mv`。
P2 只搬界面用到的写操作（`playlist_add/del/update/tracks_add/tracks_del/tracks_sort`、`user_history`、
`user_preference`）；P3（一起听 / MV / EQ / 识曲 / 插件）默认不做，除非点名。

持久化（2026-11-30 用户确认，按数据形态分两套）：

- **配置偏好 / 小对象 → JSON**（沿用 `store/`）：设备身份、账号凭证、音量/音质/主题、
  搜索历史；目录 0700、凭证 0600，原子写入。理由：稀疏、小、需要可手工查看/编辑。
- **主资料库 → SQLite**（新增 `store/library.go`，驱动 `modernc.org/sqlite v1.63.0`，
  纯 Go、无 cgo）：歌曲/歌单/曲目索引、播放历史、收藏缓存。理由：需要按歌单、时间查询、
  分页、去重，JSON 做不动。库文件与目录 0600/0700，WAL，`user_version` 迁移。
- 换库/加表必须单独提交并补迁移测试（旧库能升级、重复迁移幂等）。

### S0 结果（2026-11-30）

真机联调第一次跑通，登录态为自用账号；9 条链路全绿：

| 链路 | 结果 |
| --- | --- |
| `register_dev` | 首次 `status=1` 但 `data:[]`（风控），重试同一 GUID 分配到 DFID；GUID/MID 按上游 `DeviceIdentity.cpp` 生成并落盘 |
| `search` | 30 首，首条《晴天》 |
| `song_url_auth_merge` | 主链 2 条 / 备份 1 条（URL 未打印，未泄露 key/auth） |
| `search_lyric` + `lyric` | 1 个候选，KRC 正文 5592 字节（base64） |
| `user_detail` | 昵称与 uid 正确 |
| `user_playlist` | 4 个歌单（自建/收藏/喜欢） |
| `playlist_detail` | 《Ricardo喜欢的音乐》213 首 |
| `playlist_track_all_new` | 30 首成功解码，首条《泪流决堤》 |
| `rank_list` | 55 个榜单 |

已记入 `LESSON.md`：register_dev 的 unassigned 属风控而非解码 bug；`v4/get_list_all_file_v3`
对收藏歌单返回 0 曲目，冒烟样本要选自建歌单。复跑命令：`go run ./tools/livecheck -smoke`
（凭证在 `store`，0600；`-login` 重新扫码）。

---

## 2. 单个模块的标准流水线（每个模块都要走完）

```
① 开发（子代理）
   按 02-endpoint-template.md 四件套实现 + 注册表接入
   ↓
② 审查（主代理或独立审查子代理）
   对照 05-conventions.md + 上游 file:line，检查：
   - wire 与 domain 是否隔离；Convert 是否为纯函数
   - 是否用 jsonutil.Decode（禁止本地 decodeFrom）
   - 错误文本是否泄露 token/签名/URL
   - 请求装配是否对齐上游参数/默认值/回退链
   - 是否有测试；测试是否覆盖 null/数字字符串/错误码/溢出
   ↓
③ 测试门禁
   go build ./... && go vet ./... && go test ./...
   任一失败 → 打回 ①，记录失败原因，修复后重跑
   ↓
④ 瘦身与性能优化（业务逻辑不变）
   - 消除重复代码（提取公共 wire/convert helper）
   - 减少不必要的分配/拷贝；数字解码走精确路径
   - 保持对外行为/DTO/错误码完全不变
   - 优化后再跑 ③ 全绿，确保行为不变
   ↓
⑤ 提交
   Conventional Commits，body 写清验证与未验证项
```

**打回规则**：审查或测试任何一条不通过，子代理必须修复后重新提交，主代理复验通过才进入下一步。
**优化铁律**：瘦身/优化阶段禁止改变行为；若发现必须改行为，退回 ① 重新走流程。

---

## 3. 子进程/仓库卫生纪律（多代理共享一棵工作树）

- **每个代理一个 commit 窗口**：同一时刻只有一个代理写代码；完成后立即提交，再启动下一个。
  （端点之间无依赖时可"并行调研、串行落地"：多个代理各自只读分析，主代理逐个落地并提交。）
- **禁止抢改**：`main.go`、`go.mod`、`api/registry.go`、`docs/architecture/`、`.gitignore`
  由主代理统一改；子代理只写自己负责的端点目录/服务/UI 子包。
- **冲突处理**：若两个代理改同一文件，后启动者必须先 `git pull`（本地即重新读取工作树）再改。
- **提交署名**：AI 协作如实署名，body 写清验证了什么、没验证什么。

---

## 4. 检查命令（每个模块必跑）

```bash
export PATH="$HOME/.local/go/bin:$PATH"; cd /home/rinnki/项目/EchoMusicGo
go build ./...                  # 编译
go vet ./...                    # 静态检查
go test ./...                   # 测试（每个新端点必须有测试）
go tool mygo vet .              # 动 ui/ 或窗口生命周期时（参数是目录）
bash tools/check-upstream.sh    # 上游协议面是否变化（起步应为 0）
```

---

## 5. 进度跟踪

每完成一个模块，更新本文底部的进度表与 `TodoWrite`。做到 L3-P1 时，
在本文记录最终状态与未验证项（真机出声需登录态，如实标注）。

### 进度表（随开发更新）

| 模块 | 状态 | 审查 | 测试 | 优化 | 备注 |
| --- | --- | --- | --- | --- | --- |
| L0 接线 | ✅ 完成 | 通过（H1/M2 打回已修） | 通过 | 完成（M1/L2/L3/L5/M6） | — |
| L1-P0 端点 | ✅ 完成（16 端点） | 通过（CRITICAL Host/Router 回退 + HIGH 测试修复） | 通过（18 端点注册机检） | 完成（常量统一/userkit/死代码） | MD5 key 公式按源码修正；`07/08` 契约已校正 |
| L1-P1 端点 | ✅ 45/45 | 部分（主代理自查） | 通过（85 端点注册机检） | 部分（14 个共享 helper） | 第二批 9 个（dycover/images/发现卡/弹幕）已落地 |
| L1-P2/P3 端点 | ⏸ 降级为按需 | — | — | — | 不再整批搬；只搬界面真正调用的写操作（§1.5） |
| S0 验证底座 | ✅ 完成 | 通过（自用账号真机） | 9 条链路全绿 | — | `register_dev` + `store/` + `livecheck`；见 §1.5「S0 结果」 |
| S1 播放内核 | ✅ 完成 | 通过（主代理复核） | 通过（`player` 24 个测试函数，跑 `-race`） | — | Range 分块 + 预取 + 自动续播；真机出声仍待验 |
| S2 服务层 | ✅ 完成 | 通过（主代理复核） | 通过（fake client + SQLite 迁移/并发） | — | auth/library/discovery/playback + SQLite 资料库 + JSON 偏好 |
| L2 服务/存储 | ✅ 完成（S2） | 通过 | 通过 | — | 四个 service + SQLite 资料库 |
| S3 UI 外壳 | ✅ 完成 | 通过（主代理复核） | 通过（`ui` 状态/渲染测试，跑 `-race`） | — | 真窗口手验待用户扫码；KRC 歌词解析已在 S5 补上（`services/lyrics.go`） |
| S4 端点补齐 | ✅ 完成 | 通过（主代理复核） | 通过（离线 + 真网 livecheck 27/27，2026-12-01 扩到 29/29） | — | L1-P1 22/22 + P2 写/历史/偏好 9；apiutil 四模式与 kmrcdn origin 已补 |
| S5 收尾 | ✅ 完成（Wayland 置顶受环境限制） | 通过（主代理复核） | 通过（UI 45 个测试函数；歌词解码 7 组） | — | 托盘/迷你/桌面歌词/设置/快捷键已接线并实拍；手验清单 `09-s5-manual-checklist.md` |
| L3-P1 UI | ✅ 完成（= S5 收尾） | 通过（主代理复核） | 通过（`go test -race ./ui`） | — | 设置/右键菜单/队列抽屉/桌面歌词+迷你/登录遮罩均已落地，与上一行同一批交付 |

> 进度（2026-12-01）：协议层 85/134；**S0–S5 全部完成**（L3-P1 UI 与 S5 是同一批交付，见上表两行）。真机验证：只读 29 条链路 +
> P2 写链路 7 步（临时歌单，跑完即删）全绿。剩余 49 个 P2/P3 长尾按需搬。（依 2026-12-01 `bash scripts/ci-stats.sh` 与 `livecheck -full` 29/29 实测，原写"78/134……剩余 56 个"、更早写"73/134……只读 27 条链路……剩余 61 个"）
>
> 已知限制（非代码缺陷）：Wayland 下桌面歌词/迷你窗的置顶依赖 `gtk-layer-shell`，
> 缺库时退化为普通窗口（启动会提示）；macOS/Windows/X11 不受影响。
>
> 仍无测试文件的包（截至 2026-12-01 盘点，会随并行开发变化）：仅 `tools/livecheck`；
> `probe`(main) 由集成入口覆盖，其余包均已有测试。
> 数字口径见 `scripts/ci-stats.sh`（CI 写进 step summary），不要在此抄写具体计数。
> （依 2026-12-01 `go list -f '{{if and (not .TestGoFiles) (not .XTestGoFiles)}}…'` 实测与 AGENTS.md「验证现状」订正，原写 11 个无测试包）

## 6. 后续规划：可分发开源版（2026-12-01 用户裁决）

> **方向变更**：从「自用 + L3-P1 停止线」升级为「可分发、开源共享、尽量对齐上游功能面」。
> 用户原话：「能够分发给大家使用……这不就是开源精神吗」「基本都可以搬的（社交关系确实不用、
> 还有投屏）」「现在还是比较毛坯房，跟上游搞差异化是差不多完成后才的事」。
> **原「完成 L3-P1 即停」的停止线作废**，按下表推进。**本章是规划，任务尚未执行。**

### 6.1 明确排除（含依据）

| 范围 | 决定 | 依据 |
| --- | --- | --- |
| 插件系统 | 不做 | 只读调研 ses_dcf3d1382ffetRn6ZCqajykc1G：上游插件是 `.echomod`（QML/JS 扩展），非 C ABI 动态库；官方仅 4 个同作者插件；MyGo 无 QML/JS 引擎，无法复用 |
| 社交关系 12 端点 | 不做 | 用户明确排除（follow/fans/friends/visitors/blacklist 等） |
| 投屏（UPnP/AirPlay） | 不做 | 用户明确排除 |
| EQ / 音效（5 端点） | 触发式，等官方 | MyGo v0.10.0 audio 包无 DSP 挂点；官方 issue #2109 / PR #2114（`audio.NewOutput` 低延迟 PCM 输出）maintainer 已认可但 PR 未合并；合并/发版后升级 MyGo 再做 |

### 6.2 路线（按批推进，每批可独立验证）

| 批次 | 内容 | 规模 | 依赖 / 状态 |
| --- | --- | --- | --- |
| **A** | 基建收尾：ui 三态 16 处收敛为公共组件、services 6 份 `identity()` 收敛；版本号/关于页、结构化日志（`echo-log` 语义）、崩溃记录/诊断导出 | 小–中 | 无；趁 UI 结构还在脑子里先做 |
| **B1** | 会员/资产 6 端点：`user_batch_union_vipinfo`（按上游 6635fda 新版字段）、`user_purchased_songs/albums`、`user_grade_info/progress`、`youth_listen_level_rank` | 中 | vipinfo 协议字段有上游变更，搬时按新版 |
| **B2** | 歌单补齐 3 端点：`playlist_tags`、`import_playlist`、`playlist_sort` | 中 | 沿用 `services/playlist_write.go` 模式 |
| **B3** | 登录方式 6 端点：`login_qq`、`login_openplat`、`login_qq_qr_create/check`、`login_wx_create/check` | 中 | 需登录态真网验 |
| **B4** | 评论写 5 端点：`comment_music_send`、`comment_album_send`、`comment_playlist_send`、`comment_floor_send`、`comment_music_del` | 中 | 之前归「明确不做」，2026-12-01 用户裁决纳入 |
| **C** | 能力模块：简繁转换（`echo-opencc`）、系统媒体控制（MPRIS）、音频体验层（淡入淡出/交叉淡入，MyGo 已有变速/混音）；听歌识曲需先验证系统音频采集能力，不行就搁置 | 中–大 | 听歌识曲可能像 EQ 一样卡住，先能力验证再定 |
| **D** | MV/视频 6 端点：`video_detail`/`video_privilege`/`video_url`/`user_video_collect`/`mv_collect`/`mv_collect_del` + `ui/video` 播放 | 中 | ✅ 已解锁：MyGo v0.10.0 有 `ui/video`（MP4/H.264+AAC 硬解码带声音，跨平台）+ 移动端 `plugins/videoplayer` |
| **G** | 分发打磨：安装包（CI 已覆盖三平台六架构）、自动更新、用户手册/开发文档、开源协议选择、多语言 | 中 | 追平功能面之后再做 |
| **EQ** | 触发式：PR #2114 merged → 升级 MyGo → `audio.NewOutput` 做 DSP → UI 设置页 | 中 | 已设每小时自动检查，merged/closed 时唤醒 |

### 6.3 执行纪律

- 每批一个目标、Independent proof：协议四件套 + 注册机检 + services + UI + 测试 + CI 门禁全绿。
- 机器测试全由 CI `verify` job 执行（tidy/build/build-e2e/vet/staticcheck/gofmt/test -race+覆盖率/协议向量/mygo vet），本地只做真机项。
- **不改** `go.mod`（除非有理由且单独成提交）、`AGENTS.md` 硬约束、`../EchoMusicNext`、API 协议语义。
- 整体是**按月算的长期路线**，按批交付而非一次全做。

### 6.4 批次完成情况与增量（2026-12-02）

- 已完成：B1 会员资产 6 端点、B2 歌单补齐 3 端点、B3 登录方式 6 端点、B4 评论写 5 端点、
  C 能力模块（简繁转换、系统媒体控制；音频淡入淡出/听歌识曲为可行性报告）、D MV/视频 6 端点、
  G 分发打磨（更新检查、README 草稿、协议建议、i18n 评估）。
- 额外补齐：`playlist_pic_upload`（歌单封面，新增 imgphp `stream.php` 传输）、
  `user_listen_report`（CSCC 听歌上报，新增 `d.kugou.com` 传输 + 加密/会话）。
- 当前已注册 operation = 113（口径以 `bash scripts/ci-stats.sh` 为准）。
- 剩余上游端点去向：**明确不做**（社交关系 12、投屏、插件）；**暂缓/受阻**（一起听 3、
  音效+耳机目录 5 需 MyGo `audio.NewOutput`、听歌识曲 `audio_match` 需系统音频采集）；
  **未接入传输**：头像上传 imgphp multipart（`user_avatar_upload` 返回 `KindUnsupported`）。
- CI `verify` 增量（2026-12-02）：`staticcheck` 增加 **U1000（死代码/瘦身）** 门禁；新增
  **性能基准冒烟**（`go test -bench` 记录，不设阈值）与 **二进制体积记录**；新增
  [`.github/pull_request_template.md`](../../.github/pull_request_template.md)（含 UI 审核勾选）。
- UI 打磨：拆分为 [`10-ui-review-checklist.md`](10-ui-review-checklist.md)（对照上游 QML 的逐页可执行清单）。

---

### 执行障碍记录（2026-11-30，含更正）

首次 L1-P1 批量派发时，4 个端点代理 + 1 个 UI 调研代理全部 stall（系统 background-agent-stall 报告），
随后改为主代理手工批量落地 23 个端点。**事后确认是当时子代理额度耗尽，不是机制故障**，
不得据此禁用于代理：后续 S1–S4 照常派发，靠「一个写手 + 文件归属」防冲突，见 §3。
