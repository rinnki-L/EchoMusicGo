package services

// 账号与安全编排（设备列表/踢线/资料编辑/头像上传与更新）的测试。
// 全走 fake 传输，不碰网络；断言请求装配、DTO 映射与「上传未接入」语义。

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"probe/api/user_avatar_upload"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

type fakeAccountClient struct {
	responses [][]byte
	err       error

	endpoints []apiutil.Endpoint
	modes     []apiutil.RequestMode
	hits      int
}

func (c *fakeAccountClient) next() ([]byte, error) {
	if c.err != nil {
		return nil, c.err
	}
	if c.hits >= len(c.responses) {
		return nil, errors.New("unexpected extra call")
	}
	raw := c.responses[c.hits]
	c.hits++
	return raw, nil
}

func (c *fakeAccountClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	c.endpoints = append(c.endpoints, ep)
	return c.next()
}

func (c *fakeAccountClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	c.endpoints = append(c.endpoints, ep)
	c.modes = append(c.modes, mode)
	return c.next()
}

func strPtr(v string) *string { return &v }

func uint32Ptr(v uint32) *uint32 { return &v }

func loginDeviceFixture() domain.LoginDevice {
	active, appID, clientVersion := uint64(1760500000), uint32(1005), uint32(11440)
	return domain.LoginDevice{
		ID:                   "target-mid",
		TransportFingerprint: "target-fp",
		Model:                "Pixel",
		Platform:             "Android",
		Location:             "广东 深圳",
		ActiveAtSeconds:      &active,
		AppID:                &appID,
		ClientVersion:        &clientVersion,
	}
}

const deviceListJSON = `{"status":1,"error_code":0,"data":{"li":[
 {"mid":"self-mid","mt":"fp","t":10,"app":"Android","dev":"Pixel"},
 {"mid":"other-mid","mt":"fp2","t":20,"app":"iPhone","dev":"iPhone 15"}
]}}`

func TestAccountSecurityRequiresLogin(t *testing.T) {
	st := openStore(t) // 未写凭证 → 未登录
	c := &fakeAccountClient{}
	svc := NewAccountSecurity(st, c)

	calls := map[string]func() error{
		"devices": func() error {
			_, err := svc.Devices(context.Background())
			return err
		},
		"kick": func() error {
			return svc.KickDevice(context.Background(), loginDeviceFixture())
		},
		"profile": func() error {
			return svc.UpdateProfile(context.Background(), ProfilePatch{Nickname: strPtr("x")})
		},
		"upload": func() error {
			_, err := svc.UploadAvatar(context.Background(), "/nonexistent.png")
			return err
		},
		"update-avatar": func() error {
			_, err := svc.UpdateAvatar(context.Background(), "a.png")
			return err
		},
	}
	for name, call := range calls {
		apiErr, ok := call().(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindAuthentication {
			t.Fatalf("%s 未登录应 authentication: %v", name, apiErr)
		}
	}
	if c.hits != 0 {
		t.Fatalf("未登录不应发请求: %d", c.hits)
	}
}

func TestAccountSecurityDevices(t *testing.T) {
	st := loginStore(t)
	c := &fakeAccountClient{responses: [][]byte{[]byte(deviceListJSON)}}
	svc := NewAccountSecurity(st, c)

	devices, err := svc.Devices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("devices=%d", len(devices))
	}
	ep := c.endpoints[0]
	if ep.Path != "/v2/get_dev" || ep.Router != "userinfoservice.kugou.com" {
		t.Fatalf("endpoint=%+v", ep)
	}
	// 当前设备由持久化设备身份（MID）决定，而不是硬编码。
	identity, err := Identity(st)
	if err != nil {
		t.Fatal(err)
	}
	var current int
	for _, device := range devices {
		if device.Current {
			current++
			if device.ID != identity.MID {
				t.Fatalf("当前设备 ID=%q，期望持久化 MID=%q", device.ID, identity.MID)
			}
		}
	}
	if current > 1 {
		t.Fatalf("最多一台当前设备，实际 %d: %+v", current, devices)
	}
}

func TestAccountSecurityKickDeviceMapsRow(t *testing.T) {
	st := loginStore(t)
	c := &fakeAccountClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0}`)}}
	svc := NewAccountSecurity(st, c)

	if err := svc.KickDevice(context.Background(), loginDeviceFixture()); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/loginservice/v1/dev_logout" || ep.Method != "GET" {
		t.Fatalf("endpoint=%+v", ep)
	}
	want := map[string]string{
		"t_mid":       "target-mid",
		"t":           "1760500000",
		"t_appid":     "1005",
		"t_clientver": "11440",
		"dfid":        "target-fp",
	}
	for key, value := range want {
		if ep.Params[key] != value {
			t.Errorf("param %s=%q want %q", key, ep.Params[key], value)
		}
	}
}

func TestAccountSecurityKickDeviceIncompleteRow(t *testing.T) {
	st := loginStore(t)
	c := &fakeAccountClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0}`)}}
	svc := NewAccountSecurity(st, c)

	// 缺活跃时间/AppID/客户端版本的设备不可移除（上游同样的 input 校验）。
	incomplete := domain.LoginDevice{ID: "target-mid", TransportFingerprint: "fp"}
	apiErr, ok := svc.KickDevice(context.Background(), incomplete).(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("应 input 错误: %v", apiErr)
	}
	if c.hits != 0 {
		t.Fatal("校验失败不应发请求")
	}
}

func TestAccountSecurityUpdateProfile(t *testing.T) {
	st := loginStore(t)
	c := &fakeAccountClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":""}`)}}
	svc := NewAccountSecurity(st, c)

	err := svc.UpdateProfile(context.Background(), ProfilePatch{
		Nickname:  strPtr("新昵称"),
		Gender:    uint32Ptr(1),
		Birthday:  strPtr(""),
		Signature: strPtr("签名"),
	})
	if err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/v1/update_userinfo" || ep.Router != "update.user.kugou.com" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if len(c.modes) != 1 || !c.modes[0].Cloud || !c.modes[0].ClearDefaults {
		t.Fatalf("应以 request_grade 传输: %+v", c.modes)
	}
	var body map[string]any
	if err := json.Unmarshal(ep.Body, &body); err != nil {
		t.Fatal(err)
	}
	data := body["data"].(map[string]any)
	if data["nickname"] != "新昵称" || data["sex"] != "1" ||
		data["birthday"] != "" || data["signature"] != "签名" {
		t.Fatalf("data=%v", data)
	}
}

func TestAccountSecurityUpdateProfileEmptyPatch(t *testing.T) {
	st := loginStore(t)
	c := &fakeAccountClient{}
	svc := NewAccountSecurity(st, c)
	apiErr, ok := svc.UpdateProfile(context.Background(), ProfilePatch{}).(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindInput || apiErr.Message != "资料没有变化" {
		t.Fatalf("空补丁应 input: %v", apiErr)
	}
	if c.hits != 0 {
		t.Fatal("空补丁不应发请求")
	}
}

func TestAccountSecurityUploadAvatarUnsupported(t *testing.T) {
	old := nowLocalDate
	nowLocalDate = func() string { return "20261010" }
	defer func() { nowLocalDate = old }()

	st := loginStore(t)
	c := &fakeAccountClient{}
	svc := NewAccountSecurity(st, c)

	path := filepath.Join(t.TempDir(), "avatar.png")
	image := append([]byte("\x89PNG\r\n\x1a\n"), []byte("payload")...)
	if err := os.WriteFile(path, image, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := svc.UploadAvatar(context.Background(), path)
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindUnsupported {
		t.Fatalf("当前传输应 unsupported: %v", err)
	}
	// 界面把 unsupported 显示为「当前环境不支持」，不能冒充成功。
	if strings.Contains(apiErr.Error(), path) {
		t.Fatalf("错误文本不应回显路径: %q", apiErr.Error())
	}
	if c.hits != 0 {
		t.Fatal("上传传输缺失时不应发端点请求")
	}
}

func TestAccountSecurityUploadAvatarReadFailure(t *testing.T) {
	st := loginStore(t)
	c := &fakeAccountClient{}
	svc := NewAccountSecurity(st, c)
	_, err := svc.UploadAvatar(context.Background(), filepath.Join(t.TempDir(), "missing.png"))
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("缺文件应 input: %v", apiErr)
	}
	if c.hits != 0 {
		t.Fatal("读文件失败不应发请求")
	}
}

func TestAccountSecurityUploadAvatarRejectsOversizeBeforeRead(t *testing.T) {
	st := loginStore(t)
	c := &fakeAccountClient{}
	svc := NewAccountSecurity(st, c)
	path := filepath.Join(t.TempDir(), "huge.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(user_avatar_upload.MaxImageBytes + 1); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	_, uploadErr := svc.UploadAvatar(context.Background(), path)
	apiErr, ok := uploadErr.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("超大头像应在读入前拒绝: %v", uploadErr)
	}
	if c.hits != 0 {
		t.Fatal("超大图片不应发请求")
	}
}

func TestAccountSecurityUpdateAvatar(t *testing.T) {
	st := loginStore(t)
	c := &fakeAccountClient{responses: [][]byte{[]byte(`{"status":1,"error_code":34236}`)}}
	svc := NewAccountSecurity(st, c)

	update, err := svc.UpdateAvatar(context.Background(), "uploaded.png")
	if err != nil {
		t.Fatal(err)
	}
	if !update.ReviewPending {
		t.Fatal("应透传待审核标记")
	}
	if !strings.HasSuffix(update.AvatarURL, "uploaded.png") {
		t.Fatalf("avatar_url=%q", update.AvatarURL)
	}
	if len(c.modes) != 1 || !c.modes[0].Cloud || !c.modes[0].ClearDefaults {
		t.Fatalf("应以 request_grade 传输: %+v", c.modes)
	}
}

func TestAccountSecurityUpdateAvatarInvalidName(t *testing.T) {
	st := loginStore(t)
	c := &fakeAccountClient{}
	svc := NewAccountSecurity(st, c)
	_, err := svc.UpdateAvatar(context.Background(), "../x.png")
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindInput {
		t.Fatalf("非法文件名应 input: %v", apiErr)
	}
	if c.hits != 0 {
		t.Fatal("非法文件名不应发请求")
	}
}

func TestAccountSecurityTransportErrorPropagated(t *testing.T) {
	st := loginStore(t)
	want := apierr.New(apierr.KindTransport, "网络请求失败")
	c := &fakeAccountClient{err: want}
	svc := NewAccountSecurity(st, c)
	_, err := svc.Devices(context.Background())
	if err != want {
		t.Fatalf("应透传传输错误: %v", err)
	}
	if strings.Contains(err.Error(), "http") {
		t.Fatalf("错误文本不应含 URL: %q", err.Error())
	}
}

func TestAccountSecurityMissingStoreOrClient(t *testing.T) {
	if _, err := NewAccountSecurity(nil, &fakeAccountClient{}).Devices(context.Background()); err == nil {
		t.Fatal("缺存储应报错")
	}
	if _, err := NewAccountSecurity(openStore(t), nil).Devices(context.Background()); err == nil {
		t.Fatal("缺传输客户端应报错")
	}
}

type fakeAvatarUploadClient struct {
	fakeAccountClient
	body        []byte
	contentType string
	raw         []byte
	uploads     int
}

func (c *fakeAvatarUploadClient) UploadAvatar(_ context.Context, body []byte, contentType string) ([]byte, error) {
	c.uploads++
	c.body, c.contentType = body, contentType
	return c.raw, nil
}

func TestAccountSecurityUploadAvatarUsesImageTransport(t *testing.T) {
	old := nowLocalDate
	nowLocalDate = func() string { return "20261010" }
	defer func() { nowLocalDate = old }()

	st := loginStore(t)
	c := &fakeAvatarUploadClient{raw: []byte(`{"IsSuccess":true,"FileName":["returned.png"]}`)}
	svc := NewAccountSecurity(st, c)
	path := filepath.Join(t.TempDir(), "avatar.png")
	if err := os.WriteFile(path, append([]byte("\x89PNG\r\n\x1a\n"), []byte("payload")...), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := svc.UploadAvatar(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if file != "returned.png" || c.uploads != 1 {
		t.Fatalf("file=%q uploads=%d", file, c.uploads)
	}
	if !strings.HasPrefix(c.contentType, "multipart/form-data; boundary=") || len(c.body) == 0 {
		t.Fatalf("contentType=%q body=%d", c.contentType, len(c.body))
	}
	if strings.Contains(string(c.body), "tok") {
		t.Fatal("头像上传体不应包含 token")
	}
	if c.hits != 0 {
		t.Fatal("头像上传不应走普通端点")
	}
}
