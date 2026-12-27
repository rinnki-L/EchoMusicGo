package player

// 取消/重建（Close → Open）后能力状态是否正确的回归测试：倍速与保调是用户
// 设置，跨音源保留；A-B 循环与防休眠占用是「针对当前音源」的状态，Close 后
// 必须清空。对应 Task 7「取消重建」覆盖。

import (
	"context"
	"testing"
	"time"
)

func TestPlayerCapabilitiesAfterCloseAndReopen(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	acq, rel := 0, 0
	p.SetKeepAwake(func() func() {
		acq++
		return func() { rel++ }
	})

	openTestSource(t, p, 8000) // 1s
	p.SetSpeed(1.5)
	p.SetPreservesPitch(true)
	if !p.SetLoopRange(100*time.Millisecond, 400*time.Millisecond) {
		t.Fatal("SetLoopRange 失败")
	}
	p.Play()
	if acq != 1 || rel != 0 {
		t.Fatalf("播放后 acq=%d rel=%d，想要 1/0", acq, rel)
	}

	// Close：清循环、释放防休眠；倍速/保调作为用户设置保留。
	p.Close()
	if _, _, active := p.LoopRange(); active {
		t.Fatal("Close 后 A-B 循环应清空")
	}
	if rel != 1 {
		t.Fatalf("Close 后应释放防休眠：rel=%d", rel)
	}
	if p.Speed() != 1.5 || !p.PreservesPitch() {
		t.Fatalf("Close 不应丢倍速/保调：speed=%v pitch=%v", p.Speed(), p.PreservesPitch())
	}

	// 重建：新音源沿用倍速/保调，且不带着旧循环。
	if err := p.Open(context.Background(), Source{URL: mustRangeURL(t, 4000)}); err != nil {
		t.Fatalf("重开音源: %v", err)
	}
	defer p.Close()
	if got := innerSpeed(p); got != 1.5 {
		t.Fatalf("重建后 inner.Speed = %v，想要 1.5", got)
	}
	if pitch, ok := innerPitch(p); !ok || !pitch {
		t.Fatalf("重建后 inner.PreservesPitch = %v ok=%v", pitch, ok)
	}
	if _, _, active := p.LoopRange(); active {
		t.Fatal("重建后不应有 A-B 循环")
	}
	if acq != rel {
		t.Fatalf("获取/释放不配对：acq=%d rel=%d", acq, rel)
	}
}

// mustRangeURL 起一个本地 Range 服务并返回 URL（复用 newRangeServer）。
func mustRangeURL(t *testing.T, frames int) string {
	t.Helper()
	srv, _ := newRangeServer(t, wavBytes(frames))
	return srv.URL + "/song"
}
