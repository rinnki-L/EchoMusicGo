package ui

// 律动效果：Now Playing「律动」页签里可选的大字歌词动画。
//
// 前三种（流光/云阶/倾诉）是 Cloudy ui_stage 的逐词/逐字动画，只画当前一句；
// 后七种（米偌/回环/心象/群唱/浮名/时计/镜台）移植自 Folia 0.8.6 对应 visualizer
// （AGPL-3.0，只读参考；见 docs/architecture/11-cloudy-only.md），各自是整首歌的
// 满屏构图，自带底部控件，占用整个律动页区域。
//
//   flow      流光：词从四周弹入、发光、落定后轻微漂移（Folia 经典）。
//   partita   云阶：分行错落，每行从一侧滑入，词再弹入。
//   tilt      倾诉：断成几段，一段倾斜，字形随唱到而涨缩。
//   miro      米偌：半透明纸面卡片 + 流动细线 + 逐字错落写出（手写感）。
//   claddagh  回环：歌词沿倾斜椭圆轨道推进，当前句前方放大（窄窗降级纵向堆叠）。
//   cadenza   心象：拼贴排版——当前句大字块居中偏置，前后句碎片散落。
//   cappella  群唱：歌词排成聊天气泡消息流。
//   fume      浮名：整首歌排成多栏文章，镜头随当前句推移。
//   pendolo   时计：Folia 钟表机芯（齿轮/摆轮/弧线歌词），小窗/减弱动效自动降级。
//   diorama   镜台：3D 点云空间 + 镜头缓行 + 空间中的歌词字块。
//
// 选择落 store.Preferences.NpStageStyle（即本列表下标），经 SaveNpScene 读写下标。
// 0/1/2 沿用旧值，追加七项不影响历史存档。

import (
	"log"
)

// npRhythmDef 是一款律动效果。
type npRhythmDef struct {
	key, label string
}

// npRhythms 是可选律动效果；下标即 Preferences.NpStageStyle。默认流光排第一。
var npRhythms = []npRhythmDef{
	{key: "flow", label: "流光"},
	{key: "partita", label: "云阶"},
	{key: "tilt", label: "倾诉"},
	{key: "miro", label: "米偌"},
	{key: "claddagh", label: "回环"},
	{key: "cadenza", label: "心象"},
	{key: "cappella", label: "群唱"},
	{key: "fume", label: "浮名"},
	{key: "pendolo", label: "时计"},
	{key: "diorama", label: "镜台"},
}

// normalizeNpRhythm 收敛到已知下标，越界回落到流光（0）。
func normalizeNpRhythm(i int) int {
	if i < 0 || i >= len(npRhythms) {
		return 0
	}
	return i
}

// npRhythmIndex 返回 key 在列表里的下标；未知回落到流光（0）。
func npRhythmIndex(key string) int {
	for i, r := range npRhythms {
		if r.key == key {
			return i
		}
	}
	return 0
}

// npRhythmAt 按下标取律动效果；越界回落到流光。
func npRhythmAt(i int) npRhythmDef {
	return npRhythms[normalizeNpRhythm(i)]
}

// npRhythmLabel 返回 key 的显示名。
func npRhythmLabel(key string) string { return npRhythmAt(npRhythmIndex(key)).label }

// npRhythmLabels 返回菜单标签（中文原文，供 s.tr 翻译）。
func npRhythmLabels() []string {
	out := make([]string, len(npRhythms))
	for i, r := range npRhythms {
		out[i] = r.label
	}
	return out
}

// clampF32 把 v 夹到 [lo, hi]。
func clampF32(v, lo, hi float32) float32 { return max(lo, min(v, hi)) }

// chooseNpRhythm 立即应用并保存律动效果。切走镜台时释放其半分辨率 Canvas、
// 粒子与测量缓存，避免换效果后仍在后台持有大块内存。
func (s *Shell) chooseNpRhythm(i int) {
	i = normalizeNpRhythm(i)
	if npRhythmAt(s.npStageStyle).key == "diorama" && npRhythmAt(i).key != "diorama" {
		s.npDiorama.release()
	}
	s.npStageStyle = i
	if s.deps.SaveNpScene == nil {
		s.notice = "律动效果只在本次运行生效"
		s.refresh()
		return
	}
	if err := s.deps.SaveNpScene(s.npBackground, s.npStageStyle, s.npSparks); err != nil {
		log.Printf("ui: 保存律动效果失败: %v", err)
		s.notice = "保存律动效果失败：" + s.briefReason(err)
	}
	s.refresh()
}
