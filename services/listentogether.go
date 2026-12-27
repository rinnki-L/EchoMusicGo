package services

// 一起听（Listen Together）编排：把 room/music/chat 三个端点的 Query 装配成
// 带类型结果的业务方法，并提供「心跳 + 播放同步 + 断线重连」的轮询协调器。
//
// 传输走 Gateway（OriginGateway / android 签名），与上游 listen_together*.rs
// 的 client.request 一致。播放仍归房主所有：本服务只读取房间同步事实，不
// 伪造取址授权；PlaybackURL 返回的是房主指定曲目的音频源。

import (
	"context"
	"time"

	"probe/api/listen_together_chat"
	"probe/api/listen_together_music"
	"probe/api/listen_together_room"
	"probe/apierr"
	"probe/domain"
	"probe/store"
)

// ListenTogetherService 是一起听编排入口。
type ListenTogetherService struct {
	st     *store.Store
	client EndpointCaller
}

// NewListenTogether 构造服务。
func NewListenTogether(st *store.Store, client EndpointCaller) *ListenTogetherService {
	return &ListenTogetherService{st: st, client: client}
}

func (s *ListenTogetherService) ready() error {
	if s == nil || s.st == nil {
		return apierr.New(apierr.KindInternal, "缺少存储")
	}
	if s.client == nil {
		return apierr.New(apierr.KindInternal, "缺少传输客户端")
	}
	return nil
}

// ---- 房间 ----

// RoomCreate 创建房间。privacy：1=公开 2=密码/容量房。
func (s *ListenTogetherService) RoomCreate(ctx context.Context, name string, privacy uint8, capacity uint32) (*domain.ListenTogetherRoomSession, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	session, apiErr := listen_together_room.Execute(ctx, s.client, id, listen_together_room.Query{
		Action: listen_together_room.ActionCreate, Name: name, Privacy: privacy, Capacity: capacity,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	return session, nil
}

// RoomStatus 查询当前账号在（可指定）房间的状态。
func (s *ListenTogetherService) RoomStatus(ctx context.Context, roomID string) (*domain.ListenTogetherRoomSession, error) {
	return s.roomSession(ctx, listen_together_room.ActionStatus, roomID, false)
}

// RoomJoin 加入房间。
func (s *ListenTogetherService) RoomJoin(ctx context.Context, roomID string) (*domain.ListenTogetherRoomSession, error) {
	return s.roomSession(ctx, listen_together_room.ActionJoin, roomID, false)
}

// RoomState 读取房间信息。
func (s *ListenTogetherService) RoomState(ctx context.Context, roomID string) (*domain.ListenTogetherRoomSession, error) {
	return s.roomSession(ctx, listen_together_room.ActionState, roomID, false)
}

// RoomHeartbeat 发送心跳。
func (s *ListenTogetherService) RoomHeartbeat(ctx context.Context, roomID string) (*domain.ListenTogetherRoomSession, error) {
	return s.roomSession(ctx, listen_together_room.ActionHeartbeat, roomID, false)
}

// RoomLeave 离开房间。
func (s *ListenTogetherService) RoomLeave(ctx context.Context, roomID string) (*domain.ListenTogetherRoomSession, error) {
	return s.roomSession(ctx, listen_together_room.ActionLeave, roomID, false)
}

// RoomDismiss 解散房间（房主）。
func (s *ListenTogetherService) RoomDismiss(ctx context.Context, roomID string) (*domain.ListenTogetherRoomSession, error) {
	return s.roomSession(ctx, listen_together_room.ActionDismiss, roomID, false)
}

// RoomUpdateChat 开关房间聊天。
func (s *ListenTogetherService) RoomUpdateChat(ctx context.Context, roomID string, enabled bool) (*domain.ListenTogetherRoomSession, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	session, apiErr := listen_together_room.Execute(ctx, s.client, id, listen_together_room.Query{
		Action: listen_together_room.ActionUpdateChat, RoomID: roomID, Enabled: enabled,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	return session, nil
}

func (s *ListenTogetherService) roomSession(ctx context.Context, action listen_together_room.Action, roomID string, _ bool) (*domain.ListenTogetherRoomSession, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	session, apiErr := listen_together_room.Execute(ctx, s.client, id, listen_together_room.Query{Action: action, RoomID: roomID})
	if apiErr != nil {
		return nil, apiErr
	}
	return session, nil
}

// ---- 房间浏览 ----

// Rooms 拉一页推荐房间。page 从 1 开始。
func (s *ListenTogetherService) Rooms(ctx context.Context, page, pageSize uint32, tags string) (*domain.ListenTogetherRoomPage, error) {
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionList, Page: page, PageSize: pageSize, Tags: tags})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherRoomPage), nil
}

// History 拉一页历史房间。
func (s *ListenTogetherService) History(ctx context.Context, cursor uint64) (*domain.ListenTogetherRoomPage, error) {
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionHistory, Cursor: cursor})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherRoomPage), nil
}

// Detail 读取房间详情。
func (s *ListenTogetherService) Detail(ctx context.Context, roomID string) (*domain.ListenTogetherRoom, error) {
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionDetail, RoomID: roomID})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherRoom), nil
}

// Members 读取房间成员。
func (s *ListenTogetherService) Members(ctx context.Context, roomID string, pageSize uint32) (*domain.ListenTogetherMembers, error) {
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionMembers, RoomID: roomID, PageSize: pageSize})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherMembers), nil
}

// ---- 队列 / 播放同步 ----

// Initialize 用一批歌曲初始化房间队列（最多 50）。
func (s *ListenTogetherService) Initialize(ctx context.Context, roomID string, audios []domain.ListenTogetherAudioRef, progress *domain.ListenTogetherInitialPlayback) (*domain.ListenTogetherCommandResult, error) {
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionInitialize, RoomID: roomID, Audios: audios, Progress: progress})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherCommandResult), nil
}

// Sync 拉取当前播放同步状态（歌曲 + 进度 + 暂停/模式）。
func (s *ListenTogetherService) Sync(ctx context.Context, roomID string) (*domain.ListenTogetherRoomPlayback, error) {
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionSync, RoomID: roomID})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherRoomPlayback), nil
}

// PlaybackURL 取当前曲目的音频源。
func (s *ListenTogetherService) PlaybackURL(ctx context.Context, roomID string, audio domain.ListenTogetherAudioRef) (*domain.ListenTogetherAudioSource, error) {
	ref := audio
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionPlaybackURL, RoomID: roomID, Audio: &ref})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherAudioSource), nil
}

// SwitchTrack 切歌（automatic 表示自动切歌）。
func (s *ListenTogetherService) SwitchTrack(ctx context.Context, roomID string, audio domain.ListenTogetherAudioRef, version string, automatic bool) (*domain.ListenTogetherCommandResult, error) {
	ref := audio
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionSwitch, RoomID: roomID, Audio: &ref, Version: version, Automatic: automatic})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherCommandResult), nil
}

// PlayerMode 设置播放模式。
func (s *ListenTogetherService) PlayerMode(ctx context.Context, roomID string, mode uint8) (*domain.ListenTogetherCommandResult, error) {
	return s.command(ctx, listen_together_music.Query{Action: listen_together_music.ActionPlayer, RoomID: roomID, PlayerKind: listen_together_music.PlayerMode, Mode: mode})
}

// PlayerSeek 跳转播放进度。
func (s *ListenTogetherService) PlayerSeek(ctx context.Context, roomID string, positionMS uint64) (*domain.ListenTogetherCommandResult, error) {
	return s.command(ctx, listen_together_music.Query{Action: listen_together_music.ActionPlayer, RoomID: roomID, PlayerKind: listen_together_music.PlayerSeek, PositionMS: positionMS})
}

// PlayerPlaying 设置播放/暂停。
func (s *ListenTogetherService) PlayerPlaying(ctx context.Context, roomID string, playing bool) (*domain.ListenTogetherCommandResult, error) {
	return s.command(ctx, listen_together_music.Query{Action: listen_together_music.ActionPlayer, RoomID: roomID, PlayerKind: listen_together_music.PlayerPlaying, Playing: playing})
}

// Playlist 拉取房间播放列表（cursor 非空表示翻页）。
func (s *ListenTogetherService) Playlist(ctx context.Context, roomID string, cursor *domain.ListenTogetherAudioRef) (*domain.ListenTogetherRoomPlaylist, error) {
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionPlaylist, RoomID: roomID, CursorAudio: cursor})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherRoomPlaylist), nil
}

// RecentPlaylist 拉取最近播放列表。
func (s *ListenTogetherService) RecentPlaylist(ctx context.Context, roomID string) (*domain.ListenTogetherRoomPlaylist, error) {
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionRecentPlaylist, RoomID: roomID})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherRoomPlaylist), nil
}

// OrderSong 点歌（进入待唱队列）。
func (s *ListenTogetherService) OrderSong(ctx context.Context, roomID string, audio domain.ListenTogetherAudioRef) (*domain.ListenTogetherCommandResult, error) {
	ref := audio
	return s.command(ctx, listen_together_music.Query{Action: listen_together_music.ActionOrderSong, RoomID: roomID, Audio: &ref})
}

// SongOrders 拉取待唱队列。
func (s *ListenTogetherService) SongOrders(ctx context.Context, roomID string) (*domain.ListenTogetherSongOrders, error) {
	out, err := s.music(ctx, listen_together_music.Query{Action: listen_together_music.ActionSongOrders, RoomID: roomID})
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherSongOrders), nil
}

// RemoveSong 移除待唱歌曲（房主/管理）。
func (s *ListenTogetherService) RemoveSong(ctx context.Context, roomID string, audio domain.ListenTogetherAudioRef, requesterID string) (*domain.ListenTogetherCommandResult, error) {
	ref := audio
	return s.command(ctx, listen_together_music.Query{Action: listen_together_music.ActionRemoveSong, RoomID: roomID, Audio: &ref, RequesterID: requesterID})
}

// AddSongs 向队列加歌（requesterID 非空为「点歌通过」语义）。
func (s *ListenTogetherService) AddSongs(ctx context.Context, roomID string, audios []domain.ListenTogetherAudioRef, version, requesterID string, progress *domain.ListenTogetherInitialPlayback) (*domain.ListenTogetherCommandResult, error) {
	return s.command(ctx, listen_together_music.Query{Action: listen_together_music.ActionAddSongs, RoomID: roomID, Audios: audios, Version: version, RequesterID: requesterID, Progress: progress})
}

// ---- 聊天 ----

// ChatSend 发送一条消息（1–200 字符）。nickname/avatarURL 由调用方从账号态提供。
func (s *ListenTogetherService) ChatSend(ctx context.Context, roomID, text, nickname, avatarURL string) (*domain.ListenTogetherCommandResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	out, apiErr := listen_together_chat.Execute(ctx, s.client, id, listen_together_chat.Query{
		Action: listen_together_chat.ActionSend, RoomID: roomID, Text: text, Nickname: nickname, AvatarURL: avatarURL,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	return out.(*domain.ListenTogetherCommandResult), nil
}

// ChatHistory 拉取聊天历史（maxID 空表示最新一页）。
func (s *ListenTogetherService) ChatHistory(ctx context.Context, roomID, maxID string) (*domain.ListenTogetherChatPage, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	out, apiErr := listen_together_chat.Execute(ctx, s.client, id, listen_together_chat.Query{
		Action: listen_together_chat.ActionHistory, RoomID: roomID, MaxID: maxID,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	return out.(*domain.ListenTogetherChatPage), nil
}

// ---- 内部 ----

func (s *ListenTogetherService) music(ctx context.Context, q listen_together_music.Query) (any, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := identityFromStore(s.st)
	if err != nil {
		return nil, err
	}
	out, apiErr := listen_together_music.Execute(ctx, s.client, id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	return out, nil
}

func (s *ListenTogetherService) command(ctx context.Context, q listen_together_music.Query) (*domain.ListenTogetherCommandResult, error) {
	out, err := s.music(ctx, q)
	if err != nil {
		return nil, err
	}
	return out.(*domain.ListenTogetherCommandResult), nil
}

// ---- 断线重连轮询 ----

// defaultHeartbeat 是没有会话心跳间隔时的兜底（对齐上游常见 60s）。
const defaultHeartbeat = 60 * time.Second

// ListenTogetherSync 是「心跳 + 播放同步 + 断线重连」的轮询协调器。
// 它不自己起 goroutine：调用方按固定节奏调用 Tick，注入 now 便于测试。
type ListenTogetherSync struct {
	svc           *ListenTogetherService
	roomID        string
	heartbeat     time.Duration
	lastHeartbeat time.Time
	reconnects    int
}

// NewSync 构造一个房间轮询协调器。heartbeatSeconds=0 时用 60s 兜底。
func (s *ListenTogetherService) NewSync(roomID string, heartbeatSeconds uint64) *ListenTogetherSync {
	hb := defaultHeartbeat
	if heartbeatSeconds > 0 {
		hb = time.Duration(heartbeatSeconds) * time.Second
	}
	return &ListenTogetherSync{svc: s, roomID: roomID, heartbeat: hb}
}

// Reconnects 返回已发生的重连次数（供诊断/UI 展示）。
func (c *ListenTogetherSync) Reconnects() int { return c.reconnects }

// ListenTogetherTick 是一次轮询的结果。
type ListenTogetherTick struct {
	Playback *domain.ListenTogetherRoomPlayback
	Hearted  bool // 本次发送了心跳
	Rejoined bool // 本次发生了断线重连
	Err      error
}

// Tick 执行一轮轮询：到点发心跳；随后拉同步。任一步遇非认证失败（传输/业务）
// 就尝试重连（读房间信息，必要时重新加入），成功后重试一次。认证失败直接上抛，
// 交由上层引导重新登录。
func (c *ListenTogetherSync) Tick(ctx context.Context, now time.Time) ListenTogetherTick {
	res := ListenTogetherTick{}
	if c.lastHeartbeat.IsZero() || now.Sub(c.lastHeartbeat) >= c.heartbeat {
		if _, err := c.svc.RoomHeartbeat(ctx, c.roomID); err != nil {
			if ltIsAuth(err) {
				res.Err = err
				return res
			}
			if rerr := c.reconnect(ctx); rerr != nil {
				res.Err = rerr
				return res
			}
			res.Rejoined = true
		} else {
			res.Hearted = true
		}
		c.lastHeartbeat = now
	}
	playback, err := c.svc.Sync(ctx, c.roomID)
	if err != nil {
		if ltIsAuth(err) {
			res.Err = err
			return res
		}
		if rerr := c.reconnect(ctx); rerr != nil {
			res.Err = rerr
			return res
		}
		res.Rejoined = true
		playback, err = c.svc.Sync(ctx, c.roomID)
		if err != nil {
			res.Err = err
			return res
		}
	}
	res.Playback = playback
	return res
}

// reconnect 读取房间信息；若已不在房间（room_id 为空）则重新加入。
func (c *ListenTogetherSync) reconnect(ctx context.Context) error {
	state, err := c.svc.RoomState(ctx, c.roomID)
	if err != nil {
		return err
	}
	session := state
	if session == nil || session.RoomID == "" {
		joined, jerr := c.svc.RoomJoin(ctx, c.roomID)
		if jerr != nil {
			return jerr
		}
		session = joined
	}
	if session != nil && session.HeartbeatSec != nil && *session.HeartbeatSec > 0 {
		c.heartbeat = time.Duration(*session.HeartbeatSec) * time.Second
	}
	c.reconnects++
	return nil
}

func ltIsAuth(err error) bool {
	if e, ok := err.(*apierr.ApiError); ok {
		return e.Kind == apierr.KindAuthentication
	}
	return false
}
