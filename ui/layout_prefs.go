package ui

// 播放栏 / 侧栏的布局自定义（基础可用版，对齐上游 PlayerLayoutBoard /
// SidebarLayoutPopup 的能力子集）：
//   - 播放栏右侧控件顺序可调、可隐藏；
//   - 侧栏分组（主导航 / 我的歌单 / 收藏的歌单）顺序可调，主导航可折叠。
//
// 持久化走单个 UILayoutPrefs（wiredeps 适配 store.Preferences 的四个字段）。
// 上游是拖拽排序 + 缩略图预览；这里用设置页的「上移/下移/隐藏」按钮实现
// 同一目标的可用最小版，未做拖拽与像素级分区预览。

import "log"

// UILayoutPrefs 是布局自定义的持久化载体（ui 侧类型，避免直接依赖 store）。
type UILayoutPrefs struct {
	PlayerBarOrder      []string
	PlayerBarHidden     []string
	SidebarGroupOrder   []string
	SidebarNavCollapsed bool
}

// playerBarDefaultOrder 是播放栏右侧可重排动作的缺省顺序（与旧界面对齐）。
// sleep/speed 指示器与「更多」不参与重排（始终在末尾，见 playerbar.go）。
var playerBarDefaultOrder = []string{
	"mode", "queue", "cast", "lyrics", "mini", "desktoplyric", "nowplaying", "info", "plugins",
}

// playerBarActionLabels 是动作的中文名，用于设置页。
var playerBarActionLabels = map[string]string{
	"mode":         "播放模式",
	"queue":        "播放队列",
	"cast":         "投屏",
	"lyrics":       "歌词",
	"mini":         "迷你播放器",
	"desktoplyric": "桌面歌词",
	"nowplaying":   "播放页",
	"info":         "歌曲资料",
	"plugins":      "插件小组件",
}

// sidebarGroupDefaultOrder 是侧栏分组缺省顺序。
var sidebarGroupDefaultOrder = []string{"nav", "mine", "saved"}

// sidebarGroupLabels 是侧栏分组中文名，用于设置页。
var sidebarGroupLabels = map[string]string{
	"nav":   "主导航",
	"mine":  "我的歌单",
	"saved": "收藏的歌单",
}

// normalizeOrder 按 known 过滤 in（去重、丢弃未知），再把缺省里缺失的补到末尾。
// 保证顺序始终是 known 的一个排列，坏配置不会让某块消失。
func normalizeOrder(in, known []string) []string {
	valid := make(map[string]bool, len(known))
	for _, id := range known {
		valid[id] = true
	}
	seen := make(map[string]bool, len(known))
	out := make([]string, 0, len(known))
	for _, id := range in {
		if valid[id] && !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	for _, id := range known {
		if !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out
}

// normalizeHidden 把隐藏集合收敛为 known 的子集（去重、丢未知）。
func normalizeHidden(in, known []string) map[string]bool {
	valid := make(map[string]bool, len(known))
	for _, id := range known {
		valid[id] = true
	}
	set := make(map[string]bool)
	for _, id := range in {
		if valid[id] {
			set[id] = true
		}
	}
	return set
}

// moveInOrder 把 id 在 order 中前移/后移 delta 位（越界即停）。
func moveInOrder(order []string, id string, delta int) []string {
	idx := -1
	for i, v := range order {
		if v == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return order
	}
	j := idx + delta
	if j < 0 || j >= len(order) {
		return order
	}
	out := append([]string(nil), order...)
	out[idx], out[j] = out[j], out[idx]
	return out
}

// applyLayoutPrefs 把持久化布局落到界面状态（缺省补齐、脏值收敛）。
func (s *Shell) applyLayoutPrefs(p UILayoutPrefs) {
	s.playerBarOrder = normalizeOrder(p.PlayerBarOrder, playerBarDefaultOrder)
	s.playerBarHidden = normalizeHidden(p.PlayerBarHidden, playerBarDefaultOrder)
	s.sidebarGroupOrder = normalizeOrder(p.SidebarGroupOrder, sidebarGroupDefaultOrder)
	s.sidebarNavCollapsed = p.SidebarNavCollapsed
}

// layoutPrefs 把界面状态打包成持久化载体；隐藏集合按缺省顺序展开，
// 写盘稳定、便于阅读。
func (s *Shell) layoutPrefs() UILayoutPrefs {
	hidden := make([]string, 0, len(s.playerBarHidden))
	for _, id := range playerBarDefaultOrder {
		if s.playerBarHidden[id] {
			hidden = append(hidden, id)
		}
	}
	return UILayoutPrefs{
		PlayerBarOrder:      append([]string(nil), s.playerBarOrder...),
		PlayerBarHidden:     hidden,
		SidebarGroupOrder:   append([]string(nil), s.sidebarGroupOrder...),
		SidebarNavCollapsed: s.sidebarNavCollapsed,
	}
}

// playerBarOrderNow 返回当前播放栏动作顺序；空时回退缺省（未 Init 的测试壳）。
func (s *Shell) playerBarOrderNow() []string {
	if len(s.playerBarOrder) == 0 {
		return playerBarDefaultOrder
	}
	return s.playerBarOrder
}

// sidebarGroupOrderNow 返回当前侧栏分组顺序；空时回退缺省。
func (s *Shell) sidebarGroupOrderNow() []string {
	if len(s.sidebarGroupOrder) == 0 {
		return sidebarGroupDefaultOrder
	}
	return s.sidebarGroupOrder
}

// playerBarActionAvailable 报告某播放栏动作在当前依赖下是否可用（用于布局
// 设置只列出真正能显示的动作，避免把未接线的动作列成可调项）。
func (s *Shell) playerBarActionAvailable(id string) bool {
	switch id {
	case "mode", "queue", "lyrics", "nowplaying", "info":
		return true
	case "cast":
		return s.deps.Cast != nil
	case "mini":
		return s.deps.ToggleMini != nil
	case "desktoplyric":
		return s.deps.ToggleDesktopLyrics != nil
	case "plugins":
		return len(s.pluginWidgets) > 0
	}
	return false
}

// saveLayout 异步落盘布局；失败只记日志，不打断交互。
func (s *Shell) saveLayout() {
	save := s.deps.SaveLayout
	if save == nil {
		return
	}
	p := s.layoutPrefs()
	go func() {
		if err := save(p); err != nil {
			log.Printf("ui: 保存布局偏好失败: %v", err)
		}
	}()
}

// movePlayerBarAction 前移/后移一个播放栏动作并保存。
func (s *Shell) movePlayerBarAction(id string, delta int) {
	s.playerBarOrder = moveInOrder(s.playerBarOrder, id, delta)
	s.saveLayout()
}

// togglePlayerBarHidden 切换一个播放栏动作的隐藏状态并保存。
func (s *Shell) togglePlayerBarHidden(id string) {
	if s.playerBarHidden == nil {
		s.playerBarHidden = make(map[string]bool)
	}
	s.playerBarHidden[id] = !s.playerBarHidden[id]
	s.saveLayout()
}

// moveSidebarGroup 前移/后移一个侧栏分组并保存。
func (s *Shell) moveSidebarGroup(id string, delta int) {
	s.sidebarGroupOrder = moveInOrder(s.sidebarGroupOrder, id, delta)
	s.saveLayout()
}
