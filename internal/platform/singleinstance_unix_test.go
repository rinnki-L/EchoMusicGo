//go:build unix

package platform

import (
	"testing"
	"time"
)

func TestSingleInstancePrimaryAndActivation(t *testing.T) {
	dir := t.TempDir()
	res, inst, err := Acquire(dir, "")
	if err != nil || res != Primary {
		t.Fatalf("首次 Acquire res=%v err=%v", res, err)
	}
	if inst == nil {
		t.Fatal("主实例 inst 不应为 nil")
	}
	defer inst.Close()

	got := make(chan string, 1)
	inst.OnActivate(func(url string) { got <- url })

	res2, inst2, err := Acquire(dir, "echomusic://song/123")
	if err != nil || res2 != Activated {
		t.Fatalf("第二实例应 Activated：res=%v err=%v", res2, err)
	}
	if inst2 != nil {
		t.Fatal("第二实例不应持有 inst")
	}
	select {
	case url := <-got:
		if url != "echomusic://song/123" {
			t.Fatalf("转发 URL=%q", url)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("主实例未收到激活")
	}
}

// 激活早于 OnActivate 注册时应暂存并在注册后补齐。
func TestSingleInstanceQueuesBeforeCallback(t *testing.T) {
	dir := t.TempDir()
	res, inst, err := Acquire(dir, "")
	if err != nil || res != Primary {
		t.Fatalf("Acquire res=%v err=%v", res, err)
	}
	defer inst.Close()

	res2, _, err := Acquire(dir, "")
	if err != nil || res2 != Activated {
		t.Fatalf("第二实例应 Activated：res=%v err=%v", res2, err)
	}
	got := make(chan string, 1)
	inst.OnActivate(func(url string) { got <- url })
	select {
	case url := <-got:
		if url != "" {
			t.Fatalf("补齐的激活 URL 应为空，得到 %q", url)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("注册后未补齐暂存激活")
	}
}

// Close 释放锁后，新进程可再次成为主实例。
func TestSingleInstanceReleaseOnClose(t *testing.T) {
	dir := t.TempDir()
	res, inst, err := Acquire(dir, "")
	if err != nil || res != Primary {
		t.Fatalf("Acquire res=%v err=%v", res, err)
	}
	if err := inst.Close(); err != nil {
		t.Fatal(err)
	}
	res2, inst2, err := Acquire(dir, "")
	if err != nil || res2 != Primary {
		t.Fatalf("关闭后应可再次成为主实例：res=%v err=%v", res2, err)
	}
	if inst2 != nil {
		inst2.Close()
	}
}
