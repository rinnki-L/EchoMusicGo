package comment_image_upload

import (
	"context"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type fakeBSS struct {
	calls    []bssCall
	response [][]byte
	err      error
}

type bssCall struct {
	url, method   string
	params        map[string]string
	authorization string
	body          []byte
}

func (f *fakeBSS) RequestCloudUpload(_ context.Context, rawURL, method string, params map[string]string, authorization string, body []byte) ([]byte, error) {
	f.calls = append(f.calls, bssCall{rawURL, method, params, authorization, body})
	if f.err != nil {
		return nil, f.err
	}
	if len(f.calls) > len(f.response) {
		return nil, apierr.New(apierr.KindInternal, "unexpected extra call")
	}
	return f.response[len(f.calls)-1], nil
}

func pngBytes() []byte {
	// 8 字节 PNG 魔数 + 4 字节占位即可通过上游的 extension 判定。
	return append([]byte("\x89PNG\r\n\x1a\n"), []byte("data")...)
}

func loginID() apiutil.Identity {
	return apiutil.Identity{UserID: 900001, Token: "tok", MID: "mid", DFID: "dfid", UUID: "uuid"}
}

func assertSignature(t *testing.T, params map[string]string) {
	t.Helper()
	if params["signature"] == "" {
		t.Fatal("missing signature")
	}
	copyParams := make(map[string]string, len(params))
	for k, v := range params {
		if k != "signature" {
			copyParams[k] = v
		}
	}
	if want := apiutil.SignatureAndroid(copyParams, nil); params["signature"] != want {
		t.Fatal("signature mismatch")
	}
}

func TestExecuteTwoPhaseUpload(t *testing.T) {
	image := pngBytes()
	c := &fakeBSS{response: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"authorization":"BSS-TOKEN"}}`),
		[]byte(`{"status":1,"error_code":0,"data":{"x-bss-filename":"abc.png","x-bss-bucket":"cmtimg"}}`),
	}}
	result, apiErr := Execute(context.Background(), c, loginID(), Query{Image: image})
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.URL != "https://cmtimgbssdl.kugou.com/abc.png" {
		t.Fatalf("url=%q", result.URL)
	}
	if len(c.calls) != 2 {
		t.Fatalf("calls=%d", len(c.calls))
	}
	auth, upload := c.calls[0], c.calls[1]
	if auth.method != "GET" || auth.url != authURL {
		t.Fatalf("auth call=%+v", auth)
	}
	if auth.params["bucket"] != "cmtimg" || auth.params["filename"] != "" || auth.params["method"] != "POST" ||
		auth.params["loginType"] != "1" || auth.params["extranet"] != "1" || auth.params["version"] != "11440" ||
		auth.params["userid"] != "900001" || auth.params["token"] != "tok" {
		t.Fatalf("auth params=%v", auth.params)
	}
	if auth.params["buVerifyCode"] != md5Hex(uploadVerifyRaw) {
		t.Fatalf("buVerifyCode=%q", auth.params["buVerifyCode"])
	}
	assertSignature(t, auth.params)
	if upload.method != "POST" || upload.url != uploadURL || upload.authorization != "BSS-TOKEN" {
		t.Fatalf("upload call=%+v", upload)
	}
	if upload.params["extendname"] != "png" || upload.params["authorization"] != "BSS-TOKEN" ||
		upload.params["use_ext"] != "1" || upload.params["body_empty"] != "1" {
		t.Fatalf("upload params=%v", upload.params)
	}
	assertSignature(t, upload.params)
	if string(upload.body) != string(image) {
		t.Fatal("上传体不是原图字节")
	}
}

func TestExecuteValidation(t *testing.T) {
	c := &fakeBSS{response: [][]byte{[]byte(`{"status":1,"error_code":0}`)}}
	// 未登录。
	_, err := Execute(context.Background(), c, apiutil.Identity{}, Query{Image: pngBytes()})
	if err == nil || err.Kind != apierr.KindAuthentication {
		t.Fatalf("anonymous=%+v", err)
	}
	// 图片过短 / 超限 / 格式不支持。
	for _, image := range [][]byte{
		[]byte("short"),
		append([]byte("RIFFxxxxNOPE"), make([]byte, 16)...),
		make([]byte, MaxImageBytes+1),
	} {
		_, err := Execute(context.Background(), c, loginID(), Query{Image: image})
		if err == nil || err.Kind != apierr.KindInput {
			t.Fatalf("image len=%d err=%+v", len(image), err)
		}
	}
	if len(c.calls) != 0 {
		t.Fatal("校验失败不应发起请求")
	}
}

func TestExecuteResponseAndTransportErrors(t *testing.T) {
	// auth 成功但缺 authorization → decode。
	c := &fakeBSS{response: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{}}`)}}
	if _, err := Execute(context.Background(), c, loginID(), Query{Image: pngBytes()}); err == nil || err.Kind != apierr.KindDecode {
		t.Fatalf("missing auth token=%+v", err)
	}
	// 上传响应 bucket 不符 / 缺 filename。
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":{"x-bss-filename":"x.png","x-bss-bucket":"other"}}`,
		`{"status":1,"error_code":0,"data":{"x-bss-bucket":"cmtimg"}}`,
	} {
		c := &fakeBSS{response: [][]byte{
			[]byte(`{"status":1,"error_code":0,"data":{"authorization":"T"}}`),
			[]byte(raw),
		}}
		if _, err := Execute(context.Background(), c, loginID(), Query{Image: pngBytes()}); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("bad upload data(%s)=%+v", raw, err)
		}
	}
	// 业务失败：服务端 message 覆盖默认文案。
	c = &fakeBSS{response: [][]byte{[]byte(`{"status":0,"error_code":5,"message":"图片太大"}`)}}
	_, err := Execute(context.Background(), c, loginID(), Query{Image: pngBytes()})
	if err == nil || err.Kind != apierr.KindBusiness || err.Message != "图片太大" {
		t.Fatalf("business error=%+v", err)
	}
	// 传输错误原样返回（不含 URL/token）。
	want := apierr.New(apierr.KindTransport, "网络请求失败")
	c = &fakeBSS{err: want}
	_, got := Execute(context.Background(), c, loginID(), Query{Image: pngBytes()})
	if got != want {
		t.Fatalf("transport error=%+v", got)
	}
	if strings.Contains(got.Error(), "http") {
		t.Fatalf("错误文本不应含 URL: %q", got.Error())
	}
}

func TestExtension(t *testing.T) {
	jpeg := append([]byte{0xff, 0xd8, 0xff}, make([]byte, 9)...)
	webp := append([]byte("RIFFxxxxWEBP"), make([]byte, 4)...)
	for _, tc := range []struct {
		data []byte
		want string
	}{{jpeg, "jpg"}, {pngBytes(), "png"}, {webp, "webp"}} {
		ext, err := extension(tc.data)
		if err != nil || ext != tc.want {
			t.Fatalf("extension(%q)=%q,%v", tc.want, ext, err)
		}
	}
}
