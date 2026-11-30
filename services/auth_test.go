package services

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"probe/apierr"
	"probe/domain"
	"probe/store"
)

const qrKeyResponse = `{"status":1,"error_code":0,"data":{"qrcode":"KEY-1","qrcode_img":"data:image/png;base64,AA=="}}`

func TestAuthStartReturnsQrSession(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(qrKeyResponse)}}
	a := NewAuth(st, c)

	session, err := a.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if session.Key != "KEY-1" || session.ImageDataURL == "" {
		t.Fatalf("二维码会话不符: %+v", session)
	}
	if len(c.endpoints) != 1 || c.endpoints[0].Path != "/v2/qrcode" {
		t.Fatalf("应请求一次 /v2/qrcode，实际 %+v", c.endpoints)
	}
	if c.endpoints[0].Params["appid"] != "1001" {
		t.Fatalf("appid 应为 1001: %v", c.endpoints[0].Params)
	}
}

func TestAuthPollAuthorizedPersistsCredentials(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"status":4,"userid":900001,"token":"TOKEN","nickname":"nick","pic":"http://avatar"}}`),
	}}
	a := NewAuth(st, c)
	a.SetClock(func() time.Time { return time.Unix(1_700_000_000, 0) })

	status, err := a.Poll(context.Background(), "KEY-1")
	if err != nil {
		t.Fatal(err)
	}
	if status.State != domain.QrStateAuthorized || status.Authorization == nil {
		t.Fatalf("状态不符: %+v", status)
	}

	creds, found, err := a.Credentials()
	if err != nil || !found {
		t.Fatalf("授权后应落盘凭证: found=%v err=%v", found, err)
	}
	if creds.UserID != 900001 || creds.Token != "TOKEN" || creds.Nickname != "nick" ||
		creds.AvatarURL != "http://avatar" || creds.SavedAtUnix != 1_700_000_000 {
		t.Fatalf("凭证字段不符: %+v", creds)
	}

	id, err := a.Identity()
	if err != nil {
		t.Fatal(err)
	}
	if id.UserID != 900001 || id.Token != "TOKEN" {
		t.Fatalf("Identity 未合成登录态: userID=%d", id.UserID)
	}
}

func TestAuthPollWaitingAndExpiredDoNotPersist(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want domain.QrLoginState
	}{
		{"waiting", `{"status":1,"error_code":0,"data":{"status":1}}`, domain.QrStateWaiting},
		{"scanned", `{"status":1,"error_code":0,"data":{"status":2}}`, domain.QrStateScanned},
		{"expired", `{"status":1,"error_code":0,"data":{"status":0}}`, domain.QrStateExpired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := openStore(t)
			c := &fakeClient{responses: [][]byte{[]byte(tc.raw)}}
			a := NewAuth(st, c)
			status, err := a.Poll(context.Background(), "KEY-1")
			if err != nil {
				t.Fatal(err)
			}
			if status.State != tc.want {
				t.Fatalf("state=%q, want %q", status.State, tc.want)
			}
			if _, found, err := a.Credentials(); err != nil || found {
				t.Fatalf("非授权状态不应落盘: found=%v err=%v", found, err)
			}
			if id, _ := a.Identity(); id.UserID != 0 {
				t.Fatalf("非授权状态应保持匿名: %d", id.UserID)
			}
		})
	}
}

func TestAuthLogoutClearsCredentialsKeepsDevice(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"status":4,"userid":42,"token":"TOK"}}`),
	}}
	a := NewAuth(st, c)
	if _, err := a.Poll(context.Background(), "K"); err != nil {
		t.Fatal(err)
	}
	deviceBefore, err := a.Identity()
	if err != nil || !foundDevice(st) {
		t.Fatalf("登录后应有设备身份: err=%v", err)
	}

	if err := a.Logout(); err != nil {
		t.Fatal(err)
	}
	if _, found, err := a.Credentials(); err != nil || found {
		t.Fatalf("登出后凭证应删除: found=%v err=%v", found, err)
	}
	id, err := a.Identity()
	if err != nil {
		t.Fatal(err)
	}
	if id.UserID != 0 || id.Token != "" {
		t.Fatalf("登出后应为匿名态: userID=%d", id.UserID)
	}
	if id.GUID != deviceBefore.GUID {
		t.Fatalf("登出不应换设备: %q → %q", deviceBefore.GUID, id.GUID)
	}
	if !foundDevice(st) {
		t.Fatal("登出后设备文件应保留")
	}
}

func TestAuthCredentialsFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 无 POSIX 权限语义")
	}
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":1,"error_code":0,"data":{"status":4,"userid":42,"token":"TOK"}}`),
	}}
	a := NewAuth(st, c)
	if _, err := a.Poll(context.Background(), "K"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(st.Dir(), store.CredentialsFile+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("凭证文件权限 = %o, want 600", perm)
	}
}

func TestAuthRefreshRequiresLogin(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{}
	a := NewAuth(st, c)
	_, err := a.Refresh(context.Background())
	if err == nil {
		t.Fatal("未登录刷新应报错")
	}
	if e, ok := err.(*apierr.ApiError); !ok || e.Kind != apierr.KindInput {
		t.Fatalf("应为 input 错误，实际 %v", err)
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("未登录时不应发请求，实际 %d", len(c.endpoints))
	}
}

func TestAuthWithoutStoreOrClient(t *testing.T) {
	if _, err := NewAuth(nil, &fakeClient{}).Start(context.Background()); err == nil {
		t.Fatal("缺存储应报错")
	}
	st := openStore(t)
	if _, err := NewAuth(st, nil).Start(context.Background()); err == nil {
		t.Fatal("缺客户端应报错")
	}
}

func foundDevice(st *store.Store) bool {
	var device store.Device
	found, err := st.Read(store.DeviceFile, &device)
	return err == nil && found
}
