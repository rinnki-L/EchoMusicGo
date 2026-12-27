package ui

// 「为你推荐」首页的推荐歌单网格与官方榜单卡：
//   - 今日为你推荐：Cloudy ui_style_daily.go:97-109 recommendedGrid /
//     ui_pages.go:126-182 playlistCard 的形态（168 列、GapX20/GapY28、
//     封面主导、右上角播放数、悬停播放按钮、hover 上浮 5px + 1.015）。
//   - 官方榜单：Cloudy ui_pages.go:236-273 chartCard（84×84 封面 + 榜单名 /
//     更新频率 + 前 3 首）。前 3 首来自既有 rank_audio 端点（470c938
//     rank_audio.rs:407-427，pagesize 100 / page 1），只取前三首做试听，
//     不新增协议、不造数据。
//
// 依赖方向不变：本文件属于 ui，只调既有 ShellDeps。

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/api/rankcatalog"
	"probe/domain"
)

// rankPreviewMax 是首页榜单卡展示的条数（与 Cloudy chartCard 的前三首一致）。
const rankPreviewMax = 3

// ensureRankPreviews 为当前这一代榜单拉前 3 首试听；同一代只拉一次。
func (s *Shell) ensureRankPreviews() {
	if s.rankState != stateLoaded || len(s.ranks) == 0 {
		return
	}
	if s.rankPreviewFor == s.rankGen {
		return
	}
	s.rankPreviewFor = s.rankGen
	s.loadRankPreviews()
}

// loadRankPreviews 并发拉前 4 个榜单的前 3 首。未接入 RankSongs 时逐个标
// unavailable，界面显示「未接入榜单曲目服务」，不假装有试听。
func (s *Shell) loadRankPreviews() {
	s.rankPreviewGen++
	gen := s.rankPreviewGen
	if s.rankPreview == nil {
		s.rankPreview = make(map[uint64][]SearchRow)
		s.rankPreviewState = make(map[uint64]searchState)
		s.rankPreviewErr = make(map[uint64]string)
	}
	official := s.ranks
	if len(official) > 4 {
		official = official[:4]
	}
	if s.deps.RankSongs == nil {
		for _, rank := range official {
			id := rankID(rank)
			if id == 0 {
				continue
			}
			s.rankPreviewState[id] = stateUnavailable
			s.rankPreviewErr[id] = "未接入榜单曲目服务"
		}
		return
	}
	fetch := s.deps.RankSongs
	for _, rank := range official {
		id := rankID(rank)
		if id == 0 {
			continue
		}
		s.rankPreviewState[id] = stateLoading
		s.rankPreviewErr[id] = ""
		go func(rankID uint64) {
			songs, err := fetch(context.Background(), rankID)
			s.update(func() { s.applyRankPreview(gen, rankID, songs, err) })
		}(id)
	}
}

// applyRankPreview 写入一代榜单试听结果；迟到的响应直接丢弃。
func (s *Shell) applyRankPreview(gen, id uint64, songs []domain.SearchSong, err error) {
	if gen != s.rankPreviewGen {
		return
	}
	if s.rankPreview == nil {
		s.rankPreview = make(map[uint64][]SearchRow)
		s.rankPreviewState = make(map[uint64]searchState)
		s.rankPreviewErr = make(map[uint64]string)
	}
	if err != nil {
		log.Printf("ui: 榜单试听加载失败: %v", err)
		s.rankPreviewState[id] = stateError
		s.rankPreviewErr[id] = s.briefReason(err)
		return
	}
	if len(songs) == 0 {
		s.rankPreview[id] = nil
		s.rankPreviewState[id] = stateEmpty
		s.rankPreviewErr[id] = ""
		return
	}
	s.rankPreview[id] = mapRows(songs[:min(len(songs), rankPreviewMax)])
	s.rankPreviewState[id] = stateLoaded
	s.rankPreviewErr[id] = ""
}

// rankID 取可空 ID 的值。
func rankID(r rankcatalog.Rank) uint64 {
	if r.ID == nil {
		return 0
	}
	return *r.ID
}

// officialChartsSection 是首页的「官方榜单」区块：Cloudy chartCard 形态。
func (s *Shell) officialChartsSection(c *ui.Context, t *ui.Theme) {
	col := ui.Column(c).FillWidth().Gap(8).MarginTop(34)
	col = s.entryEnter(c, col, "home-charts")
	col.Children(func() {
		// Cloudy 首页的 section 只有标题（ui_pages.go:31-33），「全部榜单」
		// 入口留给左侧栏/命令面板与 deck 的「查看全部」。
		cloudySectionTitle(c, "官方榜单")
		if stateView(c, s.rankState, s.rankErr,
			"榜单列表为空：服务端没有返回榜单。可点「刷新」重试") {
			return
		}
		official := s.ranks
		if len(official) > 4 {
			official = official[:4]
		}
		cols := min(4, max(2, s.homeColumns(c, 260)))
		width := s.homeCardWidth(c, cols)
		ui.Grid(c).Columns(cols).GapX(20).GapY(20).Children(func() {
			for i := range official {
				s.chartCard(c, t, official[i], width, i)
			}
		})
	})
}

// chartCard 是一张榜单卡：84×84 封面 + 榜单名/更新频率 + 前 3 首试听。
func (s *Shell) chartCard(c *ui.Context, t *ui.Theme, rank rankcatalog.Rank, width float32, at int) {
	card := ui.ButtonBase(c.Key(fmt.Sprintf("chart-%s-%d", rankKey(rank), at))).Width(width).Height(108).
		Padding(12).Gap(14).Radius(CardRadius).AlignItems(ui.Center).
		FocusRing(false).Label(rank.Title)
	hovered := card.Hovered()
	bg := t.SurfaceHover
	if hovered {
		bg = t.SurfacePressed
	}
	card.Background(card.AnimateColor("bg", bg, motionAnim(motionHover)))
	card.Shadow(0, float32(1), float32(2), float32(-1), s.pal.cardShade)

	freq := rank.UpdateFrequency
	if freq == "" {
		freq = "更新未知"
	}
	card.Children(func() {
		cover := ui.Box(c).Size(84, 84).Shrink(0).Radius(8).
			Shadow(0, 3, 10, -2, s.pal.cardShade)
		cover.Children(func() {
			if rank.CoverURL == "" {
				ui.Box(c).Fill().Radius(8).Background(t.SurfaceHover).Center().Children(func() {
					ui.Icon(c, iconNote).Size(30, 30).TextColor(t.TextMuted).Opacity(0.5)
				})
			} else {
				s.coverElem(c, rank.CoverURL, 84, 84, CoverMedia)
			}
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Baseline).Children(func() {
				// 卡窄时只让榜单名省略，更新频率保持完整（Cloudy 同排布）。
				ui.Text(c, rank.Title).FontSize(14).FontWeight(700).SingleLine().
					Shrink(1).MinWidth(0)
				ui.Text(c, freq).FontSize(11).TextColor(t.TextMuted).SingleLine().Shrink(0)
			})
			s.rankPreviewLines(c, t, rank, at)
		})
	})
	if card.Clicked() {
		s.openRank(rank)
	}
}

// rankPreviewLines 画榜单前三首，按试听的三态显示：
// loading 用骨架条，empty/error/unavailable 各给一行原因，loaded 显示
// 「序号 + 歌名 + 歌手」，点一行从这首开始试听（队列就是这三首）。
func (s *Shell) rankPreviewLines(c *ui.Context, t *ui.Theme, rank rankcatalog.Rank, at int) {
	id := rankID(rank)
	if id == 0 {
		ui.Text(c, "这个榜单没有可用的榜单 ID").FontSize(12).TextColor(t.TextMuted).SingleLine()
		return
	}
	state := s.rankPreviewState[id]
	switch state {
	case stateLoaded:
		rows := s.rankPreview[id]
		if len(rows) == 0 {
			ui.Text(c, "暂无试听").FontSize(12).TextColor(t.TextMuted).SingleLine()
			return
		}
		for i := range rows {
			if i >= rankPreviewMax {
				break
			}
			idx := i
			row := rows[i]
			line := ui.ButtonBase(c.Key(fmt.Sprintf("rank-preview-%d-%d-%d", id, at, i))).
				FillWidth().Height(18).FocusRing(false).Label(row.Title)
			line.Children(func() {
				ui.Row(c).Gap(7).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Textf(c, "%d", idx+1).FontSize(12).FontWeight(700).Width(10).
						FontFeatures("tnum").TextColor(t.TextMuted)
					ui.RichText(c,
						ui.Span{Text: row.Title, Weight: 500},
						ui.Span{Text: "  " + row.Artists, Color: t.TextMuted},
					).FontSize(12).SingleLine().Shrink(1).MinWidth(0)
				})
			})
			if line.Clicked() {
				s.playRows(rows, idx)
			}
		}
	case stateLoading:
		shimmer := pageShimmer(c)
		for i := 0; i < rankPreviewMax; i++ {
			shimmer.text(c, 12, 1.3).WidthPercent(cloudyBoneWidth(i) * 0.7)
		}
	case stateError:
		msg := "试听加载失败"
		if s.rankPreviewErr[id] != "" {
			msg += "：" + s.rankPreviewErr[id]
		}
		ui.Text(c, msg).FontSize(12).TextColor(t.TextMuted).SingleLine()
	case stateUnavailable:
		ui.Text(c, "未接入榜单曲目服务").FontSize(12).TextColor(t.TextMuted).SingleLine()
	default:
		ui.Text(c, "暂无试听").FontSize(12).TextColor(t.TextMuted).SingleLine()
	}
}

// playRankPreview 试听榜单：已有前三首就直接播；没有就先拉一次。
func (s *Shell) playRankPreview(rank rankcatalog.Rank, i int) {
	id := rankID(rank)
	if id == 0 {
		s.notice = "这个榜单没有可用的榜单 ID：换一个榜单，或点「刷新」重试"
		return
	}
	if rows := s.rankPreview[id]; len(rows) > 0 {
		s.playRows(rows, min(i, len(rows)-1))
		return
	}
	if s.deps.RankSongs == nil {
		s.notice = "未接入榜单曲目服务；接线后即可试听"
		return
	}
	fetch := s.deps.RankSongs
	go func() {
		songs, err := fetch(context.Background(), id)
		s.update(func() {
			if err != nil {
				s.notice = "榜单试听加载失败：" + s.briefReason(err)
				return
			}
			rows := mapRows(songs[:min(len(songs), rankPreviewMax)])
			if len(rows) == 0 {
				s.notice = "这个榜单暂时没有可试听的歌曲"
				return
			}
			if s.rankPreview == nil {
				s.rankPreview = make(map[uint64][]SearchRow)
				s.rankPreviewState = make(map[uint64]searchState)
				s.rankPreviewErr = make(map[uint64]string)
			}
			s.rankPreview[id] = rows
			s.rankPreviewState[id] = stateLoaded
			s.playRows(rows, min(i, len(rows)-1))
		})
	}()
}

// homeTodayPlaylists 是「今日为你推荐」：Cloudy recommendedGrid 的推荐歌单
// 网格，复用既有 top_playlists（topCards），最多两排。
func (s *Shell) homeTodayPlaylists(c *ui.Context, t *ui.Theme) {
	col := ui.Column(c).FillWidth().Gap(8).MarginTop(34)
	col = s.entryEnter(c, col, "home-today")
	col.Children(func() {
		cloudySectionTitle(c, "今日为你推荐")
		if stateView(c, s.topState, s.topErr,
			"推荐歌单为空：服务端没有返回歌单。可点「刷新」重试") {
			return
		}
		cols := s.homeColumns(c, 168)
		width := s.homeCardWidth(c, cols)
		shown := min(len(s.topCards), max(1, cols*2))
		ui.Grid(c).Columns(cols).GapX(20).GapY(28).Children(func() {
			for i := 0; i < shown; i++ {
				s.homePlaylistCard(c, t, s.topCards[i], width)
			}
		})
	})
}

// homePlaylistCard 是 Cloudy 的 playlistCard / coverCard 形态：封面 + 右上角
// 播放数 + 名字（两行）+ 一行副文本；悬停封面抬起并出现播放按钮。
func (s *Shell) homePlaylistCard(c *ui.Context, t *ui.Theme, card playlistcard.PlaylistCard, width float32) {
	title := strings.TrimSpace(card.Title)
	if title == "" {
		title = "未知歌单"
	}
	// Cloudy 的 playlistCard 副文本是榜单更新频率；推荐歌单没有，就不留
	// 空行，卡高与 Cloudy coverCard 的无副文本情形一致。
	height := width + contentCardGap + contentCardTitleH
	col := ui.Column(c).Width(width).Height(height).Padding(0).Gap(0)
	hovered := col.Hovered()
	col = col.OnClick(func() { s.openTopPlaylist(card) })
	col = s.cardEnter(c, col, "home-playlist-"+card.ID)

	col.Children(func() {
		art := ui.Box(c).Size(width, width).Radius(CardRadius)
		if hovered {
			art.Shadow(0, 12, 28, -6, s.pal.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, s.pal.cardShade)
		}
		pose := ui.Pose{}
		if hovered {
			pose = ui.Pose{Y: -5, Scale: 1.015}
		}
		art.AnimatePose(pose, ui.Snappy)
		art.Children(func() {
			if card.CoverURL == "" {
				ui.Box(c).Fill().Radius(CardRadius).Background(t.SurfaceHover)
			} else {
				s.coverElem(c, card.CoverURL, width, width, CoverCard)
			}
			if card.Metadata.PlayCount != nil && *card.Metadata.PlayCount > 0 {
				white := ui.Hex("#ffffff")
				ui.Row(c).Absolute().Top(8).Right(8).Padding(2, 7).Radius(999).Gap(3).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.35)).TextColor(white).
					Children(func() {
						ui.Icon(c, iconHeadset).Size(10, 10)
						ui.Text(c, playsCount(float64(*card.Metadata.PlayCount))).
							FontSize(10.5).FontWeight(600)
					})
			}
			s.homePlayButton(c, t, card, hovered)
		})
		ui.Text(c, title).FontSize(contentCardTitleSize).FontWeight(500).
			Width(width).Height(contentCardTitleH).MaxLines(2).Wrap().LineHeight(1.35).
			MarginTop(contentCardGap)

	})
}

// homePlayButton 是歌单卡悬停时出现的 accent 播放按钮（Cloudy coverPlay）。
func (s *Shell) homePlayButton(c *ui.Context, t *ui.Theme, card playlistcard.PlaylistCard, shown bool) {
	b := ui.ButtonBase(c.Key("home-play-"+card.ID)).Size(38, 38).Radius(999).Center().
		TextColor(t.AccentText).Label("播放 " + card.Title).FocusRing(false).
		Absolute().Bottom(10).Right(10)
	b.Background(t.Accent)
	b.Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.3))
	pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6}
	if shown || b.Hovered() {
		pose = ui.Pose{Scale: 1}
		if b.Hovered() {
			pose.Scale = 1.08
		}
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		ui.Icon(c, iconPlay).Size(15, 15).Margin(0, 0, 0, 2)
	})
	if b.Clicked() {
		s.playTopPlaylist(card)
	}
}

// playTopPlaylist 从推荐歌单卡直接播放：取曲目（既有两跳服务）后整体入队。
func (s *Shell) playTopPlaylist(card playlistcard.PlaylistCard) {
	if strings.TrimSpace(card.ID) == "" {
		s.notice = "这个推荐歌单没有可用的歌单 ID：换一个歌单，或点「刷新」重试"
		return
	}
	if s.deps.PublicPlaylistTracks == nil {
		s.notice = "未接入公开歌单曲目服务；接线后即可播放"
		return
	}
	fetch := s.deps.PublicPlaylistTracks
	id := card.ID
	go func() {
		songs, err := fetch(context.Background(), id)
		s.update(func() {
			if err != nil {
				log.Printf("ui: 推荐歌单取曲失败: %v", err)
				s.notice = "推荐歌单加载失败：" + s.briefReason(err)
				return
			}
			rows := mapRows(songs)
			if len(rows) == 0 {
				s.notice = "这个歌单暂时没有可播放的歌曲"
				return
			}
			s.playRows(rows, 0)
		})
	}()
}

// playsCount 把播放数格式化成 Cloudy plays() 的样式（1.2亿 / 356万 / 9800）。
func playsCount(n float64) string {
	switch {
	case n >= 1e8:
		return fmt.Sprintf("%.1f亿", n/1e8)
	case n >= 1e4:
		return fmt.Sprintf("%.0f万", n/1e4)
	default:
		return fmt.Sprintf("%.0f", n)
	}
}
