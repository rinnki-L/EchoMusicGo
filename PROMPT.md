# 提示词：用 Go + MyGo 重写 EchoMusic（参照 EchoMusicNext）

把下面整段复制给新的 agent / 会话。它是自包含的，不需要读本仓以外的任何文档。

---

## 角色与目标

我在 `C:\echo-music-go` 有一个**独立的新 Git 仓**（当前只有 MyGo 官方 native 脚手架：`go.mod` / `main.go` / `main_test.go` / `mygo.json` / `resources/icon.png`，Go 1.27.4 已装在 `C:\go\bin`，GOPROXY=`https://goproxy.cn,direct`）。

我要**用纯 Go + MyGo 框架**（github.com/egoist/mygo v0.10.0，纯 Go 无 cgo，native UI 用 `ui` 包自绘，不用 webview）从零实现一个第三方酷狗音乐播放器，自用。

**唯一参考是 `C:\echo-music-go\EchoMusicNext`**（我 clone 下来的上游副本，commit `470c938`，只读，不修改、不提交）。我要的是"照着 EchoMusicNext 重写"——不是照 mimao，不是照原版 EchoMusic。**不要引用 `C:\da\lib\music`（mimao 的 Dart 实现）**，那不是这次的参考。

## 参考怎么用

- 上游协议层在 `EchoMusicNext/crates/echo-api/`：
  - `src/lib.rs`（35KB，入口）、`src/util/request.rs`（93KB，请求装配）、`src/util/crypto.rs`（20KB，签名/加密）、`src/util/signature.rs`、`src/error.rs`；
  - `src/module/` 下**一端点一文件**（`get_verify_info.rs`、`song_auth.rs`、`search.rs` 等）；
  - `src/domain.rs` + `src/domain/`、`src/util/response.rs`（数据模型）；
  - 测试在 `crates/echo-api/tests/`（`protocol.rs`、`contracts.rs`、`network_transport.rs` 等）——**把这份当规格**：上游测试断言了什么，我的 Go 实现就要对什么。
- 翻译方法：把 Rust 的 `module/<端点>.rs` + 对应 `tests/` 里的契约，翻成 Go 的 `api/<端点>.go` + Go 表驱动测试。一行一行对，不"顺手优化"参数、默认值、校验、回退链。
- 读不懂的 Rust trait / error 层次，只理解为"它怎么组装请求、怎么解码、什么情况报什么错"，不要照搬整套架构。

## 工程纪律（必须遵守）

1. **先建上下文与停止条件，再改代码。** 文档与源码不一致时先指出，别为迎合文档改代码。本提示词与上游源码冲突时，以上游源码为准，并告诉我差异。
2. **协议层与 UI 分离**：`api/`（协议，随上游更新搬运）、`player/`（MyGo audio 播放链）、`ui/`（MyGo 自绘界面）、`store/`（SQLite 存储）。"上游更新我就移植"——90% 的更新只落在 `api/`，UI 一行不碰。
3. **重构与行为分离**：纯结构改动和改变行为的新逻辑分开提交，每步可独立评审、可回滚。
4. **测试是事实源**：`api/` 每个端点都要有表驱动测试，断言请求装配、解码边界、失败码、回退顺序。第一刀的验收：`go test ./...` 全绿。
5. **能用编译器/测试机检的约束就别靠人肉**：依赖版本固定（go.mod 已钉 mygo v0.10.0）；新增依赖写明理由。
6. **证据边界**：探针通过 ≠ 全项目可用；如实写"不能证明什么"。不静默吞异常、不造空实现冒充"已适配"。
7. **提交**：Conventional Commits（如 `feat(api): 搜索端点`），一个 commit 一个目标，body 写清验证了什么、没验证什么。改到哪提交到哪。
8. **不碰上游副本**：`EchoMusicNext/` 只读；它的 git 状态不要动。

## 第一刀的范围（先做这个，别铺开）

只做"搜索 → 取址 → 播一首歌"的最小闭环：

1. **骨架**：确认 `go.mod` / `mygo.json` / `main.go` / `resources/icon.png` 能用（图标现在是 MyGo 默认，之后可换成 EchoMusic 的 `build/icons/icon.png`）。`go test ./...` 起步全绿。
2. **api/**：从上游翻这四个端点 —— `src/module/search.rs`（搜索）、`src/module/get_verify_info.rs`、`src/module/song_auth.rs`、`src/module/song_url_auth.rs`（取播放地址）。每个配 Go 表驱动测试，契约对齐上游 `tests/`（`contracts.rs` / `protocol.rs` / `network_transport.rs` 里相关断言）。
3. **player/**：验证 MyGo 的 `audio.OpenStream` 能否吃"带自定义 header 的 HTTP 流"（酷狗取址链要 header/授权串）。读 `mygo` 模块缓存里 `audio/` 的源码确认 `OpenStream` 的参数类型（`io.Reader` 还是 `io.ReadSeeker`）——这是第一刀唯一有技术风险的点。若不支持自定义 header，如实报告并给出方案（自己用 `net/http` 拉流包成 `io.Reader` 喂进去），不伪造成功。
4. **ui/**：极简——一个搜索输入框 + 结果列表 + 播放按钮，纯 Go `ui` 自绘，照官方模板的 `ui.Column` / `ui.TextInput` / `ui.PrimaryButton` 写法。串通"输入歌名→搜索→点结果→取址→播放"。

**明确不做**：歌词动效、频谱、EQ、插件系统、登录、歌单读写、MV/视频、云盘、评论。自用第一版只要能搜能播。

## 验收

- `go test ./...` 全绿（api 测试断言对齐上游契约）。
- `go tool mygo dev` 能起窗口，手动搜一首歌、点播放能出声（出声需要酷狗账号登录态——没有就如实记为"待验，缺登录态"，别冒充通过）。
- 每个阶段结束 `git commit`。

---

（附：原版 EchoMusic 的图标在 `EchoMusicNext/app/assets/` 或上游 `hoowhoami/EchoMusic` 的 `build/icons/`，要用时再取。）
