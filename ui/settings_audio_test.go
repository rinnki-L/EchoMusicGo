package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestEnsureAudioOutputLoadsDevices(t *testing.T) {
	done := make(chan struct{}, 2)
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { fn(); done <- struct{}{} },
		AudioOutputDevices: func(context.Context) (AudioOutputState, error) {
			return AudioOutputState{
				Backend: "pulse", Available: true, Selected: "usb",
				Devices: []AudioOutputDevice{
					{ID: "pci", Name: "内置音频", Default: true},
					{ID: "usb", Name: "USB 耳机"},
				},
			}, nil
		},
	})
	s.ensureAudioOutput()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("等待音频设备加载超时")
	}
	if !s.audioOutputLoaded || !s.audioOutputAvailable || len(s.audioOutputDevices) != 2 {
		t.Fatalf("设备未载入: %+v", s.shellAudioOutput)
	}
	if got := s.selectedAudioOutputLabel(); got != "USB 耳机" {
		t.Fatalf("选中设备标签=%q", got)
	}
}

func TestSwitchAudioOutputUpdatesSelection(t *testing.T) {
	done := make(chan struct{}, 2)
	var gotID string
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { fn(); done <- struct{}{} },
		AudioOutputSwitch: func(_ context.Context, id string) error {
			gotID = id
			return nil
		},
	})
	s.audioOutputAvailable = true
	s.audioOutputDevices = []AudioOutputDevice{
		{ID: "pci", Name: "内置音频", Default: true},
		{ID: "usb", Name: "USB 耳机"},
	}
	s.audioOutputSelected = "pci"

	s.switchAudioOutput("usb")
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("等待切换回调超时")
	}
	if gotID != "usb" {
		t.Fatalf("切换命令 id=%q", gotID)
	}
	if s.audioOutputSelected != "usb" || s.audioOutputDevices[0].Default || !s.audioOutputDevices[1].Default {
		t.Fatalf("切换后状态未更新: %+v", s.shellAudioOutput)
	}
	if s.notice != "已切换输出设备" {
		t.Fatalf("成功提示=%q", s.notice)
	}
}

func TestSwitchAudioOutputFailureKeepsSelection(t *testing.T) {
	done := make(chan struct{}, 2)
	s := newTestShell(ShellDeps{
		Update: func(fn func()) { fn(); done <- struct{}{} },
		AudioOutputSwitch: func(context.Context, string) error {
			return errors.New("没有后端")
		},
	})
	s.audioOutputSelected = "pci"
	s.switchAudioOutput("usb")
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("等待切换回调超时")
	}
	if s.audioOutputSelected != "pci" {
		t.Fatalf("失败不应改选择: %q", s.audioOutputSelected)
	}
	if !strings.Contains(s.notice, "切换输出设备失败") {
		t.Fatalf("失败提示=%q", s.notice)
	}
}

func TestSelectedAudioOutputLabelUnknownDevice(t *testing.T) {
	s := newTestShell(ShellDeps{})
	s.audioOutputSelected = "gone"
	if got := s.selectedAudioOutputLabel(); got != "上次设备不可用，跟随系统默认" {
		t.Fatalf("label=%q", got)
	}
}
