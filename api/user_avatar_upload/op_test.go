package user_avatar_upload

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

// endpointOnlyClient 只实现 api.Client：apiutil 当前就是这样，缺上传能力。
type endpointOnlyClient struct{ calls int }

func (c *endpointOnlyClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, _ apiutil.Endpoint) ([]byte, error) {
	c.calls++
	return nil, nil
}

// fakeUploadClient 记录上传体，不碰网络。
type fakeUploadClient struct {
	endpointOnlyClient
	body        []byte
	contentType string
	raw         []byte
	err         error
	uploads     int
}

func (c *fakeUploadClient) UploadAvatar(_ context.Context, body []byte, contentType string) ([]byte, error) {
	c.uploads++
	c.body, c.contentType = body, contentType
	return c.raw, c.err
}

func validQuery() Query {
	image := append([]byte("\x89PNG\r\n\x1a\n"), []byte("payload")...)
	return Query{ImageBase64: encode(image), LocalDate: "20261010"}
}

func loginIdentity() apiutil.Identity {
	return apiutil.Identity{MID: "m", DFID: "d", UserID: 900001, Token: "fixture-token"}
}

func TestExecuteUploadsAndReturnsFileName(t *testing.T) {
	c := &fakeUploadClient{raw: []byte(`{"IsSuccess":true,"FileName":["returned.png"]}`)}
	upload, apiErr := Execute(context.Background(), c, loginIdentity(), validQuery())
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if upload.FileName != "returned.png" {
		t.Fatalf("file_name=%q", upload.FileName)
	}
	if c.uploads != 1 || c.calls != 0 {
		t.Fatalf("upload=%d endpoint=%d", c.uploads, c.calls)
	}
	if !strings.HasPrefix(c.contentType, "multipart/form-data; boundary=") {
		t.Fatalf("contentType=%q", c.contentType)
	}
	if !bytes.HasPrefix(c.body, []byte("--EchoMusicAvatarBoundary\r\n")) {
		t.Fatalf("body 不是 multipart: %q", c.body[:32])
	}
	// 明文 token 不进入上传体。
	if bytes.Contains(c.body, []byte("fixture-token")) {
		t.Fatal("上传体不应包含明文 token")
	}
}

func TestExecuteWithoutUploadTransportIsUnsupported(t *testing.T) {
	// 与 user_cloud_upload 的 BSS 阶段同一先例：apiutil 没有外部上传传输，
	// 校验完输入后返回 KindUnsupported，不假装成功。
	c := &endpointOnlyClient{}
	_, apiErr := Execute(context.Background(), c, loginIdentity(), validQuery())
	if apiErr == nil || apiErr.Kind != apierr.KindUnsupported {
		t.Fatalf("应 unsupported: %v", apiErr)
	}
	if !strings.Contains(apiErr.Message, "未接入") {
		t.Fatalf("文案应说明未接入: %q", apiErr.Message)
	}
	if c.calls != 0 {
		t.Fatal("不应发起任何端点请求")
	}
}

func TestExecuteValidationRunsBeforeTransportCheck(t *testing.T) {
	c := &endpointOnlyClient{}
	// 坏图片先报 input，而不是先报 unsupported。
	_, apiErr := Execute(context.Background(), c, loginIdentity(),
		Query{ImageBase64: "!!!!", LocalDate: "20261010"})
	if apiErr == nil || apiErr.Kind != apierr.KindInput {
		t.Fatalf("应 input: %v", apiErr)
	}
	// 未登录先报 authentication。
	_, apiErr = Execute(context.Background(), c, apiutil.Identity{MID: "m", DFID: "d"}, validQuery())
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("应 authentication: %v", apiErr)
	}
	if c.calls != 0 {
		t.Fatal("不应发起任何端点请求")
	}
}

func TestExecutePropagatesUploadFailure(t *testing.T) {
	want := apierr.New(apierr.KindTransport, "网络请求失败")
	c := &fakeUploadClient{err: want}
	_, apiErr := Execute(context.Background(), c, loginIdentity(), validQuery())
	if apiErr != want {
		t.Fatalf("上传错误应原样返回: %v", apiErr)
	}
	if strings.Contains(apiErr.Error(), "http") {
		t.Fatalf("错误文本不应含 URL: %q", apiErr.Error())
	}
}

func TestExecuteUploadResponseFailure(t *testing.T) {
	c := &fakeUploadClient{raw: []byte(`{"IsSuccess":false,"FileName":[]}`)}
	_, apiErr := Execute(context.Background(), c, loginIdentity(), validQuery())
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness || apiErr.Message != "头像上传失败" {
		t.Fatalf("应 business: %v", apiErr)
	}
}
