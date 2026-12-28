// Package player 用 MyGo audio 封装播放层，并为在线音源提供可寻址（io.ReadSeeker）
// 适配。MyGo 的 audio.OpenStream 只接收 io.ReadSeeker（audio/audio.go:225），
// http.Response.Body 不可 Seek，故不能把带酷狗 header 的网络流直接喂进去。
//
// 流式读取（第二刀，见 stream.go）：优先 HTTP Range。打开时一次探测拿到
// 总长度与首块，之后 256 KiB 分块按需拉取，顺序读预读下一块，Seek 到中间
// 不从头下载；块缓存 16 块（4 MiB）。服务端不支持 Range / 长度未知时退回
// 整首缓冲，行为不差于旧实现。正在播放中途绝不切换音源：主/备回退只发生
// 在「打开」阶段。
//
// 预取与续播：Preload 探测下一首并缓存首块（及下一块），Open 命中同一
// source 时不再重复下载首块；SetNext 在曲目自然播完时取下一首并 Open+Play，
// 取不到或出错只停（错误进日志，不进 UI）。
//
// ctx 生命周期（重要）：传给 Open 的 ctx 会贯穿整个流的读取期——取消它
// 会中止在途分块请求、预读与后续 Read。调用方不要用 defer cancel() 后
// 继续播放；UI 侧用 context.Background() 即符合此约定。
//
// 格式支持：MyGo 核心只注册 WAV（audio/wav.go:10），但 v0.10.0 自带
// mp3/flac/aac/mp4/vorbis 解码子包，其 init() 均调用 audio.RegisterFormat。
// 本包用空导入触发这些格式注册；这些子包依赖 mygo 已声明的可选解码库，
// go mod tidy 后会新增 indirect 依赖（commit b079b3f，见
// docs/architecture/05-conventions.md §7）。
package player

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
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

// NextFunc 为自动续播取源。ok=false 表示队列到头，应当停下；
// err 只进日志，不上抛到 UI。
type NextFunc func(ctx context.Context) (Source, bool, error)

// maxPlaybackSpeed 是倍速上限，与 MyGo audio.Player.SetSpeed 的钳制值一致
// （audio.go:434）。UI 只暴露到 5x，但内核能力到 16x，这里不擅自压低。
const maxPlaybackSpeed = 16

// Player 持有 MyGo audio.Player 与当前 source。切歌时 Close 旧的，避免泄漏。
type Player struct {
	mu     sync.Mutex
	inner  *mygoaudio.Player
	source Source
	volume float64
	// mute 只静音本机输出（gainDecoder 出口置零），不影响解码和 PCM tap；
	// AirPlay 投放时本机扬声器静音、PCM 仍送给接收器。
	mute bool

	// speed 是播放倍速（1=原速）；preservesPitch 为真时变速保持音高。
	// 两者都与音量一样在 adoptInner 时重应用到新音源（切歌不丢）。
	speed          float64
	preservesPitch bool

	// A-B 循环：loopOn 为真时在 [loopStart, loopEnd] 间循环。切歌与曲目自然
	// 播完都会清掉（不跨曲保留）。
	loopStart, loopEnd time.Duration
	loopOn             bool

	// 防休眠：keepAwake 由组装层注入（player 不直接依赖 mygo），调用它返回
	// 一个 release；awakeRelease 是当前持有的释放函数，nil 表示未占用。
	// awakeMu 串行化获取/释放，避免重复获取与漏释放。
	awakeMu      sync.Mutex
	keepAwake    func() (release func())
	awakeRelease func()

	// trackEndHook 在曲目自然播完时回调（跨曲稳定，由 SetTrackEndHook 注入）；
	// 供睡眠定时等上层感知「一首歌真的播完了」。nil 表示无监听。
	trackEndHook func()

	// 自动续播：next 由 SetNext 注入；advancing 防 OnEnd 重入；
	// gen 每次成功切歌递增，用于丢弃过期的结束回调与在途续播。
	next      NextFunc
	advancing bool
	gen       uint64
	// openSeq 是 Open/StartCrossfade 的请求代际：异步打开完成后只有最新请求
	// 可以 adoptInner，避免旧请求在阻塞返回后覆盖新音源。
	openSeq       uint64
	innerGen      uint64
	endInner      *mygoaudio.Player // 已挂过内部 OnEnd 的 inner
	advanceCancel context.CancelFunc

	// tap 是当前 inner 的解码出口旁路（见 analysis.go），分析器挂在它上面。
	tap *tapDecoder

	// eq 是均衡器设置（跨曲记忆，切歌时重应用到新音源）；eqd 是当前音源的
	// EQ 解码器包装（见 eq.go），用于实时热更新。未打开音源时 eqd 为 nil。
	eq  EQSettings
	eqd *eqDecoder

	// gaind 是当前音源的软件增益解码器（见 gain.go）；音量 >100% 时把超出
	// 部分交给它并软限幅。未打开音源时为 nil。
	gaind *gainDecoder

	// norm 是音量归一化设置（跨曲记忆）；normd 是当前音源的归一化解码器
	// （见 normalize.go）。未打开音源时 normd 为 nil。
	norm  NormalizationSettings
	normd *normDecoder

	// 脉冲响应卷积（见 impulse.go）：跨曲记忆的 IR/干湿比/开关，impd 是当前
	// 音源的卷积解码器。未打开音源时 impd 为 nil。
	impulse    *ImpulseResponse
	impulseMix float64
	impulseOn  bool
	impd       *impulseDecoder

	// preload 是最近一次 Preload 的探测结果，Open 命中同 source 时消费掉。
	preload *preload

	// diskCache 是分块流的磁盘缓存（可选）；nil 时走无缓存路径。
	diskCache *DiskCache

	// startPlayback 在自动续播打开新音源后调用；默认 p.Play，
	// 测试替换为 no-op 以避开声卡。
	startPlayback func()

	// fade 为切歌淡入淡出开关（等价 xfade.Enabled）；fadeGen 让在途的音量渐变
	// 失效（改音量/再次切歌）。fadeDur/fadeCurve 是淡变时长与曲线（见
	// transition.go）；xfade 保存完整设置以便切歌重应用。
	fade         bool
	fadeGen      uint64
	fadeDur      time.Duration
	fadeCurve    FadeCurve
	xfade        CrossfadeSettings
	pausePending bool // Pause 的淡出仍在进行：与 fadeGen 解耦，SetVolume 不能取消暂停意图

	// 双轨交叠：Preload 在淡变开启时把下一首解码成 pending；StartCrossfade
	// 把它与当前曲同时播放，等功率/线性淡变结束后再关闭旧轨。
	crossfadePending *preparedTrack
	crossfadeOut     *fadeOutTrack
	crossfadeBusy    bool
}

// preparedTrack 是 Preload 在淡变开启时预先打开/解码的下一首。openSourceStream
// 已把 EQ/归一化/卷积/增益链套好，StartCrossfade 只需换指针并起播。
type preparedTrack struct {
	key   string
	inner *mygoaudio.Player
	tap   *tapDecoder
	eqd   *eqDecoder
	gd    *gainDecoder
	nd    *normDecoder
	impd  *impulseDecoder
	src   Source
}

func (t *preparedTrack) close() {
	if t != nil && t.inner != nil {
		t.inner.Close()
	}
}

// fadeOutTrack 是双轨交叠中正在淡出的旧轨；旧轨不再由 p.inner 指向，但
// 仍持有自己的软件增益解码器。
type fadeOutTrack struct {
	inner *mygoaudio.Player
	gd    *gainDecoder
}

var errCrossfadeUnavailable = errors.New("player: 当前无法双轨交叠淡变")

var errOpenSuperseded = errors.New("player: 打开请求已被更新的请求取代")

// New 返回一个未打开音源的 Player。
func New() *Player {
	p := &Player{volume: 1, speed: 1, fadeDur: defaultFadeDuration, fadeCurve: FadeEqualPower}
	p.startPlayback = p.Play
	return p
}

// SetDiskCache 注入分块流的磁盘缓存；nil 关闭缓存（无缓存回退）。
func (p *Player) SetDiskCache(cache *DiskCache) {
	if p == nil {
		return
	}
	p.diskCache = cache
}

// Open 打开一个音源；ctx 贯穿整个流的读取期（取消会中止后续读取）。
// 先主 URL，失败（网络/HTTP 非 2xx/解码失败）再依次尝试 Backup；
// 一旦打开成功就不再换源。命中 Preload 缓存的同一 source 时以它起手，
// 首块不重复下载。
func (p *Player) Open(ctx context.Context, src Source) error {
	p.finishCrossfade()
	urls := sourceURLs(src)
	if len(urls) == 0 {
		return errSourceEmpty
	}

	var lastErr error
	eq := p.EQ()
	norm := p.Normalization()
	p.mu.Lock()
	ir := p.impulse
	impOn := p.impulseOn
	impMix := p.impulseMix
	p.openSeq++
	openGen := p.openSeq
	p.mu.Unlock()
	if pl := p.takePreload(src); pl != nil {
		inner, tap, eqd, gd, nd, impd, err := openSourceStream(pl.open(ctx, src.Headers, p.diskCache), eq, norm, ir, impOn, impMix)
		if err == nil {
			if !p.adoptInner(inner, tap, eqd, gd, nd, impd, src, openGen) {
				return errOpenSuperseded
			}
			return nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}

	for _, u := range urls {
		st, err := openURLWithCache(ctx, u, src.Headers, p.diskCache)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		inner, tap, eqd, gd, nd, impd, err := openSourceStream(st, eq, norm, ir, impOn, impMix)
		if err != nil {
			lastErr = err
			continue
		}
		if !p.adoptInner(inner, tap, eqd, gd, nd, impd, src, openGen) {
			return errOpenSuperseded
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errNoSource
	}
	return lastErr
}

// openURL 探测一个 URL 并构造流（分块模式不发第二次请求，首块已随
// 探测响应拿到）。
func openURL(ctx context.Context, rawURL string, headers map[string]string) (*stream, error) {
	return openURLWithCache(ctx, rawURL, headers, nil)
}

func openURLWithCache(ctx context.Context, rawURL string, headers map[string]string, cache *DiskCache) (*stream, error) {
	pl, err := probe(ctx, rawURL, headers, 1)
	if err != nil {
		return nil, err
	}
	return pl.open(ctx, headers, cache), nil
}

// openSourceStream 把流交给 MyGo 解析文件头。解码失败时关掉流再回退，
// 避免把半开的分块请求留给下一个候选 URL。
//
// 这里是「解码器出口」的接线点：用 NewDecoder 拿真实解码器，套一层
// eqDecoder（PCM 均衡），再套一层 tapDecoder（每次 Read 出去的数据同步喂
// 分析器），最后套一层 gainDecoder（音量 >100% 软件增益+软限幅），交给
// NewPlayer。播放路径仍是 MyGo 原生，不改 MyGo、不加 cgo、不重复请求网络。
func openSourceStream(st *stream, eq EQSettings, norm NormalizationSettings, ir *ImpulseResponse, impulseOn bool, impulseMix float64) (*mygoaudio.Player, *tapDecoder, *eqDecoder, *gainDecoder, *normDecoder, *impulseDecoder, error) {
	d, _, err := mygoaudio.NewDecoder(st)
	if err != nil {
		st.Close()
		return nil, nil, nil, nil, nil, nil, fmt.Errorf("player: 解码音源失败: %w", err)
	}
	eqd := newEQDecoder(d, eq)
	tap := newTapDecoder(eqd, st)
	// 归一化层放在分析旁路之后、用户音量增益之前：只对齐曲目自身响度。
	nd := newNormDecoder(tap, norm)
	// 脉冲响应卷积层：音效试听/应用，未启用时直通。
	impd := newImpulseDecoder(nd, ir, impulseOn, impulseMix)
	// 软件增益层放在最后、交给 MyGo 之前：音量 >100% 的放大不影响频谱/响度
	// 等分析读数，也不改 MyGo 原生播放路径。
	gd := newGainDecoder(impd, tap.Close)
	return mygoaudio.NewPlayer(gd), tap, eqd, gd, nd, impd, nil
}

// tapDecoder 在解码器出口旁路 PCM：Read 返回的帧照常交给 MyGo 播放，同时
// 同步喂给分析器（仅在 SetAnalyzing(true) 时）。它实现 io.Closer，关闭时
// 关掉底层 stream，避免泄漏。
type tapDecoder struct {
	mygoaudio.Decoder
	closer io.Closer
	rate   int

	mu       sync.Mutex
	analyzer *analyzer
	accL     []float32
	accR     []float32
	accAt    int64 // 当前分块首帧的绝对帧号，-1 表示无
	at       int64 // 下一帧的绝对帧号
}

// anWindow 是 fftSize 帧的 Hann 窗。
var anWindow = func() (w [fftSize]float32) {
	for i := range w {
		w[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fftSize-1)))
	}
	return w
}()

func newTapDecoder(d mygoaudio.Decoder, closer io.Closer) *tapDecoder {
	return &tapDecoder{Decoder: d, closer: closer, rate: d.SampleRate(), accAt: -1}
}

func (t *tapDecoder) currentAnalyzer() *analyzer {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.analyzer
}

func (t *tapDecoder) Read(buf []float32) (int, error) {
	n, err := t.Decoder.Read(buf)
	if n > 0 {
		deliverPCM(buf[:n], t.Decoder.Channels(), t.rate)
		if analyzing.Load() {
			t.feed(buf[:n])
		}
	}
	return n, err
}

func (t *tapDecoder) SetPosition(frame int64) error {
	t.mu.Lock()
	t.accL, t.accR = t.accL[:0], t.accR[:0]
	t.accAt = -1
	t.at = frame
	t.mu.Unlock()
	return t.Decoder.SetPosition(frame)
}

func (t *tapDecoder) Close() error {
	if t.closer != nil {
		return t.closer.Close()
	}
	if c, ok := t.Decoder.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

// feed 把一段交错 PCM（t.Decoder.Channels() 声道）按 fftSize 分块喂给分析器。
func (t *tapDecoder) feed(stereo []float32) {
	ch := min(t.Decoder.Channels(), 2)
	if ch < 1 {
		return
	}
	frames := len(stereo) / ch
	if frames == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.analyzer == nil {
		t.analyzer = newAnalyzer(t.rate)
	}
	align := func() bool {
		skip := int((fftSize - t.at%fftSize) % fftSize)
		if skip >= frames {
			t.at += int64(frames)
			return false
		}
		stereo = stereo[skip*ch:]
		frames -= skip
		t.at += int64(skip)
		t.accAt = t.at
		return true
	}
	if t.accAt < 0 {
		if !align() {
			return
		}
	} else if t.at != t.accAt+int64(len(t.accL)) {
		// 不连续（seek）：重新对齐。
		t.accL, t.accR = t.accL[:0], t.accR[:0]
		t.accAt = -1
		if !align() {
			return
		}
	}
	for i := 0; i < frames; i++ {
		base := i * ch
		l := stereo[base]
		r := l
		if ch >= 2 {
			r = stereo[base+1]
		}
		t.accL = append(t.accL, l)
		t.accR = append(t.accR, r)
		if len(t.accL) == fftSize {
			t.analyzer.analyze(t.accAt/int64(fftSize), t.accL, t.accR, &anWindow)
			t.accAt += int64(fftSize)
			t.accL, t.accR = t.accL[:0], t.accR[:0]
		}
	}
	t.at += int64(frames)
}

// adoptInner 换上新播放器：先换指针再关旧的（避免持锁做重活），
// 并视 next 是否已注入决定挂不挂内部 OnEnd。正常手动/自动 Open 走这里，
// 会顺手丢弃预载的下首（双轨交叠由 adoptInnerKeep 单独处理）。
// 返回 false 表示 openGen 已过期，新 inner 会被关闭、不改变当前音源。
func (p *Player) adoptInner(inner *mygoaudio.Player, tap *tapDecoder, eqd *eqDecoder, gd *gainDecoder, nd *normDecoder, impd *impulseDecoder, src Source, openGen uint64) bool {
	old, ok := p.adoptInnerKeep(inner, tap, eqd, gd, nd, impd, src, openGen)
	if !ok {
		inner.Close()
		return false
	}
	p.dropPrepared()
	if old != nil {
		old.Close()
	}
	return true
}

// adoptInnerKeep 是 adoptInner 的不关旧轨版本，返回旧 inner 供双轨淡出。
// 第二个返回值为 false 表示请求代际已过期，未做任何切换。
func (p *Player) adoptInnerKeep(inner *mygoaudio.Player, tap *tapDecoder, eqd *eqDecoder, gd *gainDecoder, nd *normDecoder, impd *impulseDecoder, src Source, openGen uint64) (*mygoaudio.Player, bool) {
	p.mu.Lock()
	if p.openSeq != openGen {
		p.mu.Unlock()
		return nil, false
	}
	old := p.inner
	p.gen++
	gen := p.gen
	p.inner = inner
	p.innerGen = gen
	p.pausePending = false
	p.source = src
	p.tap = tap
	p.eqd = eqd
	p.gaind = gd
	p.normd = nd
	p.impd = impd
	p.endInner = nil
	// 切歌自动重置 A-B 循环：新音源默认不循环，且不跨曲保留 A/B 点。
	p.loopStart, p.loopEnd, p.loopOn = 0, 0, false
	attach := p.next != nil
	if attach {
		p.endInner = inner
	}
	v := p.volume
	mute := p.mute
	speed := p.speed
	pitch := p.preservesPitch
	eq := p.eq
	norm := p.norm
	ir := p.impulse
	impOn := p.impulseOn
	impMix := p.impulseMix
	p.mu.Unlock()

	// 把最新 EQ 设置热更新到新音源的解码器（open 期间设置可能已变）。
	if eqd != nil {
		eqd.setSettings(eq)
	}
	if nd != nil {
		nd.setSettings(norm)
	}
	if impd != nil {
		impd.setImpulse(ir, impOn, impMix)
	}
	// 音量 >100% 的部分交给软件增益层并软限幅；原生音量封顶 1。
	native, boost := splitVolume(v)
	inner.SetVolume(native)
	if gd != nil {
		gd.setGain(boost)
		gd.setMute(mute)
	}
	// 倍速/保调与音量一样随切歌重应用：新音源默认 1x/不保调，不重设会丢。
	// speed<=0 只可能出现在零值构造（正常经 New 为 1），此时交给 MyGo 忽略。
	if speed > 0 {
		inner.SetSpeed(speed)
	}
	if pitch {
		inner.SetPreservesPitch(true)
	}
	// 始终挂一个内部 OnEnd：曲目自然播完时清 A-B 循环（与自动续播监听并存，
	// 但两者的作用域互不依赖——续播没接线时这个也要生效）。
	inner.OnEnd(func() { p.naturalEnd(inner, gen) })
	if attach {
		p.attachEnd(inner, gen)
	}
	return old, true
}

// naturalEnd 是曲目自然播完（非循环、非手动切歌）时的内部收尾：清 A-B 循环。
// 只对「仍是当前 inner」的回调生效，避免切歌后过期回调误清新曲的循环状态。
func (p *Player) naturalEnd(inner *mygoaudio.Player, gen uint64) {
	p.mu.Lock()
	if p.inner != inner || p.innerGen != gen {
		p.mu.Unlock()
		return
	}
	p.loopStart, p.loopEnd, p.loopOn = 0, 0, false
	autoAdvance := p.next != nil
	hook := p.trackEndHook
	p.mu.Unlock()
	// 没有自动续播时，曲目自然播完就是真停：这里释放防休眠并通知 track-end
	// 钩子（睡眠定时的「播完当前曲」靠它收尾）。有续播时由 trackEnded 的取源
	// 环节统一判断 ShouldHaltAtTrackEnd 并在此停下，这里不碰钩子/占用，避免
	// 与续播判定竞争（钩子提前触发会让「停下」被误判成「可续播」）。
	if !autoAdvance {
		p.setAwake(false)
		if hook != nil {
			hook()
		}
	}
}

// Preload 探测下一首并缓存开头至多 preloadBlocks 块，供之后 Open 命中。
// 多次 Preload 只保留最近一次成功的探测结果；失败不清掉旧的。
// 只探测，不解码，也不占播放状态。
//
// 开启双轨交叠淡变时额外把该源解码成 pending（不播放），StartCrossfade
// 到时直接起播，省掉曲末才打开新源的延迟。
func (p *Player) Preload(ctx context.Context, src Source) error {
	urls := sourceURLs(src)
	if len(urls) == 0 {
		return errSourceEmpty
	}
	var lastErr error
	for _, u := range urls {
		pl, err := probe(ctx, u, src.Headers, preloadBlocks)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		pl.key = sourceKey(src)
		p.mu.Lock()
		p.preload = pl
		enabled := p.xfade.Enabled && p.xfade.Duration > 0
		p.mu.Unlock()
		if enabled {
			p.prepareCrossfadeFromPreload(pl, src)
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errNoSource
	}
	return lastErr
}

// prepareCrossfadeFromPreload 解码探测结果作为下一首的待播轨。失败只放弃
// 交叠（Open 仍能用预取的块正常打开），不影响 Preload 的成功结果。
func (p *Player) prepareCrossfadeFromPreload(pl *preload, src Source) {
	p.mu.Lock()
	eq := p.eq
	norm := p.norm
	ir := p.impulse
	impOn := p.impulseOn
	impMix := p.impulseMix
	enabled := p.xfade.Enabled && p.xfade.Duration > 0
	p.mu.Unlock()
	if !enabled {
		return
	}
	st := pl.open(context.Background(), src.Headers, p.diskCache)
	inner, tap, eqd, gd, nd, impd, err := openSourceStream(st, eq, norm, ir, impOn, impMix)
	if err != nil {
		st.Close()
		return
	}
	pt := &preparedTrack{key: pl.key, inner: inner, tap: tap, eqd: eqd, gd: gd, nd: nd, impd: impd, src: src}
	p.mu.Lock()
	old := p.crossfadePending
	stillEnabled := p.xfade.Enabled && p.xfade.Duration > 0
	if stillEnabled {
		p.crossfadePending = pt
	}
	p.mu.Unlock()
	if !stillEnabled {
		pt.close()
		return
	}
	old.close()
}

// prepareCrossfadeSource 在 pending 与 src 不匹配（或没有）时按普通 Open
// 的候选回退链打开一条待播轨。用于 Preload 未被调用或源已变化的兜底。
func (p *Player) prepareCrossfadeSource(ctx context.Context, src Source) (*preparedTrack, error) {
	urls := sourceURLs(src)
	if len(urls) == 0 {
		return nil, errSourceEmpty
	}
	eq := p.EQ()
	norm := p.Normalization()
	p.mu.Lock()
	ir := p.impulse
	impOn := p.impulseOn
	impMix := p.impulseMix
	p.mu.Unlock()
	var lastErr error
	for _, u := range urls {
		st, err := openURLWithCache(ctx, u, src.Headers, p.diskCache)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		inner, tap, eqd, gd, nd, impd, err := openSourceStream(st, eq, norm, ir, impOn, impMix)
		if err != nil {
			lastErr = err
			continue
		}
		return &preparedTrack{
			key: sourceKey(src), inner: inner, tap: tap, eqd: eqd, gd: gd,
			nd: nd, impd: impd, src: src,
		}, nil
	}
	if lastErr == nil {
		lastErr = errNoSource
	}
	return nil, lastErr
}

// dropPrepared 关闭尚未使用的预解码下一首。
func (p *Player) dropPrepared() {
	p.mu.Lock()
	pt := p.crossfadePending
	p.crossfadePending = nil
	p.mu.Unlock()
	pt.close()
}

// takePrepared 取走与 src 完全匹配的预解码下一首；不匹配时保留 pending
// 并返回 nil（StartCrossfade 会退回收源现开）。
func (p *Player) takePrepared(src Source) *preparedTrack {
	key := sourceKey(src)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.crossfadePending == nil || p.crossfadePending.key != key {
		return nil
	}
	pt := p.crossfadePending
	p.crossfadePending = nil
	return pt
}

// StartCrossfade 把 src 作为下一首与当前曲同时播放，按当前淡变设置完成
// 双轨交叠后关闭旧轨。调用方（自动续播编排）应先通过 Preload 让下一首进入
// pending；没有 pending 时本方法会按普通候选链现开，仍可交叠，只是起播延迟
// 略高。当前没有播放中的音源或淡变关闭时返回 errCrossfadeUnavailable，调用方
// 回退到现有单解码淡变路径。
func (p *Player) StartCrossfade(ctx context.Context, src Source) error {
	p.finishCrossfade()
	p.mu.Lock()
	old := p.inner
	oldGd := p.gaind
	ok := old != nil && old.Playing() && p.fade && p.fadeDur > 0
	target := p.volume
	dur := p.fadeDur
	curve := p.fadeCurve
	if !ok {
		p.mu.Unlock()
		return errCrossfadeUnavailable
	}
	p.crossfadeBusy = true
	p.openSeq++
	openGen := p.openSeq
	p.mu.Unlock()

	pt := p.takePrepared(src)
	if pt == nil {
		var err error
		pt, err = p.prepareCrossfadeSource(ctx, src)
		if err != nil {
			p.mu.Lock()
			p.crossfadeBusy = false
			p.mu.Unlock()
			return err
		}
	}

	// 现开期间当前曲可能已结束/被手动切走：此时放弃交叠，关掉新轨。
	p.mu.Lock()
	if p.inner != old || !p.fade {
		p.crossfadeBusy = false
		p.mu.Unlock()
		pt.close()
		return errCrossfadeUnavailable
	}
	p.fadeGen++
	gen := p.fadeGen
	out := &fadeOutTrack{inner: old, gd: oldGd}
	p.crossfadeOut = out
	p.crossfadeBusy = false
	p.mu.Unlock()

	returned, ok := p.adoptInnerKeep(pt.inner, pt.tap, pt.eqd, pt.gd, pt.nd, pt.impd, pt.src, openGen)
	if !ok {
		// 现开期间已有更新的 Open/StartCrossfade：放弃本次交叠，恢复旧轨状态。
		p.mu.Lock()
		if p.crossfadeOut == out {
			p.crossfadeOut = nil
		}
		p.mu.Unlock()
		pt.close()
		return errOpenSuperseded
	}
	if returned != nil && returned != old {
		// 正常不应发生；保守关掉返回的旧轨避免泄漏。
		returned.Close()
	}
	setEffectiveVolume(pt.inner, pt.gd, 0)
	pt.inner.Play()
	p.setAwake(true)
	p.clearPreloadKey(pt.key)
	go p.rampCrossfade(old, oldGd, pt.inner, pt.gd, gen, target, dur, curve)
	return nil
}

// rampCrossfade 双轨等功率/线性淡变：旧轨 target→0，新轨 0→target。
func (p *Player) rampCrossfade(oldInner *mygoaudio.Player, oldGd *gainDecoder, newInner *mygoaudio.Player, newGd *gainDecoder, gen uint64, target float64, dur time.Duration, curve FadeCurve) {
	steps := int(dur / fadeTick)
	if steps < 1 {
		steps = 1
	}
	for i := 1; i <= steps; i++ {
		p.mu.Lock()
		ok := p.fadeGen == gen && p.inner == newInner && p.crossfadeOut != nil
		p.mu.Unlock()
		if !ok {
			return // 被暂停/切歌/关淡变接管，由接管方关闭旧轨。
		}
		t := float64(i) / float64(steps)
		setEffectiveVolume(oldInner, oldGd, target*fadeOutGain(curve, t))
		setEffectiveVolume(newInner, newGd, target*fadeGain(curve, t))
		time.Sleep(fadeTick)
	}
	p.mu.Lock()
	finish := p.fadeGen == gen && p.inner == newInner && p.crossfadeOut != nil
	if finish {
		p.crossfadeOut = nil
	}
	p.mu.Unlock()
	if finish {
		setEffectiveVolume(newInner, newGd, target)
		oldInner.Close()
	}
}

// finishCrossfade 立即结束在途双轨淡变：关旧轨并把新轨音量恢复为设定值。
// 用户暂停/停止/改音量或手动切歌时调用，避免旧轨继续出声到淡变结束。
func (p *Player) finishCrossfade() {
	p.mu.Lock()
	fo := p.crossfadeOut
	p.crossfadeOut = nil
	p.fadeGen++
	inner := p.inner
	gd := p.gaind
	vol := p.volume
	p.mu.Unlock()
	if fo != nil {
		fo.inner.Close()
	}
	if inner != nil {
		setEffectiveVolume(inner, gd, vol)
	}
}

// clearPreloadKey 清掉与 key 匹配的探测缓存（双轨已消费该源）。
func (p *Player) clearPreloadKey(key string) {
	p.mu.Lock()
	if p.preload != nil && p.preload.key == key {
		p.preload = nil
	}
	p.mu.Unlock()
}

// takePreload 在 source 与最近一次 Preload 完全一致时取走探测结果。
// key 含 URL 集合与 header，避免把带不同凭证/请求头的同一 URL 误配。
func (p *Player) takePreload(src Source) *preload {
	key := sourceKey(src)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.preload == nil || p.preload.key != key {
		return nil
	}
	pl := p.preload
	p.preload = nil
	return pl
}

// SetNext 注入自动续播取源函数。nil 表示关闭续播。
// 曲目自然播完（MyGo 的 OnEnd）时调用 next：拿到源就 Open+Play，
// 返回 false 或出错则停下；错误只进日志。
func (p *Player) SetNext(next NextFunc) {
	p.mu.Lock()
	p.next = next
	inner, gen := p.inner, p.innerGen
	attach := next != nil && inner != nil && p.endInner != inner
	if attach {
		p.endInner = inner
	}
	p.mu.Unlock()
	if attach {
		p.attachEnd(inner, gen)
	}
}

// attachEnd 给 inner 挂内部 OnEnd。回调只把「哪个 inner、哪一代」带回来，
// 现场再读 p.next，所以 SetNext(nil)/替换 next 无需重新挂载。
func (p *Player) attachEnd(inner *mygoaudio.Player, gen uint64) {
	inner.OnEnd(func() { p.trackEnded(inner, gen) })
}

// trackEnded 是 OnEnd 的接线：判定是否该续播、取源、打开、开播。
// 在 MyGo 自己的 goroutine 上执行，绝不持 p.mu 调 next/Open/Close，
// 且用 advancing + gen 挡住重复/过期回调（同一 inner 被多个监听器
// 触发时只会续播一次）。
func (p *Player) trackEnded(inner *mygoaudio.Player, gen uint64) {
	p.mu.Lock()
	if p.next == nil || p.inner != inner || p.innerGen != gen || p.advancing || p.crossfadeBusy {
		p.mu.Unlock()
		return
	}
	p.advancing = true
	next := p.next
	if p.advanceCancel != nil {
		p.advanceCancel() // 上一首已结束，其上下文可以回收
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.advanceCancel = cancel
	p.mu.Unlock()

	keep := false // 续播成功后保留 ctx，直到下一次续播或 Close
	defer func() {
		if !keep {
			cancel()
			// 没续播成（队列到头/出错/过期）：释放防休眠，别让它一直占着。
			p.setAwake(false)
		}
		p.mu.Lock()
		if !keep {
			p.advanceCancel = nil
		}
		p.advancing = false
		p.mu.Unlock()
	}()

	src, ok, err := resolveNext(ctx, next)
	if err != nil {
		log.Printf("player: 自动续播取源失败: %v", err)
		return
	}
	if !ok {
		return
	}

	p.mu.Lock()
	stale := p.gen != gen || ctx.Err() != nil
	p.mu.Unlock()
	if stale {
		return
	}

	if err := p.Open(ctx, src); err != nil {
		log.Printf("player: 自动续播打开音源失败: %v", err)
		return
	}
	keep = true
	if p.startPlayback != nil {
		p.startPlayback()
	} else {
		p.Play()
	}
}

// resolveNext 是「是否续播、取哪个源」的决策：取不到、队列到头或出错
// 都返回 ok=false，由调用方决定只记日志。ctx 已取消时不调用 next。
func resolveNext(ctx context.Context, next NextFunc) (Source, bool, error) {
	if next == nil {
		return Source{}, false, nil
	}
	if err := ctx.Err(); err != nil {
		return Source{}, false, err
	}
	src, ok, err := next(ctx)
	if err != nil {
		return Source{}, false, err
	}
	if !ok {
		return Source{}, false, nil
	}
	if len(sourceURLs(src)) == 0 {
		return Source{}, false, errSourceEmpty
	}
	return src, true, nil
}

// sourceURLs 按主→备顺序列出可用 URL，跳过空串。
func sourceURLs(src Source) []string {
	urls := make([]string, 0, 1+len(src.Backup))
	if src.URL != "" {
		urls = append(urls, src.URL)
	}
	for _, u := range src.Backup {
		if u != "" {
			urls = append(urls, u)
		}
	}
	return urls
}

// sourceKey 是 Preload/Open 的匹配键：URL 集合 + 排序后的 header。
// header 值可能是凭证，只在内存里比较，绝不打日志。
func sourceKey(src Source) string {
	var b strings.Builder
	b.WriteString(src.URL)
	for _, u := range src.Backup {
		b.WriteString("\x00")
		b.WriteString(u)
	}
	keys := make([]string, 0, len(src.Headers))
	for k := range src.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteString("\x00")
		b.WriteString(k)
		b.WriteString("\x01")
		b.WriteString(src.Headers[k])
	}
	return b.String()
}

// download 用带自定义 header 的 GET 下载完整音源，供「服务端不支持
// Range」的退回路径使用。错误绝不写完整 URL、签名 query 或 token
// （契约 §0 凭证纪律）。
func download(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, errOpenRequest
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errOpenFailed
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
		return nil, errOpenRead
	}
	return data, nil
}

// 以下方法把 MyGo audio.Player 的能力透传出去。没有打开音源时，控制类
// 方法静默无操作，查询类返回零值——不伪造成功。

func (p *Player) Play() {
	p.finishCrossfade()
	p.mu.Lock()
	inner := p.inner
	if inner == nil {
		p.mu.Unlock()
		return
	}
	if !p.fade {
		// 快速路径也要取消在途暂停淡出：否则暂停 goroutine 会在 Play 之后
		// 把同一个 inner 又 Pause 掉（如在暂停淡出中关闭淡变再点播放）。
		p.fadeGen++
		p.pausePending = false
		p.mu.Unlock()
		inner.Play()
		p.setAwake(true)
		return
	}
	p.fadeGen++
	gen := p.fadeGen
	target := p.volume
	dur := p.fadeDur
	curve := p.fadeCurve
	gd := p.gaind
	p.pausePending = false
	p.mu.Unlock()
	setEffectiveVolume(inner, gd, 0)
	inner.Play()
	p.setAwake(true)
	go p.rampFade(inner, gen, target, dur, curve, true)
}

func (p *Player) Pause() {
	p.finishCrossfade()
	p.mu.Lock()
	inner := p.inner
	if inner == nil {
		p.mu.Unlock()
		return
	}
	if !p.fade {
		p.mu.Unlock()
		inner.Pause()
		p.setAwake(false)
		return
	}
	p.fadeGen++
	gen := p.fadeGen
	target := p.volume
	dur := p.fadeDur
	if dur > pauseFadeCap {
		dur = pauseFadeCap
	}
	curve := p.fadeCurve
	p.pausePending = true
	p.mu.Unlock()
	// 用户已请求暂停：立刻释放防休眠（不必等淡出结束）。
	p.setAwake(false)
	go func() {
		p.rampFade(inner, gen, target, dur, curve, false)
		// 暂停意图独立于 fadeGen：淡出期间 SetVolume/SetCrossfade 会改 fadeGen，
		// 但用户要的暂停仍必须落地；Play 会清 pausePending 来取消它。
		p.mu.Lock()
		shouldPause := p.pausePending && p.inner == inner
		if shouldPause {
			p.pausePending = false
		}
		p.mu.Unlock()
		if shouldPause {
			inner.Pause()
		}
	}()
}

// gainOf 读取当前音源的软件增益解码器（调用方需自行持锁或接受 nil）。
// 这里独立成函数只是为了让 Play 在解锁前少写一行。
func (p *Player) gainOf() *gainDecoder {
	p.mu.Lock()
	gd := p.gaind
	p.mu.Unlock()
	return gd
}

// rampFade 用给定曲线把 inner 的有效音量从 0 抬到 target（fadeIn）或从
// target 压到 0（fadeOut），跨 dur。被 SetVolume/SetCrossfade/切歌/再次
// 开关打断（fadeGen 变了）就停下。注意：读 gd 时持锁，sleep 不持锁。
func (p *Player) rampFade(inner *mygoaudio.Player, gen uint64, target float64, dur time.Duration, curve FadeCurve, fadeIn bool) {
	if dur <= 0 {
		// 无时长：直接落到端点（fadeIn 到 target，fadeOut 到 0）。
		if fadeIn {
			setEffectiveVolume(inner, p.gainOf(), target)
		} else {
			setEffectiveVolume(inner, p.gainOf(), 0)
		}
		return
	}
	steps := int(dur / fadeTick)
	if steps < 1 {
		steps = 1
	}
	for i := 1; i <= steps; i++ {
		p.mu.Lock()
		ok := p.fadeGen == gen && p.inner == inner
		gd := p.gaind
		p.mu.Unlock()
		if !ok {
			return
		}
		t := float64(i) / float64(steps)
		var g float64
		if fadeIn {
			g = fadeGain(curve, t)
		} else {
			g = fadeOutGain(curve, t)
		}
		setEffectiveVolume(inner, gd, target*g)
		time.Sleep(fadeTick)
	}
}

// setEffectiveVolume 施加有效音量 v：原生音量封顶 1，超出部分交给软件增益层
// （见 gain.go 的 splitVolume）。gd 为当前音源的增益解码器，可为 nil。
func setEffectiveVolume(inner *mygoaudio.Player, gd *gainDecoder, v float64) {
	native, boost := splitVolume(v)
	inner.SetVolume(native)
	if gd != nil {
		gd.setGain(boost)
	}
}

// SetFade 开关切歌淡入淡出；关闭时把音量恢复为当前设定值。开关只影响
// Enabled，保留已设置的时长/曲线。
func (p *Player) SetFade(on bool) {
	if !on {
		p.finishCrossfade()
	}
	p.mu.Lock()
	p.fade = on
	p.xfade.Enabled = on
	p.fadeGen++
	inner := p.inner
	vol := p.volume
	gd := p.gaind
	p.mu.Unlock()
	if !on {
		p.dropPrepared()
	}
	if inner != nil {
		setEffectiveVolume(inner, gd, vol)
	}
}

// SetCrossfade 设置完整淡变参数（开关 / 时长 / 曲线）。设置记忆在 Player 上，
// 下次 Play 起作用的淡入与 Pause 的淡出都采用它；关闭时把音量恢复为当前值。
func (p *Player) SetCrossfade(s CrossfadeSettings) {
	s = s.normalized()
	p.finishCrossfade()
	p.mu.Lock()
	p.xfade = s
	p.fade = s.Enabled
	p.fadeDur = s.Duration
	p.fadeCurve = s.Curve
	p.fadeGen++
	inner := p.inner
	vol := p.volume
	gd := p.gaind
	p.mu.Unlock()
	if !s.Enabled {
		p.dropPrepared()
	}
	if inner != nil {
		setEffectiveVolume(inner, gd, vol)
	}
}

// Crossfading 报告是否正处于双轨交叠淡变中（旧轨尚未关闭）。
func (p *Player) Crossfading() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.crossfadeOut != nil
}

// Crossfade 返回当前淡变设置。
func (p *Player) Crossfade() CrossfadeSettings {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.xfade
}

func (p *Player) Stop() {
	p.finishCrossfade()
	p.mu.Lock()
	p.pausePending = false
	inner := p.inner
	p.mu.Unlock()
	if inner != nil {
		inner.Stop()
	}
	p.setAwake(false)
}

func (p *Player) Playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inner != nil && p.inner.Playing()
}

func (p *Player) SetVolume(v float64) {
	if math.IsNaN(v) {
		return
	}
	if v < 0 {
		v = 0
	}
	if v > maxVolumeBoost {
		v = maxVolumeBoost
	}
	p.finishCrossfade()
	p.mu.Lock()
	p.volume = v
	p.fadeGen++ // 用户改音量时取消在途淡入淡出，避免被渐变覆盖
	inner := p.inner
	gd := p.gaind
	p.mu.Unlock()
	if inner != nil {
		setEffectiveVolume(inner, gd, v)
	}
}

func (p *Player) Volume() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.volume
}

// SetOutputMute 静音/恢复本机输出。静音发生在 gainDecoder 出口，不改变
// Player.Volume，也不影响解码与 PCM tap（AirPlay 投放用）。
func (p *Player) SetOutputMute(on bool) {
	p.mu.Lock()
	p.mute = on
	gd := p.gaind
	p.mu.Unlock()
	gd.setMute(on)
}

// OutputMuted 报告本机输出是否被 SetOutputMute 静音。
func (p *Player) OutputMuted() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mute
}

// SetSpeed 设置播放倍速（1=原速）。无效值（<=0 或 Inf）忽略，上限
// maxPlaybackSpeed 与 MyGo 一致；是否保持音高交给 SetPreservesPitch。
// 变化立即作用于当前音源，并在切歌（adoptInner）时重新应用。
func (p *Player) SetSpeed(v float64) {
	if !(v > 0) || math.IsInf(v, 0) {
		return
	}
	if v > maxPlaybackSpeed {
		v = maxPlaybackSpeed
	}
	p.mu.Lock()
	p.speed = v
	inner := p.inner
	p.mu.Unlock()
	if inner != nil {
		inner.SetSpeed(v)
	}
}

// Speed 返回当前倍速（默认 1）。
func (p *Player) Speed() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.speed
}

// SetPreservesPitch 设置变速时是否保持音高（默认 false，与 MyGo/HTML 一致：
// false 变速变调，true 时间伸缩保调）。变化立即作用于当前音源并在切歌时重应用。
func (p *Player) SetPreservesPitch(on bool) {
	p.mu.Lock()
	p.preservesPitch = on
	inner := p.inner
	p.mu.Unlock()
	if inner != nil {
		inner.SetPreservesPitch(on)
	}
}

// PreservesPitch 报告变速是否保持音高。
func (p *Player) PreservesPitch() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.preservesPitch
}

// SetTrackEndHook 注入「曲目自然播完」回调（跨曲稳定，nil 清除）。回调在
// MyGo 的 OnEnd goroutine 上执行，实现方不要持锁做重活。
func (p *Player) SetTrackEndHook(fn func()) {
	p.mu.Lock()
	p.trackEndHook = fn
	p.mu.Unlock()
}

// SetLoopRange 设置 A-B 循环：在 [start, end] 间无缝循环。end<=start 视为
// 非法；end<=0 表示循环到曲末（需已知时长）。超出时长的 end 会被钳到时长。
// 成功设到当前音源返回 true。切歌与自然播完会用 ClearLoop 的语义重置。
func (p *Player) SetLoopRange(start, end time.Duration) bool {
	if start < 0 {
		return false
	}
	p.mu.Lock()
	inner := p.inner
	p.mu.Unlock()
	var dur time.Duration
	if inner != nil {
		dur = inner.Duration()
	}
	if end <= 0 {
		if dur <= 0 {
			return false
		}
		end = dur
	}
	if dur > 0 && end > dur {
		end = dur
	}
	if end <= start {
		return false
	}
	p.mu.Lock()
	p.loopStart, p.loopEnd, p.loopOn = start, end, true
	p.mu.Unlock()
	if inner != nil {
		inner.SetLoopRange(start, end)
	}
	return true
}

// ClearLoop 清除 A-B 循环，恢复整首播放。
func (p *Player) ClearLoop() {
	p.mu.Lock()
	p.loopStart, p.loopEnd, p.loopOn = 0, 0, false
	inner := p.inner
	p.mu.Unlock()
	if inner != nil {
		inner.SetLoop(false)
	}
}

// LoopRange 返回当前 A-B 循环区间；active=false 时 start/end 为 0。
func (p *Player) LoopRange() (start, end time.Duration, active bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.loopOn {
		return 0, 0, false
	}
	return p.loopStart, p.loopEnd, true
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

// Close 停止并释放当前音源，同时取消在途的自动续播。Player 本身可继续
// Open 新音源。
func (p *Player) Close() {
	p.mu.Lock()
	inner := p.inner
	fo := p.crossfadeOut
	p.crossfadeOut = nil
	pt := p.crossfadePending
	p.crossfadePending = nil
	p.inner = nil
	p.tap = nil
	p.eqd = nil
	p.gaind = nil
	p.normd = nil
	p.impd = nil
	p.pausePending = false
	p.gen++     // 让在途/过期的续播判定失效
	p.openSeq++ // 让在途 Open 不能在本对象关闭后再 adopt
	p.fadeGen++
	p.loopStart, p.loopEnd, p.loopOn = 0, 0, false
	if p.advanceCancel != nil {
		p.advanceCancel()
		p.advanceCancel = nil
	}
	p.mu.Unlock()
	if inner != nil {
		inner.Close()
	}
	if fo != nil {
		fo.inner.Close()
	}
	pt.close()
	p.setAwake(false) // 关闭/退出：释放防休眠
}

// Source 返回当前音源（可能为零值）。
func (p *Player) Source() Source {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.source
}

// HasSource 报告当前是否已打开音源（Open 成功后为 true，Close 后为 false）。
// 播放栏据此判断「恢复出来的曲目」是否只停在 UI 状态、播放器尚未装载音源：
// 这种情况下直接调用 Play() 是静默无操作（见 Play 对 inner==nil 的处理），
// 必须先走一次取址 + Open 才能出声。
func (p *Player) HasSource() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inner != nil
}
