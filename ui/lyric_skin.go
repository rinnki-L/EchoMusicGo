package ui

// 歌词皮肤：只改歌词高亮与桌面歌词的配色，不动主题、强调色或页面其他部分。
//
// cover 跟随封面（默认，沿用当前 accent.Mix 的渐染）；mono 素白；gold / teal /
// rose 是三种固定色调。设置页用一个分段控件选择，选中即落盘。

import "github.com/egoist/mygo/ui"

// lyricSkinDef 是一种歌词皮肤；dark / light 是桌面歌词在深/浅主题下的
// 已唱文字色（Now Playing 背景始终是深色场景，用 dark）。
type lyricSkinDef struct {
	key, label string
	dark       ui.Color
	light      ui.Color
	tint       bool
}

var lyricSkins = []lyricSkinDef{
	{key: "cover", label: "跟随封面"},
	{key: "mono", label: "素白", tint: true},
	{key: "gold", label: "暖金", dark: ui.Hex("#F2C879"), light: ui.Hex("#A9761C"), tint: true},
	{key: "teal", label: "青碧", dark: ui.Hex("#6FE3D2"), light: ui.Hex("#0F8C7F"), tint: true},
	{key: "rose", label: "樱粉", dark: ui.Hex("#F5A3B7"), light: ui.Hex("#C2416B"), tint: true},
}

// normalizeLyricSkin 收敛到已知 key，空串与未知值回落到 cover。
func normalizeLyricSkin(key string) string {
	for _, s := range lyricSkins {
		if s.key == key {
			return key
		}
	}
	return "cover"
}

// lyricSkinIndex 返回 key 在分段控件里的下标。
func lyricSkinIndex(key string) int {
	key = normalizeLyricSkin(key)
	for i, s := range lyricSkins {
		if s.key == key {
			return i
		}
	}
	return 0
}

// lyricSkinAt 按下标取皮肤；越界回落到 cover。
func lyricSkinAt(i int) lyricSkinDef {
	if i < 0 || i >= len(lyricSkins) {
		return lyricSkins[0]
	}
	return lyricSkins[i]
}

func lyricSkinLabel(key string) string {
	return lyricSkinAt(lyricSkinIndex(key)).label
}

func lyricSkinLabels() []string {
	out := make([]string, len(lyricSkins))
	for i, s := range lyricSkins {
		out[i] = s.label
	}
	return out
}

// lyricSkinSungColor 返回 Now Playing 已唱片段的颜色；cover 不指定（用封面
// accent 混白），由调用方继续沿用原逻辑。
func lyricSkinSungColor(key string, white ui.Color) (ui.Color, bool) {
	d := lyricSkinAt(lyricSkinIndex(key))
	if !d.tint {
		return ui.Color{}, false
	}
	if d.key == "mono" {
		// 素白不做彩色，靠明度区分已唱/未唱：已唱略暗一档。
		return white.Alpha(0.58), true
	}
	return d.dark, true
}

// lyricSkinLineColors 返回桌面歌词已唱（高亮）与未唱/下一行的颜色；cover
// 不指定（由调用方拿封面强调色），mono 也不指定（用主题黑白）。
func lyricSkinLineColors(key string, dark bool) (sung, unplayed ui.Color, ok bool) {
	d := lyricSkinAt(lyricSkinIndex(key))
	if !d.tint || d.key == "mono" {
		return ui.Color{}, ui.Color{}, false
	}
	if dark {
		return d.dark, d.dark.Alpha(0.60), true
	}
	return d.light, d.light.Alpha(0.60), true
}

// lyricSkinLineColor 返回桌面歌词已唱/整行的颜色；cover 不指定。
func lyricSkinLineColor(key string, dark bool) (ui.Color, bool) {
	sung, _, ok := lyricSkinLineColors(key, dark)
	return sung, ok
}
