package barrage

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

const validHash = "abcdef0123456789abcdef0123456789"

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestComment(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

func identity() apiutil.Identity {
	return apiutil.Identity{UserID: 42, Token: "TOKEN", MID: "mid-1", DFID: "dfid-1", UUID: "uuid-1"}
}

func TestFetchBytesAssemblesCommentRequest(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"childrenid":"CID","list":[]}`)}
	if _, err := FetchBytes(context.Background(), c, identity(), ListQuery{Hash: validHash, Page: 2, PageSize: 50}, "articulossong", "bad"); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("请求次数=%d", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/index.php" ||
		ep.Router != "m.comment.service.kugou.com" || ep.Method != "GET" || len(ep.Body) != 0 {
		t.Fatalf("endpoint=%+v", ep)
	}
	want := map[string]string{
		"r": "comments/getCommentWithLike", "code": "articulossong", "extdata": validHash,
		"p": "2", "pagesize": "50", "kugouid": "42", "ver": "6", "clienttoken": "TOKEN",
		"appid": "3116", "clientver": "11440", "mid": "mid-1", "uuid": "uuid-1", "dfid": "dfid-1",
	}
	for key, value := range want {
		if ep.Params[key] != value {
			t.Errorf("params[%s]=%q，期望 %q", key, ep.Params[key], value)
		}
	}
	clienttime, err := strconv.ParseUint(ep.Params["clienttime"], 10, 64)
	if err != nil {
		t.Fatalf("clienttime=%q", ep.Params["clienttime"])
	}
	if ep.Params["key"] != apiutil.TimestampKey(clienttime) {
		t.Fatalf("key=%q，期望 TimestampKey(%d)", ep.Params["key"], clienttime)
	}
}

func TestFetchBytesRejectsInvalidInput(t *testing.T) {
	c := &fakeClient{}
	cases := []ListQuery{
		{Hash: "bad", Page: 1, PageSize: 1},
		{Hash: validHash, Page: 0, PageSize: 1},
		{Hash: validHash, Page: 1, PageSize: 0},
	}
	for _, q := range cases {
		_, err := FetchBytes(context.Background(), c, identity(), q, "code", "弹幕标识或分页无效")
		if err == nil {
			t.Errorf("%+v 应报输入错误", q)
		}
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("校验失败不应发请求")
	}
}

func TestFetchConvertsPage(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"childrenid":"CID","count":"2767",
		"list":[{"special_child_name":"Song","special_child_id":"SID","content":"hi"}]}`)}
	page, err := Fetch(context.Background(), c, identity(), ListQuery{Hash: validHash, Page: 1, PageSize: 1}, "c", "bad")
	if err != nil {
		t.Fatal(err)
	}
	if page.ResourceID != "CID" || page.Total == nil || *page.Total != 2767 {
		t.Fatalf("page=%+v", page)
	}
	if len(page.Comments) != 1 || page.Comments[0].ResourceName != "Song" || page.Comments[0].Content != "hi" {
		t.Fatalf("comments=%+v", page.Comments)
	}
}

func TestSubmitBuildsExactBodyAndProof(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"err_code":0}`)}
	raw, err := Submit(context.Background(), c, identity(), "articulossong", "CID", "Song", "hello")
	if err != nil {
		t.Fatal(err)
	}
	ack, err := ConvertAck(raw)
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	ep := c.endpoints[0]
	if ep.Method != "POST" || ep.Path != "/index.php" || ep.Router != "m.comment.service.kugou.com" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Headers["Content-Type"] != "application/json; charset=UTF-8" {
		t.Fatalf("headers=%v", ep.Headers)
	}
	wantBody := `{"data":{"content":"hello","images":[]}}`
	if string(ep.Body) != wantBody {
		t.Fatalf("body=%q，期望 %q", ep.Body, wantBody)
	}
	want := map[string]string{
		"r": "commentsv3/add", "code": "articulossong", "childrenid": "CID",
		"kugouid": "42", "ver": "6", "clienttoken": "TOKEN", "appid": "3116",
		"clientver": "11440", "mid": "mid-1", "uuid": "uuid-1", "dfid": "dfid-1",
		"childrenname": "Song",
	}
	for key, value := range want {
		if ep.Params[key] != value {
			t.Errorf("params[%s]=%q，期望 %q", key, ep.Params[key], value)
		}
	}
	if got, wantProof := ep.Params["key"], proof(ep.Params["clienttime"], "mid-1", wantBody); got != wantProof {
		t.Fatalf("key=%q，期望 %q", got, wantProof)
	}
}

func TestSubmitRejectsEmptyChildren(t *testing.T) {
	c := &fakeClient{}
	if _, err := Submit(context.Background(), c, identity(), "c", "", "n", "x"); err == nil {
		t.Fatal("空 childrenid 应报输入错误")
	}
	if len(c.endpoints) != 0 {
		t.Fatal("校验失败不应发请求")
	}
}

func TestConvertAckStatuses(t *testing.T) {
	cases := []struct {
		raw      string
		accepted bool
		code     *int64
	}{
		{`{"status":1,"err_code":0}`, true, nil},
		{`{"status":1}`, true, nil},
		{`{"status":1,"err_code":401}`, false, int64Ptr(401)},
		{`{"status":0,"err_code":0}`, false, int64Ptr(0)},
		{`{"err_code":5}`, false, int64Ptr(5)},
	}
	for _, tc := range cases {
		ack, err := ConvertAck([]byte(tc.raw))
		if tc.accepted {
			if err != nil || ack == nil || !ack.Accepted {
				t.Errorf("%s: ack=%+v err=%v", tc.raw, ack, err)
			}
			continue
		}
		var apiErr *apierr.ApiError
		if !errors.As(err, &apiErr) || apiErr.Kind != apierr.KindBusiness {
			t.Errorf("%s: 期望 business，得到 %v", tc.raw, err)
			continue
		}
		if tc.code != nil && (apiErr.Code == nil || *apiErr.Code != *tc.code) {
			t.Errorf("%s: code=%v，期望 %d", tc.raw, apiErr.Code, *tc.code)
		}
	}
}

func TestConvertAckPropagatesProviderMessageSafely(t *testing.T) {
	_, err := ConvertAck([]byte(`{"status":1,"err_code":401,"message":"内容违规"}`))
	if err == nil || !strings.Contains(err.Error(), "内容违规") {
		t.Fatalf("message 应透传: %v", err)
	}
	if strings.Contains(err.Error(), "http") {
		t.Fatalf("错误文本不应包含 URL: %v", err)
	}
	if _, err := ConvertAck([]byte(`not json`)); err == nil {
		t.Fatal("坏 JSON 应解码失败")
	}
}

func TestSubmitBodyMatchesFrozenBytes(t *testing.T) {
	body, err := submitBody("a\nb")
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	data := decoded["data"].(map[string]any)
	if data["content"] != "a\nb" {
		t.Fatalf("content=%v", data["content"])
	}
	if images, ok := data["images"].([]any); !ok || len(images) != 0 {
		t.Fatalf("images=%v", data["images"])
	}
	if _, ok := data["album_audio_id"]; ok {
		t.Fatalf("album_audio_id 缺省不应出现")
	}
}

func int64Ptr(v int64) *int64 { return &v }
