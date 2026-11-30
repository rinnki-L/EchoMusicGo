# 05 · 命名与工程规范

> 本文固化跨文档、跨端点、跨阶段的统一约定，避免"每个端点一套写法"。来源：上游
> `docs/formatting.md` 的工程纪律 + 本项目 `AGENTS.md`/`LESSON.md` 的踩坑记录 + 本次架构决策。

---

## 1. 命名约定

| 对象 | 规则 | 示例 |
| --- | --- | --- |
| 端点目录 | `snake_case`，= 上游 `module/<op>.rs` 文件名 | `api/login_qr_key/` |
| Operation 常量 | `Op` + PascalCase | `api.OpLoginQrKey` |
| 注册表 SnakeName | 上游 serde operation 值（snake_case） | `"login_qr_key"` |
| Query 类型 | `Query`（端点内唯一） | `lyric.Query` |
| wire 类型 | `wire` 前缀 + 语义，私有 | `wireEnvelope`、`wireData` |
| Convert 函数 | `Convert(raw []byte) (DTO, error)` | `lyric.Convert` |
| Execute 函数 | `Execute(ctx, client, id, q)` | `lyric.Execute` |
| DTO | 共享放 `domain/`，端点独有放 `api/<op>/dto.go` | `domain.Lyric`、`fm.FmSongs` |
| 测试文件 | `convert_test.go` / `op_test.go` | — |
| 上游证据注释 | `// 对齐 module/<op>.rs:<line>` | `// 对齐 lib.rs:264-267` |

**不按 Go 直觉改上游字段名**：wire 结构里的 `jumpurl`、`r#type`、`mixsongid` 等照抄，
只在 convert 里映射到语义 DTO。

---

## 2. 依赖方向（编译期机检）

```
ui / services / player → api → apiutil / domain / apierr
```

- 禁止反向 import；`api/` 不得 import 上层。
- `api/` 只做网络请求 + 解码，**不写文件、不读配置、不碰全局时钟**（时间通过参数注入）。
- 用 `tools/check-imports.sh`（可选）扫描 `api/` 的 import 白名单；或 `go list -deps` 机检。

---

## 3. 错误与凭证（硬约束）

- `ApiError` 与日志绝不嵌入 URL、签名 query、token；只含 kind/code/计数。
- `apiutil.Identity` 不实现 `String()`。
- 错误文本固定模板，堆栈进日志不进 UI。
- 签名盐随源码落库（`signature.go` 三个盐 32/32/26 字符，`timestamp.go` 的 `timestampKeySecret` 41 字符），
  与上游 `util/signature.rs:6/31/46`、`util/cloudlist.rs:51-56` 逐字节一致，`tests/protocol.rs:117-165`
  的固定向量已实跑匹配；不得展开、替换或"猜一个更像真的"。
  `song_auth.rs:38` 的 `authorization` 直接绑定响应里的 `data.auth`（该行把 `authorization` 绑到响应 `data` 对象的 `auth` 字段；`grep -c SECRET` 为 0、`grep -c 'data\.auth'` 为 2），
  Go 侧 `api/playback/playback.go` 的 `Authorization: auth` 同源，**与上游一致**，不是占位符。

---

## 4. 解码纪律

见 `02-endpoint-template.md` §4。核心：数字字符串精确解码（不经 float64）、可选字段宽容、
列表字段 null→空 slice、strict 只约束当前节点、Envelope 走 `decodeEnvelope` 标记接口。

**禁止**：新端点再写本地 `decodeFrom`；统一用 `jsonutil.Decode`。

---

## 5. 测试策略

- 上游契约测试依赖本地 fixture（不入库）；Go 版用 `api/<op>/testdata/` 自造样本。
- **测试现状**：`57e44fc` 曾删除全部 `_test.go`；架构阶段起已恢复。数字口径的唯一来源是
  `bash scripts/ci-stats.sh`（CI 的 `verify` job 把它写进 `$GITHUB_STEP_SUMMARY`），本文不抄具体计数。
  `go test -race ./...` 是有效门禁，CI `verify` job 同跑。每个新端点必须带测试；`api/search`、
  `api/playback`、`apierr`、`domain` 主体等目前仍是"无测试文件的包"，这份清单会随并行开发变化。
  `domain` 主体测试见 `domain/*_test.go`。
- 验证命令（在 `/home/rinnki/项目/EchoMusicGo` 跑，Go 在 `~/.local/go/bin`）：
  ```bash
  go build ./...
  go vet ./...
  gofmt -l .                # 必须为空；提交前跑 gofmt -w .
  go test -race ./...       # 与 CI 门禁同一条命令
  go tool mygo vet .        # 动 ui/ 或窗口生命周期时必跑（参数是目录，不是包模式）
  bash scripts/ci-stats.sh  # 打印测试文件/测试函数/包/operation 的实测数字
  ```
- 真机出声需登录态；未验证就在 commit body 明写，**不冒充通过**。

---

## 6. 提交纪律

- Conventional Commits + scope：`feat(api): 歌词端点`、`fix(apiutil): 签名盐对齐`、
  `chore(arch): 固化 baseline`。
- 一个 commit 一个目标；body 写清**验证了什么、没验证什么**。
- 重构（纯结构）与行为变更分开提交。
- 阶段结束即提交，保持历史可回滚。
- AI 协作如实署名，不冒充纯人工。

---

## 7. 模块导入（player 层的技术更正）

**已实测**：MyGo v0.10.0 `audio/` 自带 mp3/flac/aac/mp4/vorbis 解码器，只需空导入触发：

```go
import (
    _ "github.com/egoist/mygo/audio/mp3"
    _ "github.com/egoist/mygo/audio/flac"
    _ "github.com/egoist/mygo/audio/aac"
    _ "github.com/egoist/mygo/audio/mp4"
    _ "github.com/egoist/mygo/audio/vorbis"
)
```

证据：`mygo@v0.10.0/audio/{mp3,flac,aac,mp4,vorbis}/*.go` 均在 `init()` 调
`audio.RegisterFormat`。**注意**：这些子包虽随 mygo 模块分发，但依赖外部解码库
（go-mp3 / mewkiz-flac / go-aac / oggvorbis / icza-bitio 等 mygo 已声明的可选依赖），
空导入后需 `go mod tidy` 补 go.sum 哈希，go.mod 会新增若干 **indirect** 依赖
（见 commit `b079b3f`）。**无新增直接依赖，但不是"零依赖"**。

> 这更正了 `LESSON.md` 旧条目「MyGo 核心只注册 WAV，需新增解码库」——该判断前半不准确
> （v0.10.0 已内置各格式子包，核心 `audio.go` 默认只注册 WAV，需显式空导入），
> 后半"需新增依赖"以 indirect 形式部分成立。按 `AGENTS.md`「文档自己会改」纪律同步修正。

---

## 8. 文档维护

- `docs/architecture/` 随仓库走（已调整 `.gitignore` 放行）。
- 上游 `PROMPT.md`/`docs/` 等临时契约文档仍在仓库外备份，不入库。
- 本文与源码冲突时**按源码做**，并指出差异（继承 `AGENTS.md` 纪律）。
- 架构决策变更需更新对应文档并留依据，不静默改。
