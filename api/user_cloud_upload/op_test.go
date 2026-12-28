package user_cloud_upload

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

func TestHostAcceptsOnlyBssOrigins(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"bssulbig.kugou.com", "https://bssulbig.kugou.com"},
		{"http://BSS-01.service.kugou.com/", "https://bss-01.service.kugou.com"},
		{"https://bss.kugou.com:443", "https://bss.kugou.com"},
	} {
		got, err := host(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("host(%q)=%q,%v want %q", tc.in, got, err, tc.want)
		}
	}
	for _, in := range []string{
		"gateway.kugou.com", "bss.bad.kugou.com", "bss.kugou.com.evil.com",
		"evilbss.kugou.com", "bss.kugou.com:8080", "ftp://bss.kugou.com",
		"https://user@bss.kugou.com", "bss.kugou.com/path", "bss.kugou.com#fragment",
	} {
		if _, err := host(in); err == nil {
			t.Fatalf("host(%q) 应失败", in)
		}
	}
}

func TestDecodePartBounds(t *testing.T) {
	ok := base64.StdEncoding.EncodeToString(make([]byte, 13))
	if _, err := decodePart(ok, 2); err != nil {
		t.Fatalf("valid part rejected: %v", err)
	}
	big := base64.StdEncoding.EncodeToString(make([]byte, partBytes+1))
	for _, tc := range []struct {
		data string
		part uint32
	}{
		{"", 1}, {"!", 1}, {base64.StdEncoding.EncodeToString([]byte{1}), 0},
		{base64.StdEncoding.EncodeToString([]byte{1}), 101}, {big, 1},
	} {
		if _, err := decodePart(tc.data, tc.part); err == nil {
			t.Fatalf("decodePart(%d) 应失败", tc.part)
		}
	}
}

func TestConvertAddAcknowledgementAndAuth(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":{"list":null}}`,
	} {
		ack, err := ConvertAdd([]byte(raw))
		if err != nil {
			t.Fatalf("convert_add(%s): %v", raw, err)
		}
		if len(ack.List) != 0 || ack.Counters.ListCount != nil {
			t.Fatalf("ack not empty: %+v", ack)
		}
	}
	if _, err := ConvertBss([]byte(`{"status":0,"error_code":20017}`)); err == nil || err.Kind != apierr.KindAuthentication {
		t.Fatalf("20017 should be authentication, got %+v", err)
	}
}

func TestBssStagesUnsupportedWithoutTransport(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d", GUID: "g"}
	q := Query{Stage: StageAuth, Hash: "0123456789abcdef0123456789abcdef"}
	_, err := Execute(context.Background(), &modeNoop{}, nil, id, q)
	if err == nil || err.Kind != apierr.KindUnsupported {
		t.Fatalf("auth without transport should be unsupported, got %+v", err)
	}
	// 非法 hash 应在传输前被拒（input，而非 unsupported）。
	_, err = Execute(context.Background(), &modeNoop{}, nil, id, Query{Stage: StageAuth, Hash: "bad"})
	if err == nil || err.Kind != apierr.KindInput {
		t.Fatalf("invalid hash should be input error, got %+v", err)
	}
}

type modeNoop struct{}

func (modeNoop) RequestEndpointMode(context.Context, apiutil.Identity, apiutil.Endpoint, apiutil.RequestMode) ([]byte, error) {
	return nil, nil
}

// fakeUpload 模拟 BSS 直传，记录装配出来的请求。
type fakeUpload struct {
	raw   string
	err   error
	calls []uploadCall
}

type uploadCall struct {
	rawURL, method string
	params         map[string]string
	authorization  string
	body           []byte
}

func (u *fakeUpload) RequestCloudUpload(_ context.Context, rawURL, method string, params map[string]string, authorization string, body []byte) ([]byte, error) {
	u.calls = append(u.calls, uploadCall{rawURL, method, params, authorization, body})
	return []byte(u.raw), u.err
}

type modeClientRaw struct {
	raw []byte
	err error
}

func (m *modeClientRaw) RequestEndpointMode(context.Context, apiutil.Identity, apiutil.Endpoint, apiutil.RequestMode) ([]byte, error) {
	return m.raw, m.err
}

const goodHash = "0123456789abcdef0123456789abcdef"

const bssEnvelope = `{"status":1,"error_code":0,"data":{"authorization":"A","upload_id":"U","external_host":"bss.kugou.com","x-bss-hash":"H","x-bss-filename":"F","partnumber":2,"total_length":100}}`

// TestExecuteStagesWithTransport 覆盖 auth/initiate/part/complete 四阶段的装配与解码。
func TestExecuteStagesWithTransport(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d", GUID: "g"}

	// auth：GET，params 带 signature，返回 BssData。
	u := &fakeUpload{raw: bssEnvelope}
	dto, aerr := Execute(context.Background(), &modeNoop{}, u, id, Query{Stage: StageAuth, Hash: goodHash})
	if aerr != nil {
		t.Fatal(aerr)
	}
	bd, ok := dto.(*BssData)
	if !ok || bd.UploadID != "U" || bd.Authorization != "A" || bd.Hash != "H" || bd.Filename != "F" || bd.Partnumber == nil || *bd.Partnumber != 2 ||
		bd.TotalLength == nil || *bd.TotalLength != 100 {
		t.Fatalf("bss data: %+v", dto)
	}
	call := u.calls[0]
	if call.method != "GET" || !strings.Contains(call.rawURL, "/bsstrackercdngz/v1/upload/auth") || call.params["signature"] == "" || call.params["method"] != "POST" {
		t.Fatalf("auth call: %+v", call)
	}

	// initiate：POST initiate/music，带 extendname/authorization。
	u = &fakeUpload{raw: bssEnvelope}
	if _, aerr := Execute(context.Background(), &modeNoop{}, u, id, Query{Stage: StageInitiate, Hash: goodHash, Ext: "mp3", Authorization: "AUTH"}); aerr != nil {
		t.Fatal(aerr)
	}
	if u.calls[0].rawURL != "https://bssulbig.kugou.com/v2/multipart/initiate/music" || u.calls[0].params["extendname"] != "mp3" || u.calls[0].authorization != "AUTH" {
		t.Fatalf("initiate call: %+v", u.calls[0])
	}

	// part：body 为解码后的分片字节。
	data := base64.StdEncoding.EncodeToString([]byte("hello"))
	u = &fakeUpload{raw: bssEnvelope}
	if _, aerr := Execute(context.Background(), &modeNoop{}, u, id, Query{Stage: StagePart, Hash: goodHash, Data: data, Part: 1, Transfer: Transfer{Host: "bss.kugou.com", Authorization: "AUTH", UploadID: "U"}}); aerr != nil {
		t.Fatal(aerr)
	}
	if !strings.HasSuffix(u.calls[0].rawURL, "/v3/multipart/upload") || string(u.calls[0].body) != "hello" {
		t.Fatalf("part call: %+v", u.calls[0])
	}

	// complete：partnumber = 分片数，md5 小写。
	u = &fakeUpload{raw: bssEnvelope}
	if _, aerr := Execute(context.Background(), &modeNoop{}, u, id, Query{Stage: StageComplete, Hash: goodHash, Parts: 3, Transfer: Transfer{Host: "bss.kugou.com", Authorization: "AUTH", UploadID: "U"}}); aerr != nil {
		t.Fatal(aerr)
	}
	if !strings.HasSuffix(u.calls[0].rawURL, "/v3/multipart/complete") || u.calls[0].params["partnumber"] != "3" || u.calls[0].params["md5"] != goodHash {
		t.Fatalf("complete call: %+v", u.calls[0])
	}
}

// TestExecuteAuthGate 覆盖未登录：不发起任何请求。
func TestExecuteAuthGate(t *testing.T) {
	u := &fakeUpload{raw: bssEnvelope}
	if _, aerr := Execute(context.Background(), &modeNoop{}, u, apiutil.Identity{}, Query{Stage: StageAuth, Hash: goodHash}); aerr == nil || aerr.Kind != apierr.KindAuthentication {
		t.Fatalf("anonymous should be authentication error, got %+v", aerr)
	}
	if len(u.calls) != 0 {
		t.Fatal("anonymous should not request")
	}
}

// TestBuildStageErrors 覆盖各阶段的输入校验（buildStage 先于传输失败）。
func TestBuildStageErrors(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t", MID: "m", DFID: "d", GUID: "g"}
	tr := Transfer{Host: "bss.kugou.com", Authorization: "AUTH", UploadID: "U"}
	for _, q := range []Query{
		{Stage: StageAuth, Hash: "bad"},                                         // 非法指纹
		{Stage: StageInitiate, Hash: goodHash},                                  // 缺 ext
		{Stage: StageInitiate, Hash: goodHash, Ext: "mp3"},                      // 缺 authorization
		{Stage: StageInitiate, Hash: goodHash, Ext: "m p3", Authorization: "A"}, // ext 非字母数字
		{Stage: StagePart, Hash: goodHash, Data: "!!!", Part: 1, Transfer: tr},  // 分片编码非法
		{Stage: StagePart, Hash: goodHash, Data: "", Part: 1, Transfer: tr},     // 分片为空
		{Stage: StagePart, Hash: goodHash, Data: "AA==", Part: 1},               // 缺 transfer
		{Stage: StageComplete, Hash: goodHash, Parts: 0, Transfer: tr},          // 分片数 0
		{Stage: StageComplete, Hash: goodHash, Parts: 101, Transfer: tr},        // 分片数超限
		{Stage: StageComplete, Hash: goodHash, Parts: 1},                        // 缺 transfer
		{Stage: "bogus", Hash: goodHash},                                        // 未知阶段
	} {
		if _, aerr := Execute(context.Background(), &modeNoop{}, nil, id, q); aerr == nil || aerr.Kind != apierr.KindInput {
			t.Fatalf("stage=%s ext=%s 应为 input 错误，got %+v", q.Stage, q.Ext, aerr)
		}
	}
}

// TestExecuteAddWritesMetadataToEnvelope 固定 seed 解开 add 信封，确认
// hash_std / audio_id / album_audio_id / author_name 都进入请求体。
func TestExecuteAddWritesMetadataToEnvelope(t *testing.T) {
	old := newEnvelope
	var captured any
	newEnvelope = func(value any, userID uint64, token string) (*apiutil.PlaylistEnvelope, error) {
		captured = value
		return apiutil.PlaylistEnvelopeWithSeed(value, userID, token, "Ab12Cd")
	}
	t.Cleanup(func() { newEnvelope = old })

	id := apiutil.Identity{UserID: 1, Token: "t"}
	file := CloudFile{
		Name: "n.mp3", Ext: "mp3", AuthorName: "Singer",
		Hash: "0123456789abcdef0123456789abcdef", HashStd: "fedcba9876543210fedcba9876543210",
		AudioID: 11, AlbumAudioID: 22, Size: 33, Timelen: 44,
	}
	raw := []byte(`{"status":1,"error_code":0,"data":{"list":[]}}`)
	if _, aerr := ExecuteAdd(context.Background(), &modeClientRaw{raw: raw}, id, file); aerr != nil {
		t.Fatal(aerr)
	}
	body, ok := captured.(map[string]any)
	if !ok {
		t.Fatalf("envelope value=%T", captured)
	}
	rows, ok := body["data"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("data=%#v", body["data"])
	}
	row, ok := rows[0].(map[string]any)
	if !ok {
		t.Fatalf("row=%T", rows[0])
	}
	for key, want := range map[string]any{
		"name": "n.mp3", "ext": "mp3", "author_name": "Singer",
		"hash": file.Hash, "hash_std": file.HashStd,
		"audio_id": uint64(11), "album_audio_id": uint64(22),
		"size": uint64(33), "timelen": uint64(44),
	} {
		if row[key] != want {
			t.Fatalf("%s=%#v want %#v (row=%#v)", key, row[key], want, row)
		}
	}
}

// TestExecuteAdd 覆盖 add 阶段：鉴权 / 指纹校验 / 成功 / 传输错误 / 解码错误。
func TestExecuteAdd(t *testing.T) {
	id := apiutil.Identity{UserID: 1, Token: "t"}
	file := CloudFile{Name: "n", Ext: "mp3", Hash: goodHash}

	if _, aerr := ExecuteAdd(context.Background(), &modeClientRaw{}, apiutil.Identity{}, file); aerr == nil || aerr.Kind != apierr.KindAuthentication {
		t.Fatalf("anonymous add: %+v", aerr)
	}
	if _, aerr := ExecuteAdd(context.Background(), &modeClientRaw{}, id, CloudFile{Hash: "bad"}); aerr == nil || aerr.Kind != apierr.KindInput {
		t.Fatalf("bad hash add: %+v", aerr)
	}
	if _, aerr := ExecuteAdd(context.Background(), &modeClientRaw{}, id, CloudFile{Hash: goodHash, HashStd: "bad"}); aerr == nil || aerr.Kind != apierr.KindInput {
		t.Fatalf("bad hash_std add: %+v", aerr)
	}

	raw := []byte(`{"status":1,"error_code":0,"data":{"list":[{"kv_id":1,"album_audio_id":2,"hash":"abc","extra":9}],"list_count":1}}`)
	got, aerr := ExecuteAdd(context.Background(), &modeClientRaw{raw: raw}, id, file)
	if aerr != nil {
		t.Fatal(aerr)
	}
	if len(got.List) != 1 || got.List[0].KVid == nil || *got.List[0].KVid != 1 || got.List[0].Hash != "abc" || got.List[0].Metadata["extra"] == nil {
		t.Fatalf("add data: %+v", got)
	}

	if _, aerr := ExecuteAdd(context.Background(), &modeClientRaw{err: errors.New("boom")}, id, file); aerr == nil {
		t.Fatal("transport error should fail")
	}
	if _, aerr := ExecuteAdd(context.Background(), &modeClientRaw{raw: []byte("not json")}, id, file); aerr == nil {
		t.Fatal("decode error should fail")
	}
}

// TestValidateHash 覆盖指纹校验边界。
func TestValidateHash(t *testing.T) {
	if err := ValidateHash(goodHash); err != nil {
		t.Fatalf("valid hash rejected: %v", err)
	}
	for _, h := range []string{"", "zz", strings.Repeat("g", 32), goodHash[:31], goodHash + "0"} {
		if err := ValidateHash(h); err == nil {
			t.Fatalf("hash %q 应失败", h)
		}
	}
}

// TestConvertBssEdges 覆盖空 data / 非对象 data。
func TestConvertBssEdges(t *testing.T) {
	for _, raw := range []string{`{"status":1,"error_code":0}`, `{"status":1,"error_code":0,"data":null}`} {
		d, aerr := ConvertBss([]byte(raw))
		if aerr != nil || d == nil || d.UploadID != "" {
			t.Fatalf("empty bss(%s): %+v %+v", raw, d, aerr)
		}
	}
	if _, aerr := ConvertBss([]byte(`{"status":1,"error_code":0,"data":[1,2]}`)); aerr == nil {
		t.Fatal("non-object data should fail")
	}
}

// TestSmallHelpers 覆盖转换小工具。
func TestSmallHelpers(t *testing.T) {
	if !isAlnum("abc123") || isAlnum("") || isAlnum("a b") {
		t.Fatal("isAlnum")
	}
	if !isHostLabel("bss-01") || isHostLabel("BSS") || isHostLabel("a.b") {
		t.Fatal("isHostLabel")
	}
	if upperASCII("aB1-") != "AB1-" {
		t.Fatal("upperASCII")
	}
	if len(md5HexStr("x")) != 32 {
		t.Fatal("md5HexStr")
	}
	if n := numberOf(json.Number("5")); n == nil || *n != 5 {
		t.Fatalf("numberOf: %v", n)
	}
	if numberOf(nil) != nil {
		t.Fatal("numberOf(nil)")
	}
	if toU32(nil) != nil {
		t.Fatal("toU32(nil)")
	}
	if u := toU32(numberOf(json.Number("5"))); u == nil || *u != 5 {
		t.Fatalf("toU32: %v", u)
	}
	if textOf("s") != "s" || textOf(nil) != "" || textOf(json.Number("7")) != "7" {
		t.Fatal("textOf")
	}
	if uintToStr(0) != "0" || uintToStr(123) != "123" {
		t.Fatal("uintToStr")
	}
	if rem := remaining(map[string]any{"a": 1, "b": 2}, "a"); len(rem) != 1 || rem["b"] != 2 {
		t.Fatalf("remaining: %+v", rem)
	}
	if remaining(map[string]any{"a": 1}, "a") != nil {
		t.Fatal("remaining empty should be nil")
	}
	if remaining(nil, "a") != nil {
		t.Fatal("remaining(nil)")
	}
}
