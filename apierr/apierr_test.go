package apierr

import (
	"encoding/json"
	"strings"
	"testing"
)

// 上游 error.rs:40-57 的 kind 取值；表驱动锁住分类，避免新增 kind 时静默改名。
func TestKindCatalogMatchesUpstream(t *testing.T) {
	cases := []struct {
		name string
		kind string
	}{
		{"authentication", KindAuthentication},
		{"business", KindBusiness},
		{"cancelled", KindCancelled},
		{"challenge", KindChallenge},
		{"clock", KindClock},
		{"decode", KindDecode},
		{"device_registration_decrypt", KindDeviceRegistrationDecrypt},
		{"device_registration_unassigned", KindDeviceRegistrationUnassigned},
		{"http", KindHTTP},
		{"input", KindInput},
		{"internal", KindInternal},
		{"limit", KindLimit},
		{"numeric_overflow", KindNumericOverflow},
		{"provider", KindProvider},
		{"resource_limit", KindResourceLimit},
		{"transport", KindTransport},
		{"unsupported", KindUnsupported},
	}
	for _, c := range cases {
		if c.kind != c.name {
			t.Errorf("kind 常量 %s=%q，期望 %q（error.rs:40-57）", c.name, c.kind, c.name)
		}
	}
}

// 构造函数 → kind/code/文案，逐条对齐 error.rs:68-125。
func TestConstructors(t *testing.T) {
	cases := []struct {
		name    string
		err     *ApiError
		kind    string
		code    *int64
		message string
	}{
		{"New", New(KindInput, "坏输入"), KindInput, nil, "坏输入"},
		{"Business", Business(35002), KindBusiness, i64(35002), "请求失败"},
		{"Decode", Decode(), KindDecode, nil, "无法解码接口返回的数据"},
		{"ResourceLimit", ResourceLimit(), KindResourceLimit, nil, "接口资源超过解码内存预算"},
		{"Encoding", Encoding(), KindInternal, nil, "无法编码接口请求数据"},
		{"NumericOverflow", NumericOverflow(), KindNumericOverflow, nil, "接口数值超出目标单位可表示范围"},
		{"Authentication", Authentication(20018), KindAuthentication, i64(20018), "账号认证无效，请重新登录"},
	}
	for _, c := range cases {
		if c.err.Kind != c.kind {
			t.Errorf("%s kind=%q want %q", c.name, c.err.Kind, c.kind)
		}
		if c.message != c.err.Message {
			t.Errorf("%s message=%q want %q", c.name, c.err.Message, c.message)
		}
		switch {
		case c.code == nil && c.err.Code != nil:
			t.Errorf("%s 不应带 code，得到 %d", c.name, *c.err.Code)
		case c.code != nil && c.err.Code == nil:
			t.Errorf("%s 缺 code，期望 %d", c.name, *c.code)
		case c.code != nil && *c.code != *c.err.Code:
			t.Errorf("%s code=%d want %d", c.name, *c.err.Code, *c.code)
		}
	}
}

func i64(v int64) *int64 { return &v }

// Success 判定矩阵（request.rs:1032-1038）：status==1 && code==0 才算成功。
func TestSuccessMatrix(t *testing.T) {
	cases := []struct {
		name     string
		status   uint32
		code     int64
		wantErr  bool
		wantKind string
		wantCode int64
	}{
		{"成功", 1, 0, false, "", 0},
		{"status=1 但错误码非 0", 1, 20018, true, KindBusiness, 20018},
		{"status=0 且 code=0", 0, 0, true, KindBusiness, 0},
		{"status=0 且 code=20018", 0, 20018, true, KindBusiness, 20018},
		{"status=2", 2, 0, true, KindBusiness, 0},
		{"status 极大", 1 << 31, 0, true, KindBusiness, 0},
		{"负数错误码", 1, -1, true, KindBusiness, -1},
		{"错误码 35005", 0, 35005, true, KindBusiness, 35005},
	}
	for _, c := range cases {
		err := Success(c.status, c.code)
		if !c.wantErr {
			if err != nil {
				t.Errorf("%s: 期望 nil，得到 %v", c.name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: 期望失败，得到 nil", c.name)
			continue
		}
		if err.Kind != c.wantKind {
			t.Errorf("%s: kind=%q want %q", c.name, err.Kind, c.wantKind)
		}
		if err.Code == nil || *err.Code != c.wantCode {
			t.Errorf("%s: code=%v want %d", c.name, err.Code, c.wantCode)
		}
	}
}

// 成功时返回 nil 指针；同时记录 LESSON §二 的 typed-nil 坑：
// 直接把 (*ApiError)(nil) 赋给 error 接口会得到非 nil 接口，所以调用方
// （apiutil.Success）必须显式判空后再返回 error。
func TestSuccessReturnsNilPointer(t *testing.T) {
	var apiErr *ApiError = Success(1, 0)
	if apiErr != nil {
		t.Fatal("Success(1,0) 应返回 nil")
	}
	var asError error = apiErr
	// typed-nil 装进 error 接口后接口值必然非 nil（Go 语言保证）。
	// 用 helper 的函数边界做比较，避免 staticcheck 把 `asError == nil`
	// 直接判成恒假（SA4023）——这里要验证的正是这一 Go 语义本身。
	if errorIsNil(asError) {
		t.Fatal("typed nil 装进 error 接口本应为非 nil；接口语义变了？")
	}
}

// errorIsNil 把 `e == nil` 的比较藏到函数边界之后，令 staticcheck 不对
// 调用点做常量折叠（SA4023），从而能真正测试 typed-nil 的接口语义。
func errorIsNil(e error) bool { return e == nil }

// Error() 只输出 kind/code/message（error.rs:39、59-66）。
func TestErrorTextFormat(t *testing.T) {
	cases := []struct {
		name string
		err  *ApiError
		want string
	}{
		{"带 code", Business(35002), "business(35002): 请求失败"},
		{"无 code", New(KindDecode, "无法解码"), "decode: 无法解码"},
		{"nil 接收者", nil, "<nil>"},
		{"认证", Authentication(20018), "authentication(20018): 账号认证无效，请重新登录"},
	}
	for _, c := range cases {
		var got string
		if c.err == nil {
			var nilErr *ApiError
			got = nilErr.Error()
		} else {
			got = c.err.Error()
		}
		if got != c.want {
			t.Errorf("%s: Error()=%q want %q", c.name, got, c.want)
		}
	}
}

// 硬约束：错误文本不得含 URL / token / 签名 query / auth。
func TestErrorTextNeverCarriesCredentials(t *testing.T) {
	secrets := []string{
		"https://gateway.kugou.com/v1/x?a=1&signature=deadbeef",
		"token=SECRET-TOKEN",
		"authorization=AUTH-SECRET",
		"signature=deadbeef",
		"&key=tracker-key",
	}
	// 这些是调用方可能持有的凭证片段；ApiError 只能装固定文案，
	// 构造时若被塞进去，Error() 就会泄露。用固定模板构造的实例逐条断言。
	errs := []*ApiError{
		Business(35002),
		Decode(),
		Authentication(20018),
		Transport(ClassConnect, "连接失败"),
		TransportTimeout(),
		New(KindInput, "歌曲 hash 无效"),
		ChallengeError(Challenge{EventID: "evt-1"}),
	}
	for _, err := range errs {
		text := err.Error()
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				t.Fatalf("错误文本泄露凭证 %q: %s", secret, text)
			}
		}
		for _, bad := range []string{"http://", "https://", "token", "signature", "authorization"} {
			if strings.Contains(strings.ToLower(text), bad) {
				t.Errorf("错误文本含敏感标记 %q: %s", bad, text)
			}
		}
	}
}

// 构造器塞进凭证时必须由调用方承担；这里锁住"Error() 不额外拼接诊断/transport"，
// 即诊断字段不会意外进入文本。
func TestErrorTextIgnoresDiagnosticsAndTransport(t *testing.T) {
	err := Transport(ClassConnect, "连接失败").WithDiagnostics(RequestDiagnostics{
		Phase:         "connect",
		ReceivedBytes: 12,
	})
	text := err.Error()
	if text != "transport: 连接失败" {
		t.Fatalf("Error()=%q，不应拼接诊断字段", text)
	}
	if strings.Contains(text, "connect") {
		t.Fatal("Error() 不应包含 transport class")
	}
}

func TestTransportFactories(t *testing.T) {
	cases := []struct {
		name    string
		err     *ApiError
		class   string
		message string
	}{
		{"Transport 非超时", Transport(ClassConnect, "连接失败"), ClassConnect, "连接失败"},
		{"TransportTimeout", TransportTimeout(), ClassTimeout, "网络请求超时"},
		{"Transport body", Transport(ClassBody, "响应中断"), ClassBody, "响应中断"},
	}
	for _, c := range cases {
		if c.err.Kind != KindTransport {
			t.Errorf("%s: kind=%q want transport", c.name, c.err.Kind)
		}
		if c.err.Transport == nil || *c.err.Transport != c.class {
			t.Errorf("%s: transport=%v want %q", c.name, c.err.Transport, c.class)
		}
		if c.err.Message != c.message {
			t.Errorf("%s: message=%q want %q", c.name, c.err.Message, c.message)
		}
	}
}

func TestChallengeError(t *testing.T) {
	err := ChallengeError(Challenge{EventID: "evt-42"})
	if err.Kind != KindChallenge {
		t.Fatalf("kind=%q", err.Kind)
	}
	if err.Challenge == nil || err.Challenge.EventID != "evt-42" {
		t.Fatalf("challenge=%+v", err.Challenge)
	}
	// header 事件 id 不是业务 code，不暗示数值。
	if err.Code != nil {
		t.Fatalf("challenge 不应带 code: %d", *err.Code)
	}
}

// AtServiceResponse 只记录 phase/status/字节数（error.rs:116-125）。
func TestAtServiceResponse(t *testing.T) {
	err := Business(35002).AtServiceResponse("song_authorization_response", 0, 128)
	if err.Diagnostics == nil {
		t.Fatal("缺 diagnostics")
	}
	d := err.Diagnostics
	if d.Phase != "song_authorization_response" {
		t.Errorf("phase=%q", d.Phase)
	}
	if d.ServiceStatus == nil || *d.ServiceStatus != 0 {
		t.Errorf("service_status=%v", d.ServiceStatus)
	}
	if d.ReceivedBytes != 128 {
		t.Errorf("received_bytes=%d", d.ReceivedBytes)
	}
	if d.HTTPStatus != nil || d.Quality != nil || d.IOKind != nil {
		t.Errorf("不应写入未提供的诊断: %+v", d)
	}
}

func TestWithDiagnosticsAndNilReceiver(t *testing.T) {
	var nilErr *ApiError
	if got := nilErr.WithDiagnostics(RequestDiagnostics{Phase: "x"}); got != nil {
		t.Fatal("nil 接收者 WithDiagnostics 应返回 nil")
	}
	if got := nilErr.AtServiceResponse("x", 1, 2); got != nil {
		t.Fatal("nil 接收者 AtServiceResponse 应返回 nil")
	}
	err := New(KindTransport, "x")
	diag := RequestDiagnostics{Phase: "recv", ElapsedMS: 7, ReceivedBytes: 3}
	if err.WithDiagnostics(diag) != err {
		t.Fatal("WithDiagnostics 应返回同一指针")
	}
	if err.Diagnostics == nil || err.Diagnostics.ElapsedMS != 7 {
		t.Fatalf("diagnostics=%+v", err.Diagnostics)
	}
}

// IsLoginExpired：code==20018 或消息含「登录已过期」（request.rs:894-896, 920-940）。
func TestIsLoginExpiredMatrix(t *testing.T) {
	cases := []struct {
		name    string
		code    int64
		message string
		want    bool
	}{
		{"码 20018", 20018, "", true},
		{"文案命中", 0, "用户登录已过期，请重新登录", true},
		{"码与文案都命中", 20018, "登录已过期", true},
		{"其它码", 35002, "", false},
		{"空", 0, "", false},
		{"相似但不命中", 0, "登录失败", false},
	}
	for _, c := range cases {
		if got := IsLoginExpired(c.code, c.message); got != c.want {
			t.Errorf("%s: IsLoginExpired(%d,%q)=%v want %v", c.name, c.code, c.message, got, c.want)
		}
	}
}

// JSON 形态对齐上游 serde：可选字段 omitempty，response_details 空时省略。
func TestJSONShape(t *testing.T) {
	raw, err := json.Marshal(Business(35002))
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	if obj["kind"] != "business" {
		t.Errorf("kind=%v", obj["kind"])
	}
	if obj["code"] != float64(35002) {
		t.Errorf("code=%v", obj["code"])
	}
	if obj["message"] != "请求失败" {
		t.Errorf("message=%v", obj["message"])
	}
	for _, absent := range []string{"challenge", "transport", "diagnostics", "response_details", "retry_after_seconds"} {
		if _, ok := obj[absent]; ok {
			t.Errorf("空可选字段 %s 不应序列化: %s", absent, raw)
		}
	}
}

// 诊断 JSON 键名对齐 error.rs:6-18。
func TestDiagnosticsJSONKeys(t *testing.T) {
	status := uint16(502)
	kind := "connection_refused"
	service := uint32(0)
	quality := "flac"
	err := New(KindHTTP, "服务不可用").WithDiagnostics(RequestDiagnostics{
		Phase: "receive", ElapsedMS: 12, HTTPStatus: &status, ReceivedBytes: 64,
		IOKind: &kind, ServiceStatus: &service, Quality: &quality,
	})
	raw, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		t.Fatal(marshalErr)
	}
	var obj struct {
		Diagnostics map[string]any `json:"diagnostics"`
	}
	if unmarshalErr := json.Unmarshal(raw, &obj); unmarshalErr != nil {
		t.Fatal(unmarshalErr)
	}
	for _, key := range []string{"phase", "elapsed_ms", "http_status", "received_bytes", "io_kind", "service_status", "quality"} {
		if _, ok := obj.Diagnostics[key]; !ok {
			t.Errorf("诊断缺键 %s: %s", key, raw)
		}
	}
}
