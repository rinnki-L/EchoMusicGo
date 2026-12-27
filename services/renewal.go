package services

// 登录自动续期：墙钟调度 AuthService.Refresh。
//
// 设计要点（对齐需求 item3）：
//   - 到期前续期：以凭证 SavedAtUnix 为基准，每 refreshInterval 主动续一次；
//     续期成功会把 SavedAtUnix 刷新为当前时间，下一次从新基准推算。
//   - 失败退避：失败按指数退避（minBackoff × 2^(n-1)，上限 maxBackoff），
//     不空转；某次成功后退避清零。
//   - 重启恢复：下次到期时间完全由持久化的 SavedAtUnix 推算，重启后若已过期
//     立即续期，未过期则等到期。
//   - 不打印凭证：本服务从不持有/输出 token；错误来自 api 层（apierr 已保证
//     不含 URL/token）。日志由调用方按需打印一句不含凭证的简述。
//
// 说明：协议未给出明确的 token 失效时间，refreshInterval 是「到期前」的安全
// 提前量（默认 4h）；调用方可用 SetInterval 调整，测试可注入时钟。

import (
	"context"
	"fmt"
	"sync"
	"time"

	"probe/store"
)

// renewal 默认参数。
const (
	defaultRefreshInterval = 4 * time.Hour
	defaultMinBackoff      = 1 * time.Minute
	defaultMaxBackoff      = 1 * time.Hour
	loggedOutPollInterval  = 30 * time.Second
)

// RenewalService 是登录续期调度器。零值不可用，必须用 NewRenewal。
type RenewalService struct {
	st      *store.Store
	refresh func(ctx context.Context) error

	interval   time.Duration
	minBackoff time.Duration
	maxBackoff time.Duration
	now        func() time.Time

	mu          sync.Mutex
	failures    int
	lastRefresh time.Time
	lastErr     string
}

// NewRenewal 构造续期调度器。auth 的 Refresh 作为默认续期动作。
func NewRenewal(auth *AuthService, st *store.Store) *RenewalService {
	return &RenewalService{
		st: st,
		refresh: func(ctx context.Context) error {
			_, err := auth.Refresh(ctx)
			return err
		},
		interval:   defaultRefreshInterval,
		minBackoff: defaultMinBackoff,
		maxBackoff: defaultMaxBackoff,
		now:        time.Now,
	}
}

// SetClock 注入时钟（测试用）。
func (r *RenewalService) SetClock(now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.now = now
}

// SetInterval 调整续期间隔与退避范围（测试/配置用）；非正值忽略。
func (r *RenewalService) SetInterval(interval, minBackoff, maxBackoff time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if interval > 0 {
		r.interval = interval
	}
	if minBackoff > 0 {
		r.minBackoff = minBackoff
	}
	if maxBackoff >= minBackoff && maxBackoff > 0 {
		r.maxBackoff = maxBackoff
	}
}

// SetRefresh 替换续期动作（测试用；nil 恢复不可用）。
func (r *RenewalService) SetRefresh(fn func(ctx context.Context) error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refresh = fn
}

// Status 返回最近一次成功续期时间、最近失败简述、失败次数与距下次到期的时长。
func (r *RenewalService) Status() (lastRefresh time.Time, lastErr string, failures int, next time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastRefresh, r.lastErr, r.failures, r.nextDelayLocked()
}

// NextDelay 计算距下次续期的墙钟时长：0 表示应立即续期。
func (r *RenewalService) NextDelay() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.nextDelayLocked()
}

func (r *RenewalService) nextDelayLocked() time.Duration {
	if r.failures > 0 {
		return r.backoffLocked()
	}
	creds, found, err := LoadCredentials(r.st)
	if err != nil || !found || creds.UserID == 0 || creds.Token == "" {
		// 未登录 / 读取失败：短轮询以便登录后尽快接手；读取失败不当作续期失败。
		return loggedOutPollInterval
	}
	base := time.Unix(int64(creds.SavedAtUnix), 0)
	if !r.lastRefresh.IsZero() && r.lastRefresh.After(base) {
		base = r.lastRefresh
	}
	due := base.Add(r.interval)
	delay := due.Sub(r.now())
	if delay < 0 {
		return 0
	}
	return delay
}

func (r *RenewalService) backoffLocked() time.Duration {
	delay := r.minBackoff
	for i := 1; i < r.failures; i++ {
		delay *= 2
		if delay >= r.maxBackoff {
			return r.maxBackoff
		}
	}
	if delay > r.maxBackoff {
		delay = r.maxBackoff
	}
	return delay
}

// Tick 执行一次续期尝试（不判断是否到期，由调用方/循环决定时机）。
// 未登录时直接返回 nil（无可续）。
func (r *RenewalService) Tick(ctx context.Context) error {
	r.mu.Lock()
	refresh := r.refresh
	r.mu.Unlock()
	if refresh == nil {
		return fmt.Errorf("services: 续期动作不可用")
	}
	creds, found, err := LoadCredentials(r.st)
	if err != nil {
		r.recordFailure("读取凭证失败")
		return err
	}
	if !found || creds.UserID == 0 || creds.Token == "" {
		// 未登录：清空失败计数，避免登录前的陈旧退避影响登录后的首次续期。
		r.mu.Lock()
		r.failures = 0
		r.lastErr = ""
		r.mu.Unlock()
		return nil
	}
	if rerr := refresh(ctx); rerr != nil {
		r.recordFailure(firstLine(rerr.Error()))
		return rerr
	}
	r.mu.Lock()
	r.failures = 0
	r.lastRefresh = r.now()
	r.lastErr = ""
	r.mu.Unlock()
	return nil
}

func (r *RenewalService) recordFailure(reason string) {
	r.mu.Lock()
	r.failures++
	r.lastErr = reason
	r.mu.Unlock()
}

// Start 启动后台墙钟循环；返回停止函数。ctx 取消也会结束。
func (r *RenewalService) Start(ctx context.Context) func() {
	ctx, cancel := context.WithCancel(ctx)
	go r.loop(ctx)
	return cancel
}

func (r *RenewalService) loop(ctx context.Context) {
	timer := time.NewTimer(r.NextDelay())
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			// 到期才续期；若当前未到期（例如刚登录），Tick 仍会安全跳过持久化。
			if r.NextDelay() == 0 {
				_ = r.Tick(ctx)
			}
			next := r.NextDelay()
			if next <= 0 {
				next = time.Second
			}
			timer.Reset(next)
		}
	}
}
