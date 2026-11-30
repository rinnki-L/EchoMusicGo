package ui

// 设置页：默认音质 / 音量 / 只读信息。主题切换不做（避免与系统外观打架），
// 页面里也不放假入口。
//
// 音质选择立即落盘（deps.SetQuality），下一次取址生效；音量复用播放栏的
// 链路（Slider 改动即 SetVolume，松手后 SaveVolume）。

import (
	"log"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// 音质取值必须与 store.Preferences.Quality / services.QualityFromPreference 一致。
var (
	qualityValues = []string{"standard", "higher", "flac"}
	qualityLabels = []string{"标准", "较高", "无损"}
)

// normalizeQuality 收敛到三档；空串、未知值都回退 standard。
func normalizeQuality(q string) string {
	switch strings.ToLower(strings.TrimSpace(q)) {
	case "higher":
		return "higher"
	case "flac":
		return "flac"
	default:
		return "standard"
	}
}

func qualityIndex(q string) int {
	q = normalizeQuality(q)
	for i, v := range qualityValues {
		if v == q {
			return i
		}
	}
	return 0
}

func qualityLabel(q string) string {
	i := qualityIndex(q)
	if i < 0 || i >= len(qualityLabels) {
		return qualityLabels[0]
	}
	return qualityLabels[i]
}

// chooseQuality 应用并保存默认音质；失败只提示，不改变已显示的选择。
func (s *Shell) chooseQuality(q string) {
	q = normalizeQuality(q)
	s.quality = q
	s.qualityPick = qualityIndex(q)
	set := s.deps.SetQuality
	if set == nil {
		s.notice = "未接入设置服务：音质选择只在本次运行生效"
		return
	}
	if err := set(q); err != nil {
		log.Printf("ui: 保存默认音质失败: %v", err)
		s.notice = "保存默认音质失败：" + briefReason(err) +
			"。本次运行仍按「" + qualityLabel(q) + "」取址"
		return
	}
	s.notice = "默认音质已设为「" + qualityLabel(q) + "」，下一次取址生效"
}

func (s *Shell) settingsPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(14).Children(func() {
		ui.Text(c, "设置").FontSize(22).Bold()
		ui.Scroll(c).Fill().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(18).Children(func() {
				s.qualitySection(c, t)
				ui.Divider(c)
				s.volumeSection(c, t)
				ui.Divider(c)
				s.infoSection(c, t)
				if s.deps.ToggleMini != nil || s.deps.ToggleDesktopLyrics != nil {
					ui.Divider(c)
					s.windowSection(c, t)
				}
			})
		})
	})
}

func (s *Shell) qualitySection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "默认音质").FontSize(15).Bold()
		ui.Text(c, "选中即保存，下一次取址生效；正在播放的曲目不会重新加载。").
			TextColor(t.TextMuted).FontSize(11).Wrap()
		// qualityPick 由 Segmented 在点击时写回，chooseQuality 再对齐；
		// 不要每帧用 s.quality 覆盖，否则会抹掉刚点下的选择。
		seg := ui.Segmented(c, &s.qualityPick, qualityLabels...).
			Label("默认音质").FillEqually().Width(280)
		if seg.Changed() {
			if s.qualityPick >= 0 && s.qualityPick < len(qualityValues) {
				s.chooseQuality(qualityValues[s.qualityPick])
			}
		}
		ui.Text(c, "当前："+qualityLabel(s.quality)).
			TextColor(t.TextMuted).FontSize(11)
	})
}

func (s *Shell) volumeSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "音量").FontSize(15).Bold()
		ui.Text(c, "拖动立即生效，松手后保存。").
			TextColor(t.TextMuted).FontSize(11)
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			vol := ui.Slider(c, &s.volume, 0, 1).Width(220).Label("音量")
			if vol.Changed() {
				s.volume = clampUnit(s.volume)
				if s.player != nil {
					s.player.SetVolume(s.volume)
				}
				s.volumeDirty = true
			}
			if s.volumeDirty && !vol.Dragging() {
				s.saveVolume()
			}
			ui.Text(c, percentText(s.volume)).TextColor(t.TextMuted).FontSize(11)
		})
	})
}

func (s *Shell) infoSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "存储与账号").FontSize(15).Bold()

		dir, library := "未接入", "未接入"
		if s.deps.StorageInfo != nil {
			if s.storageDir != "" {
				dir = s.storageDir
			}
			if s.storageLib != "" {
				library = s.storageLib
			}
		}
		account := "未接入"
		if s.accountKnown {
			account = "未登录"
			if s.loggedIn {
				account = s.nickname
				if account == "" {
					account = "已登录"
				}
			}
		}

		s.infoRow(c, t, "存储目录", dir)
		s.infoRow(c, t, "资料库文件", library)
		s.infoRow(c, t, "当前账号", account)

		about := s.about
		if strings.TrimSpace(about) == "" {
			about = "未接入"
		}
		s.infoRow(c, t, "版本", about)
	})
}

func (s *Shell) infoRow(c *ui.Context, t *ui.Theme, label, value string) {
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Text(c, label).Width(96).TextColor(t.TextMuted).FontSize(12)
		ui.Text(c, value).FontSize(12).Wrap().Grow(1)
	})
}

// windowSection 只在接线层提供了窗口动作时出现，避免假入口。
func (s *Shell) windowSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "窗口").FontSize(15).Bold()
		ui.Text(c, "迷你播放器与桌面歌词是独立窗口，可在这里开合。").
			TextColor(t.TextMuted).FontSize(11).Wrap()
		ui.Row(c).Gap(8).Children(func() {
			if s.deps.ToggleMini != nil && ui.Button(c, "迷你播放器").Clicked() {
				s.deps.ToggleMini()
			}
			if s.deps.ToggleDesktopLyrics != nil && ui.Button(c, "桌面歌词").Clicked() {
				s.deps.ToggleDesktopLyrics()
			}
		})
	})
}

func percentText(v float64) string {
	return strconv.Itoa(int(clampUnit(v)*100+0.5)) + "%"
}
