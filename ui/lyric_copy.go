package ui

// 歌词复制：当前行 / Shift 连选 / 全部，含译文与音译。复制走 deps.CopyText
// （接线层用 mygo.Clipboard），成功/失败都经 notice 提示。选择区间用
// lyricSelAnchor / lyricSelEnd 两个行下标表示（-1 表示无选择）。

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// lyricLineCopyText 把一行歌词连同译文/音译拼成复制文本（各自一行，跳过空）。
func lyricLineCopyText(line LyricLine) string {
	parts := make([]string, 0, 3)
	if strings.TrimSpace(line.Text) != "" {
		parts = append(parts, line.Text)
	}
	if s := strings.TrimSpace(line.Translation); s != "" {
		parts = append(parts, line.Translation)
	}
	if s := strings.TrimSpace(line.Romanization); s != "" {
		parts = append(parts, line.Romanization)
	}
	return strings.Join(parts, "\n")
}

// lyricLinesCopyText 复制 [lo,hi] 闭区间（自动收敛到有效范围）。
func lyricLinesCopyText(lines []LyricLine, lo, hi int) string {
	if len(lines) == 0 {
		return ""
	}
	if lo < 0 {
		lo = 0
	}
	if hi >= len(lines) {
		hi = len(lines) - 1
	}
	if hi < lo {
		return ""
	}
	parts := make([]string, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		if line := lyricLineCopyText(lines[i]); line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, "\n")
}

// lyricSelection 返回规范化后的选择区间 [lo,hi] 与是否有效。
func (s *Shell) lyricSelection() (lo, hi int, ok bool) {
	if s.lyricSelAnchor < 0 || s.lyricSelEnd < 0 {
		return 0, 0, false
	}
	lo, hi = s.lyricSelAnchor, s.lyricSelEnd
	if lo > hi {
		lo, hi = hi, lo
	}
	return lo, hi, true
}

// selectLyricRow 处理行点击：Shift 在位且有锚点时扩展区间，否则单行选择。
func (s *Shell) selectLyricRow(i int, mods ui.Modifiers) {
	if s.lyricDoc == nil || i < 0 || i >= len(s.lyricDoc.Lines) {
		return
	}
	if mods&ui.Shift != 0 && s.lyricSelAnchor >= 0 {
		s.lyricSelEnd = i
	} else {
		s.lyricSelAnchor = i
		s.lyricSelEnd = i
	}
	s.refresh()
}

// clearLyricSelection 清除选择区间。
func (s *Shell) clearLyricSelection() {
	if s.lyricSelAnchor != -1 || s.lyricSelEnd != -1 {
		s.lyricSelAnchor = -1
		s.lyricSelEnd = -1
		s.refresh()
	}
}

// copyText 把文本写进剪贴板；label 用于提示（如「当前行」）。
func (s *Shell) copyText(text, label string) {
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		s.notice = "没有可复制的歌词"
		return
	}
	copyFn := s.deps.CopyText
	if copyFn == nil {
		s.notice = "复制失败：未接入剪贴板"
		return
	}
	if err := copyFn(text); err != nil {
		s.notice = "复制失败：" + s.briefReason(err)
		return
	}
	s.notice = "已复制" + label
}

// copyCurrentLyric 复制播放位置处的当前行（含译文/音译）。
func (s *Shell) copyCurrentLyric() {
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		s.notice = "没有可复制的歌词"
		return
	}
	pos := time.Duration(0)
	if s.player != nil {
		pos = s.player.Position()
	}
	idx := s.lyricIndexAt(pos)
	if idx < 0 {
		idx = 0
	}
	s.copyText(lyricLineCopyText(s.lyricDoc.Lines[idx]), "当前行")
}

// copySelectedLyric 复制 Shift 连选的区间；没有选择时提示先选。
func (s *Shell) copySelectedLyric() {
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		s.notice = "没有可复制的歌词"
		return
	}
	lo, hi, ok := s.lyricSelection()
	if !ok {
		s.notice = "先按住 Shift 选择要复制的歌词行"
		return
	}
	s.copyText(lyricLinesCopyText(s.lyricDoc.Lines, lo, hi), "所选歌词")
}

// copyAllLyric 复制整份歌词（含译文/音译）。
func (s *Shell) copyAllLyric() {
	if s.lyricDoc == nil || len(s.lyricDoc.Lines) == 0 {
		s.notice = "没有可复制的歌词"
		return
	}
	s.copyText(lyricLinesCopyText(s.lyricDoc.Lines, 0, len(s.lyricDoc.Lines)-1), "全部歌词")
}

// openLyricCopyMenu 打开复制菜单（当前行 / 所选 / 全部）。
func (s *Shell) openLyricCopyMenu(x, y float32) {
	items := []cloudyMenuItem{
		{Label: "复制当前行", Do: s.copyCurrentLyric},
		{Label: "复制所选歌词", Do: s.copySelectedLyric},
		{Label: "复制全部歌词", Do: s.copyAllLyric},
	}
	s.openCloudyMenu(x, y, items)
}
