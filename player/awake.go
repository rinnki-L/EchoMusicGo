package player

// 播放防休眠：播放时占用一次系统防休眠（release 返回时释放），暂停/停止/
// 曲目自然播完/Close 都释放。获取器由组装层注入（main 里用
// mygo.Power.KeepAwake），player 包不直接依赖 mygo，便于单测用假实现。

// SetKeepAwake 注入「阻止系统休眠」的获取器：调用返回 release。nil 关闭并
// 释放当前占用。注入时若已在播放会立即补一次获取，避免接线晚于起播。
func (p *Player) SetKeepAwake(fn func() (release func())) {
	p.awakeMu.Lock()
	p.keepAwake = fn
	release := p.awakeRelease
	if fn == nil {
		p.awakeRelease = nil
	}
	p.awakeMu.Unlock()
	if fn == nil && release != nil {
		release()
		return
	}
	if fn != nil && p.Playing() {
		p.setAwake(true)
	}
}

// setAwake 按需获取/释放一次防休眠占用。重复的 true 不会重复获取，重复的
// false 也不会重复释放——awakeRelease 是否为 nil 即占用与否。
func (p *Player) setAwake(want bool) {
	p.awakeMu.Lock()
	defer p.awakeMu.Unlock()
	if want {
		if p.awakeRelease == nil && p.keepAwake != nil {
			if rel := p.keepAwake(); rel != nil {
				p.awakeRelease = rel
			}
		}
		return
	}
	if p.awakeRelease != nil {
		rel := p.awakeRelease
		p.awakeRelease = nil
		rel()
	}
}
