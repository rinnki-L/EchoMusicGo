package ui

// 封面歌词皮肤：左列大封面（鼠标悬停 3D 轻微倾斜）+ 标题/控件，右列逐字歌词。
// 有动态专辑视频时用视频替换静态封面（见 np_video.go），否则回退静态封面。
// 是经典布局的封面强调变体，按 Cloudy 平面风格实现。

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// npCoverLyricsPane 画封面歌词皮肤。
func (s *Shell) npCoverLyricsPane(c *ui.Context, pos time.Duration, accent ui.Color, w, h float32, white ui.Color) {
	s.ensureLyrics()
	s.npDynamicCoverVideo()
	song := s.nowPlaying
	side := min(npSideMax(w), w*0.34)
	if side < 240 {
		side = min(240, w*0.4)
	}
	padX := max(float32(40), w*0.05)
	ui.Row(c).FillWidth().FillHeight().Padding(0, padX, 24, padX).Gap(max(float32(40), w*0.04)).
		AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Width(side).Justify(ui.Center).Gap(14).Children(func() {
			cover := min(side, h*0.46)
			s.npCoverArea(c, song.CoverURL, cover, white)
			ui.Text(c, songTitle(song)).FontSize(22).FontWeight(700).SingleLine().MaxLines(2).Wrap()
			ui.Text(c, joinArtists(song.Artists)).FontSize(14).TextColor(white.Alpha(0.62)).SingleLine()
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				favCount := ""
				if s.npFavKnown {
					favCount = countLabel(s.npFavCount)
				}
				s.npHeart(c, white, favCount).MarginLeft(-3)
				if ui.ButtonBase(c).Padding(0).Label("评论").Children(func() {
					ui.Text(c, "评论 "+countLabel(s.npCommentCnt)).FontSize(12).
						FontWeight(500).TextColor(white.Alpha(0.72))
				}).Clicked() {
					s.openNpComments()
				}
				if iconButtonColor(c, iconMore, "更多", "更多", white.Alpha(0.7)).Clicked() {
					s.openSongInfo(song)
				}
			})
			if !s.npCalm {
				s.npScrub(c, pos, accent, white)
				s.npTransport(c, white)
				s.npVolume(c, white)
			}
		})
		ui.Column(c).Grow(1).Basis(0).Children(func() {
			s.npLyricColumn(c, pos, accent, h, white)
		})
	})
}

// npCoverArea 画封面/动态视频，并在鼠标悬停时轻微倾斜（交互倾斜）。
func (s *Shell) npCoverArea(c *ui.Context, url string, size float32, white ui.Color) {
	box := ui.Box(c.Key("np-cover-tilt")).Width(size).Height(size).Radius(14).
		Shadow(0, 22, 46, -14, ui.RGBA(0, 0, 0, 0.55))
	if px, _, over := box.PointerPosition(); over && size > 0 {
		// 依指针横向位置倾斜 ±6°，并微微放大；移出回正。
		ang := (px/size - 0.5) * 6
		box.AnimatePose(ui.Pose{Rotate: ang, Scale: 1.03}, ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.15}})
		c.After(16 * time.Millisecond)
	} else {
		box.AnimatePose(ui.Pose{Rotate: 0, Scale: 1}, ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond}})
	}
	box.Children(func() {
		ui.Box(c).Fill().Radius(14).Children(func() {
			if p := s.npVideoPlayer(&s.npCoverVideo); p != nil {
				npVideoClip(c, p, 14)
				return
			}
			s.coverElem(c, url, size, size, CoverCard)
		})
	})
}
