package user_cloud_upload

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

// modeClient 只实现 request_mcloud（Add 阶段用）。
type modeClient struct {
	ep   apiutil.Endpoint
	mode apiutil.RequestMode
	raw  []byte
	err  error
	call int
}

func (c *modeClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.call++
	c.ep, c.mode = ep, mode
	return c.raw, c.err
}

func (c *modeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.call++
	c.ep = ep
	return c.raw, c.err
}

// uploadFake 额外实现 BSS 上传传输。
type uploadFake struct {
	modeClient
	uploadURL    string
	uploadMethod string
	uploadParams map[string]string
	uploadAuth   string
	uploadBody   []byte
	uploadCalls  int
}

func (c *uploadFake) RequestCloudUpload(_ context.Context, url, method string, params map[string]string, authorization string, body []byte) ([]byte, error) {
	c.uploadCalls++
	c.uploadURL, c.uploadMethod, c.uploadParams, c.uploadAuth, c.uploadBody = url, method, params, authorization, body
	return c.raw, c.err
}

func withSeams(t *testing.T) (string, func()) {
	t.Helper()
	const seed = "A1b2C3"
	oldEnvelope, oldClock := newEnvelope, nowSeconds
	newEnvelope = func(value any, userID uint64, token string) (*apiutil.PlaylistEnvelope, error) {
		return apiutil.PlaylistEnvelopeWithSeed(value, userID, token, seed)
	}
	nowSeconds = func() uint64 { return 1700000000 }
	return seed, func() { newEnvelope, nowSeconds = oldEnvelope, oldClock }
}

func idFixture() apiutil.Identity {
	return apiutil.Identity{UserID: 900001, Token: "fixture-token", MID: "mid", DFID: "dfid", GUID: "guid"}
}

const testHash = "FC4BE23B4E972707F36B8A828A93BA8A"

func TestExecuteAddAssembly(t *testing.T) {
	seed, restore := withSeams(t)
	defer restore()
	id := idFixture()
	reply, _ := apiutil.PlaylistEnvelopeWithSeed(map[string]any{
		"status": 1, "error_code": 0,
		"data": map[string]any{"list_count": "1", "list": []any{map[string]any{"kv_id": 123, "hash": "H", "size": 1152044}}},
	}, id.UserID, id.Token, seed)

	c := &modeClient{raw: reply.Body}
	f := &CloudFile{Name: "歌.mp3", Ext: "mp3", AuthorName: "歌手", Hash: testHash, HashStd: "", AudioID: 123, AlbumAudioID: 456, Size: 1152044, TimeLen: 6000}
	data, err := Execute(context.Background(), c, id, Query{Stage: "add", File: f})
	if err != nil {
		t.Fatal(err)
	}
	add, ok := data.(*AddData)
	if !ok || len(add.List) != 1 || add.List[0].KVid == nil || *add.List[0].KVid != 123 {
		t.Fatalf("add=%+v", data)
	}

	ep := c.ep
	if ep.Origin != apiutil.OriginMcloud || ep.Path != "/v1/add_files" || ep.Method != http.MethodPost {
		t.Fatalf("Endpoint 不符: %+v", ep)
	}
	if ep.Headers["Content-Type"] != "application/x-www-form-urlencoded" {
		t.Fatalf("content-type=%q", ep.Headers["Content-Type"])
	}
	if !c.mode.Cloud || !c.mode.ClearDefaults {
		t.Fatalf("mode=%+v", c.mode)
	}
	for _, excluded := range []string{"token", "userid", "signature"} {
		if _, ok := ep.Params[excluded]; ok {
			t.Fatalf("params 不应带 %s: %v", excluded, ep.Params)
		}
	}

	checker, _ := apiutil.PlaylistEnvelopeWithSeed(nil, id.UserID, id.Token, seed)
	plain, derr := checker.Decrypt(ep.Body)
	if derr != nil {
		t.Fatal(derr)
	}
	var body map[string]any
	if err := json.Unmarshal(plain, &body); err != nil {
		t.Fatal(err)
	}
	if body["list_ver"] != float64(0) {
		t.Fatalf("list_ver=%v", body["list_ver"])
	}
	rows, _ := body["data"].([]any)
	if len(rows) != 1 {
		t.Fatalf("data=%v", body["data"])
	}
	row, _ := rows[0].(map[string]any)
	want := map[string]any{
		"name": "歌.mp3", "ext": "mp3", "author_name": "歌手", "hash": testHash,
		"hash_std": "", "audio_id": float64(123), "album_audio_id": float64(456),
		"size": float64(1152044), "timelen": float64(6000), "bitrate": float64(4),
	}
	for key, wantValue := range want {
		if row[key] != wantValue {
			t.Fatalf("body[%q]=%v want %v", key, row[key], wantValue)
		}
	}
}

func TestExecuteBSSAuthAssembly(t *testing.T) {
	oldClock := nowSeconds
	nowSeconds = func() uint64 { return 1700000000 }
	defer func() { nowSeconds = oldClock }()

	id := idFixture()
	c := &uploadFake{modeClient: modeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"authorization":"AUTH","upload_id":"UP"}}`)}}
	data, err := Execute(context.Background(), c, id, Query{Stage: "auth", Hash: testHash})
	if err != nil {
		t.Fatal(err)
	}
	bss, ok := data.(*BssData)
	if !ok || bss.Authorization != "AUTH" || bss.UploadID != "UP" {
		t.Fatalf("bss=%+v", data)
	}

	if c.uploadURL != "https://gateway.kugou.com/bsstrackercdngz/v1/upload/auth" || c.uploadMethod != http.MethodGet {
		t.Fatalf("url/method=%q/%q", c.uploadURL, c.uploadMethod)
	}
	if c.uploadAuth != "" || len(c.uploadBody) != 0 {
		t.Fatalf("auth/body=%q/%v", c.uploadAuth, c.uploadBody)
	}
	params := c.uploadParams
	if params["method"] != "POST" || params["loginType"] != "1" || params["extranet"] != "1" {
		t.Fatalf("params=%v", params)
	}
	wantCode := md5Hex([]byte("3116" + BUCKET + "8ae10344e9738dcb"))
	if params["buVerifyCode"] != wantCode {
		t.Fatalf("buVerifyCode=%q want %q", params["buVerifyCode"], wantCode)
	}
	if params["token"] != id.Token || params["userid"] != "900001" {
		t.Fatalf("BSS params 应带 token/userid: %v", params)
	}
	unsigned := map[string]string{}
	for k, v := range params {
		if k != "signature" {
			unsigned[k] = v
		}
	}
	if want := apiutil.SignatureAndroid(unsigned, []byte{}); params["signature"] != want {
		t.Fatalf("signature=%q want %q", params["signature"], want)
	}
}

func TestExecutePartAssembly(t *testing.T) {
	oldClock := nowSeconds
	nowSeconds = func() uint64 { return 1700000000 }
	defer func() { nowSeconds = oldClock }()

	id := idFixture()
	chunk := []byte{1, 2, 3, 4}
	c := &uploadFake{modeClient: modeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"partnumber":2,"total_length":4}}`)}}
	q := Query{
		Stage: "part", Hash: testHash,
		Transfer: &Transfer{Host: "bss.kugou.com", Authorization: "AUTH", UploadID: "UP"},
		Data:     base64.StdEncoding.EncodeToString(chunk), Part: 2,
	}
	data, err := Execute(context.Background(), c, id, q)
	if err != nil {
		t.Fatal(err)
	}
	bss := data.(*BssData)
	if bss.Partnumber == nil || *bss.Partnumber != 2 {
		t.Fatalf("partnumber=%v", bss.Partnumber)
	}
	if c.uploadURL != "http://bss.kugou.com/v3/multipart/upload" || c.uploadMethod != http.MethodPost {
		t.Fatalf("url/method=%q/%q", c.uploadURL, c.uploadMethod)
	}
	if c.uploadAuth != "AUTH" || string(c.uploadBody) != string(chunk) {
		t.Fatalf("auth/body=%q/%v", c.uploadAuth, c.uploadBody)
	}
	p := c.uploadParams
	if p["upload_id"] != "UP" || p["authorization"] != "AUTH" || p["partnumber"] != "2" || p["body_empty"] != "1" {
		t.Fatalf("params=%v", p)
	}
}

func TestExecuteBSSWithoutUploadClient(t *testing.T) {
	// modeClient 不实现 RequestCloudUpload → BSS 阶段 unsupported。
	c := &modeClient{}
	_, err := Execute(context.Background(), c, idFixture(), Query{Stage: "auth", Hash: testHash})
	if err == nil || err.(*apierr.ApiError).Kind != apierr.KindUnsupported {
		t.Fatalf("应 unsupported: %v", err)
	}
}

func TestExecuteAddValidation(t *testing.T) {
	c := &modeClient{}
	if _, err := Execute(context.Background(), c, idFixture(), Query{Stage: "add", File: nil}); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("缺 file 应 input: %v", err)
	}
	if _, err := Execute(context.Background(), c, idFixture(), Query{Stage: "add", File: &CloudFile{Hash: "bad"}}); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("坏 hash 应 input: %v", err)
	}
	if _, err := Execute(context.Background(), c, idFixture(), Query{Stage: "bogus"}); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("未知阶段应 input: %v", err)
	}
	if c.call != 0 {
		t.Fatal("校验失败不应发起请求")
	}
}

func TestExecuteBSSInitiateValidation(t *testing.T) {
	c := &uploadFake{}
	for _, q := range []Query{
		{Stage: "initiate", Hash: testHash, Ext: "", Authorization: "A"},
		{Stage: "initiate", Hash: testHash, Ext: "m p3", Authorization: "A"},
		{Stage: "initiate", Hash: testHash, Ext: "mp3", Authorization: ""},
	} {
		if _, err := Execute(context.Background(), c, idFixture(), q); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
			t.Fatalf("initiate 校验应 input: %v (%+v)", err, q)
		}
	}
}

func TestHandlerTypeMismatch(t *testing.T) {
	entry, ok := api.Lookup(api.OpUserCloudUpload)
	if !ok {
		t.Fatal("user_cloud_upload 未注册")
	}
	if _, err := entry.Handler(context.Background(), &modeClient{}, idFixture(), Query{}); err == nil {
		t.Fatal("错误 Query 类型应报错")
	}
}
