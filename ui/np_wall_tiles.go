package ui

// 选歌页封面砖：封面、当前曲环与投影、指针下的歌名渐变、搜索时的光晕与变暗。

import (
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// wallLook 是一张封面此刻的样子。
type wallLook struct {
	playing, caption bool
	match, at, dim   bool
	lift             float32
}

// npWallTile 画第 i 首歌的封面砖，x 是它在行内的位置。
func (s *Shell) npWallTile(c *ui.Context, song *domain.SearchSong, i int, x float32, look wallLook, accent, white ui.Color) {
	ring := float32(0.9)
	if look.dim {
		ring = 0.35
	}
	tile := ui.Box(c.Key(i)).Absolute().Left(x).Top(0).Size(wallTile, wallTile).Radius(14).
		Label(songTitle(*song))
	if look.lift != 1 {
		tile.AnimatePose(ui.Pose{Scale: look.lift},
			ui.Animation{Spring: ui.SpringOptions{Duration: 400 * time.Millisecond, Bounce: 0.2}})
	}
	if look.dim {
		tile = tile.Opacity(wallDim)
	}
	if look.playing {
		tile = tile.Shadow(0, 14, 30, -8, ui.RGBA(0, 0, 0, 0.6))
	}
	if look.at {
		tile = tile.Shadow(0, 0, 34, 3, accent.Alpha(0.65))
	} else if look.match {
		tile = tile.Shadow(0, 0, 18, 0, white.Alpha(0.35))
	}
	tile.Children(func() {
		ui.Box(c).Size(wallTile, wallTile).Radius(14).Children(func() {
			s.coverElem(c, song.CoverURL, wallTile, wallTile, CoverCard)
		})
		if look.caption {
			ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(14).
				Padding(8).Gap(1).Justify(ui.End).PassThrough().Children(func() {
				ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(14).PassThrough().
					Draw(func(p *ui.Painter, r ui.Rect) {
						p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
							{Color: ui.RGBA(0, 0, 0, 0), At: 0},
							{Color: ui.RGBA(0, 0, 0, 0.78), At: 1},
						}}, 14)
					})
				ui.Text(c, songTitle(*song)).FontSize(12).FontWeight(700).
					TextColor(white).SingleLine()
				if artists := joinArtists(song.Artists); artists != "" {
					ui.Text(c, artists).FontSize(10.5).TextColor(white.Alpha(0.7)).SingleLine()
				}
			})
		}
		if look.playing {
			ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(14).
				Border(2, white.Alpha(ring)).PassThrough()
		}
	})
}
