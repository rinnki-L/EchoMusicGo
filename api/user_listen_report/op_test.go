package user_listen_report

import (
	"bytes"
	"context"
	"testing"
	"time"

	"probe/apierr"
	"probe/apiutil"
)

type fakeCSCC struct {
	resp  []byte
	path  string
	meth  string
	param map[string]string
	body  []byte
	calls int
}

func (f *fakeCSCC) RequestCSCC(_ context.Context, path, method string, params map[string]string, body []byte) ([]byte, error) {
	f.calls++
	f.path, f.meth, f.param, f.body = path, method, params, append([]byte(nil), body...)
	return f.resp, nil
}

func ptrU64(v uint64) *uint64 { return &v }

func TestConvertErrorCodes(t *testing.T) {
	if _, err := Convert([]byte(`{"status":1,"errcode":0}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := Convert([]byte(`{"status":0,"errcode":1203}`)); err == nil || err.Code == nil || *err.Code != 1203 {
		t.Fatalf("errcode=1203 应 business: %v", err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":0,"errcode":1203}`)); err == nil || err.Code == nil || *err.Code != 1203 {
		t.Fatalf("回退 errcode 失败: %v", err)
	}
	if _, err := Convert([]byte(`{"status":0}`)); err == nil || err.Code != nil {
		t.Fatalf("status=0 且无 code 应 business(code=nil): %v", err)
	}
}

func TestExecuteEndWithPreloadedSession(t *testing.T) {
	listenSessions.clear()
	id := apiutil.Identity{
		UserID: 1, Token: "qrsig=qr", MID: "1234567890",
		UUID: "00112233-4455-6677-8899-aabbccddeeff", DeviceName: "EchoMusicNext",
	}
	uuid := "00112233445566778899aabbccddeeff"
	seed := "0123456789abcdef0123456789abcdef"
	listenSessions.put(sessionKey(id, uuid), &storedSession{
		data:    sessionData{Cookie: "qrsig=xyz", Clienttime: 123, Serverstr: "server-key"},
		seed:    seed,
		expires: time.Now().Add(time.Minute),
	})
	f := &fakeCSCC{resp: []byte(`{"status":1,"errcode":0}`)}
	acc, err := Execute(context.Background(), f, id, Query{Event: EventEnd, MixSongID: 5288783, DurationMS: ptrU64(4250)})
	if err != nil || acc == nil || !acc.Accepted {
		t.Fatalf("acc=%+v err=%v", acc, err)
	}
	if f.path != "/v2/post" || f.meth != "POST" {
		t.Fatalf("post path/method=%s %s", f.path, f.meth)
	}
	if f.param["cookie"] != "qrsig=xyz" || f.param["appid"] != "3116" || f.param["sign"] == "" || f.param["length"] == "" {
		t.Fatalf("params=%v", f.param)
	}
	cipherKey := md5HexStr(uuid + "123" + seed + "server-key")
	decrypted, decErr := apiutil.Aes256Decrypt(f.body, []byte(cipherKey), []byte(uuid[:16]))
	if decErr != nil {
		t.Fatalf("body 解密失败: %v", decErr)
	}
	// 外层是 zlib(header + zlib(fields))：先解外层再拆 header。
	plain, zErrOuter := unzlib(decrypted)
	if zErrOuter != nil {
		t.Fatalf("外层解压失败: %v", zErrOuter)
	}
	idx1 := bytes.Index(plain, []byte("\r\n"))
	if idx1 < 0 {
		t.Fatal("缺 header 行")
	}
	idx2 := bytes.Index(plain[idx1+2:], []byte("\r\n"))
	if idx2 < 0 {
		t.Fatal("缺 header 第二行")
	}
	fieldsZ := plain[idx1+2+idx2+2:]
	fields, zErr := unzlib(fieldsZ)
	if zErr != nil {
		t.Fatalf("fields 解压失败: %v", zErr)
	}
	s := string(fields)
	for _, want := range []string{"duration=4250", "state=中断播放", "mixsongid=5288783", "mod=EchoMusicNext"} {
		if !bytes.Contains(fields, []byte(want)) {
			t.Fatalf("fields 缺 %q: %s", want, s)
		}
	}
}

func TestExecuteValidation(t *testing.T) {
	listenSessions.clear()
	cases := []struct {
		name string
		id   apiutil.Identity
		q    Query
	}{
		{"anonymous", apiutil.Identity{}, Query{Event: EventStart, MixSongID: 1}},
		{"end-no-duration", apiutil.Identity{UserID: 1, Token: "t", MID: "m", UUID: "00112233445566778899aabbccddeeff", DeviceName: "d"}, Query{Event: EventEnd, MixSongID: 1}},
		{"short-uuid", apiutil.Identity{UserID: 1, Token: "t", MID: "m", UUID: "abc", DeviceName: "d"}, Query{Event: EventStart, MixSongID: 1}},
		{"zero-song", apiutil.Identity{UserID: 1, Token: "t", MID: "m", UUID: "00112233445566778899aabbccddeeff", DeviceName: "d"}, Query{Event: EventStart, MixSongID: 0}},
	}
	for _, c := range cases {
		f := &fakeCSCC{}
		if _, err := Execute(context.Background(), f, c.id, c.q); err == nil || err.(*apierr.ApiError).Kind != apierr.KindInput {
			t.Fatalf("%s 应 input: %v", c.name, err)
		}
		if f.calls != 0 {
			t.Fatalf("%s 校验失败不应请求", c.name)
		}
	}
}
