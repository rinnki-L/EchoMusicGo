# 00 · 共享契约（所有并行线必须先读）

> 本文件是 `C:\echo-music-go` 仓库的**唯一类型契约**。所有并行线写的代码都必须对齐这里的 Go 类型/常量/依赖方向。
> 依据：EchoMusicNext commit `470c938` 的 `crates/echo-api/` 源码实测提取（带 `file:line`），非猜测。
> **任何线都不得修改本文件**；契约有错或缺项，报告给用户，由用户决定。

---

## 0. 仓库坐标与铁律

- 项目根：`C:\echo-music-go`，独立 Git 仓，`main` 分支。
- Go 1.27.4（`C:\go\bin\go.exe`），GOPROXY=`https://goproxy.cn,direct`。
- 框架：MyGo `github.com/egoist/mygo v0.10.0`（纯 Go、无 cgo、native UI 用 `ui` 包自绘）。
- **唯一参考**：`C:\echo-music-go\EchoMusicNext`（只读副本，commit `470c938`）。**禁止引用 `C:\da\lib\music`（mimao Dart）**，本次重写只照 EchoMusicNext。
- **只读副本不可修改、不可提交**；`EchoMusicNext/` 应留在 `.gitignore` 之外还是之内由用户定，各线不要动它的 git 状态。
- 依赖方向（不可反转）：`ui → player → api → (domain/error/util)`。`api` 不 import `ui`/`player`；`domain` 不 import 任何上层。
- 每个阶段结束 `git add && git commit`，Conventional Commits（`feat(api): ...`、`test(search): ...`），body 写清验证了什么/没验证什么。一个 commit 一个目标。
- 错误/凭证纪律：**`ApiError` 与日志中绝不嵌入 URL、签名 query、token**（上游 `error.rs:39` 明确此约束）。签名 query 含凭证。

---

## 1. 包结构（各线只写自己那一块）

```
echo-music-go/
  domain/      # M0：纯数据 DTO，无依赖
  apierr/      # M0：ApiError + RequestDiagnostics
  apiutil/     # M1：request 装配 / signature / crypto / verification
  api/
    search/    # M2
    playback/  # M3：get_verify_info + song_auth + song_url_auth(_merge)
  player/      # M4：MyGo audio 封装
  ui/          # M5：MyGo ui 自绘页面
  main.go      # M0：组装（只由 M0 线碰）
  docs/        # 本目录
```

**各线不得改别人目录的文件**，尤其 `main.go`、`go.mod`、`00-SHARED-CONTRACT.md`。需要接线时报告用户统一做。

---

## 2. 错误模型（对齐 `error.rs`）

上游**不是 enum**，是单个 struct 用 `kind: &str` 判别。Go 用：

```go
package apierr

type ApiError struct {
    Kind            string   // 见下方 kind 取值
    Code            *int64   // business/authentication 等携带的服务码
    RetryAfterSeconds *uint64
    Message         string
    Challenge       *Challenge
    Transport       *string  // timeout/connect/body/decode/request/redirect/builder/other
    Diagnostics     *RequestDiagnostics
    ResponseDetails []any
}

type RequestDiagnostics struct {
    Phase         string
    ElapsedMS     uint64
    HTTPStatus    *uint16
    ReceivedBytes int
    IOKind        *string
    ServiceStatus *uint32
    Quality       *string
}

type Challenge struct { EventID string }
```

`kind` 全量取值（实测 grep）：`authentication` `business` `cancelled` `challenge` `clock` `decode` `device_registration_decrypt` `http` `input` `internal` `limit` `numeric_overflow` `provider` `resource_limit` `transport` `unsupported`。

判别与判定规则（**照抄语义**）：
- 业务成功判定：`status == 1 && code == 0`，否则 `ApiError{Kind:"business", Code:&code}`（`util/request.rs:1032-1038`）。
- 登录过期：`code == 20018` 或消息含「登录已过期」，全局拦截（`request.rs:894-896, 920-940`）。
- 验证码挑战：`error_code == 20028` 或 `status == 0` 时提 `Challenge`，事件 id 优先级 `body.ssaCode` → `ssa-code` header → `body.data.event_id`（`util/verification.rs:12-34`）。
- 构造用工厂函数（`ApiError.Business/Decode/Authentication/...`），不要裸填 `Kind` 字符串散落各处。

---

## 3. Identity / Client（`util/request.rs`）

```go
package apiutil

type Identity struct {
    UserID            uint64
    Token, T1         string
    MID, DFID, UUID   string
    GUID, MAC         string
    DeviceName        string
    RenderFingerprint string
}

// 认证模式：非 CurrentAccount 时把 UserID/Token/T1 清零（request.rs:69-93）
type AuthenticationMode int
const (
    CurrentAccount AuthenticationMode = iota
    DeviceOnly
    IndependentDevice
)

type Client struct { /* http client, timeout, baseURL, listen sessions */ }

func NewClient() (*Client, error)                    // baseURL 默认 https://gateway.kugou.com
func (c *Client) SetTimeoutSeconds(s float64) bool   // 范围 0..=300
func (c *Client) SetTransportPort(port uint16) bool  // 本地回环代理，拒绝任意上游 URL

// 端点统一用这个发请求（Endpoint 指定 origin/path/router/method/params/body/headers）
type Origin string
const (
    OriginGateway Origin = "gateway"  // → baseURL
    OriginTracker Origin = "tracker"  // → https://trackercdngz.kugou.com
    OriginLyrics  Origin = "lyrics"   // → https://lyrics.kugou.com
    OriginVerification Origin = "verification" // → https://verifyservice.kugou.com
    OriginMcloud Origin = "mcloud"    // → https://mcloudservice.kugou.com
    // 其余 origin 见 request.rs:118-139、594-617，用到时再补
)

type Endpoint struct {
    Origin  Origin
    Path    string
    Router  string   // 可选，进 x-router header
    Method  string
    Params  map[string]string
    Body    []byte
    Headers map[string]string
}

func (c *Client) RequestEndpoint(ctx context.Context, id Identity, ep Endpoint) ([]byte, error)
```

**默认请求参数**（`request.rs:524-533`，每次请求装配时注入，端点参数覆盖同名项）：
`appid=3116`、`clientver=11440`、`clienttime=<unix秒>`、`dfid=<id.DFID>`、`mid=<id.MID>`、`uuid=-`。
- 默认 header：`User-Agent: Android15-1070-11083-46-0-DiscoveryDRADProtocol-wifi`、`dfid`、`mid`、可选 `clienttime`、可选 `x-router`（`request.rs:620-647`）。
- body 非空时默认 `Content-Type: application/json`（`request.rs:648-658`）。
- 响应体上限 16 MiB（`request.rs:764-917`）。

---

## 4. 签名常量（对齐 `util/signature.rs`，直接写死）

全部是**小写 MD5 hex**，对 `BTreeMap` 按 key 排序拼 `key=value`，前后夹盐，部分含 body：

| 函数 | 盐 | 含 body |
|---|---|---|
| `SignatureAndroid(params, body)` | `LnT6xpN3khm36zse0QzvmgTZ3waWdRSA` | 是 |
| `SignatureWeb(params, body)` | `NVPh5oo715z5DIWAeQlhMDsWXXQV4hwt` | 是 |
| `AlbumCoverSignature(params)` | `OIlwieks28dk2k092lksi2UIkp` | 否 |
| `TrackerKey(hash, mid, userID)` | `hash + "185672dd44712f60bb1736df5a377e823116" + mid + userID` | — |
| `CloudKey(hash)` | `"musicclound" + hash + "20026ebd1ac3134c880bda6a2194537843caa0162e2e7"` | — |

**端点签名选择规则**（`request.rs:553-563`）：`QrLogin | DeviceLogout | SumComment` 用 web，其余用 android。
`tracker_key` 里的 hash **必须先转小写**（`song_url_auth.rs:135-163`）。

---

## 5. 解码纪律（对齐 `util/response.rs`，最容易错）

**数字字符串必须精确解码，绝不经过 float64**（`response.rs:1-3`）。Go 里用 `json.Number` + 自定义 `UnmarshalJSON`，把 `"00123"`、`"+00123"`、指数字符串等精确转整数或原样保留文本 id。

通用响应信封：

```go
type Envelope[T any] struct {
    Status    uint32 `json:"status"`
    ErrorCode int64  `json:"error_code"`
    Data      T      `json:"data"`
}
// 也有 errcode 拼写：ErrcodeEnvelope{Status, Errcode, Data}
// 无 data 的：AckEnvelope{Status, ErrorCode}
```

解码防护（对齐 `response.rs:44-107`）：
- `null` / 不可解析的**可选字段** → 零值或 `nil`，不连坐整行失败。
- 列表字段 `null` / `{}` → 空 slice，不 panic。
- `number_map` 单条坏值不应丢弃其余已知条目。
- 文本 id 保留原始拼写（不要当数字再格式化）。

---

## 6. domain 类型（对齐 `domain.rs` / `domain/discovery.rs`）

Go 1.27 支持泛型，`Page[T]` 用泛型。命名与 Rust 一致（snake_case → Go 导出 CamelCase）：

```go
package domain

type ArtistRef struct { ID *uint64; Name string }
type SongSummary struct {
    ID, Hash, Title       string
    Artists               []ArtistRef
    AlbumID, AlbumTitle   string  // AlbumTitle 可空用 *string 或 string，见下方说明
    DurationMS            *uint64
    CoverURL              string
    Privilege             *uint32
}
type Page[T any] struct { Page, PageSize *uint32; Total *uint64; Items []T }
type SearchSong struct {
    AudioID *uint64
    SongSummary           // Go 用嵌入式结构体表达 Rust 的 #[serde(flatten)]
    Metadata CatalogSongFacts
    Original *bool
    OriginalCode *uint32
}
type CatalogSongFacts struct {
    PaymentType, FailureCode, OldCopyrightCode, OriginalityCode *uint32
    Rights *CatalogRights
    Resources []AudioResource
}
type AudioResource struct {
    Quality string; Hash *string; SizeBytes, DurationMS, BitRateBPS *uint64
    Extension *string; Privilege, PaymentType, FailureCode, DownloadStatus *uint32
}
type SearchResults struct { // 对齐 Rust enum(tag="kind", content="page")
    Kind  string // songs|albums|artists|playlists|lyrics|mvs
    Value any    // *Page[SearchSong] 等
}

// 播放
type Quality int
const (
    QualityStandard Quality = iota
    QualityHigher
    QualityFlac
    QualityHiRes
    QualityViperTape
    QualityViperClear
    QualityViperAtmos
    QualityAutomatic
)
type SoundEffect int
const (
    EffectNone SoundEffect = iota
    EffectPiano; EffectVocal; EffectAccompaniment; EffectSubwoofer
    EffectAncient; EffectSurnay; EffectDj
)
type PlaybackSource struct {
    Hash, Extension, FileName       string
    URLs, BackupURLs                []string
    FileSizeBytes, BitRateBPS       *uint64
    DurationMS, StandardDurationMS  *uint64
    FileHead                        *uint64
    Loudness, Peak, Gain            *float64
}
```

**quality → tracker 字符串**（`song_url_auth.rs:104-126`，照抄）：
`Standard→"128"` `Higher→"320"` `Flac→"flac"` `HiRes→"high"`；音效 → `magic_*`（见源码逐项确认，不要猜）。

**Playback Query**（`song_url_auth_merge.rs:38-49`）：
```go
type Query struct {
    Hash, OriginPage  string
    AlbumID, SongID   uint64
    Quality           Quality
    Effect            SoundEffect
    Authorization     *string
}
```

**Search Query**（`search.rs:24-29`）：
```go
type SearchKind int
const (KindSong SearchKind = iota; KindAlbum; KindAuthor; KindSpecial; KindLyric; KindMv)
type SearchQuery struct { Keyword string; Kind SearchKind; Page, PageSize uint32 }
```

> 上面 `AlbumTitle` 等可空字段：Go 里统一用指针（ `*string` / `*uint64` / `*uint32`）表达 Rust 的 `Option<T>`；**不要**用空字符串代替 null，否则丢语义。

---

## 7. 契约变更流程

发现本文件与上游源码不符：
1. 不要改代码去迁就本文件；
2. 报告用户，附 `file:line` 证据；
3. 用户确认后改本文件，并在改动处留 `（依 EchoMusicNext <path>:<line> 修正，原写"…"）`。
