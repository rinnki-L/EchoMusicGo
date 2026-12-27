package ui

// 一起听页（扩展 P3）：房间发现 / 房间内（队列同步 + 聊天 + 成员）。
//
// 三态纪律：loading / empty / error / unavailable 显式区分；未登录先给登录引导。
// 房间内进入「轮询」模式：每 ~2s 拉一次播放同步，心跳与断线重连交给 services
// 的 ListenTogetherSync 协调器（经 ShellDeps 注入），UI 只负责节奏与展示。
// 播放仍归房主所有：本页只展示房主同步的当前曲目与进度，不伪造取址授权。

import (
	"context"
	"log"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// LTRoomCard 是「发现」里的一张房间卡。
type LTRoomCard struct {
	ID            string
	Name          string
	OwnerName     string
	MemberCount   *uint64
	BackgroundURL string
	CurrentTitle  string
}

// LTDiscoverView 是一页推荐房间。
type LTDiscoverView struct {
	Items  []LTRoomCard
	Ended  bool
	Cursor uint64
}

// LTMember 是房间成员。
type LTMember struct {
	ID        string
	Name      string
	AvatarURL string
}

// LTNowPlaying 是房主同步的当前播放状态。
type LTNowPlaying struct {
	Hash       string
	SongID     string
	Title      string
	PositionMS *uint64
	Paused     bool
	PlayMode   *uint32
	PauseKnown bool
}

// LTChatMessageView 是一条聊天消息。
type LTChatMessageView struct {
	ID           string
	AuthorName   string
	AuthorAvatar string
	Text         string
	SentAt       *uint64
}

// LTRoomView 是房间内的综合视图（详情 + 成员 + 队列 + 最新聊天）。
type LTRoomView struct {
	ID            string
	Name          string
	OwnerID       string
	OwnerName     string
	MemberCount   *uint64
	PrivacyCode   *uint32
	ChatCode      *uint32
	ActiveCode    *uint32
	IsOwner       bool
	ChatEnabled   bool
	BackgroundURL string
	Members       []LTMember
	Queue         []domain.SearchSong
	Version       string
	NowPlaying    *LTNowPlaying
	Chat          []LTChatMessageView
	HeartbeatSec  uint64
}

// LTTickView 是一次轮询（心跳 + 同步 + 重连）的结果。
type LTTickView struct {
	Playback   *LTNowPlaying
	Hearted    bool
	Rejoined   bool
	Reconnects int
}

// shellListen 收纳一起听页的界面状态。
type shellListen struct {
	ltTab int // 0=发现 1=房间（有房间时自动切）

	ltRooms      *LTDiscoverView
	ltRoomsState searchState
	ltRoomsErr   string
	ltRoomsGen   uint64

	ltCreateName string
	ltPrivacyIdx int
	ltCapacity   string
	ltBusy       bool
	ltActionErr  string

	ltRoomID     string
	ltRoom       *LTRoomView
	ltRoomState  searchState
	ltRoomErr    string
	ltRoomGen    uint64
	ltRoomTab    int // 0=队列 1=聊天 2=成员
	ltChatInput  string
	ltChatBusy   bool
	ltLastTickAt time.Time
	ltTickBusy   bool
	ltReconnects int
	ltNowPlaying *LTNowPlaying
}

// ensureListenTogether 进入页面时按需加载房间发现（未登录清空以渲染登录引导）。
func (s *Shell) ensureListenTogether() {
	if !s.loggedIn {
		s.ltRooms = nil
		s.ltRoomsState = stateIdle
		s.ltRoomID = ""
		s.ltRoom = nil
		s.ltRoomState = stateIdle
		return
	}
	if s.ltRoomID != "" {
		if s.ltRoomState == stateIdle {
			s.loadListenRoom(s.ltRoomID)
		}
		return
	}
	if s.ltRoomsState != stateIdle {
		return
	}
	s.loadListenRooms()
}

func (s *Shell) loadListenRooms() {
	s.ltRoomsGen++
	gen := s.ltRoomsGen
	s.ltRoomsErr = ""
	if s.deps.ListenTogetherRooms == nil {
		s.ltRoomsState = stateUnavailable
		s.ltRoomsErr = "未接入一起听服务"
		return
	}
	s.ltRoomsState = stateLoading
	s.ltRooms = nil
	fetch := s.deps.ListenTogetherRooms
	go func() {
		view, err := fetch(context.Background(), 1, 30, "")
		s.update(func() { s.applyListenRooms(gen, view, err) })
	}()
}

func (s *Shell) applyListenRooms(gen uint64, view *LTDiscoverView, err error) {
	if gen != s.ltRoomsGen {
		return
	}
	if err != nil {
		log.Printf("ui: 一起听房间列表加载失败: %v", err)
		s.ltRooms = nil
		s.ltRoomsState = stateError
		s.ltRoomsErr = s.briefReason(err)
		return
	}
	if view == nil || len(view.Items) == 0 {
		s.ltRooms = view
		s.ltRoomsState = stateEmpty
		return
	}
	s.ltRooms = view
	s.ltRoomsState = stateLoaded
}

func (s *Shell) loadListenRoom(roomID string) {
	s.ltRoomGen++
	gen := s.ltRoomGen
	s.ltRoomErr = ""
	if s.deps.ListenTogetherRoom == nil {
		s.ltRoomState = stateUnavailable
		s.ltRoomErr = "未接入一起听服务"
		return
	}
	s.ltRoomState = stateLoading
	fetch := s.deps.ListenTogetherRoom
	go func() {
		view, err := fetch(context.Background(), roomID)
		s.update(func() { s.applyListenRoom(gen, view, err) })
	}()
}

func (s *Shell) applyListenRoom(gen uint64, view *LTRoomView, err error) {
	if gen != s.ltRoomGen {
		return
	}
	if err != nil {
		log.Printf("ui: 一起听房间加载失败: %v", err)
		s.ltRoomState = stateError
		s.ltRoomErr = s.briefReason(err)
		return
	}
	if view == nil {
		s.ltRoomState = stateEmpty
		return
	}
	s.ltRoom = view
	s.ltNowPlaying = view.NowPlaying
	s.ltRoomState = stateLoaded
}

func (s *Shell) joinListenRoom(roomID string) {
	if s.ltBusy || roomID == "" {
		return
	}
	if s.deps.ListenTogetherJoin == nil {
		s.ltActionErr = "未接入一起听服务"
		return
	}
	s.ltBusy = true
	s.ltActionErr = ""
	join := s.deps.ListenTogetherJoin
	s.update(func() {})
	go func() {
		err := join(context.Background(), roomID)
		s.update(func() {
			s.ltBusy = false
			if err != nil {
				s.ltActionErr = s.briefReason(err)
				return
			}
			s.ltRoomID = roomID
			s.ltRoomTab = 0
			s.ltTab = 1
			s.ltRoomState = stateIdle
			s.loadListenRoom(roomID)
		})
	}()
}

func (s *Shell) createListenRoom() {
	if s.ltBusy {
		return
	}
	if s.deps.ListenTogetherCreate == nil {
		s.ltActionErr = "未接入一起听服务"
		return
	}
	name := s.ltCreateName
	privacy := uint8(s.ltPrivacyIdx + 1)
	capacity := uint32(0)
	if s.ltPrivacyIdx == 1 {
		if v, err := strconv.ParseUint(s.ltCapacity, 10, 32); err == nil {
			capacity = uint32(v)
		}
		if capacity == 0 {
			s.ltActionErr = "请填写有效房间容量"
			return
		}
	}
	s.ltBusy = true
	s.ltActionErr = ""
	create := s.deps.ListenTogetherCreate
	s.update(func() {})
	go func() {
		roomID, err := create(context.Background(), name, privacy, capacity)
		s.update(func() {
			s.ltBusy = false
			if err != nil {
				s.ltActionErr = s.briefReason(err)
				return
			}
			s.ltCreateName = ""
			s.ltCapacity = ""
			s.ltRoomID = roomID
			s.ltRoomTab = 0
			s.ltTab = 1
			s.ltRoomState = stateIdle
			s.loadListenRoom(roomID)
		})
	}()
}

func (s *Shell) leaveListenRoom(dismiss bool) {
	roomID := s.ltRoomID
	if roomID == "" {
		return
	}
	var call func(context.Context, string) error
	if dismiss {
		call = s.deps.ListenTogetherDismiss
	} else {
		call = s.deps.ListenTogetherLeave
	}
	if call == nil {
		s.ltActionErr = "未接入一起听服务"
		return
	}
	s.update(func() {
		s.ltRoomID = ""
		s.ltRoom = nil
		s.ltRoomState = stateIdle
		s.ltTab = 0
		s.ltRoomsState = stateIdle
	})
	go func() {
		if err := call(context.Background(), roomID); err != nil {
			s.update(func() { s.ltActionErr = s.briefReason(err) })
		}
	}()
}

func (s *Shell) toggleListenChat() {
	if s.ltRoom == nil || s.deps.ListenTogetherUpdateChat == nil {
		return
	}
	roomID := s.ltRoom.ID
	enabled := !s.ltRoom.ChatEnabled
	update := s.deps.ListenTogetherUpdateChat
	go func() {
		if err := update(context.Background(), roomID, enabled); err != nil {
			s.update(func() { s.ltActionErr = s.briefReason(err) })
			return
		}
		s.update(func() { s.loadListenRoom(roomID) })
	}()
}

func (s *Shell) tickListenRoom() {
	if s.ltTickBusy || s.ltRoom == nil || s.deps.ListenTogetherTick == nil {
		return
	}
	s.ltTickBusy = true
	s.ltLastTickAt = time.Now()
	roomID := s.ltRoom.ID
	heartbeat := s.ltRoom.HeartbeatSec
	tick := s.deps.ListenTogetherTick
	go func() {
		view, err := tick(context.Background(), roomID, heartbeat)
		s.update(func() {
			s.ltTickBusy = false
			if err != nil {
				s.ltRoomErr = s.briefReason(err)
				if view == nil {
					return
				}
			}
			if view == nil {
				return
			}
			s.ltReconnects = view.Reconnects
			if view.Playback != nil {
				s.ltNowPlaying = view.Playback
			}
		})
	}()
}

func (s *Shell) sendListenChat() {
	if s.ltChatBusy || s.ltRoom == nil || s.deps.ListenTogetherChatSend == nil {
		return
	}
	text := s.ltChatInput
	if text == "" {
		return
	}
	roomID := s.ltRoom.ID
	nickname := s.accountDisplayName()
	avatar := s.accountAvatarURL()
	send := s.deps.ListenTogetherChatSend
	s.ltChatBusy = true
	s.ltChatInput = ""
	go func() {
		err := send(context.Background(), roomID, text, nickname, avatar)
		s.update(func() {
			s.ltChatBusy = false
			if err != nil {
				s.ltActionErr = s.briefReason(err)
				return
			}
			s.loadListenRoom(roomID)
		})
	}()
}

// ---- 渲染 ----

func (s *Shell) listenTogetherPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "一起听", "和朋友在同一房间同步听歌、聊天", func() {
			if s.loggedIn {
				if iconButton(c, iconRefresh, "刷新", "刷新").Clicked() {
					if s.ltRoomID != "" {
						s.loadListenRoom(s.ltRoomID)
					} else {
						s.loadListenRooms()
					}
				}
			}
		})

		if !s.loggedIn {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, "一起听需要酷狗账号：扫码登录后即可创建或加入房间。").
					TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				if primaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}
		if s.ltActionErr != "" {
			ui.Text(c, s.ltActionErr).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		if s.ltRoomID != "" {
			s.listenRoomSection(c, t)
		} else {
			s.listenDiscoverSection(c, t)
		}
	})
}

func (s *Shell) listenDiscoverSection(c *ui.Context, t *ui.Theme) {
	// 创建房间表单。
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &s.ltCreateName).Label("新房间名").Placeholder("房间名").Width(200)
		cloudySegmentedNamed(c, "一起听房间权限", &s.ltPrivacyIdx, "公开", "密码房")
		if s.ltPrivacyIdx == 1 {
			ui.TextInput(c, &s.ltCapacity).Label("容量").Placeholder("人数").Width(100)
		}
		if primaryButton(c, "创建房间").Clicked() {
			s.createListenRoom()
		}
	})

	ui.Text(c, "推荐房间").FontSize(BodySize).TextColor(t.Text)
	if s.ltRoomsState == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 6, "房间加载中…")
		return
	}
	if stateView(c, s.ltRoomsState, s.ltRoomsErr, "暂时没有推荐房间，可自己创建一个", stateViewText{
		loading:     "房间加载中…",
		errorMsg:    "房间加载失败：" + s.ltRoomsErr + "。可点「刷新」重试",
		unavailable: s.ltRoomsErr,
		idle:        "尚未加载：可点「刷新」开始",
	}) {
		return
	}
	for _, card := range s.ltRooms.Items {
		card := card
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, card.Name).FontSize(BodySize).TextColor(t.Text)
				ui.Text(c, roomCardSub(card)).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			})
			if s.ltBusy {
				ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			} else if primaryButton(c, "加入").Clicked() {
				s.joinListenRoom(card.ID)
			}
		})
	}
}

func roomCardSub(card LTRoomCard) string {
	parts := []string{}
	if card.OwnerName != "" {
		parts = append(parts, "房主 "+card.OwnerName)
	}
	if card.MemberCount != nil {
		parts = append(parts, strconv.FormatUint(*card.MemberCount, 10)+" 人")
	}
	if card.CurrentTitle != "" {
		parts = append(parts, "正在听 "+card.CurrentTitle)
	}
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " · "
		}
		out += p
	}
	return out
}

func (s *Shell) listenRoomSection(c *ui.Context, t *ui.Theme) {
	// 房间内轮询：每 2s 拉一次同步（心跳/重连由协调器内部处理）。
	c.After(2 * time.Second)
	if time.Since(s.ltLastTickAt) >= 2*time.Second {
		s.tickListenRoom()
	}

	if s.ltRoomState == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "房间加载中…")
		return
	}
	if stateView(c, s.ltRoomState, s.ltRoomErr, "房间信息为空", stateViewText{
		loading:     "房间加载中…",
		errorMsg:    "房间加载失败：" + s.ltRoomErr + "。可点「刷新」重试",
		unavailable: s.ltRoomErr,
		idle:        "正在进入房间…",
	}) {
		return
	}
	room := s.ltRoom
	if room == nil {
		return
	}
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, room.Name).FontSize(BodySize).TextColor(t.Text)
			ui.Text(c, roomHeaderSub(room, s.ltReconnects)).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		})
		if room.IsOwner {
			label := "关闭聊天"
			if !room.ChatEnabled {
				label = "开启聊天"
			}
			if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
				s.toggleListenChat()
			}
			if pillButton(c, nil, "解散", t.SurfaceHover, t.Text).Clicked() {
				s.leaveListenRoom(true)
			}
		}
		if pillButton(c, nil, "离开", t.SurfaceHover, t.Text).Clicked() {
			s.leaveListenRoom(false)
		}
	})

	ui.Row(c).FillWidth().Children(func() {
		cloudySegmentedNamed(c, "一起听房间页签", &s.ltRoomTab, "队列", "聊天", "成员")
	})
	switch s.ltRoomTab {
	case 1:
		s.listenChatSection(c, t, room)
	case 2:
		s.listenMembersSection(c, t, room)
	default:
		s.listenQueueSection(c, t, room)
	}
}

func roomHeaderSub(room *LTRoomView, reconnects int) string {
	parts := []string{}
	if room.OwnerName != "" {
		parts = append(parts, "房主 "+room.OwnerName)
	}
	if room.MemberCount != nil {
		parts = append(parts, strconv.FormatUint(*room.MemberCount, 10)+" 人")
	}
	if !room.ChatEnabled {
		parts = append(parts, "聊天已关闭")
	}
	if reconnects > 0 {
		parts = append(parts, "重连 "+strconv.Itoa(reconnects)+" 次")
	}
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " · "
		}
		out += p
	}
	return out
}

func (s *Shell) listenQueueSection(c *ui.Context, t *ui.Theme, room *LTRoomView) {
	now := s.ltNowPlaying
	if now != nil && (now.Title != "" || now.SongID != "") {
		line := "正在听：" + firstNonEmpty(now.Title, now.SongID)
		if now.PositionMS != nil {
			line += " (" + formatDuration(time.Duration(*now.PositionMS)*time.Millisecond) + ")"
		}
		if now.Paused {
			line += " · 已暂停"
		}
		ui.Text(c, line).TextColor(t.Text).FontSize(BodySize).Wrap()
	}
	if len(room.Queue) == 0 {
		ui.Text(c, "房间队列为空").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	for i, song := range room.Queue {
		song := song
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, strconv.Itoa(i+1)).FontSize(CaptionSize).TextColor(t.TextMuted).Width(24)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, song.Title).FontSize(BodySize).TextColor(t.Text)
				ui.Text(c, artistLine(song)).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			})
		})
	}
}

func (s *Shell) listenChatSection(c *ui.Context, t *ui.Theme, room *LTRoomView) {
	if len(room.Chat) == 0 {
		ui.Text(c, "还没有消息，来说点什么吧").TextColor(t.TextMuted).FontSize(CaptionSize)
	} else {
		for _, m := range room.Chat {
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, m.AuthorName+": "+m.Text).FontSize(BodySize).TextColor(t.Text).Wrap()
			})
		}
	}
	if !room.ChatEnabled && !room.IsOwner {
		ui.Text(c, "房主已关闭聊天").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c, &s.ltChatInput).Placeholder("说点什么…").Label("聊天输入").Grow(1)
		if s.ltChatBusy {
			ui.Text(c, "发送中…").TextColor(t.TextMuted).FontSize(CaptionSize)
		} else if primaryButton(c, "发送").Clicked() {
			s.sendListenChat()
		}
	})
}

func (s *Shell) listenMembersSection(c *ui.Context, t *ui.Theme, room *LTRoomView) {
	if len(room.Members) == 0 {
		ui.Text(c, "成员列表为空").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	for _, m := range room.Members {
		m := m
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, firstNonEmpty(m.Name, m.ID)).FontSize(BodySize).TextColor(t.Text)
		})
	}
}

func artistLine(song domain.SearchSong) string {
	out := ""
	for i, a := range song.Artists {
		if i > 0 {
			out += "、"
		}
		out += a.Name
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
