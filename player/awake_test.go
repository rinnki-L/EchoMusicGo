package player

// 播放防休眠的单元测试：用注入的假获取器统计获取/释放次数，验证「播放占用、
// 暂停/停止/自然播完/关闭释放、不重复获取、不重复释放、不漏释放」。

import (
	"context"
	"testing"
)

func openAwakeTestPlayer(t *testing.T) (*Player, *int, *int) {
	t.Helper()
	p := New()
	p.startPlayback = func() {}
	acq, rel := 0, 0
	p.SetKeepAwake(func() func() {
		acq++
		return func() { rel++ }
	})
	openTestSource(t, p, 4000)
	return p, &acq, &rel
}

func TestPlayerKeepAwakeLifecycle(t *testing.T) {
	p, acq, rel := openAwakeTestPlayer(t)
	defer p.Close()

	p.Play()
	if *acq != 1 || *rel != 0 {
		t.Fatalf("Play 后 acq=%d rel=%d，想要 1/0", *acq, *rel)
	}
	p.Play() // 重复播放不重复获取
	if *acq != 1 {
		t.Fatalf("重复 Play 后 acq=%d，想要 1", *acq)
	}
	p.Pause()
	if *rel != 1 {
		t.Fatalf("Pause 后 rel=%d，想要 1", *rel)
	}
	p.Pause() // 重复暂停不重复释放
	if *rel != 1 {
		t.Fatalf("重复 Pause 后 rel=%d，想要 1", *rel)
	}
	p.Play()
	if *acq != 2 {
		t.Fatalf("再次 Play 后 acq=%d，想要 2", *acq)
	}
	p.Stop()
	if *rel != 2 {
		t.Fatalf("Stop 后 rel=%d，想要 2", *rel)
	}
	p.Play()
	if *acq != 3 {
		t.Fatalf("Stop 后再 Play acc=%d，想要 3", *acq)
	}
	p.Close()
	if *rel != 3 {
		t.Fatalf("Close 后 rel=%d，想要 3", *rel)
	}
	if *acq != *rel {
		t.Fatalf("获取/释放不配对：acq=%d rel=%d", *acq, *rel)
	}
}

// 无自动续播时，曲目自然播完即真停，应释放防休眠。
func TestPlayerKeepAwakeReleasedOnNaturalEndNoNext(t *testing.T) {
	p, acq, rel := openAwakeTestPlayer(t)
	defer p.Close()

	p.Play()
	if *acq != 1 {
		t.Fatalf("Play 后 acq=%d", *acq)
	}
	p.mu.Lock()
	inner, gen := p.inner, p.innerGen
	p.mu.Unlock()
	p.naturalEnd(inner, gen) // next==nil
	if *rel != 1 {
		t.Fatalf("无续播的自然播完后 rel=%d，想要 1", *rel)
	}
}

// 有自动续播时，naturalEnd 不释放（交给 trackEnded 决定），避免每首歌一顿
// 释放/再获取的抖动。
func TestPlayerKeepAwakeKeptOnNaturalEndWithNext(t *testing.T) {
	p, acq, rel := openAwakeTestPlayer(t)
	defer p.Close()
	p.SetNext(func(ctx context.Context) (Source, bool, error) {
		return Source{}, false, nil
	})

	p.Play()
	if *acq != 1 {
		t.Fatalf("Play 后 acq=%d", *acq)
	}
	p.mu.Lock()
	inner, gen := p.inner, p.innerGen
	p.mu.Unlock()
	p.naturalEnd(inner, gen)
	if *rel != 0 {
		t.Fatalf("有续播时 naturalEnd 不应释放：rel=%d", *rel)
	}
}

// 关闭获取器（nil）会释放当前占用。
func TestPlayerSetKeepAwakeNilReleases(t *testing.T) {
	p, acq, rel := openAwakeTestPlayer(t)
	defer p.Close()
	p.Play()
	if *acq != 1 {
		t.Fatalf("Play 后 acq=%d", *acq)
	}
	p.SetKeepAwake(nil)
	if *rel != 1 {
		t.Fatalf("SetKeepAwake(nil) 后 rel=%d，想要 1", *rel)
	}
	p.Pause() // 已无占用，不应再释放
	if *rel != 1 {
		t.Fatalf("取消获取器后 Pause rel=%d，想要仍为 1", *rel)
	}
}
