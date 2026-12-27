package listen_together_music

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/domain/jsonutil"
)

type fakeClient struct {
	ep    apiutil.Endpoint
	resp  []byte
	err   error
	calls int
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.calls++
	f.ep = ep
	return f.resp, f.err
}

func validID() apiutil.Identity { return apiutil.Identity{UserID: 1, Token: "t"} }

func parse(t *testing.T, s string) any {
	t.Helper()
	v, err := jsonutil.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

const song = `{"hash":"H1","mixsongid":"S1","song_name":"T1","singername":"A1"}`

func TestRooms(t *testing.T) {
	data := parse(t, `{"list":[{"roomid":"r1","room_theme":"room","member_count":3,"user_info":{"userid":"1356704987","nick_name":"owner"},"member_list":[{"userid":"u2","nick_name":"m2"}],"song_info":`+song+`,"channel_id":"c","channel_name":"cn","room_bg":"https://b/{size}.jpg","extra":"keep"}],"is_end":0,"last_id":42}`)
	page, err := rooms(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items=%d", len(page.Items))
	}
	r := page.Items[0]
	if r.ID != "r1" || r.Owner.ID != "1356704987" || r.MemberCount == nil || *r.MemberCount != 3 {
		t.Fatalf("room=%+v", r)
	}
	if r.CurrentSong == nil || r.CurrentSong.Song.Title != "T1" {
		t.Fatalf("current=%+v", r.CurrentSong)
	}
	if len(r.Members) != 1 || r.Members[0].ID != "u2" {
		t.Fatalf("members=%+v", r.Members)
	}
	if r.BackgroundURL == nil || *r.BackgroundURL != "https://b/240.jpg" {
		t.Fatalf("bg=%v", r.BackgroundURL)
	}
	if page.Ended == nil || *page.Ended != false || page.Cursor == nil || *page.Cursor != 42 {
		t.Fatalf("page ended/cursor=%+v", page)
	}
	if r.Extension["extra"] != "keep" {
		t.Fatalf("ext=%v", r.Extension)
	}
}

func TestDetail(t *testing.T) {
	data := parse(t, `{"roomid":"r","room_theme":"n","userid":"o","nick_name":"on","user_pic":"","online_user_count":2,"all_user_count":5,"room_privacy":2,"room_status":1,"switch":{"chat":1},"room_bg_content":{"bg_img":"https://b/{size}.jpg"},"global_collection_id":"g","all_extra":1}`)
	r, err := detail(data)
	if err != nil {
		t.Fatal(err)
	}
	if r.ID != "r" || r.Owner.ID != "o" || r.MemberCount == nil || *r.MemberCount != 2 {
		t.Fatalf("room=%+v", r)
	}
	if r.PrivacyCode == nil || *r.PrivacyCode != 2 || r.ChatCode == nil || *r.ChatCode != 1 || r.ActiveCode == nil || *r.ActiveCode != 1 {
		t.Fatalf("codes=%+v", r)
	}
	if r.ChannelID != "g" || r.BackgroundURL == nil || *r.BackgroundURL != "https://b/240.jpg" {
		t.Fatalf("channel/bg=%+v", r)
	}
	if r.Extension["all_user_count"] != uint64(5) || r.Extension["all_extra"] != json.Number("1") {
		t.Fatalf("ext=%v", r.Extension)
	}
}

func TestPlaylistAndSync(t *testing.T) {
	pl, err := playlist(parse(t, `{"songs_info":[`+song+`],"list_version":"1","quantity":1,"timestamp":10,"pl_extra":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if pl.Version != "1" || pl.Quantity == nil || *pl.Quantity != 1 || len(pl.Items) != 1 {
		t.Fatalf("playlist=%+v", pl)
	}
	if pl.Extension["pl_extra"] != true {
		t.Fatalf("ext=%v", pl.Extension)
	}

	sy, err := syncPlayback(parse(t, `{"progress_info":{"cur_song":"H","album_audio_id":"S","progress":5},"song_info":[`+song+`],"list_version":"2","pause":2,"play_mode":1,"timestamp":9,"sy_extra":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if sy.Hash != "H" || sy.SongID != "S" || sy.PositionMS == nil || *sy.PositionMS != 5000 {
		t.Fatalf("sync=%+v", sy)
	}
	if sy.PauseCode == nil || *sy.PauseCode != 2 || sy.PlayModeCode == nil || *sy.PlayModeCode != 1 || sy.Version != "2" || len(sy.Songs) != 1 {
		t.Fatalf("sync fields=%+v", sy)
	}
	if sy.ProviderExt["sy_extra"] != json.Number("1") {
		t.Fatalf("sync ext=%v", sy.ProviderExt)
	}

	if _, e := syncPlayback(parse(t, `{"progress_info":{"progress":18446744073709551615}}`)); e == nil || e.Kind != apierr.KindNumericOverflow {
		t.Fatalf("溢出应 numeric_overflow: %+v", e)
	}
}

func TestOrdersAndSource(t *testing.T) {
	or, err := orders(parse(t, `{"list":[{"song_info":`+song+`,"user_info":{"userid":"u"}},{"user_info":{"userid":"u2"}}],"total":2}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(or.Items) != 2 || or.Total == nil || *or.Total != 2 {
		t.Fatalf("orders=%+v", or)
	}
	if or.Items[0].Song.Song.ID != "S1" || or.Items[0].Requester.ID != "u" {
		t.Fatalf("order0=%+v", or.Items[0])
	}
	if or.Items[1].Song.Song.ID != "" || or.Items[1].Requester.ID != "u2" {
		t.Fatalf("order1=%+v", or.Items[1])
	}

	src, err := source(parse(t, `{"url":["a.kgs"],"extName":"mp3","timeLength":730,"fileSize":10,"bitRate":128000,"volume":1.0,"status":1,"src_extra":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(src.URLs) != 1 || src.Extension != "mp3" || src.DurationMS == nil || *src.DurationMS != 730000 {
		t.Fatalf("source=%+v", src)
	}
	if src.BitRateBPS == nil || *src.BitRateBPS != 128000 || src.StatusCode == nil || *src.StatusCode != 1 {
		t.Fatalf("source bits=%+v", src)
	}
	if src.ProviderExt["src_extra"] != "x" {
		t.Fatalf("source ext=%v", src.ProviderExt)
	}

	cmd, err := command(parse(t, `{"list_version":"3","other":1}`))
	if err != nil || cmd.Version != "3" {
		t.Fatalf("command=%+v %v", cmd, err)
	}
	if cmd, _ := command("nope"); cmd.Version != "" {
		t.Fatalf("非对象 command=%+v", cmd)
	}
}

func TestExecuteRequestAssembly(t *testing.T) {
	// Sync：POST + roomid/frm 参数 + 空对象 body。
	c := &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{"list_version":"1"}}`)}
	if _, e := Execute(context.Background(), c, validID(), Query{Action: ActionSync, RoomID: "r1"}); e != nil {
		t.Fatal(e)
	}
	if c.ep.Path != "/youth/v1/genting/music_sync_player" || c.ep.Method != "POST" {
		t.Fatalf("sync ep=%+v", c.ep)
	}
	if c.ep.Params["roomid"] != "r1" || c.ep.Params["frm"] != "2" {
		t.Fatalf("sync params=%v", c.ep.Params)
	}
	if string(c.ep.Body) != "{}" {
		t.Fatalf("sync body=%s", c.ep.Body)
	}

	// List：page 从 1 变 0，body 是 {"data":[]}。
	c = &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{"list":[]}}`)}
	if _, e := Execute(context.Background(), c, validID(), Query{Action: ActionList, Page: 1, PageSize: 20, Tags: "pop"}); e != nil {
		t.Fatal(e)
	}
	if c.ep.Params["page"] != "0" || c.ep.Params["pagesize"] != "20" || c.ep.Params["room_biz"] != "1009" || c.ep.Params["tags"] != "pop" {
		t.Fatalf("list params=%v", c.ep.Params)
	}
	var lbody map[string]any
	_ = json.Unmarshal(c.ep.Body, &lbody)
	if _, ok := lbody["data"]; !ok {
		t.Fatalf("list body=%v", lbody)
	}

	// RecentPlaylist：空体（不是 {}）。
	c = &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	if _, e := Execute(context.Background(), c, validID(), Query{Action: ActionRecentPlaylist, RoomID: "r1"}); e != nil {
		t.Fatal(e)
	}
	if len(c.ep.Body) != 0 {
		t.Fatalf("recent 应为空体: %q", c.ep.Body)
	}

	// AddSongs：requester 非空 → action 4 + order_userid/source 参数 + audios 带 fid。
	c = &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{"list_version":"9"}}`)}
	ref := domain.ListenTogetherAudioRef{Hash: "H", SongID: "S"}
	if _, e := Execute(context.Background(), c, validID(), Query{Action: ActionAddSongs, RoomID: "r1", Audios: []domain.ListenTogetherAudioRef{ref}, Version: "1", RequesterID: "u1"}); e != nil {
		t.Fatal(e)
	}
	if c.ep.Params["order_userid"] != "u1" || c.ep.Params["source"] != "1" {
		t.Fatalf("add params=%v", c.ep.Params)
	}
	var abody map[string]any
	_ = json.Unmarshal(c.ep.Body, &abody)
	if abody["action"] != float64(4) {
		t.Fatalf("add action=%v", abody["action"])
	}
	audios, _ := abody["audios"].([]any)
	if len(audios) != 1 {
		t.Fatalf("audios=%v", abody["audios"])
	}
	if a0, _ := audios[0].(map[string]any); a0["fid"] != float64(0) {
		t.Fatalf("audio 应带 fid=0: %v", audios[0])
	}

	// PlaybackUrl：匿名先 authentication，不发请求。
	c = &fakeClient{}
	if _, e := Execute(context.Background(), c, apiutil.Identity{}, Query{Action: ActionPlaybackURL, RoomID: "r1", Audio: &ref}); e == nil || e.Kind != apierr.KindAuthentication || c.calls != 0 {
		t.Fatalf("匿名 playback 应 authentication: %+v calls=%d", e, c.calls)
	}

	// PlaybackUrl：合法身份 → body 带 roomid + audio（不带 fid）。
	c = &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{"url":["x"],"extName":"mp3"}}`)}
	if _, e := Execute(context.Background(), c, validID(), Query{Action: ActionPlaybackURL, RoomID: "r1", Audio: &ref}); e != nil {
		t.Fatal(e)
	}
	var pbody map[string]any
	_ = json.Unmarshal(c.ep.Body, &pbody)
	if pbody["roomid"] != "r1" {
		t.Fatalf("playback body=%v", pbody)
	}
	audio, _ := pbody["audio"].(map[string]any)
	if audio["hash"] != "H" || audio["mixsongid"] != "S" {
		t.Fatalf("playback audio=%v", audio)
	}
	if _, ok := audio["fid"]; ok {
		t.Fatal("playback audio 不应带 fid")
	}
}
