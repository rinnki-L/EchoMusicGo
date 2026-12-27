package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"probe/apiutil"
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
