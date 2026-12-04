package ui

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

// ---------------- 曲目详情（榜单 / 推荐歌单 / 搜索结果）----------------

// beginTracks 切到曲目详情页并进入加载态，返回请求代号；测试直接调用它。
// 进入前把当前页压进返回栈，返回时回到打开它的页面（首页/排行榜等），
// 不再写死来源页。
func (s *Shell) beginTracks(kind, title, subtitle string) uint64 {
	s.tracksKind = kind
	s.tracksTitle = title
	s.tracksSubtitle = subtitle
	s.tracksRows = nil
	s.tracksState = stateLoading
	s.tracksErr = ""
	s.tracksList = ui.ListState{}
	s.tracksGen++
	s.sel = shellSelection{}
	s.tracksFrom = s.page
	s.pushBack()
	s.page = pageTracks
	s.notice = ""
	return s.tracksGen
}

// openRank 从榜单卡进入曲目列表。Rank.ID 可能为 nil（服务端残缺数据），
// 此时不进详情页，只给一句可执行的提示，不 panic。
func (s *Shell) openRank(rank rankcatalog.Rank) {
	if rank.ID == nil || *rank.ID == 0 {
		s.notice = "这个榜单没有可用的榜单 ID：换一个榜单，或点「刷新」重试"
		return
	}
	subtitle := rank.UpdateFrequency
	if subtitle == "" {
		subtitle = "榜单"
	}
	gen := s.beginTracks("榜单", rank.Title, subtitle)
	if s.deps.RankSongs == nil {
		s.applyTracks(gen, nil, fmt.Errorf("未接入榜单曲目服务"))
		return
	}
	fetch := s.deps.RankSongs
	rankID := *rank.ID
	go func() {
		songs, err := fetch(context.Background(), rankID)
		s.update(func() { s.applyTracks(gen, songs, err) })
	}()
}

// openTopPlaylist 从推荐歌单卡进入曲目列表。卡片 ID 是 global_collection_id，
// 服务层两跳取曲目（playlist_detail → creator_global_id → playlist_track_all），
// 与上游 PlaylistDetailContext.cpp:417-430 的 resolveSource 一致。
func (s *Shell) openTopPlaylist(card playlistcard.PlaylistCard) {
	if strings.TrimSpace(card.ID) == "" {
		s.notice = "这个推荐歌单没有可用的歌单 ID：换一个歌单，或点「刷新」重试"
		return
	}
	subtitle := card.Creator
	if subtitle == "" {
		subtitle = "推荐歌单"
	}
	gen := s.beginTracks("歌单", card.Title, subtitle)
	if s.deps.PublicPlaylistTracks == nil {
		s.applyTracks(gen, nil, fmt.Errorf("未接入公开歌单曲目服务"))
		return
	}
	fetch := s.deps.PublicPlaylistTracks
	globalID := card.ID
	go func() {
		songs, err := fetch(context.Background(), globalID)
		s.update(func() { s.applyTracks(gen, songs, err) })
	}()
}

func (s *Shell) applyTracks(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.tracksGen {
		return
	}
	if err != nil {
		log.Printf("ui: %s曲目加载失败: %v", s.tracksKind, err)
		s.tracksState = stateError
		s.tracksErr = briefReason(err)
		return
	}
	if len(songs) == 0 {
		s.tracksState = stateEmpty
		s.tracksErr = ""
		return
	}
	s.tracksRows = mapRows(songs)
	s.tracksState = stateLoaded
	s.tracksList = ui.ListState{}
}

func (s *Shell) tracksPage(c *ui.Context) {
	t := c.Theme()
	title := s.tracksTitle
	if title == "" {
		title = s.tracksKind
	}
	count := s.tracksSubtitle
	if s.tracksState == stateLoaded {
		count = fmt.Sprintf("%d 首", len(s.tracksRows))
	}

	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconBack, s.backLabel(), "返回上一页").Clicked() {
				s.goBack()
			}
			ui.Column(c).Gap(pageHeadingGap).Grow(1).Children(func() {
				pageHeading(c, title, count)
			})
			if s.tracksState == stateLoaded {
				if roundIconButton(c, iconPlay, "播放全部", "播放全部").Clicked() {
					s.playRows(s.tracksRows, 0)
				}
			}
		})
		ui.Divider(c)

		if stateView(c, s.tracksState, s.tracksErr,
			"这个"+s.tracksKind+"没有曲目：可以返回换一个，或稍后再看", stateViewText{
				loading:     "曲目加载中…",
				errorMsg:    "曲目加载失败：" + s.tracksErr + "。可返回上一页重进，或检查网络",
				unavailable: "未接入曲目服务",
			}) {
			return
		}
		s.trackRows(c, t, &s.tracksList, s.tracksRows, true, selectionScopeNone)
	})
}
