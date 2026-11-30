package personal_fm

import (
	"context"
	"encoding/json"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func decodeBody(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("body 不是合法 JSON: %v", err)
	}
	return body
}

func TestBuildBodyDefaults(t *testing.T) {
	id := apiutil.Identity{UserID: 12, Token: "tok", MID: "mid"}
	const now = uint64(1700000000000)
	raw, err := buildBody(id, Query{}, now)
	if err != nil {
		t.Fatal(err)
	}
	body := decodeBody(t, raw)
	want := map[string]any{
		"appid": float64(3116), "clienttime": float64(now), "mid": "mid",
		"action": "play", "mode": "normal", "is_overplay": float64(0),
		"song_pool_id": float64(0), "platform": "ios", "clientver": float64(11440),
		"fakem": "ca981cfc583a4c37f28d2d49000013c16a0a",
		"key":   apiutil.TimestampKey(now), "userid": float64(12), "kguid": float64(12), "token": "tok",
	}
	for key, value := range want {
		if body[key] != value {
			t.Errorf("body[%s]=%v，期望 %v", key, body[key], value)
		}
	}
	for _, key := range []string{"hash", "cur_mark", "songid", "playtime"} {
		if _, ok := body[key]; ok {
			t.Errorf("空可选字段 %s 不应出现", key)
		}
	}
}

func TestBuildBodyOptionals(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	songID, playtime := uint64(0), uint64(0)
	if _, err := buildBody(id, Query{SongID: &songID, Playtime: &playtime}, 1); err != nil {
		t.Fatal(err)
	}
	songID, playtime = 5, 6
	raw, err := buildBody(id, Query{
		Mode: ModeRadio, Action: ActionGarbage, SongPoolID: 2, RemainSongCnt: 9,
		IsOverplay: true, Hash: "h", SongID: &songID, Playtime: &playtime, CurMark: "m",
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	body := decodeBody(t, raw)
	if body["mode"] != "radio" || body["action"] != "garbage" || body["song_pool_id"] != float64(2) ||
		body["remain_songcnt"] != float64(9) || body["is_overplay"] != float64(1) ||
		body["hash"] != "h" || body["cur_mark"] != "m" ||
		body["songid"] != float64(5) || body["playtime"] != float64(6) {
		t.Fatalf("body=%v", body)
	}
}

func TestBuildBodyValidation(t *testing.T) {
	if _, err := buildBody(apiutil.Identity{}, Query{}, 1); err == nil {
		t.Fatal("匿名应要求登录")
	}
	if _, err := buildBody(apiutil.Identity{UserID: 1, Token: "t"}, Query{SongPoolID: 3}, 1); err == nil {
		t.Fatal("song_pool_id>2 应报错")
	}
}

func TestExecuteEndpoint(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"song_list":[]}}`)}
	id := apiutil.Identity{UserID: 1, Token: "tok"}
	got, err := Execute(context.Background(), c, id, Query{})
	if err != nil {
		t.Fatal(err)
	}
	if got.BatchMark != "" || len(got.Songs) != 0 {
		t.Fatalf("result=%+v", got)
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/personal_recommend" ||
		ep.Router != "persnfm.service.kugou.com" || ep.Method != "POST" {
		t.Fatalf("endpoint=%+v", ep)
	}
	body := decodeBody(t, ep.Body)
	if body["key"] == "" || body["userid"] != float64(1) {
		t.Fatalf("body=%v", body)
	}
}

func TestExecuteAnonymousDoesNotRequest(t *testing.T) {
	c := &fakeClient{}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{}); err == nil {
		t.Fatal("匿名应报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatal("未登录不应发请求")
	}
}
