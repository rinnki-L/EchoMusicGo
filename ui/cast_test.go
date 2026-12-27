package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func castTestShell(state *CastState, connect func(string), disconnect func()) *Shell {
	deps := ShellDeps{}
	deps.Cast = &CastDeps{
		Refresh:       func() {},
		StopDiscovery: func() {},
		State:         func() CastState { return *state },
		Connect:       connect,
		Disconnect:    disconnect,
	}
	s := newTestShell(deps)
	s.castOpen = true
	return s
}

func TestCastPanelSearchingState(t *testing.T) {
	state := &CastState{Searching: true}
	s := castTestShell(state, nil, nil)
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("正在搜索局域网设备…") {
		t.Fatalf("searching state not shown: %v", tt.Texts())
	}
}

func TestCastPanelEmptyState(t *testing.T) {
	state := &CastState{}
	s := castTestShell(state, nil, nil)
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("未找到可投放设备") {
		t.Fatalf("empty state not shown: %v", tt.Texts())
	}
}

func TestCastPanelErrorState(t *testing.T) {
	state := &CastState{Err: "网络不可达"}
	s := castTestShell(state, nil, nil)
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	found := false
	for _, x := range tt.Texts() {
		if strings.Contains(x, "搜索失败") && strings.Contains(x, "网络不可达") {
			found = true
		}
	}
	if !found {
		t.Fatalf("error state not shown: %v", tt.Texts())
	}
}

func TestCastPanelListAndConnect(t *testing.T) {
	var connected string
	state := &CastState{Devices: []CastDevice{
		{ID: "uuid:a", Name: "客厅音箱", Detail: "ACME · X1", Protocol: "DLNA", Available: true},
	}}
	s := castTestShell(state, func(id string) { connected = id }, nil)
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("客厅音箱") || !tt.HasText("连接") {
		t.Fatalf("device list not shown: %v", tt.Texts())
	}
	if err := tt.Click("客厅音箱"); err != nil {
		t.Fatalf("click device: %v", err)
	}
	tt.Frame()
	if connected != "uuid:a" {
		t.Fatalf("connect id=%q want uuid:a", connected)
	}
}

func TestCastPanelAirPlayUnsupported(t *testing.T) {
	var connected string
	state := &CastState{Devices: []CastDevice{
		{ID: "airplay:11:22:33:44:55:66", Name: "HomePod", Detail: "AudioAccessory6,1 · AirPlay · 仅 AirPlay 2（Phase1 不支持）", Protocol: "AirPlay", Available: false},
	}}
	s := castTestShell(state, func(id string) { connected = id }, nil)
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("HomePod") || !tt.HasText("不支持") {
		t.Fatalf("unsupported AirPlay device not shown: %v", tt.Texts())
	}
	if err := tt.Click("HomePod"); err == nil {
		// Clicking an unavailable row must not connect. Some tester builds may
		// report a miss instead of delivering the click; either is acceptable.
		if connected != "" {
			t.Fatalf("unsupported device connected: %q", connected)
		}
	}
}

func TestCastPanelActiveDisconnect(t *testing.T) {
	var disconnected bool
	state := &CastState{
		Active: true, DeviceName: "客厅音箱", Playing: true,
		Position: 30 * time.Second, Duration: 180 * time.Second,
	}
	s := castTestShell(state, nil, func() { disconnected = true })
	tt := ui.NewTester(ShellView(s), 1100, 720)
	tt.Frame()
	if !tt.HasText("正在投放到「客厅音箱」") {
		t.Fatalf("active banner not shown: %v", tt.Texts())
	}
	if err := tt.Click("断开"); err != nil {
		t.Fatalf("click disconnect: %v", err)
	}
	tt.Frame()
	if !disconnected {
		t.Fatal("disconnect callback not fired")
	}
}
