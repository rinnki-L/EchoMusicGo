# echo-music-go · 并行开发提示词索引

**目标**：纯 Go + MyGo（`github.com/egoist/mygo v0.10.0`，native UI 自绘）重写第三方酷狗音乐播放器，自用。
**唯一参考**：`C:\echo-music-go\EchoMusicNext`（commit `470c938`，只读，不改不提交）。**禁止参考 mimao 的 Dart 实现。**

## 六条并行线

| 线 | 提示词 | 负责目录 | 依赖 |
|---|---|---|---|
| M0 | `M0-foundation.md` | `domain/`、`apierr/`、`main.go` 骨架 | 无 |
| M1 | `M1-request-util.md` | `apiutil/` | M0（apierr 类型） |
| M2 | `M2-search.md` | `api/search/` | M0 + M1 |
| M3 | `M3-playback.md` | `api/playback/` | M0 + M1 |
| M4 | `M4-player.md` | `player/` | M0（domain 类型）+ M3 的接口约定 |
| M5 | `M5-ui.md` | `ui/` | M0 + M2/M3/M4 的接口（注入） |

**接线顺序**：M0 → M1 → (M2‖M3) → M4 → M5。`main.go` 的最终接线由用户统一做，各线不得抢改。

## 铁律

1. **先读 `00-SHARED-CONTRACT.md`** —— 所有线共享同一套 Go 类型/常量/依赖方向。契约有错报告用户，不自行改。
2. **各线只写自己目录**，不碰别人的文件、`main.go`、`go.mod`、`docs/`、`EchoMusicNext/`。
3. **照 EchoMusicNext 逐字移植**：参数名、盐值、错误码、解码语义一律对齐，**不「顺手优化」**。
4. **测试是事实源**：每个端点表驱动测试，断言请求装配/解码/错误码；`go test ./...` 全绿才算完成。
5. **错误/日志不写 URL、token、签名参数**（上游硬约束）。
6. **阶段 commit**：Conventional Commits，一个 commit 一个目标，body 写清验证了什么/没验证什么。
7. **不伪造成功**：不支持的能力显式报错；探针通过 ≠ 真流可用（真流需登录态）。
8. **证据边界**：上游 `tests/fixtures/api/` 在本 checkout 不存在——按提示词里列出的断言值自造 Go fixture，不去下载、不冒充跑过上游测试。

## 怎么用

把某条线的 `M*.md` 全文贴到一个新会话/新 agent，它会自包含地开工（提示词里已经写清必读的契约与上游文件）。需要并行就开多个会话各贴一份。
