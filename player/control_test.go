package player

// 播放控制面与「启动恢复后首次播放」相关的最小单元测试。
//
// 这批用例不碰真实声卡：多数直接作用于未打开音源的 Player，断言「无音源时
// 控制类方法静默无操作、查询类返回零值」这一契约（player.go:535-536 明写）。
// 需要真实音源的少数用例走 httptest + 最小 WAV，不访问网络、不落盘。

import (
	"context"
	"errors"
	"testing"
	"time"
)

// 未打开音源时，控制类方法一律静默无操作，查询类返回零值——不伪造成功。
// 这是 togglePlay 必须靠 HasSource 判断的原因：空 Player 上 Play() 不会报错，
// 也不会出声。
func TestPlayerControlNoSourceIsSilent(t *testing.T) {
	p := New()
	if p.HasSource() {
		t.Fatal("新建 Player 不应有音源")
	}

	// 控制类：全部不得 panic，且不得让 Player 变成「在播放」。
	p.Play()
	if p.Playing() {
		t.Fatal("无音源时 Play 不应让 Playing 为真")
	}
	p.Pause()
	p.Stop()
	p.Seek(5 * time.Second)
	p.SetVolume(0.3)
	p.SetFade(true)
	p.SetFade(false)

	if p.Position() != 0 || p.Duration() != 0 {
		t.Fatalf("无音源时 Position/Duration 应为 0: %v/%v", p.Position(), p.Duration())
	}
	if p.Volume() != 0.3 {
		t.Fatalf("Volume 应记住设置值 0.3，实际 %v", p.Volume())
	}
	if src := p.Source(); src.URL != "" || len(src.Backup) != 0 {
		t.Fatalf("无音源时 Source 应为零值，实际 %+v", src)
	}
}

// HasSource 只在 Open 成功后为 true，Close 后复位；失败的 Open 不应留下音源。
func TestPlayerHasSourceLifecycle(t *testing.T) {
	p := New()
	p.startPlayback = func() {}

	if err := p.Open(context.Background(), Source{}); !errors.Is(err, errSourceEmpty) {
		t.Fatalf("空 source Open = %v，想要 errSourceEmpty", err)
	}
	if p.HasSource() {
		t.Fatal("Open 失败后不应有音源")
	}

	srv, _ := newRangeServer(t, wavBytes(4000))
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/song"}); err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !p.HasSource() {
		t.Fatal("Open 成功后应报告有音源")
	}

	p.Close()
	if p.HasSource() {
		t.Fatal("Close 后不应再有音源")
	}
}

// 未装载音源时 OnEnd 返回可安全调用的 no-op off，而不是 nil 或 panic。
func TestPlayerOnEndNoSourceReturnsNoop(t *testing.T) {
	p := New()
	off := p.OnEnd(func() { t.Fatal("无音源时不应触发 OnEnd") })
	if off == nil {
		t.Fatal("OnEnd 无音源时应返回 no-op off，不能是 nil")
	}
	off()
	off() // 重复调用也必须安全
}

// 「启动恢复后首次播放」在 player 层的对应面：Open 成功即装载音源、Play 生效，
// Seek 把进度落到恢复点——上层据此在按键时走完整取址而非空 Play。
func TestPlayerFirstPlayAfterRestore(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	srv, _ := newRangeServer(t, wavBytes(8000))
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/song"}); err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer p.Close()

	// 恢复点：跳到 0.1 s（WAV 8kHz，足够在时长内）。
	const resume = 100 * time.Millisecond
	p.Seek(resume)
	if got := p.Position(); got < 90*time.Millisecond || got > 200*time.Millisecond {
		t.Fatalf("Seek 后 Position = %v，想要约 %v", got, resume)
	}

	p.Play()
	if !p.Playing() {
		t.Fatal("Open 之后 Play 应生效（恢复后首次播放能出声）")
	}
	if !p.HasSource() {
		t.Fatal("播放中应报告有音源")
	}
	p.Pause()
	if p.Playing() {
		t.Fatal("Pause 后不应仍在播放")
	}
}

// 淡入淡出开关：打开时 Play 走音量渐变，关闭后把音量恢复到设定值。
// 这里只钉「开关本身不 panic 且最终音量正确」，不断言渐变的中间态。
func TestPlayerFadeToggleKeepsVolume(t *testing.T) {
	p := New()
	p.startPlayback = func() {}
	srv, _ := newRangeServer(t, wavBytes(4000))
	if err := p.Open(context.Background(), Source{URL: srv.URL + "/song"}); err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer p.Close()

	p.SetVolume(0.5)
	p.SetFade(true)
	p.Play()
	p.Pause()
	p.SetFade(false) // 关闭时把音量写回设定值
	if v := p.Volume(); v != 0.5 {
		t.Fatalf("关闭淡入淡出后 Volume = %v，想要 0.5", v)
	}
}

// 全局分析开关的读写往返。
func TestSetAnalyzingRoundTrip(t *testing.T) {
	prev := Analyzing()
	t.Cleanup(func() { SetAnalyzing(prev) })
	SetAnalyzing(true)
	if !Analyzing() {
		t.Fatal("SetAnalyzing(true) 后 Analyzing 应为真")
	}
	SetAnalyzing(false)
	if Analyzing() {
		t.Fatal("SetAnalyzing(false) 后 Analyzing 应为假")
	}
}
