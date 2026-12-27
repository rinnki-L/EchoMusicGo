package listen_together_room

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type fakeClient struct {
	ep    apiutil.Endpoint
	id    apiutil.Identity
	resp  []byte
	err   error
	calls int
}

func (f *fakeClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.calls++
	f.id, f.ep = id, ep
	return f.resp, f.err
}

func validID() apiutil.Identity { return apiutil.Identity{UserID: 900001, Token: "t"} }

func TestConvertSessionNeverExportsToken(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"groupid":"r1","is_owner":1,"join_time":100,"heartbeat_interval":60,"room_state":1,"max_member_num":5,"owner_uid":"900001","nickname":"n","img":"https://a/{size}.jpg","introduction":"intro","switch":{"chat":1,"foo":"bar"},"access_token":"SECRET","ext_key":123}}`)
	s, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if s.RoomID != "r1" || s.Owner == nil || !*s.Owner || s.OwnerCode == nil || *s.OwnerCode != 1 {
		t.Fatalf("session=%+v", s)
	}
	if s.HeartbeatSec == nil || *s.HeartbeatSec != 60 || s.Capacity == nil || *s.Capacity != 5 {
		t.Fatalf("heartbeat/capacity=%+v", s)
	}
	if s.OwnerProfile == nil || s.OwnerProfile.ID != "900001" || s.OwnerProfile.AvatarURL == nil || *s.OwnerProfile.AvatarURL != "https://a/240.jpg" {
		t.Fatalf("owner=%+v", s.OwnerProfile)
	}
	if s.ChatCode == nil || *s.ChatCode != 1 {
		t.Fatalf("chat=%v", s.ChatCode)
	}
	sw, _ := s.Extension["switch"].(map[string]any)
	if sw["foo"] != "bar" {
		t.Fatalf("switch ext=%v", s.Extension)
	}
	if _, ok := s.Extension["ext_key"]; !ok {
		t.Fatalf("ext_key 应保留: %v", s.Extension)
	}
	encoded, _ := json.Marshal(s)
	if strings.Contains(string(encoded), "access_token") || strings.Contains(string(encoded), "SECRET") {
		t.Fatalf("响应泄露凭证: %s", encoded)
	}
}

func TestConvertStatusEmpty(t *testing.T) {
	s, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"groupid":"","is_owner":0}}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.RoomID != "" || s.Owner == nil || *s.Owner {
		t.Fatalf("status=%+v", s)
	}
}

func TestCreateValidationAndBody(t *testing.T) {
	// 匿名 → authentication，且不发请求。
	c := &fakeClient{}
	if _, e := Execute(context.Background(), c, apiutil.Identity{}, Query{Action: ActionCreate, Name: "x", Privacy: 2, Capacity: 5}); e == nil || e.Kind != apierr.KindAuthentication {
		t.Fatalf("匿名应 authentication: %+v", e)
	}
	if c.calls != 0 {
		t.Fatal("校验失败不应发请求")
	}
	// 空名/非法 privacy/0 capacity → input。
	for _, q := range []Query{
		{Action: ActionCreate, Name: "  ", Privacy: 2, Capacity: 5},
		{Action: ActionCreate, Name: "n", Privacy: 3, Capacity: 5},
		{Action: ActionCreate, Name: "n", Privacy: 2, Capacity: 0},
	} {
		if _, e := Execute(context.Background(), c, validID(), q); e == nil || e.Kind != apierr.KindInput {
			t.Fatalf("应为 input: %+v", e)
		}
	}

	// 私有房 capacity 进 body；公开房不带 capacity 且 global_collection_id 空。
	for _, tc := range []struct {
		privacy uint8
		wantCap bool
	}{
		{2, true}, {1, false},
	} {
		c := &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{"groupid":"r"}}`)}
		if _, e := Execute(context.Background(), c, validID(), Query{Action: ActionCreate, Name: "  房  ", Privacy: tc.privacy, Capacity: 7}); e != nil {
			t.Fatal(e)
		}
		if c.ep.Path != "/rmservice/v1/group/create" || c.ep.Method != "POST" {
			t.Fatalf("endpoint=%+v", c.ep)
		}
		var body map[string]any
		if err := json.Unmarshal(c.ep.Body, &body); err != nil {
			t.Fatal(err)
		}
		if body["introduction"] != "房" || body["biz"] != "1009" {
			t.Fatalf("body=%v", body)
		}
		if _, ok := body["capacity"]; ok != tc.wantCap {
			t.Fatalf("capacity presence=%v want=%v", ok, tc.wantCap)
		}
		pass, _ := body["pass_through_data"].(map[string]any)
		if pass["room_privacy"] != float64(tc.privacy) || pass["cp_notice"] != float64(1) {
			t.Fatalf("pass=%v", pass)
		}
		if _, ok := pass["global_collection_id"]; ok != (tc.privacy == 1) {
			t.Fatalf("global_collection_id presence=%v", ok)
		}
	}
}

func TestStateAndUpdateChat(t *testing.T) {
	c := &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	if _, e := Execute(context.Background(), c, validID(), Query{Action: ActionState, RoomID: "r9"}); e != nil {
		t.Fatal(e)
	}
	if c.ep.Path != "/rmservice/v1/group/info" || c.ep.Params["biz"] != "1009" {
		t.Fatalf("state endpoint=%+v", c.ep)
	}
	var body map[string]any
	_ = json.Unmarshal(c.ep.Body, &body)
	if body["groupid"] != "r9" {
		t.Fatalf("state body=%v", body)
	}

	c2 := &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{}}`)}
	if _, e := Execute(context.Background(), c2, validID(), Query{Action: ActionUpdateChat, RoomID: "r9", Enabled: true}); e != nil {
		t.Fatal(e)
	}
	var b2 map[string]any
	_ = json.Unmarshal(c2.ep.Body, &b2)
	sw, _ := b2["switch"].(map[string]any)
	if sw["chat"] != float64(1) {
		t.Fatalf("update chat body=%v", b2)
	}
}
