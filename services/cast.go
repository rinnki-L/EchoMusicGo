package services

// 投屏编排（services → cast + player/api 之上的取址）。把 SSDP 发现、设备描述
// 解析、DLNA 会话与本地播放器解耦：UI 只通过 CastSnapshot 读状态、通过少量
// 方法发起动作；真正的网络闭环（发现/装载/SOAP/轮询）在本层后台运行。
//
// 设计要点：
//   - 所有会阻塞的 SOAP/解析动作都在单一 worker goroutine 里串行执行，UI 线程
//     调用的 Play/Pause/Seek/SetVolume/Connect 只入队，绝不阻塞帧。
//   - Status/Position 等读快照，UI 每帧读都廉价。
//   - 设备只有描述确认有 AVTransport 才列进可投放列表（与 echo-upnp 一致）。
//
// AirPlay 不做：见 cast 包注释——需要 FairPlay/配对/加密 RTSP/ALAC/时间同步，
// 纯 Go 无法在本 track 内忠实实现，不伪造能力。

import (
	"context"
	"errors"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"probe/cast"
	"probe/domain"
	"probe/player"
)

// CastResolveFunc 把歌曲解析成可播放音源（PlaybackService.Resolve 的适配面）。
type CastResolveFunc func(ctx context.Context, song domain.SearchSong) (player.Source, error)

// CastDevice 是界面可见的一台投放设备。
type CastDevice struct {
	ID        string
	Name      string
	Detail    string
	Protocol  string // 固定 "DLNA"
	Available bool   // 描述已确认 AVTransport
	Resolving bool   // 描述抓取中
}

// CastSnapshot 是投屏状态的一次性只读快照。
type CastSnapshot struct {
	Searching  bool
	Err        string
	Devices    []CastDevice
	Active     bool
	Connecting bool
	DeviceName string
	Playing    bool
	Position   time.Duration
	Duration   time.Duration
	Volume     float64 // -1 表示未知
	HasMedia   bool
}

type knownDevice struct {
	identity string
	location string
	name     string
	detail   string
	address  string
	av       bool
	fetching bool
	fetched  bool
	failed   bool
}

type castCmd struct {
	kind  string
	id    string
	song  *domain.SearchSong
	src   cast.Source
	media cast.Media
	pos   time.Duration
	vol   float64
	done  chan error
}

// CastService 是投屏编排入口。零值不可用，须用 NewCast 构造。
type CastService struct {
	resolve CastResolveFunc

	discovery *cast.Discovery
	relay     *cast.Relay
	cmds      chan castCmd
	closedCh  chan struct{}

	mu         sync.Mutex
	known      map[string]*knownDevice
	order      []string
	devices    map[string]*cast.Device
	cur        *cast.Session
	active     bool
	connecting bool
	err        string
	deviceName string
	playing    bool
	position   time.Duration
	duration   time.Duration
	volume     float64
	hasMedia   bool

	onEnded func()

	// curSong 是当前投放曲目（源过期时据此重新取址+装载）。仅在 worker 内读写。
	curSong *domain.SearchSong

	// 音量去抖：连续的 SetVolume 在 60ms 内合并成一次下发（避免拖动滑杆
	// 时把每帧都发成一次 SOAP）。volTimer 到点由 flushVolume 入队一次。
	volTimer     *time.Timer
	volPending   float64
	volScheduled bool

	closeOnce sync.Once
}

// NewCast 构造投屏服务；resolve 负责把歌曲映射成音源。
func NewCast(resolve CastResolveFunc) *CastService {
	c := &CastService{
		resolve:   resolve,
		discovery: cast.NewDiscovery(),
		relay:     cast.NewRelay(),
		cmds:      make(chan castCmd, 8),
		closedCh:  make(chan struct{}),
		known:     make(map[string]*knownDevice),
		volume:    -1,
	}
	c.discovery.SetOnChange(c.syncCandidates)
	go c.run()
	return c
}

// SetOnEnded 设置「投放曲目自然播完」回调（由接线层接到队列续播）。
func (c *CastService) SetOnEnded(fn func()) {
	c.mu.Lock()
	c.onEnded = fn
	c.mu.Unlock()
}

// Refresh 启动/刷新 SSDP 搜索。
func (c *CastService) Refresh() {
	if c == nil {
		return
	}
	if err := c.discovery.Start(); err != nil {
		c.mu.Lock()
		c.err = "无法开始搜索：" + briefCastErr(err)
		c.mu.Unlock()
		return
	}
	c.mu.Lock()
	c.err = ""
	c.mu.Unlock()
	c.discovery.Refresh()
	c.syncCandidates()
}

// StopDiscovery 停止搜索并清空设备列表（面板关闭且未投放时调用）。
func (c *CastService) StopDiscovery() {
	if c == nil {
		return
	}
	c.discovery.Stop()
	c.mu.Lock()
	c.known = make(map[string]*knownDevice)
	c.order = nil
	c.mu.Unlock()
}

// Snapshot 返回当前状态快照。
func (c *CastService) Snapshot() CastSnapshot {
	if c == nil {
		return CastSnapshot{Volume: -1}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := CastSnapshot{
		Err:        c.err,
		Active:     c.active,
		Connecting: c.connecting,
		DeviceName: c.deviceName,
		Playing:    c.playing,
		Position:   c.position,
		Duration:   c.duration,
		Volume:     c.volume,
		HasMedia:   c.hasMedia,
	}
	searching := c.discovery.Running()
	avail := 0
	devices := make([]CastDevice, 0, len(c.order))
	for _, id := range c.order {
		k := c.known[id]
		if k == nil {
			continue
		}
		if k.av {
			avail++
		} else if k.failed || !k.fetching {
			continue // 没有 AVTransport 或抓取失败：不列入可投放
		}
		devices = append(devices, CastDevice{
			ID: k.identity, Name: k.displayName(), Detail: k.detail,
			Protocol: "DLNA", Available: k.av, Resolving: k.fetching,
		})
	}
	s.Devices = devices
	s.Searching = searching && avail == 0 && !c.active
	return s
}

// Active 报告是否已连接投放设备。
func (c *CastService) Active() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active
}

// HasMedia 报告投放会话是否已装载曲目。
func (c *CastService) HasMedia() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hasMedia
}

// Playing 报告投放是否在播放。
func (c *CastService) Playing() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.playing
}

// Position 返回投放进度。
func (c *CastService) Position() time.Duration {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.position
}

// Duration 返回投放曲目时长。
func (c *CastService) Duration() time.Duration {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.duration
}

// Connect 连接到设备 id；song 非 nil 时连接成功后装载并播放它。
func (c *CastService) Connect(id string, song *domain.SearchSong) {
	if c == nil {
		return
	}
	c.enqueue(castCmd{kind: "connect", id: id, song: song})
}

// Disconnect 断开投放并回到本机输出。
func (c *CastService) Disconnect() {
	if c == nil {
		return
	}
	c.enqueue(castCmd{kind: "disconnect"})
}

// PlaySong 在已连接的投放设备上装载并播放一首歌（阻塞，供取址 goroutine 调用）。
func (c *CastService) PlaySong(ctx context.Context, song domain.SearchSong) error {
	if c == nil || c.resolve == nil {
		return errors.New("services: 投屏未就绪")
	}
	src, err := c.resolve(ctx, song)
	if err != nil {
		return err
	}
	cs, ok := toCastSource(src)
	if !ok {
		return errors.New("services: 音源没有可用地址")
	}
	done := make(chan error, 1)
	c.enqueue(castCmd{kind: "load", src: cs, media: mediaFromSong(song), song: &song, done: done})
	select {
	case err := <-done:
		return err
	case <-c.closedCh:
		return errors.New("services: 投屏已关闭")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Play 恢复投放播放。
func (c *CastService) Play() {
	if c == nil {
		return
	}
	c.enqueue(castCmd{kind: "play"})
}

// Pause 暂停投放。
func (c *CastService) Pause() {
	if c == nil {
		return
	}
	c.enqueue(castCmd{kind: "pause"})
}

// Stop 停止投放并释放中转（保留连接）。
func (c *CastService) Stop() {
	if c == nil {
		return
	}
	c.enqueue(castCmd{kind: "stop"})
}

// Seek 投放定位。
func (c *CastService) Seek(pos time.Duration) {
	if c == nil {
		return
	}
	c.enqueue(castCmd{kind: "seek", pos: pos})
}

// SetVolume 设置投放设备音量（0..1）。连续调用在 60ms 内合并为一次下发。
func (c *CastService) SetVolume(v float64) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.volPending = v
	if !c.volScheduled {
		c.volScheduled = true
		c.volTimer = time.AfterFunc(60*time.Millisecond, c.flushVolume)
	}
	c.mu.Unlock()
}

// flushVolume 把去抖窗口内最后一个音量值入队一次。
func (c *CastService) flushVolume() {
	c.mu.Lock()
	v := c.volPending
	c.volScheduled = false
	c.volTimer = nil
	c.mu.Unlock()
	c.enqueue(castCmd{kind: "volume", vol: v})
}

// Close 关闭投屏服务。
func (c *CastService) Close() {
	if c == nil {
		return
	}
	c.closeOnce.Do(func() {
		close(c.closedCh)
		c.discovery.Stop()
		c.mu.Lock()
		sess := c.cur
		c.cur = nil
		c.active = false
		c.curSong = nil
		if c.volTimer != nil {
			c.volTimer.Stop()
			c.volTimer = nil
		}
		c.mu.Unlock()
		if sess != nil {
			sess.Close()
		}
		c.relay.Close()
	})
}

func (c *CastService) enqueue(cmd castCmd) {
	select {
	case c.cmds <- cmd:
	case <-c.closedCh:
		if cmd.done != nil {
			cmd.done <- errors.New("services: 投屏已关闭")
		}
	}
}

func (c *CastService) run() {
	for {
		select {
		case <-c.closedCh:
			return
		case cmd := <-c.cmds:
			var err error
			switch cmd.kind {
			case "connect":
				err = c.doConnect(cmd)
			case "disconnect":
				err = c.doDisconnect()
			case "load":
				err = c.doLoad(cmd)
			case "reload":
				err = c.doReload()
			case "play":
				err = c.sessionCall(func(s *cast.Session) error { return s.Play(context.Background()) })
			case "pause":
				err = c.sessionCall(func(s *cast.Session) error { return s.Pause(context.Background()) })
			case "stop":
				err = c.sessionCall(func(s *cast.Session) error { return s.Stop(context.Background()) })
			case "seek":
				err = c.sessionCall(func(s *cast.Session) error { return s.Seek(context.Background(), cmd.pos) })
			case "volume":
				v := cmd.vol * 100
				err = c.sessionCall(func(s *cast.Session) error { return s.SetVolume(context.Background(), v) })
			}
			if err != nil {
				c.setErr(briefCastErr(err))
			}
			if cmd.done != nil {
				cmd.done <- err
			}
		}
	}
}

func (c *CastService) sessionCall(fn func(*cast.Session) error) error {
	c.mu.Lock()
	sess := c.cur
	c.mu.Unlock()
	if sess == nil {
		return cast.ErrNotConnected
	}
	return fn(sess)
}

func (c *CastService) doConnect(cmd castCmd) error {
	c.mu.Lock()
	k := c.known[cmd.id]
	c.connecting = true
	c.err = ""
	c.mu.Unlock()
	if k == nil {
		c.mu.Lock()
		c.connecting = false
		c.mu.Unlock()
		return errors.New("设备已不可用")
	}

	// Ensure the description is resolved (it may still be fetching).
	dev := c.ensureDevice(k)
	if dev == nil {
		c.mu.Lock()
		c.connecting = false
		c.mu.Unlock()
		return cast.ErrNoAVTransport
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// Tear down any existing session first.
	c.teardownSession()

	if err := c.relay.Start(k.address); err != nil {
		c.mu.Lock()
		c.connecting = false
		c.mu.Unlock()
		return err
	}
	sess, err := cast.NewSession(dev, c.relay)
	if err != nil {
		c.mu.Lock()
		c.connecting = false
		c.mu.Unlock()
		return err
	}
	sess.SetOnState(c.applyStatus)
	sess.SetOnEnded(c.fireEnded)
	// 源过期（relay 上游 401/403/410）：重新取址+装载当前曲（worker 内串行）。
	sess.SetOnSourceExpired(func() { c.enqueue(castCmd{kind: "reload"}) })
	vol, _ := sess.ReadVolume(ctx)
	// 连接时 best-effort 取一次设备支持的协议（失败不影响播放）。
	sess.FetchProtocolInfo(ctx)

	c.mu.Lock()
	c.cur = sess
	c.active = true
	c.connecting = false
	c.deviceName = k.displayName()
	c.volume = vol
	c.playing = false
	c.hasMedia = false
	c.position = 0
	c.duration = 0
	c.curSong = nil
	c.mu.Unlock()

	if cmd.song != nil && c.resolve != nil {
		src, rerr := c.resolve(ctx, *cmd.song)
		if rerr != nil {
			c.setErr(briefCastErr(rerr))
			return nil
		}
		cs, ok := toCastSource(src)
		if !ok {
			c.setErr("音源没有可用地址")
			return nil
		}
		if lerr := sess.Load(ctx, mediaFromSong(*cmd.song), cs); lerr != nil {
			c.setErr(briefCastErr(lerr))
			return nil
		}
		// 记录当前曲，供源过期时重载。
		songCopy := *cmd.song
		c.mu.Lock()
		c.curSong = &songCopy
		c.mu.Unlock()
		if perr := sess.Play(ctx); perr != nil {
			c.setErr(briefCastErr(perr))
		}
	}
	return nil
}

func (c *CastService) doDisconnect() error {
	c.mu.Lock()
	sess := c.cur
	c.cur = nil
	c.active = false
	c.connecting = false
	c.playing = false
	c.hasMedia = false
	c.position = 0
	c.duration = 0
	c.deviceName = ""
	c.curSong = nil
	c.mu.Unlock()
	if sess != nil {
		sess.Close()
	}
	c.relay.Close()
	return nil
}

func (c *CastService) doLoad(cmd castCmd) error {
	c.mu.Lock()
	sess := c.cur
	c.mu.Unlock()
	if sess == nil {
		return cast.ErrNotConnected
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := sess.Load(ctx, cmd.media, cmd.src); err != nil {
		return err
	}
	if cmd.song != nil {
		songCopy := *cmd.song
		c.mu.Lock()
		c.curSong = &songCopy
		c.mu.Unlock()
	}
	return sess.Play(ctx)
}

// doReload 在源过期后按当前曲重新取址并装载播放（worker 内串行执行）。
func (c *CastService) doReload() error {
	c.mu.Lock()
	sess := c.cur
	song := c.curSong
	c.mu.Unlock()
	if sess == nil || song == nil || c.resolve == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	src, err := c.resolve(ctx, *song)
	if err != nil {
		return err
	}
	cs, ok := toCastSource(src)
	if !ok {
		return errors.New("services: 音源没有可用地址")
	}
	if err := sess.Load(ctx, mediaFromSong(*song), cs); err != nil {
		return err
	}
	return sess.Play(ctx)
}

func (c *CastService) teardownSession() {
	c.mu.Lock()
	sess := c.cur
	c.cur = nil
	c.mu.Unlock()
	if sess != nil {
		sess.Close()
	}
	c.relay.Close()
}

func (c *CastService) applyStatus(st cast.Status) {
	c.mu.Lock()
	c.playing = st.Playing
	c.position = st.Position
	if st.Duration > 0 {
		c.duration = st.Duration
	}
	if st.Volume >= 0 {
		c.volume = st.Volume
	}
	c.hasMedia = st.Loaded
	c.mu.Unlock()
}

// fireEnded 由 Session 的轮询 goroutine 调用（曲目自然播完）。必须异步派发：
// onEnded 一般会调 PlaySong 等阻塞在 worker 上的动作，而 worker 侧清理会话时
// 又要等轮询 goroutine 退出（Session.Close 等 pollDone）。若在此同步调用
// onEnded，就形成「worker 等轮询退出、轮询同步 onEnded 再等 worker」的死锁，
// 表现为自然播完的同一刻断开投屏会永久卡住。这里只把回调丢到独立 goroutine，
// 轮询 goroutine 立刻返回。
func (c *CastService) fireEnded() {
	c.mu.Lock()
	fn := c.onEnded
	c.mu.Unlock()
	if fn != nil {
		go fn()
	}
}

func (c *CastService) setErr(msg string) {
	c.mu.Lock()
	c.err = msg
	c.mu.Unlock()
}

// ensureDevice returns a parsed *cast.Device for k, fetching synchronously if the
// background fetch has not produced one yet.
func (c *CastService) ensureDevice(k *knownDevice) *cast.Device {
	c.mu.Lock()
	if d, ok := c.devices[k.identity]; ok {
		c.mu.Unlock()
		return d
	}
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	d, err := cast.LoadDevice(ctx, k.location)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil || d.AVTransport() == nil {
		k.failed = true
		return nil
	}
	k.av = true
	k.name = d.FriendlyName
	k.detail = deviceDetail(d)
	if c.devices == nil {
		c.devices = make(map[string]*cast.Device)
	}
	c.devices[k.identity] = d
	return d
}

// syncCandidates reconciles the SSDP candidate list into knownDevice entries and
// kicks description fetches for new/changed locations.
func (c *CastService) syncCandidates() {
	c.reconcile(c.discovery.Candidates())
}

// reconcile is the testable core of syncCandidates: fold a candidate snapshot
// into the known-device map, starting a background description fetch for each
// new or moved location.
func (c *CastService) reconcile(cands []cast.Candidate) {
	for _, cand := range cands {
		var fetch bool
		var loc string
		c.mu.Lock()
		k := c.known[cand.Identity]
		if k == nil {
			k = &knownDevice{identity: cand.Identity}
			c.known[cand.Identity] = k
			c.order = append(c.order, cand.Identity)
		}
		if k.location != cand.Location {
			k.location = cand.Location
			k.fetched = false
		}
		loc = k.location
		if !k.fetching && !k.fetched {
			k.fetching = true
			fetch = true
		}
		c.mu.Unlock()
		if fetch {
			go c.fetchDevice(k, loc)
		}
	}
}

func (c *CastService) fetchDevice(k *knownDevice, location string) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	dev, err := cast.LoadDevice(ctx, location)
	c.mu.Lock()
	k.fetching = false
	k.fetched = true
	if err != nil {
		k.failed = true
		c.mu.Unlock()
		return
	}
	k.address = hostOf(location)
	if dev.AVTransport() == nil {
		k.failed = true
		c.mu.Unlock()
		return
	}
	k.av = true
	if dev.FriendlyName != "" {
		k.name = dev.FriendlyName
	}
	k.detail = deviceDetail(dev)
	if c.devices == nil {
		c.devices = make(map[string]*cast.Device)
	}
	c.devices[k.identity] = dev
	c.mu.Unlock()
}

// devices caches parsed descriptions by identity.
func (k *knownDevice) displayName() string {
	if k.name != "" {
		return k.name
	}
	if k.address != "" {
		return k.address
	}
	if k.location != "" {
		if u, err := url.Parse(k.location); err == nil && u.Host != "" {
			return u.Hostname()
		}
	}
	return "投放设备"
}

func deviceDetail(d *cast.Device) string {
	var parts []string
	if d.Manufacturer != "" {
		parts = append(parts, d.Manufacturer)
	}
	if d.ModelName != "" {
		parts = append(parts, d.ModelName)
	}
	sort.Strings(parts)
	return strings.Join(parts, " · ")
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Hostname()
	}
	return ""
}

func briefCastErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	// Never surface URLs/queries: keep to a short reason.
	if i := strings.Index(msg, "http"); i >= 0 {
		msg = msg[:i]
	}
	msg = strings.TrimSpace(msg)
	if len(msg) > 120 {
		msg = msg[:120]
	}
	return msg
}

func toCastSource(src player.Source) (cast.Source, bool) {
	u := src.URL
	if u == "" && len(src.Backup) > 0 {
		u = src.Backup[0]
	}
	if u == "" {
		return cast.Source{}, false
	}
	return cast.Source{URL: u, Headers: src.Headers}, true
}

func mediaFromSong(song domain.SearchSong) cast.Media {
	var d time.Duration
	if song.DurationMS != nil {
		d = time.Duration(*song.DurationMS) * time.Millisecond
	}
	album := ""
	if song.AlbumTitle != nil {
		album = *song.AlbumTitle
	}
	return cast.Media{
		Title:    song.Title,
		Artist:   joinArtists(song),
		Album:    album,
		CoverURL: song.CoverURL,
		Duration: d,
	}
}

func joinArtists(song domain.SearchSong) string {
	names := make([]string, 0, len(song.Artists))
	for _, a := range song.Artists {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	return strings.Join(names, "、")
}
