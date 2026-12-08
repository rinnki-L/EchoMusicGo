# 01 · 架构设计（echo-music-go）

> 本文是随仓库走的架构契约，指导后续所有模块化开发。上游基准：`EchoMusicNext` commit
> `470c938`（对应版本 `0.1.10`，2026-11-29 的快照）。本文中的"上游"均指该基准。
>
> 配套文档：`02-endpoint-template.md`（端点模板）、`03-api-catalog.md`（134 端点清单与分批）、
> `05-conventions.md`（命名与工程规范）。跟进上游的对照面与基线机制见本文 §8。

---

## 1. 设计目标与取舍

### 1.1 三个目标（按优先级）

1. **可跟进上游**：上游 echo-api 更新时，能用最小改动、明确清单完成同步；不靠人肉记忆。
2. **可维护**：134 个端点不会随着数量增长变成一团乱麻；新增端点有固定套路，位置可预测。
3. **可验证**：每个端点的请求装配、解码、错误码都有离线测试；`convert` 是纯函数。

### 1.2 核心取舍

| 上游做法 | Go 版做法 | 理由 |
| --- | --- | --- |
| `Request` 枚举 + 手写 `execute_request` 大 match + 手写 `api_routes` 白名单（三处同步） | **单一注册表** `api/registry.go`：一张表登记 operation → handler + 元数据 | 上游自己就踩了坑：`api_routes` 69 条与 134 个变体脱节且无校验。单一事实源 + 测试保证一致。 |
| `Request` 枚举做 FFI ABI 契约 | Go 侧用 `Operation string` + 强类型 `Query`，注册表即契约面 | Go 没有 Rust 的 serde tagged enum；注册表 + 常量集能达到同等效果且可机检。 |
| 每端点 `execute` 返回 `Vec<u8>`（已编码 JSON） | `Execute` 返回**强类型 DTO**，`Encode` 独立 | 返回字节让上层每次再解码，丢失类型安全；Go 版让 `api/` 输出 DTO，UI 直接消费。 |
| wire 与 domain 严格隔离（110/135 模块复用 `response::*`） | 完全照搬：`domain/` 存稳定 DTO，`api/<op>/wire.go` 存私有 wire 结构，`jsonutil` 做容错解码 | 这是应对上游字段类型漂移的关键杠杆，必须保留。 |

---

## 2. 分层与依赖方向

```
                        ┌─────────────────────────────────────┐
                        │  cmd / main.go  组装（唯一顶层接线） │
                        └──────────────────┬──────────────────┘
                                           │
              ┌────────────────────────────┼────────────────────────────┐
              ▼                            ▼                            ▼
     ┌────────────────┐          ┌────────────────┐          ┌────────────────┐
     │      ui/       │          │    services/   │          │    player/     │
     │  MyGo 自绘界面 │          │  业务编排/状态 │          │  音频播放封装  │
     └───────┬────────┘          └───────┬────────┘          └───────┬────────┘
             │                           │                           │
             └───────────────────────────┼───────────────────────────┘
                                         ▼
                              ┌────────────────────┐
                              │       api/         │  ← 协议层：随上游更新搬运
                              │  registry + ops   │
                              └─────────┬──────────┘
                                        ▼
                    ┌───────────────────┼───────────────────┐
                    ▼                   ▼                   ▼
           ┌──────────────┐   ┌──────────────────┐  ┌──────────────┐
           │  apiutil/    │   │    domain/       │  │   apierr/    │
           │ 请求/签名/加密│   │ 稳定 DTO + jsonutil│  │ 错误模型     │
           └──────────────┘   └──────────────────┘  └──────────────┘
```

**依赖方向铁律（不可反转）**：

```
ui / services / player  →  api  →  apiutil / domain / apierr
```

- `api/` 不 import `ui`/`services`/`player`。
- `domain/`、`apierr/`、`apiutil/` 不 import 任何上层。
- `services/` 是新增层：放**跨端点的业务编排**（如"登录→拉用户信息→存凭证"、"歌单详情→批量取曲目→构造播放队列"），不放在 `api/`，因为 `api/` 必须保持"一端点一文件、随上游更新"的纯净性。
- 上游有架构门禁 `check-architecture.py:42-51` 约束"协议层不得含本地文件 IO"。Go 版对应：`api/` 只做网络请求与解码，**不写文件、不读配置、不碰时间以外的时间源**（时间通过参数注入以便测试）。

---

## 3. 目录结构（目标态）

```
echo-music-go/
├── main.go                     # 顶层组装：client → api → services → ui
├── go.mod
├── mygo.json
├── api/                        # 协议层（随上游更新；一端点一目录）
│   ├── registry.go             # ★ 单一注册表：Operation → Handler + 元数据
│   ├── registry_test.go        # ★ 机检：注册表与端点实现一一对应，无遗漏/无孤儿
│   ├── contract.go             # Operation 常量、Endpoint/Client 接口、通用 Result
│   ├── search/                 # （已实现，需按新模板调整）
│   ├── playback/               # （已实现，需按新模板调整）
│   ├── lyric/                  # 新增端点：每个一个目录
│   ├── login_qr_key/
│   ├── login_qr_check/
│   ├── user_playlist/
│   └── ...                     # Go 版已注册的 operation（数量见 scripts/ci-stats.sh）
│       ├── op.go               # Query 定义 + Execute（传输）+ 注册 init()
│       ├── wire.go             # 私有 wire 结构（照抄上游字段）
│       ├── convert.go          # ★ 纯函数 convert(raw []byte) (DTO, error)
│       ├── convert_test.go     # 表驱动解码测试（wire→DTO 容错/边界）
│       └── op_test.go          # 请求装配测试（mock Client 记录 Endpoint）
├── apiutil/                    # 传输底座（对齐 upstream util/request|crypto|signature|verification）
│   ├── request.go              # Client / Endpoint / Origin / Identity / 请求装配
│   ├── signature.go            # 5 个签名常量与函数
│   ├── crypto.go               # AES/RSA
│   ├── fingerprint.go          # SID-EDT 指纹（响应容错解码在 domain/jsonutil 与 apiutil/request.go 的 Decode）
│   └── verification.go
├── domain/                     # 稳定 DTO（跨端点共享）；每端点独有 DTO 放 api/<op>/
│   ├── search.go
│   ├── playback.go
│   ├── identity.go
│   ├── discovery.go
│   ├── library.go
│   └── jsonutil/               # 精确数字解码底座（已实现）
├── apierr/                     # 错误模型（已实现）
├── services/                   # ★ 新增：业务编排层
│   ├── auth.go                 # 登录态、凭证、用户信息
│   ├── library.go              # 歌单/收藏/历史编排
│   ├── discovery.go            # 推荐/榜单/FM 编排
│   └── playback.go             # 播放队列与音质决策
├── player/                     # 音频播放（MyGo audio；补解码空导入）
├── ui/                         # MyGo 自绘界面
├── store/                      # ★ 新增：SQLite 持久化（设置/账号/历史/缓存）
├── docs/architecture/          # 本文及配套规范（随仓库走）
└── tools/
    └── check-upstream.sh       # ★ 上游增量检查（见 §8 上游对照与基线）
```

---

## 4. 协议层的单一事实源：注册表

### 4.1 为什么不用 Rust 式的三处同步

上游 `Request` 枚举 + `execute_request` match + `api_routes` 白名单三处手工维护，已经出现
69 vs 134 条脱节且无校验。Go 版用**一张注册表**替代：

```go
// api/contract.go
type Operation string // 常量集，见 03-api-catalog.md

// Handler 是端点Execute的统一签名。Query 用 any，由注册表保证类型对应。
type Handler func(ctx context.Context, c *Client, id apiutil.Identity, query any) (DTO any, err error)

// Entry 是注册表的元数据，用于机检与更新对照。
type Entry struct {
    Op         Operation
    SnakeName  string   // 上游 operation 值，如 "search_hot"
    Upstream   string   // 上游文件路径，如 "module/search_hot.rs"
    Handler    Handler
    NewQuery   func() any // 反射/反序列化用
    OriginHint string   // 文档用途，不参与传输
}

var registry = map[Operation]Entry{} // 各端点 init() 注册
func Register(e Entry) { ... }        // 重复注册 panic（开发期暴露）
func Lookup(op Operation) (Entry, bool) { ... }
```

### 4.2 机检保证不漂移

`registry_test.go` 用 `go:embed`/目录扫描保证：

1. 每个 `api/<op>/` 目录的 `op.go` 都调用了 `Register`，且 `SnakeName` 与目录名一致；
2. 注册表条目数 == 端点目录数（去除 `search`/`playback` 历史遗留后）；
3. `Upstream` 指向的上游文件在 baseline 中存在（由 `tools/check-upstream.sh` 离线校验）；
4. 每个端点都有 `convert_test.go`。

> 这正是上游缺失的护栏：注册表与实现**编译期/测试期强绑定**，新增端点忘记注册或忘记测试会立刻红。

---

## 5. 更新隔离：为什么这样能"跟上上游"

上游协议更新的三种典型场景，Go 版的应对：

| 上游改动 | 影响面 | Go 版动作 |
| --- | --- | --- |
| 某端点 wire 字段改名/类型变 | 仅 `api/<op>/wire.go` + `convert.go` | 改一个目录，`jsonutil` 容错层吸收大部分；跑该端点 `convert_test.go` |
| 新增端点 | `lib.rs` 加变体 + `module/` 加文件 + `tests/` 加用例 | Go 版新建 `api/<op>/` 四件套 + 注册表 `init()`；跑全表机检 |
| 签名/Origin/传输策略变 | `apiutil/{signature,request}.go` | 改底座（对照本文 §8 的哈希基线）；受影响的端点测试回归 |

**关键设计**：`convert` 是纯函数，输入原始 JSON bytes，输出稳定 DTO。上游响应字段怎么变，
都只影响 wire 结构与 convert 内部，**不会渗透到 ui/services/player**。这是"90% 更新只落在 api/"的制度化保证。

---

## 6. 凭证与安全（继承自上游硬约束）

- `ApiError`、日志、诊断**绝不**嵌入 URL、签名 query、token；错误只含分类与计数。
- `apiutil.Identity` 不实现 `String()`，防止凭证被日志带出。
- 签名盐（`saltAndroid` 32 / `saltWeb` 32 / `saltAlbum` 26 字符，`timestampKeySecret` 41 字符）**随源码落库**，
  与上游 `util/signature.rs:6/31/46`、`util/cloudlist.rs:51-56` 逐字节一致（`tests/protocol.rs:117-165` 固定向量已实跑匹配）；
  不得展开、替换或猜测。`song_auth.rs:38` 的 `authorization` 直接绑定响应里的 `data.auth`（该行把 `authorization` 绑到响应 `data` 对象的 `auth` 字段，`grep -c SECRET` 为 0），
  Go 侧 `api/playback/playback.go` 的 `Authorization: auth` 同源，**与上游一致**，不是占位符。
- 传输策略集中在 `apiutil.Client` 的专用方法 + `Origin` 白名单；端点**不能传任意 URL**，
  只选预置策略（对齐上游 `Endpoint-controlled transport settings, never arbitrary URLs from QML`）。

---

## 7. 分阶段落地路线（本文定方向，细节见 03）

| 阶段 | 内容 | 产出 |
| --- | --- | --- |
| **A · 立规矩（本次）** | 架构文档、注册表接口、API 基线文件、更新检查脚本、重构现有 search/playback 到新模板 | 可运行的骨架 + 机检护栏 |
| **B · L0 打通** | `main.go` 接线、MyGo 解码空导入、真流/登录态验证、恢复测试 | 端到端"搜得出、放得出" |
| **C · P0 端点** | 登录→用户信息→歌词→歌单链路（约 15 端点） | 账号与核心内容可用 |
| **D · 服务层 + UI P0** | services/、store/、UI 三段式布局与播放栏 | "基本一致"的功能与界面 |
| **E · 长尾** | 其余端点、系统集成、UI P1/P2、插件 | 逐步逼近上游 |

**纪律**：A 阶段完成并通过评审前，不启动 B 之后的批量端点搬迁。架构先稳，代码后铺。

> 进度（2026-12-01）：B（L0 接线）、C（L1-P0 16 端点）、S0–S5 已全部完成（含 S5 收尾：设置页/托盘/快捷键/迷你播放器/桌面歌词）。
> Go 版已注册 operation 以 `grep -rn 'SnakeName:' api/ --include='*.go' | grep -v _test | wc -l` 或 `bash scripts/ci-stats.sh` 为准；上游 `Request` 枚举仍为 134 条，未实现的长尾按需搬，不再在文档里写“已实现/剩余”快照。`verify_user_info` 在上游无独立 `Request` 枚举、按任务注册。真窗口手验项见 `09-manual-checklist.md`。
> `search`/`playback` 仍用 `decode.go`/`register.go` 旧布局，四件套化未做。

---

## 8. 上游对照与基线

跟进上游时只盯下面这张「最小对照面」表（按改动概率 × 影响面排序），不是逐文件通读：

| 优先级 | 上游文件 | 盯什么 | 对应 Go 侧 |
| --- | --- | --- | --- |
| P0 | `util/signature.rs` | 5 个签名常量/函数 | `apiutil/signature.go` |
| P0 | `util/request.rs` | `Origin` 枚举、Origin→host 表、默认 baseURL、签名/query 组装顺序 | `apiutil/request.go` |
| P0 | `lib.rs` | `Request` 枚举总清单（134 operation） | `api/registry.go` + `api/contract.go` |
| P1 | `module/*.rs` + `module/mod.rs` | 单端点 Query/wire/convert 变化；新增/删除端点 | `api/<op>/` 四件套 |
| P1 | `tests/*.rs` | 测试注释里的上游 JS 语义路标（如 `tests/protocol.rs:32,39,71`） | `api/<op>/*_test.go` 固定向量 |
| P2 | `util/crypto.rs`、`util/verification.rs` | 加解密 / 挑战校验 | `apiutil/crypto.go`、`verification.go` |
| P2 | `docs/lyrics-ttml.md`、`docs/plugin-sdk.md` | 歌词 TTML profile、插件 SDK 协议 | 歌词 / 插件模块 |

基线坐标与 `watch_files` 哈希固化在 `api/API_BASELINE.json`（`upstream_repo` / `baseline_commit` / `baseline_version` / `sampled_at` / `watch_files` / `counts_at_baseline`）。`tools/check-upstream.sh` 读它，对每个 `watch_files` 算 SHA-256 与记录比对，并列出 `module/` 文件数差异；`--diff` 额外输出协议增量文件清单。退出码：0 = 无变化，1 = 有变化需人工评估，2 = 上游副本缺失/不可用。发现变化后按 `02-endpoint-template.md` 建/改 `api/<op>/` 四件套，最后单独一个 chore commit 刷新 `api/API_BASELINE.json` 的 commit 与哈希。

**现状**：本机当前没有 `../EchoMusicNext` 副本，`tools/check-upstream.sh` 现在 `exit 2`；副本恢复到该约定路径后，这套检查流程才可用。
