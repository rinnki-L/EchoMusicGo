package ui

// 听歌统计分享（W4）：把当前窗口的统计渲染成 PNG（保存/复制），或生成
// 纯文本分享文案。图片用 MyGo 的 ui.Render 离屏渲染，中英文走系统字体，
// 不引入额外字体依赖。
//
// 对照上游 HistoryStatsCapture/Share：只做本机统计的静态快照，不生成
// 服务端分享链接；文案明确写出「本机统计」。

import (
	"bytes"
	"fmt"
	"image/png"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// statsWindowFor 返回页签对应的统计窗口。
func statsWindowFor(ov *StatsOverview, tab int) StatsWindow {
	if ov == nil {
		return StatsWindow{}
	}
	if tab == 0 {
		return ov.Week
	}
	return ov.All
}

// statsTabLabel 返回页签文案（分享图片/文本用）。
func statsTabLabel(tab int, lang string) string {
	if tab == 0 {
		return translate(lang, "本周")
	}
	return translate(lang, "全部")
}

// statsRangeLabelLang 是分享文案里的时间范围。
func statsRangeLabelLang(w StatsWindow, lang string) string {
	if w.Since.IsZero() {
		return translate(lang, "全部时间")
	}
	return fmt.Sprintf(translate(lang, "自 %s 起"), w.Since.Local().Format("2006-01-02"))
}

// statsColon 返回当前语言的全角/半角冒号。
func statsColon(lang string) string {
	if normalizeLanguage(lang) == langEnglish {
		return ": "
	}
	return "："
}

// formatListenDurationLang 是分享文案里的时长格式。
func formatListenDurationLang(ms int64, lang string) string {
	if normalizeLanguage(lang) != langEnglish {
		return formatListenDuration(ms)
	}
	if ms <= 0 {
		return "0 min"
	}
	totalMin := ms / 60000
	if totalMin < 1 {
		return "< 1 min"
	}
	h := totalMin / 60
	m := totalMin % 60
	if h > 0 {
		if m > 0 {
			return fmt.Sprintf("%d h %d min", h, m)
		}
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d min", m)
}

// statsShareText 生成纯文本分享文案。
func statsShareText(ov *StatsOverview, tab int, lang string) string {
	win := statsWindowFor(ov, tab)
	var b bytes.Buffer
	sep := statsColon(lang)
	fmt.Fprintf(&b, "%s · %s\n", translate(lang, "听歌统计"), statsTabLabel(tab, lang))
	fmt.Fprintf(&b, "%s%s%s\n", translate(lang, "时间范围"), sep, statsRangeLabelLang(win, lang))
	fmt.Fprintf(&b, "%s%s%d %s\n", translate(lang, "播放次数"), sep, win.TotalPlays, translate(lang, "次"))
	fmt.Fprintf(&b, "%s%s%s\n", translate(lang, "听歌时长"), sep, formatListenDurationLang(win.TotalListenedMS, lang))
	for _, sec := range []struct {
		title string
		rows  []StatEntry
	}{
		{"最常听歌曲", win.TopSongs},
		{"最常听歌手", win.TopArtists},
		{"最常听专辑", win.TopAlbums},
	} {
		fmt.Fprintf(&b, "\n%s\n", translate(lang, sec.title))
		if len(sec.rows) == 0 {
			b.WriteString(translate(lang, "暂无记录") + "\n")
			continue
		}
		for i, e := range sec.rows {
			if i >= 5 {
				break
			}
			line := fmt.Sprintf("%d. %s", i+1, e.Title)
			if e.Subtitle != "" {
				line += " · " + e.Subtitle
			}
			line += fmt.Sprintf(" · %d %s", e.PlayCount, translate(lang, "次"))
			b.WriteString(line + "\n")
		}
	}
	b.WriteString("\n" + translate(lang, "EchoMusicGo · 本机统计"))
	return b.String()
}

// renderStatsSharePNG 把统计快照渲染为 PNG。720×1000 DIP、2x 输出。
func renderStatsSharePNG(ov *StatsOverview, tab int, dark bool, lang string) ([]byte, error) {
	img := ui.Render(func(c *ui.Context) {
		c.SetTheme(themeFor(paletteFor(dark)))
		t := c.Theme()
		win := statsWindowFor(ov, tab)
		ui.Column(c).Fill().Padding(52, 56).Gap(22).Background(t.Background).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, translate(lang, "听歌统计")).FontSize(34).FontWeight(700)
				ui.Text(c, statsTabLabel(tab, lang)+" · "+statsRangeLabelLang(win, lang)).
					FontSize(14).TextColor(t.TextMuted)
			})
			ui.Row(c).FillWidth().Gap(14).Children(func() {
				statsShareSummaryCard(c, t, translate(lang, "播放次数"),
					fmt.Sprintf("%d %s", win.TotalPlays, translate(lang, "次")))
				statsShareSummaryCard(c, t, translate(lang, "听歌时长"),
					formatListenDurationLang(win.TotalListenedMS, lang))
			})
			statsShareTopSection(c, t, translate(lang, "最常听歌曲"), win.TopSongs, "首", lang, 5)
			statsShareTopSection(c, t, translate(lang, "最常听歌手"), win.TopArtists, "位", lang, 5)
			statsShareTopSection(c, t, translate(lang, "最常听专辑"), win.TopAlbums, "张", lang, 5)
			ui.Spacer(c).Grow(1)
			ui.Text(c, translate(lang, "EchoMusicGo · 本机统计")).
				FontSize(12).TextColor(t.TextMuted)
		})
	}, 720, 1000, 2)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// statsShareSummaryCard 是分享图上的概览卡。
func statsShareSummaryCard(c *ui.Context, t *ui.Theme, label, value string) {
	ui.Column(c).Grow(1).Gap(6).Padding(18, 20).Radius(CardRadius).
		Background(t.Surface).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(t.TextMuted)
		ui.Text(c, value).FontSize(26).FontWeight(700)
	})
}

// statsShareTopSection 是分享图上的一个榜单区块。
func statsShareTopSection(c *ui.Context, t *ui.Theme, title string, rows []StatEntry, unit, lang string, limit int) {
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		ui.Text(c, title).FontSize(17).FontWeight(700)
		if len(rows) == 0 {
			ui.Text(c, translate(lang, "暂无记录")).FontSize(12.5).TextColor(t.TextMuted)
			return
		}
		if len(rows) > limit {
			rows = rows[:limit]
		}
		for i, e := range rows {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf("%d", i+1)).Width(22).FontSize(12).
					TextColor(t.TextMuted)
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, e.Title).FontSize(13.5).MaxLines(1)
					if e.Subtitle != "" {
						ui.Text(c, e.Subtitle).FontSize(11).TextColor(t.TextMuted).MaxLines(1)
					}
				})
				ui.Text(c, fmt.Sprintf("%d %s", e.PlayCount, translate(lang, unit))).
					FontSize(11.5).TextColor(t.TextMuted)
			})
		}
	})
}

// statsShareMenuItems 是页头分享按钮的菜单项。
func (s *Shell) statsShareMenuItems() []cloudyMenuItem {
	return []cloudyMenuItem{
		{Label: s.tr("保存图片"), Icon: iconArrowDown, Do: s.saveStatsImage},
		{Label: s.tr("复制图片"), Icon: iconCopy, Do: s.copyStatsImage},
		{Label: s.tr("复制文本"), Icon: iconCopy, Do: s.copyStatsText},
	}
}

// saveStatsImage 在后台渲染并让用户选择保存路径。
func (s *Shell) saveStatsImage() {
	if s.statsBusy || s.statsData == nil {
		return
	}
	s.statsBusy = true
	ov, tab, dark, lang := s.statsData, s.statsTab, s.pal.dark, s.language
	go func() {
		data, err := renderStatsSharePNG(ov, tab, dark, lang)
		path := ""
		if err == nil {
			path, err = mygo.Dialog.Save(mygo.SaveDialogOptions{
				Title:       "保存听歌统计",
				DefaultPath: "echo-music-go-stats-" + time.Now().Format("20060102") + ".png",
				ButtonLabel: "保存",
				Filters: []mygo.FileFilter{{
					Name:       "PNG 图片",
					Extensions: []string{"png"},
					MIMETypes:  []string{"image/png"},
				}},
			})
			if err == nil && path != "" {
				err = os.WriteFile(path, data, 0o644)
			}
		}
		s.update(func() {
			s.statsBusy = false
			switch {
			case err != nil:
				log.Printf("ui: 保存听歌统计图片失败: %v", err)
				s.notice = "保存统计图片失败：" + s.briefReason(err)
			case path == "":
				s.notice = "已取消保存统计图片"
			default:
				s.notice = "统计图片已保存：" + path
			}
			s.refresh()
		})
	}()
}

// copyStatsImage 在后台渲染 PNG 后写入剪贴板。
func (s *Shell) copyStatsImage() {
	if s.statsBusy || s.statsData == nil {
		return
	}
	if s.deps.CopyImage == nil {
		s.notice = "未接入剪贴板图片写入，暂时无法复制统计图片"
		s.refresh()
		return
	}
	s.statsBusy = true
	ov, tab, dark, lang := s.statsData, s.statsTab, s.pal.dark, s.language
	copyImage := s.deps.CopyImage
	go func() {
		data, err := renderStatsSharePNG(ov, tab, dark, lang)
		if err == nil {
			err = copyImage(data)
		}
		s.update(func() {
			s.statsBusy = false
			if err != nil {
				log.Printf("ui: 复制听歌统计图片失败: %v", err)
				s.notice = "复制统计图片失败：" + s.briefReason(err)
			} else {
				s.notice = "统计图片已复制到剪贴板"
			}
			s.refresh()
		})
	}()
}

// copyStatsText 生成文本分享文案并写入剪贴板。
func (s *Shell) copyStatsText() {
	if s.statsData == nil {
		return
	}
	if s.deps.CopyText == nil {
		s.notice = "未接入剪贴板，暂时无法复制统计文本"
		s.refresh()
		return
	}
	text := statsShareText(s.statsData, s.statsTab, s.language)
	if err := s.deps.CopyText(text); err != nil {
		log.Printf("ui: 复制听歌统计文本失败: %v", err)
		s.notice = "复制统计文本失败：" + s.briefReason(err)
	} else {
		s.notice = "统计文本已复制到剪贴板"
	}
	s.refresh()
}
