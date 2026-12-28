package ui

// 弹幕层与弹幕面板（W5）。
//
// 协议侧见 services.BarrageService（歌曲 song_barrage* / MV video_barrage*）。
// 交互对齐上游 modules/EchoMusic/Details/BarrageLayer.qml、BarragePanel.qml、
// BarrageController.cpp：4 条轨道、稀疏/适中/密集、顶部/上半屏/全屏、
// 透明度/字号/速度、发送成功只提示「以平台审核为准」。默认关闭（偏好见
// store.Preferences.Barrage*），避免遮挡歌词与 MV。
//
// UI 不依赖网络：读取/发送函数全部由 ShellDeps 注入；nil 时显示未接入。

import (
	"context"
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

const (
	barrageModeSong = iota
	barrageModeMV
	barrageLanes    = 4
	barrageMaxRunes = 100
	// barrageDedupWindow 是同一 user_id+文本的近期上屏抑制窗口（对齐上游
	// BarrageController 的去重口径）：池翻页回绕后同一条内容不会紧接着重复出现。
	barrageDedupWindow = 20 * time.Second
)

// BarragePrefs 是弹幕偏好的 UI 视图（与 store.Preferences 的 Barrage* 字段一一对应）。
type BarragePrefs struct {
	SongEnabled bool
	MVEnabled   bool
	Opacity     int
	Speed       float64
	FontSize    int
	Density     int
	Area        int
}

// BarrageItem 是一条可上屏弹幕。
type BarrageItem struct {
	Content string
	UserID  string
	Mine    bool
}

// BarrageData 是弹幕池的一页。
type BarrageData struct {
	ResourceID string
	Total      uint64
	Comments   []BarrageItem
}

// shellBarrage 收纳 Shell 的弹幕状态（匿名字段嵌入，s.barrageXxx 访问）。
type shellBarrage struct {
	barrageEnabled   bool
	barrageMVEnabled bool
	barrageOpacity   int
	barrageSpeed     float64
	barrageFontSize  int
	barrageDensity   int
	barrageArea      int

	barragePanel     bool
	barragePanelMode int

	barrageDraft     string
	barrageBusy      bool
	barrageStatus    string
	barrageStatusErr bool

	barrageScope  string
	barrageState  searchState
	barrageErr    string
	barrageGen    uint64
	barragePool   []BarrageItem
	barrageCursor int
	barrageNext   time.Time

	barrageFlights    []barrageFlight
	barragePendingOwn []BarrageItem
	barrageLane       int

	// barrageRecent 记录近期已上屏的 user_id+文本键（含本人发送），用于池翻页去重。
	barrageRecent map[string]time.Time
}

// barrageFlight 是一条正在飞过的弹幕。
type barrageFlight struct {
	Text     string
	Lane     int
	Started  time.Time
	Duration time.Duration
	Width    float32
	Speed    float64
	Own      bool
}

// barrageInterval 对齐 BarrageLayer.qml:58-63 的密度间隔。
func barrageInterval(density int) time.Duration {
	switch density {
	case 1:
		return 4500 * time.Millisecond
	case 3:
		return 1400 * time.Millisecond
	default:
		return 2800 * time.Millisecond
	}
}

// barrageTravel 对齐 BarrageLayer.qml:106：以 100px/s × speed 跑完
// (屏宽 + 文本宽)。
func barrageTravel(width, textWidth float32, speed float64) time.Duration {
	if speed <= 0 {
		speed = 1
	}
	return time.Duration(float64(width+textWidth) / (100 * speed) * float64(time.Second))
}

// barrageFlightX 返回当前横向位置：从右边缘向左飞。
func barrageFlightX(f barrageFlight, now time.Time, width float32) float32 {
	elapsed := now.Sub(f.Started)
	if elapsed < 0 {
		elapsed = 0
	}
	return width - float32(elapsed.Seconds()*100*f.Speed)
}

// barrageLaneY 返回第 lane 条的纵向位置（4 轨均分显示区域）。
func barrageLaneY(lane int, rect ui.Rect, fontSize int, area int) float32 {
	laneH := (rect.H*float32(barrageAreaClamp(area))/100 - 32) / float32(barrageLanes)
	if minH := float32(fontSize) * 1.4; laneH < minH {
		laneH = minH
	}
	return rect.Y + 16 + float32(lane%barrageLanes)*laneH
}

func barrageAreaClamp(area int) int {
	switch area {
	case 25, 50, 100:
		return area
	default:
		return 50
	}
}

func barrageOpacityClamp(v int) int {
	if v < 20 {
		return 20
	}
	if v > 100 {
		return 100
	}
	return v
}

func barrageSpeedClamp(v float64) float64 {
	if v != v || v < 0.5 || v > 2 {
		return 1
	}
	return v
}

func barrageFontClamp(v int) int {
	if v < 12 || v > 28 {
		return 16
	}
	return v
}

func barrageDensityClamp(v int) int {
	if v < 1 || v > 3 {
		return 2
	}
	return v
}

// normalizeBarragePrefs 把持久化/接线值收敛到 UI 允许范围。
func normalizeBarragePrefs(p BarragePrefs) BarragePrefs {
	p.Opacity = barrageOpacityClamp(p.Opacity)
	p.Speed = barrageSpeedClamp(p.Speed)
	p.FontSize = barrageFontClamp(p.FontSize)
	p.Density = barrageDensityClamp(p.Density)
	p.Area = barrageAreaClamp(p.Area)
	return p
}

// applyBarragePrefs 应用到 Shell 字段。
func (s *Shell) applyBarragePrefs(p BarragePrefs) {
	p = normalizeBarragePrefs(p)
	s.barrageEnabled = p.SongEnabled
	s.barrageMVEnabled = p.MVEnabled
	s.barrageOpacity = p.Opacity
	s.barrageSpeed = p.Speed
	s.barrageFontSize = p.FontSize
	s.barrageDensity = p.Density
	s.barrageArea = p.Area
}

// currentBarragePrefs 读取当前偏好快照。
func (s *Shell) currentBarragePrefs() BarragePrefs {
	return BarragePrefs{
		SongEnabled: s.barrageEnabled,
		MVEnabled:   s.barrageMVEnabled,
		Opacity:     s.barrageOpacity,
		Speed:       s.barrageSpeed,
		FontSize:    s.barrageFontSize,
		Density:     s.barrageDensity,
		Area:        s.barrageArea,
	}
}

// saveBarragePrefs 落盘；失败只提示，不改变当前界面。
func (s *Shell) saveBarragePrefs() {
	if s.deps.SaveBarrage == nil {
		return
	}
	if err := s.deps.SaveBarrage(s.currentBarragePrefs()); err != nil {
		log.Printf("ui: 保存弹幕设置失败: %v", err)
		s.notice = "保存弹幕设置失败：" + s.briefReason(err)
	}
}

// barrageEnabledFor 返回某模式是否开启。
func (s *Shell) barrageEnabledFor(mode int) bool {
	if mode == barrageModeMV {
		return s.barrageMVEnabled
	}
	return s.barrageEnabled
}

// barrageHashFor 返回当前页面可用的弹幕资源 hash。
func (s *Shell) barrageHashFor(mode int) string {
	if mode == barrageModeMV {
		return strings.TrimSpace(s.mvHash)
	}
	if !s.hasPlaying {
		return ""
	}
	return strings.TrimSpace(s.nowPlaying.Hash)
}

// barrageNameFor 返回发送弹幕时的资源名（尽量给平台可用于展示的名字）。
func (s *Shell) barrageNameFor(mode int) string {
	if mode == barrageModeMV {
		return strings.TrimSpace(s.mvTitle)
	}
	if !s.hasPlaying {
		return ""
	}
	return songTitle(s.nowPlaying)
}

// setBarrageEnabled 切换显示开关并立即落盘；关闭时清空飞行中的弹幕。
func (s *Shell) setBarrageEnabled(mode int, on bool) {
	if mode == barrageModeMV {
		if s.barrageMVEnabled == on {
			return
		}
		s.barrageMVEnabled = on
	} else {
		if s.barrageEnabled == on {
			return
		}
		s.barrageEnabled = on
	}
	if !on {
		s.barrageReset()
	}
	s.saveBarragePrefs()
	s.refresh()
}

// barrageReset 清空当前弹幕池与飞行状态（切歌/关闭时调用）。
func (s *Shell) barrageReset() {
	s.barrageScope = ""
	s.barrageState = stateIdle
	s.barrageErr = ""
	s.barragePool = nil
	s.barrageCursor = 0
	s.barrageFlights = nil
	s.barragePendingOwn = nil
	s.barrageNext = time.Time{}
	s.barrageLane = 0
	s.barrageRecent = nil
	s.barrageGen++
}

// barrageClearFlights 只清空飞行中的弹幕与待飞队列，保留已加载的池子，
// 用于离开播放页/MV 页：回来时同一资源不必重新请求。
func (s *Shell) barrageClearFlights() {
	s.barrageFlights = nil
	s.barragePendingOwn = nil
	s.barrageNext = time.Time{}
}

// barrageRetry 用户显式重新拉取当前资源弹幕；失败态不会在每帧自动重试。
func (s *Shell) barrageRetry(mode int) {
	hash := s.barrageHashFor(mode)
	if hash == "" || !s.barrageEnabledFor(mode) {
		return
	}
	s.barrageState = stateIdle
	s.barrageErr = ""
	s.barrageEnsureLoaded(mode, hash)
	s.refresh()
}

// barrageEnsureLoaded 按资源 hash 加载弹幕池（同一资源只请求一次）。
func (s *Shell) barrageEnsureLoaded(mode int, hash string) {
	if hash == "" || !s.barrageEnabledFor(mode) {
		return
	}
	scope := "song:" + hash
	if mode == barrageModeMV {
		scope = "mv:" + hash
	}
	if s.barrageScope != scope {
		s.barrageReset()
		s.barrageScope = scope
	}
	switch s.barrageState {
	case stateLoading, stateLoaded, stateEmpty, stateError, stateUnavailable:
		// 失败/未接入也只在切资源（scope 变化）或用户显式重试时再请求，
		// 否则每次重绘都会重新发请求并刷日志。
		return
	}
	var load func(context.Context, string) (*BarrageData, error)
	if mode == barrageModeMV {
		load = s.deps.BarrageVideo
	} else {
		load = s.deps.BarrageSong
	}
	if load == nil {
		s.barrageState = stateUnavailable
		s.barrageErr = "未接入弹幕服务"
		return
	}
	s.barrageState = stateLoading
	s.barrageErr = ""
	s.barrageGen++
	gen := s.barrageGen
	go func() {
		data, err := load(context.Background(), hash)
		s.update(func() { s.applyBarragePage(gen, data, err) })
	}()
}

// applyBarragePage 接收异步读取结果；过期代次直接丢弃。
func (s *Shell) applyBarragePage(gen uint64, data *BarrageData, err error) {
	if gen != s.barrageGen {
		return
	}
	if err != nil {
		log.Printf("ui: 弹幕加载失败: %v", err)
		s.barrageState = stateError
		s.barrageErr = s.briefReason(err)
		return
	}
	if data == nil || len(data.Comments) == 0 {
		s.barragePool = nil
		s.barrageState = stateEmpty
		return
	}
	s.barragePool = data.Comments
	s.barrageCursor = 0
	s.barrageState = stateLoaded
}

// barragePlaying 报告对应页面是否正在播放（暂停时弹幕冻结）。
func (s *Shell) barragePlaying(mode int) bool {
	if mode == barrageModeMV {
		return s.mvPlayer != nil && s.mvPlayer.Playing()
	}
	return s.npPlaying()
}

// barrageLayer 在给定容器里画弹幕层。容器应为 Absolute + Fill 的父框；
// PassThrough 保证弹幕不抢歌词/MV 控件的点击。
func (s *Shell) barrageLayer(c *ui.Context, mode int, hash string) {
	if !s.barrageEnabledFor(mode) || strings.TrimSpace(hash) == "" {
		return
	}
	s.barrageEnsureLoaded(mode, hash)
	cfg := s.currentBarragePrefs()
	ui.Box(c).Absolute().Left(0).Top(0).FillWidth().FillHeight().Clip().PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			s.barragePaint(c, p, r, mode, cfg)
		})
}

// barragePaint 推进并绘制弹幕。
func (s *Shell) barragePaint(c *ui.Context, p *ui.Painter, r ui.Rect, mode int, cfg BarragePrefs) {
	now := c.Now()
	playing := s.barragePlaying(mode)
	if playing {
		interval := barrageInterval(cfg.Density)
		if s.barrageNext.IsZero() {
			s.barrageNext = now.Add(200 * time.Millisecond)
		}
		if !now.Before(s.barrageNext) {
			if s.barrageSpawnNext(c, r, cfg, now) {
				s.barrageNext = now.Add(interval)
			} else {
				s.barrageNext = now.Add(interval)
			}
		}
	}
	alpha := float32(cfg.Opacity) / 100
	white := ui.RGBA(255, 255, 255, alpha)
	shadow := ui.RGBA(0, 0, 0, 0.7*alpha)
	kept := s.barrageFlights[:0]
	for _, f := range s.barrageFlights {
		if now.Sub(f.Started) > f.Duration+time.Second {
			continue
		}
		x := barrageFlightX(f, now, r.W)
		if x+f.Width < 0 {
			continue
		}
		y := barrageLaneY(f.Lane, r, cfg.FontSize, cfg.Area)
		if f.Own {
			p.Fill(ui.Rect{X: x - 8, Y: y - 4, W: f.Width + 16, H: float32(cfg.FontSize)*1.4 + 8},
				ui.RGBA(0, 0, 0, 0.28*alpha), 8)
		}
		p.Text(x+1.5, y+1.5, f.Text, float32(cfg.FontSize), shadow)
		p.Text(x, y, f.Text, float32(cfg.FontSize), white)
		kept = append(kept, f)
	}
	s.barrageFlights = kept
	if playing && (len(s.barrageFlights) > 0 || len(s.barragePendingOwn) > 0 || len(s.barragePool) > 0) {
		c.After(16 * time.Millisecond)
	}
	// 空/加载/错误提示只在没有飞行弹幕时显示，避免每帧刷屏。
	if len(s.barrageFlights) == 0 {
		msg := ""
		switch s.barrageState {
		case stateLoading:
			msg = "弹幕加载中…"
		case stateError:
			msg = "弹幕加载失败：" + s.barrageErr
		case stateEmpty:
			msg = "暂无弹幕"
		case stateUnavailable:
			msg = s.barrageErr
		}
		if msg != "" {
			w, _ := c.MeasureText(0, ui.Span{Text: msg, Size: 12})
			p.Text(r.X+r.W-w-20, r.Y+100, msg, 12, ui.RGBA(255, 255, 255, 150))
		}
	}
}

// barrageNextText 从本人待飞队列或弹幕池取一条可上屏文本。相同文本在
// barrageDedupWindow 内只上屏一次（池翻页回绕、本人发送后又出现在池里都会
// 被抑制）；本人待飞队列本身不受去重影响，重复发送仍按次上屏。
func (s *Shell) barrageNextText(now time.Time) (text string, own bool, ok bool) {
	if len(s.barragePendingOwn) > 0 {
		item := s.barragePendingOwn[0]
		s.barragePendingOwn = s.barragePendingOwn[1:]
		text = strings.TrimSpace(item.Content)
		s.noteBarrageRecent(item.UserID, text, now)
		return text, true, true
	}
	if len(s.barragePool) == 0 {
		return "", false, false
	}
	s.barragePruneRecent(now)
	// 跳过空文本与近期同一 user_id+text 已上屏的条目；最多绕一圈，避免
	// 全池都被抑制时死循环。
	for range s.barragePool {
		item := s.barragePool[s.barrageCursor%len(s.barragePool)]
		s.barrageCursor++
		text = strings.TrimSpace(item.Content)
		if text == "" || s.barrageRecentlySeen(item.UserID, text, now) {
			continue
		}
		s.noteBarrageRecent(item.UserID, text, now)
		return text, item.Mine, true
	}
	return "", false, false
}

// barrageDedupKey 返回上游口径的去重键：user_id + 文本。
func barrageDedupKey(userID, text string) string {
	return strings.TrimSpace(userID) + "\x00" + strings.TrimSpace(text)
}

// noteBarrageRecent 记录一条已上屏的 user_id+文本。
func (s *Shell) noteBarrageRecent(userID, text string, now time.Time) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if s.barrageRecent == nil {
		s.barrageRecent = map[string]time.Time{}
	}
	s.barrageRecent[barrageDedupKey(userID, text)] = now
}

// barrageRecentlySeen 报告同一 user_id+text 是否在去重窗口内上过屏。
func (s *Shell) barrageRecentlySeen(userID, text string, now time.Time) bool {
	key := barrageDedupKey(userID, text)
	seen, ok := s.barrageRecent[key]
	if !ok {
		return false
	}
	if now.Sub(seen) > barrageDedupWindow {
		delete(s.barrageRecent, key)
		return false
	}
	return true
}

// barragePruneRecent 顺手清掉过期条目，避免池子长时间播放后 map 无限增长。
func (s *Shell) barragePruneRecent(now time.Time) {
	for text, seen := range s.barrageRecent {
		if now.Sub(seen) > barrageDedupWindow {
			delete(s.barrageRecent, text)
		}
	}
}

// barrageSpawnNext 尝试从本人待飞队列或弹幕池取一条放进空轨道。
func (s *Shell) barrageSpawnNext(c *ui.Context, r ui.Rect, cfg BarragePrefs, now time.Time) bool {
	lane := s.barrageFreeLane(now, r.W)
	if lane < 0 {
		return false
	}
	text, own, ok := s.barrageNextText(now)
	if !ok {
		return false
	}
	w, _ := c.MeasureText(0, ui.Span{Text: text, Size: float32(cfg.FontSize)})
	s.barrageFlights = append(s.barrageFlights, barrageFlight{
		Text: text, Lane: lane, Started: now, Width: w, Speed: cfg.Speed, Own: own,
		Duration: barrageTravel(r.W, w, cfg.Speed),
	})
	s.barrageLane = (lane + 1) % barrageLanes
	return true
}

// barrageFreeLane 找一条当前没有飞行弹幕的轨道；全忙返回 -1。
func (s *Shell) barrageFreeLane(now time.Time, width float32) int {
	used := [barrageLanes]bool{}
	for _, f := range s.barrageFlights {
		if barrageFlightX(f, now, width)+f.Width >= 0 {
			used[f.Lane%barrageLanes] = true
		}
	}
	for i := 0; i < barrageLanes; i++ {
		lane := (s.barrageLane + i) % barrageLanes
		if !used[lane] {
			return lane
		}
	}
	return -1
}

// barrageLength 返回按 Unicode 字符计的草稿长度（与上游 toUcs4().size() 一致）。
func barrageLength(text string) int { return utf8.RuneCountInString(text) }

// barrageSend 发送当前面板草稿。成功只提示平台已受理，不推断审核结果。
func (s *Shell) barrageSend(mode int) {
	text := strings.TrimSpace(s.barrageDraft)
	if s.barrageBusy {
		return
	}
	if !s.loggedIn {
		s.barrageStatus = "请先登录后再发送弹幕"
		s.barrageStatusErr = true
		s.refresh()
		return
	}
	if text == "" || barrageLength(text) > barrageMaxRunes {
		s.barrageStatus = "弹幕不能为空，且最多 100 字"
		s.barrageStatusErr = true
		s.refresh()
		return
	}
	hash := s.barrageHashFor(mode)
	if hash == "" {
		s.barrageStatus = "当前没有可发送弹幕的资源"
		s.barrageStatusErr = true
		s.refresh()
		return
	}
	send := s.deps.SendBarrageSong
	if mode == barrageModeMV {
		send = s.deps.SendBarrageVideo
	}
	if send == nil {
		s.barrageStatus = "未接入弹幕发送服务"
		s.barrageStatusErr = true
		s.refresh()
		return
	}
	s.barrageBusy = true
	s.barrageStatus = "发送中…"
	s.barrageStatusErr = false
	sentDraft := s.barrageDraft
	name := s.barrageNameFor(mode)
	s.refresh()
	go func() {
		err := send(context.Background(), hash, name, text)
		s.update(func() {
			s.barrageBusy = false
			if err != nil {
				log.Printf("ui: 发送弹幕失败: %v", err)
				s.barrageStatus = "发送失败：" + s.briefReason(err)
				s.barrageStatusErr = true
				s.refresh()
				return
			}
			if s.barrageDraft == sentDraft {
				s.barrageDraft = ""
			}
			s.barrageStatus = "已提交，展示结果以平台审核为准"
			s.barrageStatusErr = false
			if s.barrageEnabledFor(mode) {
				selfID := ""
				if s.deps.BarrageSelfUserID != nil {
					selfID = strings.TrimSpace(s.deps.BarrageSelfUserID())
				}
				s.barragePendingOwn = append(s.barragePendingOwn, BarrageItem{Content: text, UserID: selfID, Mine: true})
			}
			// 对齐 BarragePanel.qml：提交后关闭面板，用 toast 告知受理。
			s.barragePanel = false
			s.notice = "已提交，展示结果以平台审核为准"
			s.refresh()
		})
	}()
}

// barragePanelBody 画面板主体；mode 决定控制哪一套开关。
func (s *Shell) barragePanelBody(c *ui.Context, mode int) {
	t := c.Theme()
	labelColor := t.Text
	muted := t.TextMuted
	if mode == barrageModeSong {
		// Now Playing 是深色层：面板本身用深色，文字固定白色更稳。
		labelColor = ui.Hex("#f5f5f7")
		muted = ui.Hex("#a7a7ad")
	}
	enabled := &s.barrageEnabled
	if mode == barrageModeMV {
		enabled = &s.barrageMVEnabled
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Text(c, "弹幕").FontSize(16).FontWeight(700).TextColor(labelColor).Grow(1)
		enabledNow := *enabled
		sw := ui.Switch(c, &enabledNow).Label("显示弹幕")
		if sw.Changed() {
			s.setBarrageEnabled(mode, enabledNow)
		}
		if pillButton(c, nil, "关闭", t.SurfaceHover, labelColor).Clicked() {
			s.barragePanel = false
			s.refresh()
		}
	})
	sliderRow := func(label, valueLabel string, value *float64, lo, hi float64, apply func(float64)) {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(12).TextColor(muted).Grow(1)
				ui.Text(c, valueLabel).FontSize(12).TextColor(muted)
			})
			sl := ui.Slider(c, value, lo, hi).Width(320).Label("弹幕" + label)
			if sl.Changed() {
				apply(*value)
			}
		})
	}
	op := float64(s.barrageOpacity)
	sliderRow("透明度", strconv.Itoa(s.barrageOpacity)+"%", &op, 20, 100, func(v float64) {
		n := barrageOpacityClamp(int(v + 0.5))
		if n != s.barrageOpacity {
			s.barrageOpacity = n
			s.saveBarragePrefs()
		}
	})
	sp := s.barrageSpeed
	sliderRow("速度", strconv.FormatFloat(s.barrageSpeed, 'f', 2, 64)+"×", &sp, 0.5, 2, func(v float64) {
		n := math.Round(v*4) / 4
		if n != s.barrageSpeed {
			s.barrageSpeed = barrageSpeedClamp(n)
			s.saveBarragePrefs()
		}
	})
	fs := float64(s.barrageFontSize)
	sliderRow("字号", strconv.Itoa(s.barrageFontSize)+" px", &fs, 12, 28, func(v float64) {
		n := barrageFontClamp(int(v + 0.5))
		if n != s.barrageFontSize {
			s.barrageFontSize = n
			s.saveBarragePrefs()
		}
	})
	ui.Column(c).FillWidth().Gap(3).Children(func() {
		ui.Text(c, "密度").FontSize(12).TextColor(muted)
		idx := s.barrageDensity - 1
		if cloudySegmentedNamed(c, "弹幕密度", &idx, "稀疏", "适中", "密集") {
			n := barrageDensityClamp(idx + 1)
			if n != s.barrageDensity {
				s.barrageDensity = n
				s.saveBarragePrefs()
				s.refresh()
			}
		}
	})
	ui.Column(c).FillWidth().Gap(3).Children(func() {
		ui.Text(c, "显示区域").FontSize(12).TextColor(muted)
		areas := []int{25, 50, 100}
		idx := 1
		for i, a := range areas {
			if a == s.barrageArea {
				idx = i
			}
		}
		if cloudySegmentedNamed(c, "弹幕显示区域", &idx, "顶部", "上半屏", "全屏") {
			n := areas[idx]
			if n != s.barrageArea {
				s.barrageArea = n
				s.saveBarragePrefs()
				s.refresh()
			}
		}
	})
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		in := ui.TextInput(c, &s.barrageDraft).Placeholder("写下此刻的感受…").Label("发送弹幕").Grow(1)
		_ = in
		count := barrageLength(s.barrageDraft)
		ui.Text(c, fmt.Sprintf("%d / %d", count, barrageMaxRunes)).FontSize(12).
			TextColor(muted)
		btn := primaryButton(c, "发送")
		if s.barrageBusy || count == 0 || count > barrageMaxRunes || !s.loggedIn {
			btn = btn.Disabled(true)
		}
		if btn.Clicked() {
			s.barrageSend(mode)
		}
	})
	if s.barrageState == stateError {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "弹幕加载失败："+s.barrageErr).TextColor(t.Danger).FontSize(CaptionSize).Wrap().Grow(1)
			if pillButton(c, nil, "重新加载", t.SurfaceHover, labelColor).Clicked() {
				s.barrageRetry(mode)
			}
		})
	}
	if s.barrageStatus != "" {
		col := ui.Hex("#8ad48a")
		if s.barrageStatusErr {
			col = t.Danger
		}
		ui.Text(c, s.barrageStatus).FontSize(12).TextColor(col).Wrap()
	}
	if !s.loggedIn {
		ui.Text(c, "登录后即可发送弹幕").FontSize(11).TextColor(muted)
	}
}

// npBarragePanel 是播放页的弹幕面板（右侧浮层）。
func (s *Shell) npBarragePanel(c *ui.Context, w, h float32, white ui.Color) {
	if !s.barragePanel || s.barragePanelMode != barrageModeSong {
		return
	}
	ui.Box(c.Key("np-barrage-panel")).Absolute().Right(20).Top(100).Width(min(400, w-40)).
		Height(min(600, h-130)).Background(ui.RGBA(18, 18, 22, 0.96)).Radius(16).
		Border(1, white.Alpha(0.14)).Children(func() {
		ui.Column(c).Fill().Padding(16).Gap(10).Children(func() {
			s.barragePanelBody(c, barrageModeSong)
		})
	})
}

// mvBarragePanel 是 MV 页的弹幕面板（内联卡片，跟随页面滚动）。
func (s *Shell) mvBarragePanel(c *ui.Context, t *ui.Theme) {
	if !s.barragePanel || s.barragePanelMode != barrageModeMV {
		return
	}
	cloudyCard(c, func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			s.barragePanelBody(c, barrageModeMV)
		})
	})
}

// toggleBarragePanel 打开/关闭指定模式的面板。
func (s *Shell) toggleBarragePanel(mode int) {
	if s.barragePanel && s.barragePanelMode == mode {
		s.barragePanel = false
	} else {
		s.barragePanel = true
		s.barragePanelMode = mode
	}
	s.barrageStatus = ""
	s.barrageStatusErr = false
	s.refresh()
}
