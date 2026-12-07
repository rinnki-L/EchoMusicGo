# 06 · 交付规划与质量门禁

> 本文定义长程开发的执行方式：**分阶段 → 按模块交付 → 审查 → 测试门禁 → 瘦身/性能优化（业务逻辑不变）**。当前方向是「可分发、开源共享、尽量对齐上游功能面」，不再以 L3-P1 为停止线。
>
> 配套：`01-architecture.md`（架构）、`02-endpoint-template.md`（端点模板）、`03-api-catalog.md`（上游端点清单与去向）、`04-upstream-sync.md`（跟进上游）、`05-conventions.md`（规范）、`14-testing.md`（测试与覆盖率）。

---

## 1. 阶段模型

| 阶段 | 内容 | 完成定义 |
| --- | --- | --- |
| **L0** | 解码空导入、player 完善、`main.go` 接线、恢复测试 | 端到端「搜得出、放得出」可编译可测 |
| **L1-P0** | 登录/用户信息/歌词/歌单链路 | 每端点四件套 + 审查 + 测试 |
| **L1-P1** | 发现/专辑歌手/评论/搜索完善 | 同上 |
| **L1-P2/P3** | 歌单写/云盘/账号安全/会员资产/评论写等长尾 | 按界面/产品需要逐批搬；状态见 `03-api-catalog.md` |
| **L2** | `services` 业务编排 + `store` SQLite/JSON | 编排层可测、不污染 `api` 纯净性 |
| **L3** | UI 外壳、播放栏、页面、Now Playing、设置、托盘/迷你/歌词 | 机器门禁 + 真机手验 |

当前 L0–L3 主链路均已落地；L1 长尾按需补，详见 `03-api-catalog.md` 与 `AGENTS.md`「当前状态」。

---

## 2. 单个模块的标准流水线

```
① 开发
   按 02-endpoint-template.md 四件套实现 + 注册表接入
   ↓
② 审查
   对照 05-conventions.md + 上游 file:line，检查：
   - wire 与 domain 是否隔离；Convert 是否为纯函数
   - 是否用 jsonutil.Decode（禁止本地 decodeFrom）
   - 错误文本是否泄露 token/签名/URL
   - 请求装配是否对齐上游参数/默认值/回退链
   - 是否有测试；测试是否覆盖 null/数字字符串/错误码/溢出
   ↓
③ 测试门禁
   gofmt -w . && go build ./... && go vet ./... && go test -race ./...
   任一失败 → 打回 ①，记录失败原因，修复后重跑
   ↓
④ 瘦身与性能优化（业务逻辑不变）
   - 消除重复代码（提取公共 wire/convert helper）
   - 减少不必要的分配/拷贝；数字解码走精确路径
   - 保持对外行为/DTO/错误码完全不变
   - 关键路径补 benchmark/内存断言（见 14-testing.md）
   ↓
⑤ 提交
   Conventional Commits，body 写清验证与未验证项
```

**打回规则**：审查或测试任何一条不通过，必须修复后重新提交。
**优化铁律**：瘦身/优化阶段禁止改变行为；若发现必须改行为，退回 ① 重新走流程。

---

## 3. 质量门禁（CI `verify`）

CI 已机器执行：

- `go mod tidy -diff`（go.mod/go.sum 干净）
- `go build ./...`、`go build -tags e2e ./...`
- `go vet ./...`、`gofmt -l`（阻塞）
- `go test -race ./...`（含 `api/registry_test.go` 注册机检、`api/architecture_test.go` 依赖方向机检）
- 按包覆盖率门禁（`scripts/coverage-gate.sh` + `scripts/coverage-thresholds.txt`）
- apiutil 协议固定向量
- `go tool mygo vet .`（native UI 生命周期）
- `staticcheck`（`SA*` + `U1000`，CI `verify` 执行；pin 版本，临时安装进 runner 临时目录，不进 go.mod/go.sum，本地不要求安装）
- 性能基准冒烟（记录，不设回归阈值）与二进制体积记录
- 每包测试耗时记录

本地提交前至少跑 `gofmt -w .`；真机项见 `09-manual-checklist.md`。

---

## 4. 持久化分工

- **配置偏好 / 小对象 → JSON**（`store/`）：设备身份、账号凭证、音量/音质/主题、搜索历史；目录 0700、凭证 0600，原子写入。
- **主资料库 → SQLite**（`store/library.go`，`modernc.org/sqlite`，纯 Go、无 cgo）：歌曲/歌单/曲目索引、播放历史、收藏缓存；WAL，`user_version` 迁移。
- 换库/加表必须单独提交并补迁移测试（旧库能升级、重复迁移幂等）。

---

## 5. 后续规划（可分发开源版）

### 5.1 明确排除

| 范围 | 决定 | 依据 |
| --- | --- | --- |
| 插件系统 | 不做 | 上游插件是 QML/JS 扩展，MyGo 无 QML/JS 引擎，无法复用 |
| 社交关系 12 端点 | 不做 | 用户明确排除（follow/fans/friends/visitors/blacklist 等） |
| 投屏（UPnP/AirPlay） | 不做 | 用户明确排除 |
| EQ / 音效 | 触发式 | 等 MyGo `audio.NewOutput`（上游 issue #2109 / PR #2114）合并发版后再做 |

### 5.2 路线

| 批次 | 内容 | 依赖 / 状态 |
| --- | --- | --- |
| **A** | 基建收尾：公共三态组件、`identity()` 收敛、版本号/关于页、结构化日志、崩溃记录/诊断导出 | 大部分已落地；剩余按需 |
| **B1** | 会员/资产：`user_batch_union_vipinfo`、`user_purchased_songs/albums`、`user_grade_info/progress`、`youth_listen_level_rank` | 已落地 |
| **B2** | 歌单补齐：`playlist_tags`、`import_playlist`、`playlist_sort` | 已落地 |
| **B3** | 登录方式：QQ / 微信 / 开放平台扫码 | 已落地，真网扫码待验 |
| **B4** | 评论写 5 端点 | 已落地，真网写操作待用户在场 |
| **C** | 能力模块：系统媒体控制、音频淡入淡出；听歌识曲先做可行性验证（简繁转换按用户要求于 2026-12-07 移除设置入口、界面接线与偏好字段；`internal/opencc` 引擎包暂留） | 已落地/部分待验 |
| **D** | ~~MV/视频 6 端点 + `ui/video` 播放~~ | 已整体移除（2026-12-05）：功能不做，端点、服务、UI、依赖与测试全部删除 |
| **G** | 分发打磨：安装包、更新检查、用户手册、多语言 | 进行中 |
| **H** | 列表多选 + 歌单拖拽排序：歌单详情/专辑详情/搜索结果/每日推荐/曲目详情（榜单·推荐歌单）/最近播放（本机+云端）/歌手热门歌曲统一多选，批量收藏/加入歌单/自建歌单移出/加入队列；自建歌单按住行提交 `SortPlaylistTracks` | 已落地（2026-12-04，2026-12-05 扩展到全部歌曲列表）；会改账号的批量写操作待用户在场真网手验 |
| **I** | 播放队列编辑 + 待播清单移植：表头「共 N 首 · 接下来 N 首」/添加歌单/清空待播、两行歌曲行、空队列列我的歌单；抽屉/待播清单移出单曲、清空二次确认、按住行拖动排序；歌曲菜单「下一首播放」真正插入当前曲之后（随机/单曲循环一次性强制） | 已落地（2026-12-04）；只扩展本地 `Queue` + 读我的歌单，无新增端点 |
| **EQ** | 触发式：PR #2114 merged → 升级 MyGo → `audio.NewOutput` 做 DSP | 等待上游 |

### 5.3 当前缺口（非协议）

- 登录态下红心写默认收藏歌单、评论发/回复/删等会改账号数据的操作需用户在场真网手验。
- 头像上传依赖的外部 BSS/imgphp multipart 未接入，`user_avatar_upload` 返回 `KindUnsupported`。
- 任务中心明确不做；歌词皮肤已做（设置页五档，只改歌词高亮与桌面歌词配色）；MV/视频已决定不做，相关代码整体移除。
- 只验 Linux（KDE Wayland）；Windows/macOS 与 X11 不做主动验证，按 issue 修。

---

## 6. 执行纪律

- 每批一个目标、可独立验证：协议四件套 + 注册机检 + services + UI + 测试 + CI 门禁。
- 机器测试由 CI `verify` 执行，本地只做真机项与 `gofmt`。
- **不改** `go.mod`（除非有理由且单独成提交）、`AGENTS.md` 硬约束、`../EchoMusicNext`、API 协议语义。
- 整体是长期路线，按批交付而非一次全做。
- 数字（operation/测试/包）只引用 `bash scripts/ci-stats.sh`，不在本文抄快照。
