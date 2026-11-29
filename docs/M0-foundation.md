# 提示词 · M0 基础层（domain / error / 组装骨架）

## 你的任务

在 `C:\echo-music-go` 实现基础层，让其他并行线有共享类型和组装骨架可用。你负责的目录/文件：

- `domain/`（全部类型）
- `apierr/`（错误模型）
- `main.go` + `main_test.go`
- `go.mod` / `go.sum`（**仅在必须加依赖时动**，且写明理由）
- `.gitignore`

**绝对不要碰** `apiutil/`、`api/`、`player/`、`ui/`、`docs/`、`EchoMusicNext/`。

## 开工前必读

1. `C:\echo-music-go\docs\00-SHARED-CONTRACT.md` —— **唯一类型契约**，你的类型必须和它一字不差（Go 命名/字段/指针语义）。
2. `C:\echo-music-go\EchoMusicNext\crates\echo-api\src\domain.rs` 与 `src/domain/discovery.rs` —— 契约的来源，有疑问读原始 Rust 确认。
3. `C:\echo-music-go\EchoMusicNext\crates\echo-api\src\error.rs` —— 错误模型来源。
4. 现有 `main.go` / `main_test.go`（MyGo 官方 native 脚手架）。

## 具体工作

### 1. `domain/` 包
按 00-SHARED-CONTRACT §6 实现全部类型：
- 搜索：`ArtistRef` / `SongSummary` / `Page[T]` / `SearchSong` / `CatalogSongFacts` / `AudioResource` / `SearchResults` / `HotKeyword` 等。
- 播放：`Quality` / `SoundEffect` / `PlaybackSource` / `Query` / `SearchQuery` / `SearchKind`。
- 身份：`Profile` / `AccountSession` / `LoginAuthorization` / `QrLoginSession` / `QrLoginState` / `QrAuthorization` / `QrLoginStatus` / `RegisteredDevice` / `ProfileIdentity`（字段见 `domain.rs:143-248`）。
- `CatalogRights` / `SongMetadata` / `AudioResource` 等 `domain/discovery.rs` 类型。
- 所有 Rust `Option<T>` → Go 指针类型；`#[serde(flatten)]` → Go 匿名嵌入字段。
- 为关键类型写 `UnmarshalJSON` 以遵守 00-SHARED-CONTRACT §5 的解码纪律（数字字符串精确解码、null 宽容、文本 id 保留）。把这套解码原语写成一个可复用小包（如 `domain/jsonutil/`），供其他线直接调用——**不要每条线各写一套**。

### 2. `apierr/` 包
按 00-SHARED-CONTRACT §2 实现 `ApiError` / `RequestDiagnostics` / `Challenge` 与工厂函数：
- `Business(code)` / `Authentication(code)` / `Decode()` / `Challenge(c)` / `Transport(kind)` 等。
- 实现 `Error() string`，**输出不得含 URL / token / 签名参数**（上游 `error.rs:39` 的硬约束）。
- `Success(status, code)` 判定 `status==1 && code==0`。
- 登录过期判定 `code==20018` 或消息含「登录已过期」。

### 3. `main.go` 骨架
保留 MyGo 官方写法（`mygo.App.WhenReady` + `mygo.NewWindow(WindowOptions{Content: ui.View(...)})` + `mygo.App.Run()`）。当前窗口内容暂时是一个占位 view（显示 "echo-music-go"），等 M5 线来替换；你的 `app` struct 里先只放占位字段。**M5 会重写 view，不要和它抢**——你只保证 window/生命周期骨架正确、能编译、测试绿。

### 4. `.gitignore`
加 `/EchoMusicNext/`（只读上游副本，不入库）、`/build/`、`.mygo/`、`mygo_windows_*.syso`（官方模板已有后三项）。

## 验收

- `go test ./...` 全绿（为 domain 解码原语、apierr 工厂/判定写表驱动测试；对齐上游 `crates/echo-api/tests/response_properties.rs` 的断言：数字字符串精确、null 宽容、文本 id 保留）。
- `go build ./...` 通过。
- 一个 commit：`feat(core): domain 类型与错误模型`（body 写清验证内容）。

## 纪律

- 先读后改；与契约不符处报告用户，不自行改契约。
- 不写空实现冒充完成；不知道的写「待补」并说明。
- 提交 Conventional Commits，一个 commit 一个目标。
