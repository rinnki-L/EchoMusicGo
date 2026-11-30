# 02 · 端点开发模板与规范

> 每个 API 端点一个目录 `api/<op>/`，严格四件套。本文给出可直接照抄的骨架、命名约定与
> 常见变体（查询类 / 复杂 Query 类 / 写操作 / 多变体 action）。上游对应模板见
> `../EchoMusicNext/crates/echo-api/src/module/{search_hot,personal_fm,playlist_tracks_add,import_playlist}.rs`。

---

## 1. 端点四件套

```
api/<op>/
├── op.go            # Query + Execute + init() 注册 + Origin/常量
├── wire.go          # 私有 wire 结构（字段照抄上游，容错 tag）
├── convert.go       # 纯函数 Convert(raw []byte) (DTO, error)
├── convert_test.go  # 表驱动：wire→DTO 的容错/边界/错误码
└── op_test.go       # 请求装配：mock Client 记录 Endpoint 并断言
```

**硬规则**：

1. `wire.go` 中的类型全部**小写私有**，仅在 `api/<op>/` 包内可见。
2. `convert.go` 不得访问网络、文件、时钟、全局状态——**纯函数**，这是可测试性的根。
3. `op.go` 的 `Execute` 只做三件事：校验入参 → 调 `client.RequestEndpoint` → 调 `Convert`。
4. 每个端点必须在 `init()` 里注册到 `api.registry`（见 `01-architecture.md` §4）。
5. 端点目录名 = 上游 `module/<op>.rs` 文件名 = 注册表 `SnakeName`，三者严格一致。

---

## 2. 骨架模板（查询类，照抄即用）

### wire.go

```go
// Package lyric 对应上游 crates/echo-api/src/module/lyric.rs。
// wire 字段照抄上游响应，不按 Go 直觉改名；容错交给 jsonutil。
package lyric

type wireEnvelope struct {
    Status  uint32          `json:"status"`
    Errcode int64           `json:"errcode"`
    Data    json.RawMessage `json:"data"`
}

type wireData struct {
    Content string `json:"content"`
    // 上游字段可能是数字字符串：一律用 jsonutil 的类型，不用 int/string 硬接。
    ID json.Number `json:"id"`
}
```

### convert.go

```go
// Convert 是纯函数：原始响应字节 → 稳定 DTO。上游字段变化只影响本文件与 wire.go。
func Convert(raw []byte) (*domain.Lyric, error) {
    var env wireEnvelope
    if err := jsonutil.Decode(raw, &env); err != nil {
        return nil, apierr.Decode("歌词响应解码失败")
    }
    if !apierr.Success(env.Status, env.Errcode) {
        return nil, apierr.Business(env.Errcode)
    }
    var d wireData
    if err := jsonutil.Decode(env.Data, &d); err != nil {
        return nil, apierr.Decode("歌词数据解码失败")
    }
    id, err := jsonutil.ExactUnsigned(d.ID)
    if err != nil {
        return nil, apierr.Decode("歌词 ID 越界")
    }
    return &domain.Lyric{ID: id, Content: d.Content}, nil
}
```

### op.go

```go
package lyric

import (
    "context"
    "net/http"
    "probe/api"
    "probe/apiutil"
    "probe/apierr"
    "probe/domain"
)

func init() {
    api.Register(api.Entry{
        Op: api.OpLyric, SnakeName: "lyric", Upstream: "module/lyric.rs",
        NewQuery: func() any { return &Query{} },
        Handler: func(ctx context.Context, c *api.Client, id apiutil.Identity, q any) (any, error) {
            return Execute(ctx, c, id, q.(*Query))
        },
    })
}

type Query struct {
    ID         string // 上游 id
    AccessKey  string // 上游 accesskey
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足，测试注入假实现）。
type Client interface {
    RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.Lyric, error) {
    if q.ID == "" || q.AccessKey == "" {
        return nil, apierr.New(apierr.KindInput, "歌词参数无效")
    }
    ep := apiutil.Endpoint{
        Origin: apiutil.OriginLyrics, Path: "/download",
        Method: http.MethodGet,
        Params: map[string]string{"id": q.ID, "accesskey": q.AccessKey},
    }
    raw, err := client.RequestEndpoint(ctx, id, ep)
    if err != nil {
        return nil, err
    }
    return Convert(raw)
}
```

---

## 3. 常见变体

### 3.1 复杂 Query（枚举子动作 / 默认值 / body 纯函数）

照抄 `personal_fm.rs`：

- Query 用 struct 或 tagged enum；字段带默认值（在 `NewQuery()` 或 `Execute` 入口归一）。
- **body 构造独立成纯函数** `func buildBody(id apiutil.Identity, q Query, now int64) ([]byte, error)`，
  时间通过参数注入，测试可断言固定 body。
- 输出 DTO 定义在 `api/<op>/dto.go`（端点独有），**不污染 `domain/`**。

### 3.2 写操作（不可重放）

照抄 `playlist_tracks_add.rs`：

- 入参校验更严：账号态 `requireAccount(id)`、ID 范围、数量/长度/hash 校验。
- `convert` 用专用信封解码（如 `cloudlist`），注意**嵌套 `code` 不是二次错误码**——
  绝不因为响应里某个 `code` 就自动重放写操作（上游明确注释此坑）。
- `Execute` 返回写结果 DTO（如 `domain.TrackWriteOutcome`）。

### 3.3 多变体 action（一个端点多个子操作）

照抄 `import_playlist.rs`：

- `Query` 用 `tagged enum`（Go 用 `Action string` 常量 + 字段集合）。
- 每个 action 一个 `convertXxx`；`Execute` 在 `switch q.Action` 里分派不同的 `convert`。

---

## 4. 解码纪律（来自 `01-architecture.md` 与上游 `response.rs`）

- **数字字符串精确解码，绝不经过 float64**：用 `json.Number` + `jsonutil.ExactUnsigned/Text`。
- `null` / 不可解析的**可选字段** → nil，不连坐整行；列表字段 `null`/`{}` → 空 slice。
- 文本 id 保留原始拼写，不当数字再格式化。
- `strict` 只约束当前节点：结构体指针字段宽容（`response::optional`），slice/map 元素严格（`Vec`）。
- Envelope 自带严格校验，用标记接口 `decodeEnvelope` 避免与 DTO 的 `UnmarshalJSON` 递归。

> 坑（见 `LESSON.md`）：M0 修复 `jsonutil` 后，`api/search/decode.go` 与
> `api/playback/decode.go` 各留了一份本地 `decodeFrom` workaround。**新端点一律用 `jsonutil.Decode`，
> 禁止再写 `decodeFrom`**；重构现有端点时清除这两份。

---

## 5. 测试要求（机检护栏）

`convert_test.go` 必须覆盖：

1. **固定向量**：用上游 `tests/` 里的断言值（如签名向量、`protocol.rs` 的固定 hash），
   精确匹配才算对。
2. **字段容错**：`null`、数字字符串、`{}`、缺字段、空列表。
3. **错误码**：业务成功 `status==1 && code==0`；失败码映射（如 `35005` → authentication）。
4. **溢出**：越界数字必须报错，不被吞成 0/nil。

`op_test.go` 必须覆盖：

1. mock `Client` 记录 `Endpoint`，断言 **Origin / Path / Method / Params / Router / Body**；
2. 入参校验失败不发起请求；
3. 日志/错误文本**不含** token、签名 query、URL（对 `ApiError.Error()` 做断言）。

> 上游契约测试依赖本地 fixture（`tests/fixtures/api/`，被 gitignore），Go 版用
> `api/<op>/testdata/*.json` 存自造样本，与上游 fixture 对齐；**不下载、不冒充跑过上游测试**。

---

## 6. 提交纪律（每个端点一个 commit）

```
feat(api): 歌词端点 lyric

- 对齐上游 module/lyric.rs:10-66（wire/convert/execute）
- 验证：convert_test.go 表驱动通过（含 null/数字字符串/错误码）；
       op_test.go 断言 Origin=lyrics、Path=/download、Params；
       错误文本不含 token/signature/URL
- 未验证：真机联调（缺登录态）；线上响应形态未实测
```

一个 commit 只搬一个端点；重构（纯结构）与行为变更分开提交。
