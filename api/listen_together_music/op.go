// Package listen_together_music 对齐上游 crates/echo-api/src/module/listen_together_music.rs：
// 音乐房间端点（房间列表/历史/详情/成员、初始化、播放同步、取址、切歌、播放器
// 指令、队列拉取、点歌/待唱/移除/加歌）。房间歌曲 wire→DTO 由 listentogetherkit
// 复用推荐歌曲目录字段 + 房间事实完成。
package listen_together_music

import (
	"context"

	"probe/api"
	"probe/api/listentogetherkit"
	"probe/api/songfacts"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpListenTogetherMusic,
		SnakeName:  "listen_together_music",
		Upstream:   "module/listen_together_music.rs",
		OriginHint: "gateway.kugou.com /youth/v1|v2/genting/*",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			client, ok := c.(listentogetherkit.Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "listen_together_music 缺少传输能力")
			}
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "listen_together_music 查询类型不匹配")
			}
			dto, apiErr := Execute(ctx, client, id, *query)
			if apiErr != nil {
				return nil, apiErr
			}
			return dto, nil
		},
	})
}

// Action 对齐 listen_together_music.rs:11-71 的 Query 枚举（tag="action"）。
type Action string

const (
	ActionList           Action = "list"
	ActionHistory        Action = "history"
	ActionDetail         Action = "detail"
	ActionMembers        Action = "members"
	ActionInitialize     Action = "initialize"
	ActionSync           Action = "sync"
	ActionPlaybackURL    Action = "playback_url"
	ActionSwitch         Action = "switch"
	ActionPlayer         Action = "player"
	ActionPlaylist       Action = "playlist"
	ActionRecentPlaylist Action = "recent_playlist"
	ActionOrderSong      Action = "order_song"
	ActionSongOrders     Action = "song_orders"
	ActionRemoveSong     Action = "remove_song"
	ActionAddSongs       Action = "add_songs"
)

// PlayerCommand 的 kind 取值（listen_together_music.rs:72-77）。
type PlayerKind string

const (
	PlayerMode    PlayerKind = "mode"
	PlayerSeek    PlayerKind = "seek"
	PlayerPlaying PlayerKind = "playing"
)

// Query 对齐 listen_together_music.rs:11-71 的联合枚举，用 Action 选择分支。
type Query struct {
	Action      Action
	Page        uint32
	PageSize    uint32
	Tags        string
	Cursor      uint64
	RoomID      string
	Audios      []domain.ListenTogetherAudioRef
	Progress    *domain.ListenTogetherInitialPlayback
	Audio       *domain.ListenTogetherAudioRef
	Version     string
	Automatic   bool
	PlayerKind  PlayerKind
	Mode        uint8
	PositionMS  uint64
	Playing     bool
	CursorAudio *domain.ListenTogetherAudioRef
	RequesterID string
}

type resultKind int

const (
	kindRooms resultKind = iota
	kindDetail
	kindMembers
	kindPlaylist
	kindSync
	kindOrders
	kindSource
	kindCommand
)

// Execute 对齐 listen_together_music.rs:530-668。
func Execute(ctx context.Context, client listentogetherkit.Client, id apiutil.Identity, q Query) (any, *apierr.ApiError) {
	path, method, params, body, kind, apiErr := build(id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	raw, apiErr := listentogetherkit.Request(ctx, client, id, path, method, params, body)
	if apiErr != nil {
		return nil, apiErr
	}
	data, apiErr := listentogetherkit.Data(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	switch kind {
	case kindRooms:
		return rooms(data)
	case kindDetail:
		return detail(data)
	case kindMembers:
		return members(data)
	case kindPlaylist:
		return playlist(data)
	case kindSync:
		return syncPlayback(data)
	case kindOrders:
		return orders(data)
	case kindSource:
		return source(data)
	default:
		return command(data)
	}
}

func build(id apiutil.Identity, q Query) (path, method string, params map[string]string, body any, kind resultKind, apiErr *apierr.ApiError) {
	switch q.Action {
	case ActionList:
		page := uint32(0)
		if q.Page > 0 {
			page = q.Page - 1
		}
		return "/youth/v2/genting/recommend", listentogetherkit.MethodPost,
			map[string]string{
				"page":      itoa(page),
				"pagesize":  itoa(q.PageSize),
				"loop_pick": "0",
				"tags":      q.Tags,
				"room_biz":  "1009",
			},
			map[string]any{"data": []any{}}, kindRooms, nil
	case ActionHistory:
		return "/youth/v1/genting/history", listentogetherkit.MethodGet,
			map[string]string{"last_id": itoa64(q.Cursor)}, nil, kindRooms, nil
	case ActionDetail:
		p := listentogetherkit.Params(q.RoomID)
		p["biz"] = "1009"
		return "/youth/v1/genting/get_musicroom_info", listentogetherkit.MethodGet, p, nil, kindDetail, nil
	case ActionMembers:
		p := listentogetherkit.Params(q.RoomID)
		p["page"] = "1"
		p["pagesize"] = itoa(q.PageSize)
		p["apiver"] = "3"
		return "/youth/v1/genting/get_musicroom_member", listentogetherkit.MethodGet, p, nil, kindMembers, nil
	case ActionInitialize:
		b := map[string]any{"sendall": 1, "audios": take50(q.Audios)}
		if q.Progress != nil {
			b["progress_info"] = listentogetherkit.Progress(*q.Progress)
		}
		return "/youth/v1/genting/init_musicroom", listentogetherkit.MethodPost, listentogetherkit.Params(q.RoomID), b, kindCommand, nil
	case ActionSync:
		p := listentogetherkit.Params(q.RoomID)
		p["frm"] = "2"
		return "/youth/v1/genting/music_sync_player", listentogetherkit.MethodPost, p, map[string]any{}, kindSync, nil
	case ActionPlaybackURL:
		b, e := listentogetherkit.Auth(id)
		if e != nil {
			return "", "", nil, nil, kindSource, e
		}
		b["roomid"] = q.RoomID
		if q.Audio != nil {
			b["audio"] = plainAudio(*q.Audio)
		}
		return "/youth/v1/genting/music_reqcmd", listentogetherkit.MethodPost,
			map[string]string{"page_id": "147780134", "ppage_id": "356753938"}, b, kindSource, nil
	case ActionSwitch:
		b := map[string]any{"act_type": 1, "list_version": q.Version}
		if q.Automatic {
			b["is_auto"] = "1"
		} else {
			b["is_auto"] = "0"
		}
		if q.Audio != nil {
			b["audio"] = plainAudio(*q.Audio)
		}
		return "/youth/v1/genting/music_sw", listentogetherkit.MethodPost, listentogetherkit.Params(q.RoomID), b, kindCommand, nil
	case ActionPlayer:
		var b map[string]any
		switch q.PlayerKind {
		case PlayerMode:
			b = map[string]any{"action": 1, "play_mode": q.Mode}
		case PlayerSeek:
			b = map[string]any{"action": 2, "progress": q.PositionMS / 1000}
		case PlayerPlaying:
			pause := "2"
			if q.Playing {
				pause = "1"
			}
			b = map[string]any{"action": 3, "pause": pause}
		default:
			return "", "", nil, nil, kindCommand, apierr.New(apierr.KindInput, "一起听播放器指令无效")
		}
		return "/youth/v1/genting/music_player_opr", listentogetherkit.MethodPost, listentogetherkit.Params(q.RoomID), b, kindCommand, nil
	case ActionPlaylist:
		b := map[string]any{"pagesize": 50}
		if q.CursorAudio != nil {
			b["audio"] = plainAudio(*q.CursorAudio)
		}
		return "/youth/v1/genting/music_fetch_list", listentogetherkit.MethodPost, listentogetherkit.Params(q.RoomID), b, kindPlaylist, nil
	case ActionRecentPlaylist:
		// 上游此端点签名空体，不是 JSON 对象 {}。
		return "/youth/v1/genting/music_recent_list", listentogetherkit.MethodPost, listentogetherkit.Params(q.RoomID), nil, kindPlaylist, nil
	case ActionOrderSong:
		var b any
		if q.Audio != nil {
			b = plainAudio(*q.Audio)
		} else {
			b = map[string]any{}
		}
		return "/youth/v1/genting/order_song", listentogetherkit.MethodPost, listentogetherkit.Params(q.RoomID), b, kindCommand, nil
	case ActionSongOrders:
		return "/youth/v1/genting/song_order_list", listentogetherkit.MethodGet, listentogetherkit.Params(q.RoomID), nil, kindOrders, nil
	case ActionRemoveSong:
		b := map[string]any{"order_userid": q.RequesterID}
		if q.Audio != nil {
			for k, v := range plainAudio(*q.Audio) {
				b[k] = v
			}
		}
		return "/youth/v1/genting/remove_song", listentogetherkit.MethodPost, listentogetherkit.Params(q.RoomID), b, kindCommand, nil
	case ActionAddSongs:
		p := listentogetherkit.Params(q.RoomID)
		action := 1
		if q.RequesterID != "" {
			action = 4
			p["order_userid"] = q.RequesterID
			p["source"] = "1"
		}
		b := map[string]any{"action": action, "list_version": q.Version, "sendall": 1, "audios": take50(q.Audios)}
		if q.Progress != nil {
			b["progress_info"] = listentogetherkit.Progress(*q.Progress)
		}
		return "/youth/v1/genting/music_add", listentogetherkit.MethodPost, p, b, kindCommand, nil
	}
	return "", "", nil, nil, kindCommand, apierr.New(apierr.KindInput, "listen_together_music 未知操作")
}

// plainAudio 对齐各端点 body 里不带 fid 的 audio 对象。
func plainAudio(ref domain.ListenTogetherAudioRef) map[string]any {
	return map[string]any{"hash": ref.Hash, "mixsongid": ref.SongID}
}

func take50(refs []domain.ListenTogetherAudioRef) []any {
	n := len(refs)
	if n > 50 {
		n = 50
	}
	out := make([]any, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, listentogetherkit.Audio(refs[i]))
	}
	return out
}

// ---- 转换函数 ----

var roomEntryConsumedKeys = []string{
	"roomid", "room_theme", "member_count", "member_list", "song_info", "user_info",
	"channel_id", "channel_name", "room_bg",
}

func rooms(data any) (*domain.ListenTogetherRoomPage, *apierr.ApiError) {
	obj, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	rawList, _ := obj["list"].([]any)
	items := make([]domain.ListenTogetherRoom, 0, len(rawList))
	for _, entry := range rawList {
		m, ok := entry.(map[string]any)
		if !ok {
			return nil, apierr.Decode()
		}
		room, apiErr := roomEntry(m)
		if apiErr != nil {
			return nil, apiErr
		}
		items = append(items, *room)
	}
	endedCode := jsonutil.OptionalUint32(obj["is_end"])
	return &domain.ListenTogetherRoomPage{
		Items:     items,
		Ended:     songfacts.Boolean(endedCode),
		EndedCode: endedCode,
		Cursor:    jsonutil.OptionalUint(obj["last_id"]),
	}, nil
}

func roomEntry(m map[string]any) (*domain.ListenTogetherRoom, *apierr.ApiError) {
	var w struct {
		RoomID      string  `json:"roomid"`
		RoomTheme   string  `json:"room_theme"`
		MemberCount *uint64 `json:"member_count"`
		ChannelID   string  `json:"channel_id"`
		ChannelName string  `json:"channel_name"`
		RoomBG      string  `json:"room_bg"`
	}
	if e := jsonutil.FromValue(m, &w); e != nil {
		return nil, apierr.Decode()
	}
	owner := listentogetherkit.Profile(mapOrNil(m["user_info"]))
	members := []domain.ListenTogetherProfile{}
	if list, ok := m["member_list"].([]any); ok {
		for _, mr := range list {
			if mm, ok := mr.(map[string]any); ok {
				members = append(members, listentogetherkit.Profile(mm))
			}
		}
	}
	var current *domain.ListenTogetherRoomSong
	if sm, ok := m["song_info"].(map[string]any); ok && len(sm) > 0 {
		rs, apiErr := listentogetherkit.Song(sm)
		if apiErr != nil {
			return nil, apiErr
		}
		current = rs
	}
	var bg *string
	if w.RoomBG != "" {
		v := domain.CoverURL(w.RoomBG)
		bg = &v
	}
	return &domain.ListenTogetherRoom{
		ID:            w.RoomID,
		Name:          w.RoomTheme,
		Owner:         owner,
		MemberCount:   w.MemberCount,
		BackgroundURL: bg,
		ChannelID:     w.ChannelID,
		ChannelName:   w.ChannelName,
		CurrentSong:   current,
		Members:       members,
		Extension:     listentogetherkit.Remaining(m, roomEntryConsumedKeys...),
	}, nil
}

var detailConsumedKeys = []string{
	"roomid", "room_theme", "userid", "nick_name", "user_pic", "online_user_count",
	"all_user_count", "room_privacy", "room_status", "switch", "room_bg_content", "global_collection_id",
}

func detail(data any) (*domain.ListenTogetherRoom, *apierr.ApiError) {
	obj, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var w struct {
		RoomID          string  `json:"roomid"`
		RoomTheme       string  `json:"room_theme"`
		UserID          string  `json:"userid"`
		NickName        string  `json:"nick_name"`
		UserPic         string  `json:"user_pic"`
		OnlineUserCount *uint64 `json:"online_user_count"`
		AllUserCount    *uint64 `json:"all_user_count"`
		RoomPrivacy     *uint32 `json:"room_privacy"`
		RoomStatus      *uint32 `json:"room_status"`
		GlobalCollID    string  `json:"global_collection_id"`
	}
	if e := jsonutil.FromValue(obj, &w); e != nil {
		return nil, apierr.Decode()
	}
	ext := listentogetherkit.Remaining(obj, detailConsumedKeys...)
	if ext == nil {
		ext = map[string]any{}
	}
	if w.AllUserCount != nil {
		ext["all_user_count"] = *w.AllUserCount
	}
	var chatCode *uint32
	if sw, ok := obj["switch"].(map[string]any); ok {
		chatCode = jsonutil.OptionalUint32(sw["chat"])
		if extra := listentogetherkit.Remaining(sw, "chat"); extra != nil {
			ext["switch"] = extra
		}
	}
	var bg *string
	if bgc, ok := obj["room_bg_content"].(map[string]any); ok {
		if img, ok := bgc["bg_img"].(string); ok && img != "" {
			v := domain.CoverURL(img)
			bg = &v
		}
		if extra := listentogetherkit.Remaining(bgc, "bg_img"); extra != nil {
			ext["room_bg_content"] = extra
		}
	}
	var avatar *string
	if w.UserPic != "" {
		v := domain.CoverURL(w.UserPic)
		avatar = &v
	}
	memberCount := w.OnlineUserCount
	if memberCount == nil {
		memberCount = w.AllUserCount
	}
	return &domain.ListenTogetherRoom{
		ID:            w.RoomID,
		Name:          w.RoomTheme,
		Owner:         domain.ListenTogetherProfile{ID: w.UserID, Name: w.NickName, AvatarURL: avatar},
		MemberCount:   memberCount,
		PrivacyCode:   w.RoomPrivacy,
		ChatCode:      chatCode,
		ActiveCode:    w.RoomStatus,
		BackgroundURL: bg,
		ChannelID:     w.GlobalCollID,
		CurrentSong:   nil,
		Members:       []domain.ListenTogetherProfile{},
		Extension:     ext,
	}, nil
}

func members(data any) (*domain.ListenTogetherMembers, *apierr.ApiError) {
	obj, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	items := []domain.ListenTogetherProfile{}
	if list, ok := obj["member_list"].([]any); ok {
		for _, mr := range list {
			if mm, ok := mr.(map[string]any); ok {
				items = append(items, listentogetherkit.Profile(mm))
			}
		}
	}
	return &domain.ListenTogetherMembers{Items: items, Total: jsonutil.OptionalUint(obj["total"])}, nil
}

var playlistConsumedKeys = []string{"songs_info", "list_version", "quantity", "timestamp"}

func playlist(data any) (*domain.ListenTogetherRoomPlaylist, *apierr.ApiError) {
	obj, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	items := []domain.ListenTogetherRoomSong{}
	if list, ok := obj["songs_info"].([]any); ok {
		for _, sr := range list {
			sm, ok := sr.(map[string]any)
			if !ok {
				return nil, apierr.Decode()
			}
			rs, apiErr := listentogetherkit.Song(sm)
			if apiErr != nil {
				return nil, apiErr
			}
			items = append(items, *rs)
		}
	}
	version, _ := obj["list_version"].(string)
	return &domain.ListenTogetherRoomPlaylist{
		Items:            items,
		Version:          version,
		Quantity:         jsonutil.OptionalUint(obj["quantity"]),
		TimestampSeconds: jsonutil.OptionalUint(obj["timestamp"]),
		Extension:        listentogetherkit.Remaining(obj, playlistConsumedKeys...),
	}, nil
}

var syncConsumedKeys = []string{"progress_info", "song_info", "list_version", "pause", "play_mode", "timestamp"}

func syncPlayback(data any) (*domain.ListenTogetherRoomPlayback, *apierr.ApiError) {
	obj, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	var progress map[string]any
	if pi, ok := obj["progress_info"].(map[string]any); ok {
		progress = pi
	}
	ext := listentogetherkit.Remaining(obj, syncConsumedKeys...)
	if ext == nil {
		ext = map[string]any{}
	}
	if extra := listentogetherkit.Remaining(progress, "cur_song", "album_audio_id", "progress"); extra != nil {
		ext["progress_info"] = extra
	}
	songs := []domain.ListenTogetherRoomSong{}
	if list, ok := obj["song_info"].([]any); ok {
		for _, sr := range list {
			sm, ok := sr.(map[string]any)
			if !ok {
				return nil, apierr.Decode()
			}
			rs, apiErr := listentogetherkit.Song(sm)
			if apiErr != nil {
				return nil, apiErr
			}
			songs = append(songs, *rs)
		}
	}
	var position *uint64
	if p := jsonutil.OptionalUint(progress["progress"]); p != nil {
		if *p > ^uint64(0)/1000 {
			return nil, apierr.NumericOverflow()
		}
		v := *p * 1000
		position = &v
	}
	var hash, songID string
	if progress != nil {
		hash, _ = progress["cur_song"].(string)
		songID, _ = progress["album_audio_id"].(string)
	}
	version, _ := obj["list_version"].(string)
	return &domain.ListenTogetherRoomPlayback{
		Hash:             hash,
		SongID:           songID,
		PositionMS:       position,
		PauseCode:        jsonutil.OptionalUint32(obj["pause"]),
		PlayModeCode:     jsonutil.OptionalUint32(obj["play_mode"]),
		TimestampSeconds: jsonutil.OptionalUint(obj["timestamp"]),
		Version:          version,
		Songs:            songs,
		ProviderExt:      ext,
	}, nil
}

func orders(data any) (*domain.ListenTogetherSongOrders, *apierr.ApiError) {
	obj, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	items := []domain.ListenTogetherSongOrder{}
	if list, ok := obj["list"].([]any); ok {
		for _, or := range list {
			m, ok := or.(map[string]any)
			if !ok {
				return nil, apierr.Decode()
			}
			song, apiErr := listentogetherkit.Song(mapOrNil(m["song_info"]))
			if apiErr != nil {
				return nil, apiErr
			}
			items = append(items, domain.ListenTogetherSongOrder{
				Song:      *song,
				Requester: listentogetherkit.Profile(mapOrNil(m["user_info"])),
			})
		}
	}
	return &domain.ListenTogetherSongOrders{Items: items, Total: jsonutil.OptionalUint(obj["total"])}, nil
}

var sourceConsumedKeys = []string{
	"url", "extName", "timeLength", "fileSize", "bitRate", "volume",
	"volume_gain", "volume_peak", "status",
}

func source(data any) (*domain.ListenTogetherAudioSource, *apierr.ApiError) {
	obj, ok := data.(map[string]any)
	if !ok {
		return nil, apierr.Decode()
	}
	urls := []string{}
	if arr, ok := obj["url"].([]any); ok {
		for _, u := range arr {
			if s, ok := u.(string); ok {
				urls = append(urls, s)
			}
		}
	}
	extension, _ := obj["extName"].(string)
	return &domain.ListenTogetherAudioSource{
		URLs:        urls,
		DurationMS:  songfacts.Mul1000(jsonutil.OptionalUint(obj["timeLength"])),
		SizeBytes:   jsonutil.OptionalUint(obj["fileSize"]),
		BitRateBPS:  jsonutil.OptionalUint(obj["bitRate"]),
		Extension:   extension,
		Volume:      jsonutil.OptionalFloat(obj["volume"]),
		VolumeGain:  jsonutil.OptionalFloat(obj["volume_gain"]),
		VolumePeak:  jsonutil.OptionalFloat(obj["volume_peak"]),
		StatusCode:  jsonutil.OptionalUint32(obj["status"]),
		ProviderExt: listentogetherkit.Remaining(obj, sourceConsumedKeys...),
	}, nil
}

func command(data any) (*domain.ListenTogetherCommandResult, *apierr.ApiError) {
	var w struct {
		ListVersion string `json:"list_version"`
	}
	if obj, ok := data.(map[string]any); ok {
		if e := jsonutil.FromValue(obj, &w); e != nil {
			return nil, apierr.Decode()
		}
	}
	return &domain.ListenTogetherCommandResult{Version: w.ListVersion}, nil
}

func mapOrNil(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func itoa(v uint32) string { return itoa64(uint64(v)) }
func itoa64(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
