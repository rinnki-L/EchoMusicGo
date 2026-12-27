package ui

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPluginMarketEnsureLoadsRows(t *testing.T) {
	done := make(chan struct{}, 4)
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { fn(); done <- struct{}{} },
		Plugin: PluginDeps{
			MarketList: func(context.Context) ([]PluginMarketRow, error) {
				return []PluginMarketRow{
					{ID: "demo", Name: "示例市场插件", Version: "1.2.3", Installable: true},
					{ID: "qml", Name: "QML 插件", Installable: false, Reason: "格式不兼容"},
				}, nil
			},
		},
	})
	s.ensurePluginMarket()
	deadline := time.After(2 * time.Second)
	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-deadline:
			t.Fatal("等待市场加载超时")
		}
	}
	if s.pluginMarketState != stateLoaded || len(s.pluginMarketRows) != 2 {
		t.Fatalf("市场状态=%v rows=%d", s.pluginMarketState, len(s.pluginMarketRows))
	}
}

func TestPluginMarketTabRenders(t *testing.T) {
	s := newTestShell(ShellDeps{
		Plugin: PluginDeps{
			List: func() ([]PluginRow, error) { return nil, nil },
			MarketList: func(context.Context) ([]PluginMarketRow, error) {
				return nil, nil
			},
		},
	})
	s.page = pagePlugins
	s.pluginTab = 1
	s.pluginMarketState = stateLoaded
	s.pluginMarketLoaded = true
	s.pluginMarketRows = []PluginMarketRow{
		{ID: "demo", Name: "示例市场插件", Version: "1.2.3", Installable: true, Score: 42},
		{ID: "qml", Name: "QML 插件", Installable: false, Reason: "EchoMusicNext QML/JS 插件，当前声明式插件宿主不支持"},
	}
	tt := ui.NewTester(ShellView(s), 960, 640)
	tt.Frame()
	if !tt.HasText("示例市场插件") || !tt.HasText("不兼容") {
		t.Fatalf("市场卡片未渲染：%q", tt.Texts())
	}
}
