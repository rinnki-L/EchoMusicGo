package services

// 听歌时长上报账本：逐字移植上游 services/playback/ListeningReporter.cpp
// 的 grade ledger 部分（:51-98 采样门槛、:132-158 结算、:160-186 失败处置）。
//
// 语义要点（与上游一致，绝不"顺手优化"）：
//   - 只有播放中、位置前进、且 wall/位置增量自洽的 tick 才计入 pending；
//   - 满 60 秒且距上次请求也满 60 秒时，先 GET user_grade_info 取基准，
//     再 POST user_grade_progress(baseline=ledger, increment=60)；
//   - 写请求失败时绝不盲目重放：只有只读基准的 transport 失败允许一次重试，
//     写请求的 business/authentication/challenge 属明确拒绝才保留这一分钟，
//     其余（超时/解码/HTTP）可能已提交，直接丢弃这一分钟。
//
// 账本不持久化：退出/会话变更即清零（上游 ListeningReporter::reset 同款）。

import (
	"context"
	"fmt"
	"log"
	"math"
	"sync"
	"time"

	"probe/api/user_grade_info"
	"probe/api/user_grade_progress"
	"probe/apierr"
	"probe/store"
)

// ListeningReporter 是播放位置采样器。零值不可用，必须 NewListeningReporter。
type ListeningReporter struct {
	st     *store.Store
	client AssetEndpointCaller

	// clock 返回单调毫秒（从构造起算），测试可替换。
	clock func() int64
	start time.Time

	mu        sync.Mutex
	ledger    uint64 // 已确认的累计听歌秒数（服务端基准）
	pendingMS int64  // 尚未结算的听歌毫秒
	sampleMS  int64  // 上次采样时刻，-1 表示无有效样本
	position  int64  // 上次采样位置（毫秒）
	lastGrade int64  // 上次发起等级请求时刻
	writing   bool
	retried   bool
}

// NewListeningReporter 构造上报器。client 需同时具备普通与模式化传输能力。
func NewListeningReporter(st *store.Store, client AssetEndpointCaller) *ListeningReporter {
	r := &ListeningReporter{st: st, client: client, start: time.Now(), sampleMS: -1}
	r.clock = func() int64 { return time.Since(r.start).Milliseconds() }
	return r
}

// Tick 用当前播放状态采样一次。eligible 表示有可上报的登录账号与曲目，
// advancing 表示播放位置正在前进。speed 非正/NaN 时按 1 处理（对齐 :80）。
func (r *ListeningReporter) Tick(eligible, advancing bool, positionMS int64, speed float64) {
	r.tickAt(eligible, advancing, positionMS, speed, r.clock())
}

// ResetPosition 在切歌/拖动进度后丢弃上一个采样点，避免把跳变计入听歌时长。
func (r *ListeningReporter) ResetPosition() {
	r.mu.Lock()
	r.sampleMS = -1
	r.mu.Unlock()
}

// Reset 在退出登录或会话变更时清零账本（上游 reset()）。
func (r *ListeningReporter) Reset() {
	r.mu.Lock()
	r.ledger, r.pendingMS, r.sampleMS, r.position = 0, 0, -1, 0
	r.lastGrade, r.writing, r.retried = 0, false, false
	r.mu.Unlock()
}

// Snapshot 供测试/诊断读取当前账本（不返回凭证）。
func (r *ListeningReporter) Snapshot() (ledger uint64, pendingMS int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ledger, r.pendingMS
}

func (r *ListeningReporter) isWriting() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.writing
}

// tickAt 对齐 ListeningReporter.cpp:56-98 的 tickAt：
// 只有 elapsed<=5s、progress>0 且不超过 elapsed*rate+1s 的样本才计入。
func (r *ListeningReporter) tickAt(eligible, advancing bool, positionMS int64, speed float64, now int64) {
	r.mu.Lock()
	if !eligible || !advancing {
		r.sampleMS = -1
		r.mu.Unlock()
		return
	}
	if r.sampleMS >= 0 {
		elapsed := now - r.sampleMS
		progress := positionMS - r.position
		rate := speed
		if math.IsNaN(rate) || rate <= 0 {
			rate = 1
		}
		if elapsed > 0 && elapsed <= 5000 && progress > 0 &&
			float64(progress) <= float64(elapsed)*rate+1000 {
			listened := int64(math.Min(float64(elapsed), float64(progress)/rate))
			r.pendingMS += listened
		}
	}
	r.sampleMS, r.position = now, positionMS
	trigger := !r.writing && r.pendingMS >= 60000 && now-r.lastGrade >= 60000
	if trigger {
		r.writing, r.retried, r.lastGrade = true, false, now
	}
	r.mu.Unlock()

	if trigger {
		go r.reportOnce()
	}
}

// reportOnce 先取服务端基准再上报一分钟（上游 :144-158），随后按错误类别处置。
func (r *ListeningReporter) reportOnce() {
	id, err := Identity(r.st)
	if err != nil || id.UserID == 0 || id.Token == "" {
		r.finish("baseline", apierr.New(apierr.KindAuthentication, "请先登录"))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	grade, err := user_grade_info.Execute(ctx, r.client, id, user_grade_info.Query{})
	if err != nil {
		r.finish("baseline", err)
		return
	}
	r.mu.Lock()
	baseline := r.ledger
	if grade != nil && grade.ListeningSeconds != nil && *grade.ListeningSeconds > baseline {
		baseline = *grade.ListeningSeconds
	}
	r.mu.Unlock()

	if _, err := user_grade_progress.Execute(ctx, r.client, id, user_grade_progress.Query{
		BaselineSeconds: baseline, IncrementSeconds: 60,
	}); err != nil {
		r.finish("write", err)
		return
	}
	r.mu.Lock()
	r.ledger = baseline + 60
	r.pendingMS -= 60000
	r.writing = false
	r.mu.Unlock()
}

// finish 对齐 ListeningReporter.cpp:160-186 的 fail：
// 只读基准的 transport 失败允许一次重试；明确拒绝才保留这一分钟，
// 不确定结果（超时/解码/HTTP）直接丢弃，绝不盲目重放写请求。
func (r *ListeningReporter) finish(phase string, err error) {
	kind := ""
	var apiErr *apierr.ApiError
	if asErr(err, &apiErr) {
		kind = apiErr.Kind
	}
	r.mu.Lock()
	if phase == "baseline" && kind == apierr.KindTransport && !r.retried {
		r.retried = true
		r.mu.Unlock()
		log.Printf("听歌等级基准请求失败，重试一次: %s", phase)
		go r.reportOnce()
		return
	}
	if phase == "write" && (kind == apierr.KindBusiness || kind == apierr.KindAuthentication || kind == apierr.KindChallenge) {
		// 明确拒绝：保留 pending，等下一个 60 秒窗口再试。
	} else {
		r.pendingMS -= 60000
		if r.pendingMS < 0 {
			r.pendingMS = 0
		}
	}
	r.writing = false
	r.mu.Unlock()
	log.Printf("听歌等级请求失败 phase=%s kind=%s", phase, kind)
}

func asErr(err error, target **apierr.ApiError) bool {
	if err == nil {
		return false
	}
	if e, ok := err.(*apierr.ApiError); ok {
		*target = e
		return true
	}
	return false
}

func (r *ListeningReporter) String() string {
	ledger, pending := r.Snapshot()
	return fmt.Sprintf("ListeningReporter{ledger=%d, pending_ms=%d}", ledger, pending)
}
