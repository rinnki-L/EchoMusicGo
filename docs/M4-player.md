# 提示词 · M4 播放层（MyGo audio + 可寻址 HTTP 流）

## 你的任务

在 `C:\echo-music-go` 实现播放层。你负责的唯一目录：

- `player/`

**绝对不要碰** `domain/`、`apierr/`、`apiutil/`、`api/`、`ui/`、`main.go`、`go.mod`（加依赖先报告用户）、`docs/`、`EchoMusicNext/`。

## 关键技术风险（已查实，必须先解决）

MyGo `audio.OpenStream` 的签名是：

```go
func audio.OpenStream(r io.ReadSeeker) (*Player, error)   // audio/audio.go:225
```

它**要 `io.ReadSeeker`，不是 `io.Reader`**。`http.Response.Body` 不可 Seek，所以"带酷狗 header 的在线流直接喂进去"**行不通**。

`Player` 的关键方法（`audio/audio.go`）：`Play()` `Pause()` `Stop()` `Playing()` `OnEnd(fn) (off func())` `Seek(t time.Duration)` `Position()` `Duration()` `SetVolume(v float64)` `Close()`。

## 你要验证并实现的方案

先读 MyGo 源码确认（模块缓存：`C:\Users\rinnki\go\pkg\mod\github.com\egoist\mygo@v0.10.0\audio\`，尤其 `audio.go` `source.go` `wav.go` 和各格式子包的 `RegisterFormat`）：

1. **可寻址流方案**（择一，实测后定，把结论写进 commit body）：
   - **A. 本地临时文件**：`net/http` 带自定义 header 拉流 → 落临时文件（`os.CreateTemp`）→ `os.File` 天然实现 `io.ReadSeeker` → `audio.OpenStream(file)`。简单可靠，但要等下载足够数据才能播，且占磁盘。
   - **B. 内存可寻址 reader**：自己实现一个 `io.ReadSeeker`，内部先缓冲已下载字节、按需 range 请求（`Range` header）回填。播放器边下边播，复杂度高。
   - **C. 全量下载到 `[]byte`**：`bytes.NewReader(data)` 实现 `io.ReadSeeker`。最简单，但必须下完整首歌才开始播——用于第一刀验证链路**可以接受**，明确标注为临时方案。
2. 用真实接口验证：`api/` 线会提供 `playback.Resolve(ctx, id, query) (*domain.PlaybackSource, error)`，拿到 `URLs[0]` + 需要的 header/授权串。你**先写一个接口桩测试**（假 URL 指向本地 HTTP server，server 校验自定义 header），证明方案可行，再接真实返回。

## 具体工作

```go
package player

// Source 是播放来源：URL + 必须携带的 header（酷狗 tracker 会给 url/backupUrl，
// 授权 header 由 api/playback 线提供）
type Source struct {
    URL     string
    Headers map[string]string
    Backup  []string
}

type Player struct { /* 内部持有 mygo audio.Player、当前 source、解码格式 */ }

func New() *Player
// Open 拉取并打开一个音源。ctx 用于取消下载。
func (p *Player) Open(ctx context.Context, src Source) error
func (p *Player) Play()
func (p *Player) Pause()
func (p *Player) Stop()
func (p *Player) SetVolume(v float64)
func (p *Player) Volume() float64
func (p *Player) Seek(t time.Duration)
func (p *Player) Position() time.Duration
func (p *Player) Duration() time.Duration
func (p *Player) OnEnd(fn func()) (off func())
```

- 格式注册：MyGo audio 默认只认 WAV；mp3/flac/aac/vorbis/mp4 要 `import _ "github.com/egoist/mygo/audio/mp3"` 等触发 `RegisterFormat`（看 `audio/` 子包文档确认）。
- 下载走 `net/http`，自定义 header 必须透传；**错误里不写完整 URL/签名/token**。
- 主/备 URL 回退：主 URL 失败（HTTP 非 2xx / 解码失败）自动尝试 `Backup`。
- 切歌时 `Close()` 旧的，避免 goroutine 泄漏。

## 验收

- `go test ./...` 全绿：用 `httptest.Server` 起假音源（生成一个短 WAV 或 mp3 字节流），断言：
  - 自定义 header 被带到服务端；
  - 播放/暂停/停止/音量/seek/position/duration/OnEnd 行为；
  - 主 URL 失败时回退到备 URL；
  - 取消 ctx 能中断下载。
- 一个 commit：`feat(player): 可寻址 HTTP 音源与播放封装`。

## 纪律

- 方案 A/B/C 的取舍写明理由与"不能证明什么"：本地假音源通过 ≠ 酷狗真流通过（真流需登录态）。
- 不伪造成功；不支持的能力显式返回错误。
