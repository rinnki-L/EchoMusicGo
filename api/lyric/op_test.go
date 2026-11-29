package lyric

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

// mockClient 记录 Endpoint 与 identity，供请求装配断言；不发起真实网络。
type mockClient struct {
	gotEP apiutil.Endpoint
	gotID apiutil.Identity
	calls int
	raw   []byte
	err   error
}

func (m *mockClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	m.calls++
	m.gotID = id
	m.gotEP = ep
	return m.raw, m.err
}

const lyricOK = `{"status":200,"error_code":0,"contenttype":0,"content":"encoded-document"}`

// TestExecuteEndpoint 对齐 lyric.rs:61-80：断言 Origin/Path/Method/Params 逐字一致。
func TestExecuteEndpoint(t *testing.T) {
	m := &mockClient{raw: []byte(lyricOK)}
	id := apiutil.Identity{MID: "mid", DFID: "dfid"}
	got, err := Execute(context.Background(), m, id, Query{ID: "song-id", AccessKey: "ak"})
	if err != nil {
		t.Fatalf("Execute 意外错误: %v", err)
	}
	if m.calls != 1 {
		t.Fatalf("RequestEndpoint 调用 %d 次，期望 1", m.calls)
	}
	ep := m.gotEP
	if ep.Origin != apiutil.OriginLyrics {
		t.Errorf("Origin=%q，期望 lyrics", ep.Origin)
	}
	if ep.Path != "/download" {
		t.Errorf("Path=%q，期望 /download", ep.Path)
	}
	if ep.Method != "GET" {
		t.Errorf("Method=%q，期望 GET", ep.Method)
	}
	wantParams := map[string]string{
		"ver": "1", "client": "android", "id": "song-id",
		"accesskey": "ak", "fmt": "krc", "charset": "utf8",
	}
	if !reflect.DeepEqual(ep.Params, wantParams) {
		t.Errorf("Params=%v，期望 %v", ep.Params, wantParams)
	}
	if m.gotID != id {
		t.Errorf("identity 未原样透传: %+v", m.gotID)
	}
	if got.Format != "krc" || got.Content != "encoded-document" || got.Encoding != "base64" {
		t.Errorf("DTO=%+v，期望 krc/base64/encoded-document", got)
	}
}

// TestExecuteInputValidation 对齐 lyric.rs:58-60：id/accesskey 任一为空都不发请求。
func TestExecuteInputValidation(t *testing.T) {
	for _, q := range []Query{{ID: "", AccessKey: "ak"}, {ID: "id", AccessKey: ""}} {
		m := &mockClient{raw: []byte(lyricOK)}
		_, err := Execute(context.Background(), m, apiutil.Identity{}, q)
		if err == nil {
			t.Fatalf("Query=%+v 期望错误", q)
		}
		if m.calls != 0 {
			t.Errorf("入参为空仍发起请求 %d 次", m.calls)
		}
		apiErr, ok := err.(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindInput {
			t.Errorf("错误类型=%v，期望 input kind", err)
		}
	}
}

// TestExecuteErrorSafety 确认两点：传输错误原样透传（不加 URL/凭证拼串）；
// 本端点自己产生的 apierr 错误文本不含 token/signature/URL。
func TestExecuteErrorSafety(t *testing.T) {
	transportErr := errors.New("https://evil?signature=SECRET&accesskey=TOKEN")
	m := &mockClient{err: transportErr}
	_, err := Execute(context.Background(), m, apiutil.Identity{}, Query{ID: "id", AccessKey: "SECRET_AK"})
	if err == nil {
		t.Fatal("期望错误")
	}
	if !errors.Is(err, transportErr) {
		t.Errorf("传输错误未原样透传: %v", err)
	}

	// 入参校验错误来自 apierr 工厂，文本必须安全。
	_, err = Execute(context.Background(), &mockClient{}, apiutil.Identity{}, Query{ID: "id"})
	if err == nil {
		t.Fatal("空 accesskey 期望错误")
	}
	assertSafeError(t, err)

	// Convert 的业务失败同样来自 apierr 工厂，文本必须安全。
	_, err = Convert([]byte(`{"status":0,"error_code":123,"contenttype":0}`))
	if err == nil {
		t.Fatal("业务失败期望错误")
	}
	assertSafeError(t, err)
}

func assertSafeError(t *testing.T, err error) {
	t.Helper()
	text := err.Error()
	for _, secret := range []string{"SECRET", "token", "signature", "https://", "accesskey"} {
		if strings.Contains(strings.ToLower(text), strings.ToLower(secret)) {
			t.Errorf("错误文本泄露 %q: %s", secret, text)
		}
	}
}

// TestRegistration 断言 init() 已把 lyric 注册到 api.registry，SnakeName/Upstream 一致。
func TestRegistration(t *testing.T) {
	e, ok := api.Lookup(api.Operation("lyric"))
	if !ok {
		t.Fatal("lyric 未在注册表登记")
	}
	if e.SnakeName != "lyric" || e.Upstream != "module/lyric.rs" {
		t.Errorf("注册元数据错误: %+v", e)
	}
	if _, ok := e.NewQuery().(*Query); !ok {
		t.Errorf("NewQuery 返回类型 %T，期望 *Query", e.NewQuery())
	}
}
