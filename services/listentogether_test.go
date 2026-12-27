package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

type ltCall struct {
	resp []byte
	err  error
}

type ltFake struct {
	calls     []ltCall
	endpoints []apiutil.Endpoint
}

func (f *ltFake) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	i := len(f.endpoints)
	f.endpoints = append(f.endpoints, ep)
	if i >= len(f.calls) {
		return nil, errors.New("unexpected extra call")
	}
	return f.calls[i].resp, f.calls[i].err
}

func TestListenTogetherRoomsUsesGateway(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{{resp: []byte(`{"status":1,"error_code":0,"data":{"list":[{"roomid":"r1","room_theme":"room","user_info":{"userid":"1","nick_name":"o"}}],"is_end":0,"last_id":5}}`)}}}
	page, err := NewListenTogether(st, c).Rooms(context.Background(), 1, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "r1" || page.Items[0].Owner.ID != "1" {
		t.Fatalf("page=%+v", page)
	}
	if c.endpoints[0].Path != "/youth/v2/genting/recommend" || c.endpoints[0].Origin != apiutil.OriginGateway {
		t.Fatalf("endpoint=%+v", c.endpoints[0])
	}
	if c.endpoints[0].Params["page"] != "0" || c.endpoints[0].Params["pagesize"] != "20" {
		t.Fatalf("params=%v", c.endpoints[0].Params)
	}
}

func TestListenTogetherChatSendAndHistory(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{
		{resp: []byte(`{"status":1,"error_code":0,"data":{"msgid":"777"}}`)},
		{resp: []byte(`{"status":1,"error_code":0,"data":{"list":[{"msgid":"1","uid":"9","message":{"alert":"hi","nickname":"n","msgtype":801}}],"is_end":1}}`)},
	}}
	svc := NewListenTogether(st, c)
	sent, err := svc.ChatSend(context.Background(), "r1", "hello", "n", "a")
	if err != nil {
		t.Fatal(err)
	}
	if sent.MessageID != "777" || c.endpoints[0].Path != "/rmservice/v1/group/chat" {
		t.Fatalf("sent=%+v ep=%s", sent, c.endpoints[0].Path)
	}
	page, err := svc.ChatHistory(context.Background(), "r1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Text != "hi" {
		t.Fatalf("history=%+v", page)
	}
}

func TestListenTogetherTickHeartbeatAndSync(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{
		{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)},
		{resp: []byte(`{"status":1,"error_code":0,"data":{"progress_info":{"cur_song":"H","album_audio_id":"S","progress":3},"song_info":[],"list_version":"1"}}`)},
	}}
	sync := NewListenTogether(st, c).NewSync("r1", 60)
	base := time.Unix(1700000000, 0)
	res := sync.Tick(context.Background(), base)
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if !res.Hearted || res.Rejoined {
		t.Fatalf("tick=%+v", res)
	}
	if res.Playback == nil || res.Playback.Hash != "H" || res.Playback.PositionMS == nil || *res.Playback.PositionMS != 3000 {
		t.Fatalf("playback=%+v", res.Playback)
	}
	if c.endpoints[0].Path != "/rmservice/v1/group/heartbeat" || c.endpoints[1].Path != "/youth/v1/genting/music_sync_player" {
		t.Fatalf("paths=%s,%s", c.endpoints[0].Path, c.endpoints[1].Path)
	}
}

func TestListenTogetherTickReconnects(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{
		{err: errors.New("boom")}, // 心跳：传输失败 → 触发重连
		{resp: []byte(`{"status":1,"error_code":0,"data":{"groupid":"","is_owner":0}}`)},                       // State：已不在房间
		{resp: []byte(`{"status":1,"error_code":0,"data":{"groupid":"r1","heartbeat_interval":30}}`)},          // Join：重新加入
		{resp: []byte(`{"status":1,"error_code":0,"data":{"progress_info":{"cur_song":"H"},"song_info":[]}}`)}, // 重试 Sync 成功
	}}
	sync := NewListenTogether(st, c).NewSync("r1", 60)
	res := sync.Tick(context.Background(), time.Unix(1700000000, 0))
	if res.Err != nil {
		t.Fatal(res.Err)
	}
	if !res.Rejoined || sync.Reconnects() != 1 {
		t.Fatalf("tick=%+v reconnects=%d", res, sync.Reconnects())
	}
	if res.Playback == nil || res.Playback.Hash != "H" {
		t.Fatalf("playback=%+v", res.Playback)
	}
	want := []string{
		"/rmservice/v1/group/heartbeat",
		"/rmservice/v1/group/info",
		"/rmservice/v1/group/join",
		"/youth/v1/genting/music_sync_player",
	}
	for i, p := range want {
		if c.endpoints[i].Path != p {
			t.Fatalf("endpoint[%d]=%s want %s", i, c.endpoints[i].Path, p)
		}
	}
}

func TestListenTogetherTickAuthFailureStops(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{{resp: []byte(`{"status":0,"error_code":51002}`)}}}
	sync := NewListenTogether(st, c).NewSync("r1", 60)
	res := sync.Tick(context.Background(), time.Unix(1700000000, 0))
	if res.Err == nil || !ltIsAuth(res.Err) {
		t.Fatalf("应认证失败: %+v", res)
	}
	if sync.Reconnects() != 0 || len(c.endpoints) != 1 {
		t.Fatalf("认证失败不应重连: reconnects=%d calls=%d", sync.Reconnects(), len(c.endpoints))
	}
}

func TestListenTogetherTickHeartbeatInterval(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{
		{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)},               // heartbeat
		{resp: []byte(`{"status":1,"error_code":0,"data":{"song_info":[]}}`)}, // sync
		{resp: []byte(`{"status":1,"error_code":0,"data":{"song_info":[]}}`)}, // sync（未到心跳点）
	}}
	sync := NewListenTogether(st, c).NewSync("r1", 60)
	t0 := time.Unix(1700000000, 0)
	if r := sync.Tick(context.Background(), t0); r.Err != nil || !r.Hearted {
		t.Fatalf("first tick=%+v", r)
	}
	if r := sync.Tick(context.Background(), t0.Add(30*time.Second)); r.Err != nil || r.Hearted {
		t.Fatalf("30s 不该再心跳: %+v", r)
	}
	if len(c.endpoints) != 3 {
		t.Fatalf("endpoints=%d", len(c.endpoints))
	}
}

func TestListenTogetherAnonymousRejected(t *testing.T) {
	st := openStore(t) // 无凭证 → 匿名
	c := &ltFake{calls: []ltCall{{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)}}}
	_, err := NewListenTogether(st, c).RoomHeartbeat(context.Background(), "r1")
	if err == nil || !ltIsAuth(err) {
		t.Fatalf("匿名应认证失败: %v", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatal("匿名不应发请求")
	}
}

// ltRouter 按请求路径返回最小合法响应，用于一次性覆盖所有业务方法的装配路径。
type ltRouter struct{ endpoints []apiutil.Endpoint }

func (f *ltRouter) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return ltResponseFor(ep.Path), nil
}

func ltResponseFor(path string) []byte {
	switch path {
	case "/rmservice/v1/group/create", "/rmservice/v1/user/get_status", "/rmservice/v1/group/join",
		"/rmservice/v1/group/info", "/rmservice/v1/group/heartbeat", "/rmservice/v1/group/leave",
		"/rmservice/v1/group/dismiss", "/rmservice/v1/group/update_info":
		return []byte(`{"status":1,"error_code":0,"data":{"groupid":"r1","is_owner":1,"heartbeat_interval":60}}`)
	case "/youth/v2/genting/recommend", "/youth/v1/genting/history":
		return []byte(`{"status":1,"error_code":0,"data":{"list":[],"is_end":1}}`)
	case "/youth/v1/genting/get_musicroom_info":
		return []byte(`{"status":1,"error_code":0,"data":{"roomid":"r1","room_theme":"房"}}`)
	case "/youth/v1/genting/get_musicroom_member":
		return []byte(`{"status":1,"error_code":0,"data":{"member_list":[],"total":0}}`)
	case "/youth/v1/genting/music_sync_player":
		return []byte(`{"status":1,"error_code":0,"data":{"progress_info":{},"song_info":[]}}`)
	case "/youth/v1/genting/music_reqcmd":
		return []byte(`{"status":1,"error_code":0,"data":{"url":[],"extName":"mp3"}}`)
	case "/youth/v1/genting/song_order_list":
		return []byte(`{"status":1,"error_code":0,"data":{"list":[],"total":0}}`)
	case "/youth/v1/genting/music_fetch_list", "/youth/v1/genting/music_recent_list":
		return []byte(`{"status":1,"error_code":0,"data":{"songs_info":[],"list_version":"1"}}`)
	case "/rmservice/v1/group/msg_history":
		return []byte(`{"status":1,"error_code":0,"data":{"list":[],"is_end":1}}`)
	case "/rmservice/v1/group/chat":
		return []byte(`{"status":1,"error_code":0,"data":{"msgid":"1"}}`)
	default:
		return []byte(`{"status":1,"error_code":0,"data":{"list_version":"1"}}`)
	}
}

func TestListenTogetherAllMethods(t *testing.T) {
	st := loginStore(t)
	c := &ltRouter{}
	svc := NewListenTogether(st, c)
	ctx := context.Background()
	ref := domain.ListenTogetherAudioRef{Hash: "H", SongID: "S"}
	steps := []func() error{
		func() error { _, e := svc.RoomCreate(ctx, "n", 2, 5); return e },
		func() error { _, e := svc.RoomStatus(ctx, "r1"); return e },
		func() error { _, e := svc.RoomJoin(ctx, "r1"); return e },
		func() error { _, e := svc.RoomState(ctx, "r1"); return e },
		func() error { _, e := svc.RoomHeartbeat(ctx, "r1"); return e },
		func() error { _, e := svc.RoomUpdateChat(ctx, "r1", true); return e },
		func() error { _, e := svc.Rooms(ctx, 1, 20, ""); return e },
		func() error { _, e := svc.History(ctx, 0); return e },
		func() error { _, e := svc.Detail(ctx, "r1"); return e },
		func() error { _, e := svc.Members(ctx, "r1", 20); return e },
		func() error { _, e := svc.Initialize(ctx, "r1", []domain.ListenTogetherAudioRef{ref}, nil); return e },
		func() error { _, e := svc.Sync(ctx, "r1"); return e },
		func() error { _, e := svc.PlaybackURL(ctx, "r1", ref); return e },
		func() error { _, e := svc.SwitchTrack(ctx, "r1", ref, "1", true); return e },
		func() error { _, e := svc.PlayerMode(ctx, "r1", 2); return e },
		func() error { _, e := svc.PlayerSeek(ctx, "r1", 5000); return e },
		func() error { _, e := svc.PlayerPlaying(ctx, "r1", true); return e },
		func() error { _, e := svc.Playlist(ctx, "r1", nil); return e },
		func() error { _, e := svc.RecentPlaylist(ctx, "r1"); return e },
		func() error { _, e := svc.OrderSong(ctx, "r1", ref); return e },
		func() error { _, e := svc.SongOrders(ctx, "r1"); return e },
		func() error { _, e := svc.RemoveSong(ctx, "r1", ref, "u1"); return e },
		func() error {
			_, e := svc.AddSongs(ctx, "r1", []domain.ListenTogetherAudioRef{ref}, "1", "", nil)
			return e
		},
		func() error { _, e := svc.ChatSend(ctx, "r1", "hi", "n", "a"); return e },
		func() error { _, e := svc.ChatHistory(ctx, "r1", ""); return e },
		func() error { _, e := svc.RoomLeave(ctx, "r1"); return e },
		func() error { _, e := svc.RoomDismiss(ctx, "r1"); return e },
	}
	for i, step := range steps {
		if err := step(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if len(c.endpoints) != len(steps) {
		t.Fatalf("endpoints=%d want %d", len(c.endpoints), len(steps))
	}
}

func listenSteps(svc *ListenTogetherService, ctx context.Context) []func() error {
	ref := domain.ListenTogetherAudioRef{Hash: "H", SongID: "S"}
	return []func() error{
		func() error { _, e := svc.RoomCreate(ctx, "n", 2, 5); return e },
		func() error { _, e := svc.RoomStatus(ctx, "r1"); return e },
		func() error { _, e := svc.RoomJoin(ctx, "r1"); return e },
		func() error { _, e := svc.RoomState(ctx, "r1"); return e },
		func() error { _, e := svc.RoomHeartbeat(ctx, "r1"); return e },
		func() error { _, e := svc.RoomUpdateChat(ctx, "r1", true); return e },
		func() error { _, e := svc.Rooms(ctx, 1, 20, ""); return e },
		func() error { _, e := svc.History(ctx, 0); return e },
		func() error { _, e := svc.Detail(ctx, "r1"); return e },
		func() error { _, e := svc.Members(ctx, "r1", 20); return e },
		func() error { _, e := svc.Initialize(ctx, "r1", []domain.ListenTogetherAudioRef{ref}, nil); return e },
		func() error { _, e := svc.Sync(ctx, "r1"); return e },
		func() error { _, e := svc.PlaybackURL(ctx, "r1", ref); return e },
		func() error { _, e := svc.SwitchTrack(ctx, "r1", ref, "1", true); return e },
		func() error { _, e := svc.PlayerMode(ctx, "r1", 2); return e },
		func() error { _, e := svc.PlayerSeek(ctx, "r1", 5000); return e },
		func() error { _, e := svc.PlayerPlaying(ctx, "r1", true); return e },
		func() error { _, e := svc.Playlist(ctx, "r1", nil); return e },
		func() error { _, e := svc.RecentPlaylist(ctx, "r1"); return e },
		func() error { _, e := svc.OrderSong(ctx, "r1", ref); return e },
		func() error { _, e := svc.SongOrders(ctx, "r1"); return e },
		func() error { _, e := svc.RemoveSong(ctx, "r1", ref, "u1"); return e },
		func() error {
			_, e := svc.AddSongs(ctx, "r1", []domain.ListenTogetherAudioRef{ref}, "1", "", nil)
			return e
		},
		func() error { _, e := svc.ChatSend(ctx, "r1", "hi", "n", "a"); return e },
		func() error { _, e := svc.ChatHistory(ctx, "r1", ""); return e },
		func() error { _, e := svc.RoomLeave(ctx, "r1"); return e },
		func() error { _, e := svc.RoomDismiss(ctx, "r1"); return e },
	}
}

func TestListenTogetherMethodsPropagateError(t *testing.T) {
	// ltFake 无预设调用 → 每次请求都返回传输错误，覆盖各方法的 apiErr!=nil 分支。
	st := loginStore(t)
	svc := NewListenTogether(st, &ltFake{})
	ctx := context.Background()
	for i, step := range listenSteps(svc, ctx) {
		if err := step(); err == nil {
			t.Fatalf("step %d 应返回错误", i)
		}
	}
}

func TestListenTogetherReadyErrors(t *testing.T) {
	if _, err := NewListenTogether(nil, &ltFake{}).Rooms(context.Background(), 1, 20, ""); err == nil {
		t.Fatal("nil store 应报错")
	}
	st := loginStore(t)
	if _, err := NewListenTogether(st, nil).ChatSend(context.Background(), "r1", "hi", "n", "a"); err == nil {
		t.Fatal("nil client 应报错")
	}
}

func TestListenTogetherTickSyncRetryReconnect(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{
		{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)},                                                // tick1 heartbeat
		{resp: []byte(`{"status":1,"error_code":0,"data":{"progress_info":{"cur_song":"A"},"song_info":[]}}`)}, // tick1 sync
		{err: errors.New("sync down")},                                                                         // tick2 sync 失败
		{resp: []byte(`{"status":1,"error_code":0,"data":{"groupid":"r1"}}`)},                                  // tick2 State：仍在房间
		{resp: []byte(`{"status":1,"error_code":0,"data":{"progress_info":{"cur_song":"B"},"song_info":[]}}`)}, // tick2 重试 sync
	}}
	sync := NewListenTogether(st, c).NewSync("r1", 60)
	t0 := time.Unix(1700000000, 0)
	if r := sync.Tick(context.Background(), t0); r.Err != nil || !r.Hearted {
		t.Fatalf("tick1=%+v", r)
	}
	r := sync.Tick(context.Background(), t0.Add(3*time.Second))
	if r.Err != nil {
		t.Fatal(r.Err)
	}
	if !r.Rejoined || sync.Reconnects() != 1 || r.Playback == nil || r.Playback.Hash != "B" {
		t.Fatalf("tick2=%+v reconnects=%d", r, sync.Reconnects())
	}
}

func TestListenTogetherTickReconnectJoinFails(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{
		{err: errors.New("hb down")},
		{resp: []byte(`{"status":1,"error_code":0,"data":{"groupid":""}}`)}, // 已不在房间
		{err: errors.New("join down")},                                      // 重新加入失败
	}}
	sync := NewListenTogether(st, c).NewSync("r1", 60)
	r := sync.Tick(context.Background(), time.Unix(1700000000, 0))
	if r.Err == nil || sync.Reconnects() != 0 {
		t.Fatalf("加入失败应报错且不计重连: %+v reconnects=%d", r, sync.Reconnects())
	}
}

func TestListenTogetherIdentityErrors(t *testing.T) {
	// 凭证文件损坏 → Identity 读取报错；所有方法应在请求前返回该错误。
	st := openStore(t)
	if err := st.Write(store.CredentialsFile, "not-an-object", true); err != nil {
		t.Fatal(err)
	}
	svc := NewListenTogether(st, &ltFake{})
	ctx := context.Background()
	for i, step := range listenSteps(svc, ctx) {
		if err := step(); err == nil {
			t.Fatalf("step %d 应因身份读取失败报错", i)
		}
	}
}

func TestListenTogetherReadyErrorsAll(t *testing.T) {
	svc := NewListenTogether(nil, &ltFake{})
	ctx := context.Background()
	for i, step := range listenSteps(svc, ctx) {
		if err := step(); err == nil {
			t.Fatalf("step %d 应因缺少存储报错", i)
		}
	}
}

func TestListenTogetherTickSyncAuth(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{
		{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)},
		{resp: []byte(`{"status":0,"error_code":51002}`)},
	}}
	sync := NewListenTogether(st, c).NewSync("r1", 60)
	r := sync.Tick(context.Background(), time.Unix(1700000000, 0))
	if r.Err == nil || !ltIsAuth(r.Err) || sync.Reconnects() != 0 {
		t.Fatalf("同步认证失败应上抛且不重连: %+v reconnects=%d", r, sync.Reconnects())
	}
}

func TestListenTogetherTickSyncReconnectRetryFails(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{
		{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)},               // heartbeat ok
		{err: errors.New("sync down")},                                        // sync 失败
		{resp: []byte(`{"status":1,"error_code":0,"data":{"groupid":"r1"}}`)}, // state ok（仍在房间）
		{err: errors.New("retry down")},                                       // 重试 sync 仍失败
	}}
	sync := NewListenTogether(st, c).NewSync("r1", 60)
	r := sync.Tick(context.Background(), time.Unix(1700000000, 0))
	if r.Err == nil || !r.Rejoined || sync.Reconnects() != 1 {
		t.Fatalf("重试失败应报错且已重连: %+v reconnects=%d", r, sync.Reconnects())
	}
}

func TestListenTogetherTickReconnectStateFails(t *testing.T) {
	st := loginStore(t)
	c := &ltFake{calls: []ltCall{
		{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)}, // heartbeat ok
		{err: errors.New("sync down")},                          // sync 失败
		{err: errors.New("state down")},                         // state 读取失败 → 重连失败
	}}
	sync := NewListenTogether(st, c).NewSync("r1", 60)
	r := sync.Tick(context.Background(), time.Unix(1700000000, 0))
	if r.Err == nil || sync.Reconnects() != 0 {
		t.Fatalf("重连读取状态失败应报错: %+v", r)
	}
}

func TestLtIsAuthPlainError(t *testing.T) {
	if ltIsAuth(errors.New("plain")) {
		t.Fatal("非 ApiError 不应判为认证失败")
	}
}
