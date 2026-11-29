// Package player 用 MyGo audio 封装播放层，并为在线音源提供可寻址（io.ReadSeeker）
// 适配。MyGo 的 audio.OpenStream 只接收 io.ReadSeeker（audio/audio.go:225），
// http.Response.Body 不可 Seek，故不能把带酷狗 header 的网络流直接喂进去。
//
// 方案取舍（第一刀）：选 C —— 全量下载到 []byte，用 bytes.NewReader 作
// io.ReadSeeker。理由：最简单可靠、零新依赖、可完整验证下载→header→回退→
// 取消→播放控制链路。代价是必须下载完整首歌才开始播，占内存；长歌/弱网
// 体验差。不能证明什么：本地 httptest 假音源通过 ≠ 酷狗真流通过（真流需
// 登录态与真实签名，且可能是 mp3/flac 等需额外解码依赖的格式）。
//
// 格式支持：MyGo 核心只注册 WAV（audio/wav.go:10），但 v0.10.0 自带
// mp3/flac/aac/mp4/vorbis 解码子包，其 init() 均调用 audio.RegisterFormat。
// 本包用空导入触发这些格式注册；这些子包依赖 mygo 已声明的可选解码库，
// go mod tidy 后会新增 indirect 依赖（commit b079b3f，见
// docs/architecture/05-conventions.md §7）。
package player

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	mygoaudio "github.com/egoist/mygo/audio"

	// 空导入触发 MyGo 内置解码器的 RegisterFormat（零新依赖）。
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/mp4"
	_ "github.com/egoist/mygo/audio/vorbis"
)

// Source 是播放来源：URL + 可选 header。酷狗 tracker 会给 url/backupUrl，
// URL 通常已自带 key/auth 查询参数，Headers 默认可为 nil；如需额外请求头
// （如 Referer/UA）由编排层在此填入。
type Source struct {
	URL     string
	Headers map[string]string
	Backup  []string
}

// Player 持有 MyGo audio.Player 与当前 source。切歌时 Close 旧的，避免泄漏。
type Player struct {
	mu     sync.Mutex
	inner  *mygoaudio.Player
	source Source
	volume float64
}

// New 返回一个未打开音源的 Player。
func New() *Player { return &Player{volume: 1} }

// Open 拉取并打开一个音源；ctx 用于取消下载。
// 先主 URL，失败（网络/HTTP 非 2xx/解码失败）再依次尝试 Backup。
func (p *Player) Open(ctx context.Context, src Source) error {
	urls := make([]string, 0, 1+len(src.Backup))
	if src.URL != "" {
		urls = append(urls, src.URL)
	}
	urls = append(urls, src.Backup...)
	if len(urls) == 0 {
		return errors.New("player: 音源 URL 为空")
	}

	var lastErr error
	for _, u := range urls {
		data, err := download(ctx, u, src.Headers)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		inner, err := mygoaudio.OpenStream(bytes.NewReader(data))
		if err != nil {
			lastErr = fmt.Errorf("player: 解码音源失败: %w", err)
			continue
		}
		p.mu.Lock()
		if p.inner != nil {
			p.inner.Close()
		}
		p.inner = inner
		p.source = src
		v := p.volume
		p.mu.Unlock()
		inner.SetVolume(v)
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("player: 无法打开音源")
	}
	return lastErr
}

// download 用带自定义 header 的 GET 下载完整音源。错误绝不写完整 URL、
// 签名 query 或 token（契约 §0 凭证纪律）。
func download(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, errors.New("player: 构造音源请求失败")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("player: 下载音源失败")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("player: 音源 HTTP 状态 %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("player: 读取音源失败")
	}
	return data, nil
}

// 以下方法把 MyGo audio.Player 的能力透传出去。没有打开音源时，控制类
// 方法静默无操作，查询类返回零值——不伪造成功。

func (p *Player) Play() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner != nil {
		p.inner.Play()
	}
}

func (p *Player) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner != nil {
		p.inner.Pause()
	}
}

func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner != nil {
		p.inner.Stop()
	}
}

func (p *Player) Playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inner != nil && p.inner.Playing()
}

func (p *Player) SetVolume(v float64) {
	p.mu.Lock()
	p.volume = v
	inner := p.inner
	p.mu.Unlock()
	if inner != nil {
		inner.SetVolume(v)
	}
}

func (p *Player) Volume() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.volume
}

func (p *Player) Seek(t time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner != nil {
		p.inner.Seek(t)
	}
}

func (p *Player) Position() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner != nil {
		return p.inner.Position()
	}
	return 0
}

func (p *Player) Duration() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner != nil {
		return p.inner.Duration()
	}
	return 0
}

// OnEnd 注册播放结束回调；没有打开音源时返回一个 no-op 的 off。
func (p *Player) OnEnd(fn func()) (off func()) {
	p.mu.Lock()
	inner := p.inner
	p.mu.Unlock()
	if inner != nil {
		return inner.OnEnd(fn)
	}
	return func() {}
}

// Close 停止并释放当前音源。Player 本身可继续 Open 新音源。
func (p *Player) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inner != nil {
		p.inner.Close()
		p.inner = nil
	}
}

// Source 返回当前音源（可能为零值）。
func (p *Player) Source() Source {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.source
}
