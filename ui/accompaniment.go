package ui

// 伴奏/原唱切换：协议层用 SoundEffect（EffectNone / EffectAccompaniment）
// 重新走一次取址链，服务层保留当前播放位置与播放/暂停状态。界面只在当前
// 曲目的 SongSummary.HasAccompaniment 明确为 true 且 PlayEffect 已接线时
// 显示入口——未知/不支持时不伪造能力。

import (
	"context"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// songHasAccompaniment 报告曲目是否明确带伴奏版本。
func songHasAccompaniment(song domain.SearchSong) bool {
	return song.HasAccompaniment != nil && *song.HasAccompaniment
}

// accompanimentAvailable 报告当前是否显示伴奏切换。
func (s *Shell) accompanimentAvailable() bool {
	if !s.hasPlaying || s.deps.PlayEffect == nil || !songHasAccompaniment(s.nowPlaying) {
		return false
	}
	// 投屏时本机播放器不持有音源，切伴奏要走投放设备，当前未接入；不显示假入口。
	if s.deps.Cast != nil && s.deps.Cast.State != nil && s.castState().Active {
		return false
	}
	return true
}

// resetAccompaniment 在切歌时回到原唱，并取消在途的音效切换请求。
func (s *Shell) resetAccompaniment() {
	s.accompanimentReq++
	if s.accompanimentCancel != nil {
		s.accompanimentCancel()
		s.accompanimentCancel = nil
	}
	s.accompaniment = false
	s.accompanimentBusy = false
}

// toggleAccompaniment 切换当前曲目的伴奏/原唱。成功前不改变 UI 状态，
// 失败给出可读原因并保持原状态。
func (s *Shell) toggleAccompaniment() {
	if s.accompanimentBusy || !s.accompanimentAvailable() {
		return
	}
	want := !s.accompaniment
	song := s.nowPlaying
	gen := s.playGen
	s.accompanimentReq++
	req := s.accompanimentReq
	ctx, cancel := context.WithCancel(context.Background())
	s.accompanimentCancel = cancel
	s.accompanimentBusy = true
	s.playErr = ""
	s.refresh()
	go func() {
		err := s.deps.PlayEffect(ctx, song, want)
		s.update(func() {
			cancel()
			if s.accompanimentReq == req {
				s.accompanimentCancel = nil
			}
			if s.accompanimentReq != req {
				// 已被切歌或新的切换请求取代：旧结果只丢弃。
				s.refresh()
				return
			}
			s.accompanimentBusy = false
			if gen != s.playGen {
				// 取址期间已经切歌：结果属于旧曲，丢弃。
				s.refresh()
				return
			}
			if err != nil {
				s.playErr = "切换伴奏失败：" + s.briefReason(err) + "。可稍后重试"
			} else {
				s.accompaniment = want
				if want {
					s.notice = "已切换为伴奏"
				} else {
					s.notice = "已切换为原唱"
				}
			}
			s.refresh()
		})
	}()
}

// accompanimentToggle 是播放页/播放栏共用的小胶囊。active 表示当前是伴奏，
// label 显示当前模式（原唱 / 伴奏），点击切换。
func (s *Shell) accompanimentToggle(c *ui.Context, white ui.Color, onDark bool) ui.Element {
	label := s.tr("原唱")
	if s.accompaniment {
		label = s.tr("伴奏")
	}
	if s.accompanimentBusy {
		label = s.tr("切换中…")
	}
	b := ui.ButtonBase(c).Height(26).PaddingX(10).Radius(999).Label(label)
	if s.accompaniment {
		b = b.Background(ui.RGBA(255, 255, 255, 0.18))
	} else if b.Hovered() {
		b = b.Background(ui.RGBA(128, 128, 128, 0.14))
	}
	tip := "切换为伴奏"
	if s.accompaniment {
		tip = "切换为原唱"
	}
	b = b.Tooltip(tip)
	b.Children(func() {
		col := c.Theme().Text
		if onDark {
			col = white.Alpha(0.78)
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(col).SingleLine()
	})
	if b.Clicked() {
		s.toggleAccompaniment()
	}
	return b
}
