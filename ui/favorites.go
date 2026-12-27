package ui

// 「我喜爱的音乐」基础页：定位默认收藏歌单，列出曲目，支持播放全部与多选。
//
// 数据来自 services.FavoriteService 解析出的默认收藏歌单曲目（与红心收藏
// 同一个歌单，口径见 services/favorite.go 的 likedRow 四轮挑选）。本页只做
// 基础展示，不做智能分类；曲目行复用 trackRows，与其它列表同一套点播路径。
//
// 多选里的「取消收藏」走默认收藏歌单的批量移出（SetFavoriteBatch），成功后
// 本页会重新读取，保证列表与账号数据同步（见 selection.go 的 applySelectionWrite）。

import (
	"context"
	"log"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func (s *Shell) ensureFavorites() {
	if s.favState == stateIdle {
		s.loadFavorites()
	}
}

// loadFavorites 进入加载态并异步读取默认收藏歌单曲目。
func (s *Shell) loadFavorites() {
	s.favGen++
	gen := s.favGen
	s.favErr = ""
	s.sel = shellSelection{}
	if !s.loggedIn {
		// 默认收藏歌单属于账号数据；未登录时给可执行的下一步，不拿认证错误恶心用户。
		s.favState = stateEmpty
		s.favTracks = nil
		return
	}
	if s.deps.FavoriteTracks == nil {
		s.favState = stateUnavailable
		s.favErr = "未接入我喜爱的音乐服务"
		return
	}
	s.favState = stateLoading
	fetch := s.deps.FavoriteTracks
	go func() {
		songs, err := fetch(context.Background())
		s.update(func() { s.applyFavorites(gen, songs, err) })
	}()
}

func (s *Shell) applyFavorites(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.favGen {
		return
	}
	if err != nil {
		log.Printf("ui: 我喜爱的音乐加载失败: %v", err)
		s.favState = stateError
		s.favErr = s.briefReason(err)
		return
	}
	if len(songs) == 0 {
		s.favState = stateEmpty
		s.favErr = ""
		s.favTracks = nil
		return
	}
	s.favTracks = mapRows(songs)
	s.favState = stateLoaded
	s.favList = ui.ListState{}
}

func (s *Shell) favoritesPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "我喜爱的音乐", "默认收藏歌单", func() {
			loaded := s.favState == stateLoaded && len(s.favTracks) > 0
			if loaded {
				if pillButton(c, iconPlay, "播放全部", t.Accent, t.AccentText).Clicked() {
					s.playRows(s.favTracks, 0)
				}
				if !s.selectionActiveFor(selectionScopeFavorites) {
					if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
						s.beginSelection(selectionScopeFavorites)
					}
				}
			}
			if iconButton(c, iconRefresh, "刷新", "刷新我喜爱的音乐").Clicked() {
				s.loadFavorites()
			}
		})

		if s.favState == stateLoading {
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "我喜爱的音乐加载中")
			return
		}
		if stateView(c, s.favState, s.favErr,
			"还没有收藏的歌曲：在播放或列表里点红心，加入默认收藏歌单") {
			return
		}
		s.selectionToolbar(c, t, selectionScopeFavorites, len(s.favTracks), false)
		s.trackRows(c, t, &s.favList, s.favTracks, false, selectionScopeFavorites)
	})
}
