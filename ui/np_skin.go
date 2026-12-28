package ui

// 播放页皮肤：决定 Now Playing「歌词」页签的整体排版（与只改配色的「歌词皮肤」
// lyric_skin.go 是两件事）。经典/封面歌词/照片墙/KTV 对齐上游 EchoMusicNext 的
// 视觉意图；米偌/回环/心象/群唱/浮名/时计/镜台移植自 Folia 0.8.6 对应 visualizer
// （AGPL-3.0，只读参考）；全部按 Cloudy 设计系统实现（见
// docs/architecture/11-cloudy-only.md「UI 不再追求 QML 像素级对齐」）：
//
//   classic   经典：左列封面+控件、右列逐字歌词（现有布局，默认）。
//   photoWall 照片墙：整页队列封面墙，可拖动/缩放/自动漂移，单击播放，右键漫游设置。
//   cover     封面歌词：大封面配交互倾斜，歌词环绕；动态专辑视频可用时替换静态封面。
//   ktv       KTV：整页 KTV 背景（动态视频或静态封面回退）+ 描边卡拉 OK 歌词。
//   miro      米偌：半透明纸面卡片 + 流动细线 + 逐字错落写出（手写感）。
//   claddagh  回环：歌词沿倾斜椭圆轨道推进，当前句在前方放大，前后句旋转渐隐；
//             窄窗降级为纵向堆叠（见 np_claddagh.go）。
//   cadenza   心象：拼贴排版——当前句大字块居中偏置，前后句碎片块散落，
//             封面色参与背景渐变（见 np_cadenza.go）。
//   cappella  群唱：歌词排成聊天气泡消息流，当前句逐字显示，前后句弱化为历史消息。
//   fume      浮名：整首歌排成多栏文章，镜头随当前句推移，几何背景与大小字块错落。
//   pendolo   时计：Folia 钟表机芯（齿轮/摆轮/弧线歌词），高负载样式，小窗/减弱动效自动降级。
//   diorama   镜台：3D 点云空间 + 镜头缓行 + 空间中的歌词字块（Folia 镜台的高配简化版）。
//
// 皮肤选择落 store.Preferences.NpSkin，经 ShellDeps.LoadNpSkin/SaveNpSkin 读写。

import (
	"log"
	"time"

	"github.com/egoist/mygo/ui"
)

// npSkinDef 是一款播放页皮肤。
type npSkinDef struct {
	key, label string
}

// npSkins 是可选播放页皮肤，下标供设置页下拉菜单使用。默认 classic 排第一。
var npSkins = []npSkinDef{
	{key: "classic", label: "经典"},
	{key: "cover", label: "封面歌词"},
	{key: "photoWall", label: "照片墙"},
	{key: "ktv", label: "KTV"},
	{key: "miro", label: "米偌"},
	{key: "claddagh", label: "回环"},
	{key: "cadenza", label: "心象"},
	{key: "cappella", label: "群唱"},
	{key: "fume", label: "浮名"},
	{key: "pendolo", label: "时计"},
	{key: "diorama", label: "镜台"},
}

// normalizeNpSkin 收敛到已知 key，空串与未知值回落到 classic。
func normalizeNpSkin(key string) string {
	for _, s := range npSkins {
		if s.key == key {
			return key
		}
	}
	return "classic"
}

// npSkinIndex 返回 key 在下拉菜单里的下标。
func npSkinIndex(key string) int {
	key = normalizeNpSkin(key)
	for i, s := range npSkins {
		if s.key == key {
			return i
		}
	}
	return 0
}

// npSkinAt 按下标取皮肤；越界回落到 classic。
func npSkinAt(i int) npSkinDef {
	if i < 0 || i >= len(npSkins) {
		return npSkins[0]
	}
	return npSkins[i]
}

// npSkinLabels 返回下拉菜单的标签。
func npSkinLabels() []string {
	out := make([]string, len(npSkins))
	for i, s := range npSkins {
		out[i] = s.label
	}
	return out
}

// npSkinLabel 返回显示名。
func npSkinLabel(key string) string { return npSkinAt(npSkinIndex(key)).label }

// chooseNpSkin 立即应用并保存播放页皮肤。
func (s *Shell) chooseNpSkin(key string) {
	key = normalizeNpSkin(key)
	// 切走 cover/ktv 时释放其动态封面/KTV 背景视频，避免换肤后视频仍在后台解码；
	// 切走镜台时释放它的半分辨率 Canvas、字块与测量缓存。
	if key != s.npSkin {
		s.closeNpVideos()
		if s.npSkin == "diorama" {
			s.npDiorama.release()
		}
	}
	s.npSkin = key
	s.npSkinPick = npSkinIndex(key)
	save := s.deps.SaveNpSkin
	if save == nil {
		s.notice = "播放页皮肤只在本次运行生效"
		s.refresh()
		return
	}
	if err := save(key); err != nil {
		log.Printf("ui: 保存播放页皮肤失败: %v", err)
		s.notice = "保存播放页皮肤失败：" + s.briefReason(err)
	}
	s.refresh()
}

// npSkinPane 画当前皮肤在「歌词」页签里的内容；返回是否已由皮肤接管。
// 返回 false 时调用方走经典布局（classic）。
func (s *Shell) npSkinPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) bool {
	switch s.npSkin {
	case "photoWall":
		s.npPhotoWallPane(c, pos, accent, w, h, white)
		return true
	case "cover":
		s.npCoverLyricsPane(c, pos, accent, w, h, white)
		return true
	case "ktv":
		s.npKtvPane(c, pos, accent, w, h, white)
		return true
	case "miro":
		s.npMiroPane(c, pos, accent, w, h, white)
		return true
	case "claddagh":
		s.npCladdaghPane(c, pos, accent, w, h, white)
		return true
	case "cadenza":
		s.npCadenzaPane(c, pos, accent, w, h, white)
		return true
	case "cappella":
		s.npCappellaPane(c, pos, accent, w, h, white)
		return true
	case "fume":
		s.npFumePane(c, pos, accent, w, h, white)
		return true
	case "pendolo":
		s.npPendoloPane(c, pos, accent, w, h, white)
		return true
	case "diorama":
		s.npDioramaPane(c, pos, accent, w, h, white)
		return true
	}
	return false
}
