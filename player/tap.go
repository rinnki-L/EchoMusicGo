package player

// PCM 订阅：AirPlay 投放需要拿到解码出口的原始 PCM（在音量/均衡之后、软件
// 增益之前），用于 ALAC 编码后经 RTP 发给接收器。这里只提供一个进程级订阅
// 点（同一时刻只允许一个投放会话），回调在解码 goroutine 上同步执行，必须
// 快速且不能阻塞；PCMSource 的 Write 只做转换与环形缓冲复制。
//
// 与 analysis.go 的旁路互不影响：分析开关关闭时仍会投递 PCM，只要有人订阅。

import "sync"

// PCMTapFunc receives interleaved float32 samples from the decoder outlet.
type PCMTapFunc func(samples []float32, channels, rate int)

var pcmTapState struct {
	mu  sync.RWMutex
	fn  PCMTapFunc
	seq uint64
}

// SubscribePCM registers fn as the process-wide PCM tap and returns an
// idempotent unsubscribe function. A later subscription replaces an earlier
// one; unsubscribing an older subscription does not remove the newer one.
func SubscribePCM(fn PCMTapFunc) (stop func()) {
	pcmTapState.mu.Lock()
	pcmTapState.seq++
	seq := pcmTapState.seq
	pcmTapState.fn = fn
	pcmTapState.mu.Unlock()
	return func() {
		pcmTapState.mu.Lock()
		if pcmTapState.seq == seq {
			pcmTapState.fn = nil
		}
		pcmTapState.mu.Unlock()
	}
}

func deliverPCM(samples []float32, channels, rate int) {
	pcmTapState.mu.RLock()
	fn := pcmTapState.fn
	pcmTapState.mu.RUnlock()
	if fn != nil {
		fn(samples, channels, rate)
	}
}
