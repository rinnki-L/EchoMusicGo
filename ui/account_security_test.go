package ui

// 设置页「账号与安全」区块的帧测试：三态、设备踢线二次确认、资料编辑提交、
// 头像上传未接入时的诚实提示。

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/apierr"
)

func securityShell(deps ShellDeps) *Shell {
	s := newTestShell(deps)
	s.loggedIn = true
	s.page = pageSettings
	return s
}

func loadedDevices() []DeviceSession {
	active := uint64(1760500000)
	appID := uint32(1005)
	version := uint32(11440)
	return []DeviceSession{
		{ID: "self", Model: "Pixel", Platform: "Android", Location: "广东 深圳",
			ActiveAtSeconds: &active, AppID: &appID, ClientVersion: &version, Current: true},
		{ID: "other", Model: "iPhone 15", Platform: "iPhone", Location: "北京",
			ActiveAtSeconds: &active, AppID: &appID, ClientVersion: &version},
	}
}

func TestAccountSecuritySectionStates(t *testing.T) {
	// 未登录：只给引导，不加载设备。
	anon := securityShell(ShellDeps{
		DeviceSessions: func(context.Context) ([]DeviceSession, error) { return nil, nil },
	})
	anon.loggedIn = false
	tt := ui.NewTester(ShellView(anon), 900, 700)
	tt.Frame()
	if !tt.HasText("账号与安全") || !tt.HasText("登录后可管理登录设备") {
		t.Fatalf("未登录引导缺失: %v", tt.Texts())
	}

	// loading
	loading := securityShell(ShellDeps{
		DeviceSessions: func(context.Context) ([]DeviceSession, error) { return nil, nil },
	})
	loading.deviceState = stateLoading
	tt = ui.NewTester(ShellView(loading), 900, 700)
	tt.Frame()
	if !tt.HasText("设备列表加载中") {
		t.Fatal("loading 态缺少加载提示")
	}

	// error
	failed := securityShell(ShellDeps{
		DeviceSessions: func(context.Context) ([]DeviceSession, error) { return nil, nil },
	})
	failed.deviceState = stateError
	failed.deviceErr = "网络连接失败"
	tt = ui.NewTester(ShellView(failed), 900, 700)
	tt.Frame()
	if !tt.HasText("设备列表暂时不可用：网络连接失败") {
		t.Fatal("error 态未显示简要原因")
	}

	// empty
	empty := securityShell(ShellDeps{
		DeviceSessions: func(context.Context) ([]DeviceSession, error) { return nil, nil },
	})
	empty.deviceState = stateEmpty
	tt = ui.NewTester(ShellView(empty), 900, 700)
	tt.Frame()
	if !tt.HasText("没有登录设备记录") {
		t.Fatal("空态缺少原因/下一步")
	}

	// unavailable：只有资料编辑依赖，设备区显示未接入。
	unavailable := securityShell(ShellDeps{
		UpdateProfile: func(context.Context, ProfilePatch) error { return nil },
	})
	unavailable.deviceState = stateUnavailable
	unavailable.deviceErr = "未接入登录设备服务"
	tt = ui.NewTester(ShellView(unavailable), 900, 700)
	tt.Frame()
	if !tt.HasText("未接入登录设备服务") {
		t.Fatal("unavailable 态未提示未接入")
	}
}

func TestAccountSecuritySectionHiddenWithoutDeps(t *testing.T) {
	s := securityShell(ShellDeps{})
	tt := ui.NewTester(ShellView(s), 900, 700)
	tt.Frame()
	if tt.HasText("账号与安全") {
		t.Fatal("依赖全为 nil 时不应渲染账号安全区块（避免假入口）")
	}
}

func TestAccountSecurityRendersLoadedDevices(t *testing.T) {
	s := securityShell(ShellDeps{
		DeviceSessions: func(context.Context) ([]DeviceSession, error) { return loadedDevices(), nil },
		KickDevice:     func(context.Context, DeviceSession) error { return nil },
	})
	s.deviceState = stateLoaded
	s.devices = loadedDevices()
	tt := ui.NewTester(ShellView(s), 900, 700)
	tt.Frame()
	for _, want := range []string{
		"登录设备", "Pixel · Android", "当前设备", "iPhone 15 · iPhone",
		"广东 深圳", "最近活跃", "踢下线",
	} {
		if !tt.HasText(want) {
			t.Fatalf("设备列表缺少 %q: %v", want, tt.Texts())
		}
	}
	// 当前设备没有踢线按钮（只剩另一台）。
	if n := countText(tt.Texts(), "踢下线"); n != 1 {
		t.Fatalf("踢下线按钮数=%d，期望 1（当前设备不可踢）", n)
	}
}

func countText(texts []string, want string) int {
	n := 0
	for _, text := range texts {
		if text == want {
			n++
		}
	}
	return n
}

func TestAccountSecurityLoadApplies(t *testing.T) {
	up := newUpdates()
	s := securityShell(ShellDeps{
		Update:         up.send,
		DeviceSessions: func(context.Context) ([]DeviceSession, error) { return loadedDevices(), nil },
	})
	s.loadAccountSecurity()
	if s.deviceState != stateLoading {
		t.Fatalf("调用后应 loading: %v", s.deviceState)
	}
	up.flush(t, 1)
	if s.deviceState != stateLoaded || len(s.devices) != 2 {
		t.Fatalf("加载结果未落地: state=%v rows=%d", s.deviceState, len(s.devices))
	}

	failed := securityShell(ShellDeps{
		Update: up.send,
		DeviceSessions: func(context.Context) ([]DeviceSession, error) {
			return nil, errors.New("网络连接失败\n第二行")
		},
	})
	failed.loadAccountSecurity()
	up.flush(t, 1)
	if failed.deviceState != stateError || failed.deviceErr != "网络连接失败" {
		t.Fatalf("错误应只保留首行: state=%v err=%q", failed.deviceState, failed.deviceErr)
	}
}

func TestAccountSecurityKickNeedsConfirmation(t *testing.T) {
	up := newUpdates()
	var kicked DeviceSession
	s := securityShell(ShellDeps{
		Update:     up.send,
		KickDevice: func(_ context.Context, device DeviceSession) error { kicked = device; return nil },
	})
	s.deviceState = stateLoaded
	s.devices = loadedDevices()
	// 阶段二加 46px 标题栏 + 播放栏增高 16px，设置页内容相应下移：
	// 取更高的窗口让「账号与安全」的设备行进入视口。
	// Cloudy 设置分类把账号与安全排在外观/播放/歌词之后，取更高窗口。
	tt := ui.NewTester(ShellView(s), 900, 1600)
	tt.Frame()

	// 第一次点击只进入确认态，不发请求。
	if err := tt.Click("踢下线"); err != nil {
		t.Fatalf("点击踢下线失败: %v", err)
	}
	up.flush(t, 1) // requestKickDevice 的重绘回调
	tt.Frame()
	if !tt.HasText("确认踢出") || !tt.HasText("取消") {
		t.Fatalf("缺少二次确认: %v", tt.Texts())
	}

	if err := tt.Click("确认踢出"); err != nil {
		t.Fatalf("点击确认踢出失败: %v", err)
	}
	up.flush(t, 1)
	if kicked.ID != "other" {
		t.Fatalf("踢出的设备=%q，期望 other", kicked.ID)
	}
	if len(s.devices) != 1 || s.devices[0].ID != "self" {
		t.Fatalf("成功后应移除该设备: %+v", s.devices)
	}
	if !strings.Contains(s.notice, "已登出该设备") {
		t.Fatalf("缺少成功提示: %q", s.notice)
	}
}

func TestAccountSecurityKickCancel(t *testing.T) {
	called := false
	s := securityShell(ShellDeps{
		KickDevice: func(context.Context, DeviceSession) error { called = true; return nil },
	})
	s.deviceState = stateLoaded
	s.devices = loadedDevices()
	tt := ui.NewTester(ShellView(s), 900, 1600)
	tt.Frame()
	if err := tt.Click("踢下线"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if called {
		t.Fatal("取消不应调用 KickDevice")
	}
	if !tt.HasText("踢下线") {
		t.Fatal("取消后应回到踢下线按钮")
	}
}

func TestAccountSecurityKickFailureKeepsRow(t *testing.T) {
	up := newUpdates()
	s := securityShell(ShellDeps{
		Update:     up.send,
		KickDevice: func(context.Context, DeviceSession) error { return errors.New("网络连接失败") },
	})
	s.deviceState = stateLoaded
	s.devices = loadedDevices()
	s.kickDevice("other")
	up.flush(t, 1)
	if len(s.devices) != 2 {
		t.Fatalf("失败应保留设备行: %+v", s.devices)
	}
	if !strings.Contains(s.notice, "踢出设备失败") || !strings.Contains(s.notice, "网络连接失败") {
		t.Fatalf("失败提示不合格: %q", s.notice)
	}
}

func TestAccountSecurityProfileSave(t *testing.T) {
	up := newUpdates()
	var got ProfilePatch
	s := securityShell(ShellDeps{
		Update: up.send,
		UpdateProfile: func(_ context.Context, patch ProfilePatch) error {
			got = patch
			return nil
		},
	})
	s.profileName = "新昵称"
	s.profileSignature = "新签名"
	s.profileBirthday = "2026-10-10"
	s.saveProfile()
	up.flush(t, 1)

	if got.Nickname == nil || *got.Nickname != "新昵称" ||
		got.Signature == nil || *got.Signature != "新签名" ||
		got.Birthday == nil || *got.Birthday != "2026-10-10" {
		t.Fatalf("patch=%+v", got)
	}
	if s.nickname != "新昵称" {
		t.Fatalf("成功后应更新显示昵称: %q", s.nickname)
	}
	if s.profileName != "" || s.profileSignature != "" || s.profileBirthday != "" {
		t.Fatal("成功后应清空输入")
	}
	if !strings.Contains(s.notice, "资料已更新") {
		t.Fatalf("缺少成功提示: %q", s.notice)
	}
}

func TestAccountSecurityProfileEmptyInput(t *testing.T) {
	called := false
	s := securityShell(ShellDeps{
		UpdateProfile: func(context.Context, ProfilePatch) error { called = true; return nil },
	})
	s.saveProfile()
	if called {
		t.Fatal("空输入不应调用 UpdateProfile")
	}
	if !strings.Contains(s.notice, "请先填写") {
		t.Fatalf("缺少输入提示: %q", s.notice)
	}
}

func TestAccountSecurityProfileFailure(t *testing.T) {
	up := newUpdates()
	s := securityShell(ShellDeps{
		Update: up.send,
		UpdateProfile: func(context.Context, ProfilePatch) error {
			return errors.New("资料字段不能为空\n细节")
		},
	})
	s.profileName = "x"
	s.saveProfile()
	up.flush(t, 1)
	if !strings.Contains(s.notice, "资料更新失败：资料字段不能为空") ||
		strings.Contains(s.notice, "细节") {
		t.Fatalf("失败提示不合格: %q", s.notice)
	}
	if s.profileBusy {
		t.Fatal("失败后应解除 busy")
	}
}

func TestAccountSecurityAvatarUnsupported(t *testing.T) {
	up := newUpdates()
	updateCalled := false
	s := securityShell(ShellDeps{
		Update: up.send,
		UploadAvatar: func(context.Context, string) (string, error) {
			return "", apierr.New(apierr.KindUnsupported, "头像上传传输未接入")
		},
		UpdateAvatar: func(context.Context, string) (AvatarUpdate, error) {
			updateCalled = true
			return AvatarUpdate{}, nil
		},
	})
	s.avatarPath = "/tmp/avatar.png"
	s.uploadAvatar()
	up.flush(t, 1)
	if updateCalled {
		t.Fatal("上传失败不应继续更新头像")
	}
	if !strings.Contains(s.notice, "当前环境不支持") {
		t.Fatalf("应如实提示不支持: %q", s.notice)
	}
	if strings.Contains(s.notice, "已更新") {
		t.Fatalf("不能假装成功: %q", s.notice)
	}
}

func TestAccountSecurityAvatarUploadThenUpdate(t *testing.T) {
	up := newUpdates()
	s := securityShell(ShellDeps{
		Update: up.send,
		UploadAvatar: func(_ context.Context, path string) (string, error) {
			if path != "/tmp/avatar.png" {
				t.Fatalf("path=%q", path)
			}
			return "uploaded.png", nil
		},
		UpdateAvatar: func(_ context.Context, file string) (AvatarUpdate, error) {
			if file != "uploaded.png" {
				t.Fatalf("file=%q", file)
			}
			return AvatarUpdate{AvatarURL: "http://c1.kgimg.com/v2/kugouicon/uploaded.png"}, nil
		},
	})
	s.avatarPath = "/tmp/avatar.png"
	s.uploadAvatar()
	up.flush(t, 1)
	if !strings.Contains(s.notice, "头像已更新") {
		t.Fatalf("缺少成功提示: %q", s.notice)
	}
	if !strings.HasSuffix(s.avatarURL, "uploaded.png") {
		t.Fatalf("头像地址未落地: %q", s.avatarURL)
	}
}

func TestAccountSecurityAvatarReviewPending(t *testing.T) {
	up := newUpdates()
	s := securityShell(ShellDeps{
		Update: up.send,
		UpdateAvatar: func(context.Context, string) (AvatarUpdate, error) {
			return AvatarUpdate{AvatarURL: "http://c1.kgimg.com/v2/kugouicon/a.png", ReviewPending: true}, nil
		},
	})
	s.avatarFile = "a.png"
	s.updateAvatarFromFile()
	up.flush(t, 1)
	if !strings.Contains(s.notice, "等待平台审核") {
		t.Fatalf("待审核应如实说明: %q", s.notice)
	}
}

func TestAccountSecurityAvatarEmptyFile(t *testing.T) {
	called := false
	s := securityShell(ShellDeps{
		UpdateAvatar: func(context.Context, string) (AvatarUpdate, error) {
			called = true
			return AvatarUpdate{}, nil
		},
	})
	s.updateAvatarFromFile()
	if called {
		t.Fatal("空文件名不应调用 UpdateAvatar")
	}
	if !strings.Contains(s.notice, "请填写已上传的头像文件名") {
		t.Fatalf("提示不合格: %q", s.notice)
	}
}

func TestDeviceSessionDetail(t *testing.T) {
	active := uint64(1760500000)
	cases := []struct {
		name   string
		device DeviceSession
		want   string
		has    string
	}{
		{"empty", DeviceSession{}, "", ""},
		{"location-only", DeviceSession{Location: "北京"}, "北京", ""},
		{"both", DeviceSession{Location: "北京", ActiveAtSeconds: &active}, "北京 · 最近活跃 ", ""},
	}
	for _, tc := range cases {
		got := deviceSessionDetail(tc.device)
		if tc.want == "" {
			if got != "" {
				t.Errorf("%s: got %q", tc.name, got)
			}
			continue
		}
		if !strings.Contains(got, strings.TrimSuffix(tc.want, " ")) {
			t.Errorf("%s: got %q", tc.name, got)
		}
	}
}
