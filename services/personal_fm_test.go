package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"probe/api/personal_fm"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

// fmBatchJSON 组装一条成功的私人 FM 响应；songs 是 song_list 的原始成员。
func fmBatchJSON(songs ...string) []byte {
	return []byte(`{"status":1,"error_code":0,"data":{"cur_mark":"batch","song_list":[` +
		strings.Join(songs, ",") + `]}}`)
}

// decodeJSONBody 把端点 body 解成 map，数字按 float64 比较。
func decodeJSONBody(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("body 不是合法 JSON: %v", err)
	}
	return body
}

func TestPersonalFMNextMapsSongsAndParams(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeClient{responses: [][]byte{fmBatchJSON(
		`{"hash":"H1","mixsongid":"MIX1","songname":"歌一","author_name":"歌手甲",`+
			`"rec_song_info":{"rec_desc":"因为你爱听","similar_desc":"0.9"},"cur_mark":"mk1"}`,
		`{"hash":"H2","mixsongid":"MIX2","songname":"歌二","cur_mark":"mk2"}`,
	)}}
	svc := NewPersonalFM(st, c)

	songs, err := svc.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 2 {
		t.Fatalf("曲目数=%d, want 2", len(songs))
	}
	first := songs[0]
	if first.ID != "MIX1" || first.Hash != "H1" || first.Title != "歌一" {
		t.Fatalf("首曲映射不符: %+v", first.SongSummary)
	}
	if len(first.Artists) != 1 || first.Artists[0].Name != "歌手甲" {
		t.Fatalf("歌手应回退 author_name: %+v", first.Artists)
	}
	if first.PersonalFm.Mark != "mk1" || first.PersonalFm.Similarity != "0.9" {
		t.Fatalf("FM 元数据不符: %+v", first.PersonalFm)
	}
	if first.Metadata.Recommendation.Headline != "因为你爱听" {
		t.Fatalf("推荐理由不符: %+v", first.Metadata.Recommendation)
	}

	// 请求装配：private FM 端点 + 缺省 play/normal + 各计数字段。
	if len(c.endpoints) != 1 {
		t.Fatalf("应只请求一次，实际 %d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/personal_recommend" ||
		ep.Router != "persnfm.service.kugou.com" || ep.Method != "POST" {
		t.Fatalf("端点不符: %+v", ep)
	}
	body := decodeJSONBody(t, ep.Body)
	for key, want := range map[string]any{
		"action": "play", "mode": "normal",
		"song_pool_id": float64(0), "remain_songcnt": float64(0),
		"is_overplay": float64(0), "appid": float64(3116), "userid": float64(900001),
	} {
		if body[key] != want {
			t.Errorf("body[%s]=%v, want %v", key, body[key], want)
		}
	}
	for _, key := range []string{"hash", "cur_mark", "songid", "playtime"} {
		if _, ok := body[key]; ok {
			t.Errorf("Next 不应带可选字段 %s: %v", key, body[key])
		}
	}
}

func TestPersonalFMNextEmpty(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeClient{responses: [][]byte{fmBatchJSON()}}
	svc := NewPersonalFM(st, c)

	songs, err := svc.Next(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(songs) != 0 {
		t.Fatalf("空结果应返回 0 首，实际 %d", len(songs))
	}
}

func TestPersonalFMNextErrors(t *testing.T) {
	st := loggedInStore(t)

	// 业务失败：原样上抛，不当空结果。
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":0,"error_code":20010,"data":{}}`)}}
	svc := NewPersonalFM(st, c)
	if _, err := svc.Next(context.Background()); err == nil {
		t.Fatal("业务失败应报错")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindBusiness {
		t.Fatalf("应为 business 错误，实际 %v", err)
	}

	// 传输失败。
	c = &fakeClient{err: errors.New("connection reset")}
	svc = NewPersonalFM(st, c)
	if _, err := svc.Next(context.Background()); err == nil {
		t.Fatal("传输失败应报错")
	}
}

func TestPersonalFMRequiresLoginAndClient(t *testing.T) {
	// 匿名身份：api 层在组装 body 时拒绝，不发请求。
	c := &fakeClient{}
	svc := NewPersonalFM(openStore(t), c)
	if _, err := svc.Next(context.Background()); err == nil {
		t.Fatal("未登录应报错")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindAuthentication {
		t.Fatalf("应为 authentication 错误，实际 %v", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("未登录不应发请求，实际 %d 次", len(c.endpoints))
	}

	// 缺客户端：ready 直接失败。
	svc = NewPersonalFM(loggedInStore(t), nil)
	if _, err := svc.Next(context.Background()); err == nil {
		t.Fatal("缺传输客户端应报错")
	}
}

func TestPersonalFMFetchParameters(t *testing.T) {
	st := loggedInStore(t)
	c := &fakeClient{responses: [][]byte{fmBatchJSON()}}
	svc := NewPersonalFM(st, c)

	songID, playtime := uint64(42), uint64(7)
	_, err := svc.Fetch(context.Background(), FMRequest{
		Mode: personal_fm.ModeRadio, Action: personal_fm.ActionGarbage,
		SongPoolID: 2, RemainSongCnt: 9, IsOverplay: true,
		Hash: "HH", SongID: &songID, Playtime: &playtime, CurMark: "mm",
	})
	if err != nil {
		t.Fatal(err)
	}
	body := decodeJSONBody(t, c.endpoints[0].Body)
	for key, want := range map[string]any{
		"mode": "radio", "action": "garbage", "song_pool_id": float64(2),
		"remain_songcnt": float64(9), "is_overplay": float64(1),
		"hash": "HH", "cur_mark": "mm", "songid": float64(42), "playtime": float64(7),
	} {
		if body[key] != want {
			t.Errorf("body[%s]=%v, want %v", key, body[key], want)
		}
	}

	// song_pool_id>2 由 api 层拒绝。
	_, err = svc.Fetch(context.Background(), FMRequest{SongPoolID: 3})
	if err == nil {
		t.Fatal("song_pool_id>2 应报错")
	} else if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindInput {
		t.Fatalf("应为 input 错误，实际 %v", err)
	}
}

func TestPersonalFMGarbageUsesAudioIDFallback(t *testing.T) {
	st := loggedInStore(t)

	// 无 audio_id：songid 回退 MixSongID（song.ID 的十进制）。
	c := &fakeClient{responses: [][]byte{fmBatchJSON()}}
	svc := NewPersonalFM(st, c)
	song := domain.SearchSong{SongSummary: domain.SongSummary{ID: "555", Hash: "HH"}}
	if err := svc.Garbage(context.Background(), song, " mk ", 5000); err != nil {
		t.Fatal(err)
	}
	body := decodeJSONBody(t, c.endpoints[0].Body)
	for key, want := range map[string]any{
		"action": "garbage", "hash": "HH", "songid": float64(555),
		"cur_mark": "mk", "playtime": float64(5),
	} {
		if body[key] != want {
			t.Errorf("body[%s]=%v, want %v", key, body[key], want)
		}
	}

	// 有 audio_id 时优先它，而不是 MixSongID。
	c = &fakeClient{responses: [][]byte{fmBatchJSON()}}
	svc = NewPersonalFM(st, c)
	audioID := uint64(777)
	song = domain.SearchSong{
		AudioID:     &audioID,
		SongSummary: domain.SongSummary{ID: "555", Hash: "HH"},
	}
	if err := svc.Garbage(context.Background(), song, "", 0); err != nil {
		t.Fatal(err)
	}
	body = decodeJSONBody(t, c.endpoints[0].Body)
	if body["songid"] != float64(777) {
		t.Fatalf("应优先 audio_id: %v", body["songid"])
	}
	if _, ok := body["playtime"]; ok {
		t.Fatalf("playtimeMS=0 不应带 playtime: %v", body["playtime"])
	}
	if _, ok := body["cur_mark"]; ok {
		t.Fatalf("空 mark 不应带 cur_mark: %v", body["cur_mark"])
	}
}
