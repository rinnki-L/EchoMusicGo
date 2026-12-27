package ui

// 「我喜爱的音乐」基础页：定位默认收藏歌单，列出曲目，支持播放全部与多选。
//
// 数据来自 services.FavoriteService 解析出的默认收藏歌单曲目（与红心收藏
// 同一个歌单，口径见 services/favorite.go 的 likedRow 四轮挑选）。本页只做
// 基础展示，不做智能分类；曲目行复用 trackRows，与其它列表同一套点播路径。
//
// 多选里的「取消收藏」走默认收藏歌单的批量移出（SetFavoriteBatch），成功后
// 本页会重新读取，保证列表与账号数据同步（见 selection.go 的 applySelectionWrite）。
//
// 页签（对照上游 FavoritesPage.qml）：歌曲 / 歌手 / 用户 / 专辑 / 视频。歌手与用户
// 来自关注列表（user_follow，按 singer 拆分）；视频来自收藏视频（user_video_collect）。
// 专辑收藏本仓库无对应端点，页签如实标注「暂不支持」，不伪造数据。

import (
	"context"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func (s *Shell) ensureFavorites() {
	if s.favState == stateIdle {
		s.loadFavorites()
	}
	switch s.favTab {
	case 1, 2:
		if s.favFollowState == stateIdle {
			s.loadFavoritesFollowing()
		}
	case 4:
		if s.favVideoState == stateIdle {
			s.loadFavoritesVideos(1)
		}
	}
}

// reloadFavoritesTab 重新拉当前页签的数据。
func (s *Shell) reloadFavoritesTab() {
	switch s.favTab {
	case 0:
		s.loadFavorites()
	case 1, 2:
		s.loadFavoritesFollowing()
	case 4:
		s.loadFavoritesVideos(1)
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

// loadFavoritesFollowing 拉关注列表并拆成歌手/用户两组。
func (s *Shell) loadFavoritesFollowing() {
	s.favFollowGen++
	gen := s.favFollowGen
	s.favFollowErr = ""
	if !s.loggedIn {
		s.favFollowState = stateEmpty
		s.favSingers, s.favUsers = nil, nil
		return
	}
	if s.deps.FavoriteFollowing == nil {
		s.favFollowState = stateUnavailable
		s.favFollowErr = "未接入关注列表服务"
		return
	}
	s.favFollowState = stateLoading
	fetch := s.deps.FavoriteFollowing
	go func() {
		rows, err := fetch(context.Background())
		s.update(func() { s.applyFavoritesFollowing(gen, rows, err) })
	}()
}

func (s *Shell) applyFavoritesFollowing(gen uint64, rows []FollowUserRow, err error) {
	if gen != s.favFollowGen {
		return
	}
	if err != nil {
		log.Printf("ui: 关注列表加载失败: %v", err)
		s.favFollowState = stateError
		s.favFollowErr = s.briefReason(err)
		return
	}
	singers := make([]FollowUserRow, 0, len(rows))
	users := make([]FollowUserRow, 0, len(rows))
	for _, r := range rows {
		if r.Singer {
			singers = append(singers, r)
		} else {
			users = append(users, r)
		}
	}
	s.favSingers, s.favUsers = singers, users
	if len(rows) == 0 {
		s.favFollowState = stateEmpty
		return
	}
	s.favFollowState = stateLoaded
}

// loadFavoritesVideos 拉一页收藏视频；page>1 追加。
func (s *Shell) loadFavoritesVideos(page uint32) {
	s.favVideoGen++
	gen := s.favVideoGen
	s.favVideoErr = ""
	if !s.loggedIn {
		s.favVideoState = stateEmpty
		s.favVideos = nil
		return
	}
	if s.deps.FavoriteVideos == nil {
		s.favVideoState = stateUnavailable
		s.favVideoErr = "未接入收藏视频服务"
		return
	}
	if page <= 1 {
		s.favVideoState = stateLoading
	} else {
		s.favVideoMore = true
	}
	fetch := s.deps.FavoriteVideos
	go func() {
		res, err := fetch(context.Background(), page, 30)
		s.update(func() { s.applyFavoritesVideos(gen, page, res, err) })
	}()
}

func (s *Shell) applyFavoritesVideos(gen uint64, page uint32, res *domain.Page[FavoriteVideoRow], err error) {
	if gen != s.favVideoGen {
		return
	}
	if page > 1 {
		s.favVideoMore = false
		if err != nil {
			return
		}
		if res == nil || len(res.Items) == 0 {
			n := uint64(len(s.favVideos))
			s.favVideoTotal = &n
			return
		}
		s.favVideos = append(s.favVideos, res.Items...)
		s.favVideoPage = page
		s.favVideoTotal = res.Total
		return
	}
	if err != nil {
		log.Printf("ui: 收藏视频加载失败: %v", err)
		s.favVideoState = stateError
		s.favVideoErr = s.briefReason(err)
		s.favVideos = nil
		return
	}
	var items []FavoriteVideoRow
	s.favVideoTotal = nil
	if res != nil {
		items = res.Items
		s.favVideoTotal = res.Total
	}
	if len(items) == 0 {
		s.favVideoState = stateEmpty
		s.favVideos = nil
		return
	}
	s.favVideos = items
	s.favVideoState = stateLoaded
	s.favVideoPage = 1
}

func (s *Shell) favoritesPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "我喜爱的音乐", "歌曲 / 歌手 / 用户 / 视频", func() {
			if s.favTab == 0 {
				loaded := s.favState == stateLoaded && len(s.favTracks) > 0
				if loaded {
					if pillButton(c, iconPlay, s.tr("播放全部"), t.Accent, t.AccentText).Clicked() {
						s.playRows(s.favTracks, 0)
					}
					if !s.selectionActiveFor(selectionScopeFavorites) {
						if pillButton(c, nil, "多选", t.SurfaceHover, t.Text).Clicked() {
							s.beginSelection(selectionScopeFavorites)
						}
					}
				}
			}
			if iconButton(c, iconRefresh, "刷新", "刷新我喜爱的音乐").Clicked() {
				s.reloadFavoritesTab()
			}
		})

		if cloudySegmentedNamed(c, "我喜爱的音乐内容", &s.favTab, "歌曲", "歌手", "用户", "专辑", "视频") {
			s.sel = shellSelection{}
			s.reloadFavoritesTab()
		}

		switch s.favTab {
		case 1:
			s.favoritesFollowGrid(c, t, "歌手", s.favSingers)
		case 2:
			s.favoritesFollowGrid(c, t, "用户", s.favUsers)
		case 3:
			s.favoritesAlbumsUnsupported(c, t)
		case 4:
			s.favoritesVideosGrid(c, t)
		default:
			s.favoritesSongsSection(c, t)
		}
	})
}

func (s *Shell) favoritesSongsSection(c *ui.Context, t *ui.Theme) {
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
}

// favoritesFollowGrid 画关注歌手/用户卡片网格。
func (s *Shell) favoritesFollowGrid(c *ui.Context, t *ui.Theme, kind string, rows []FollowUserRow) {
	if s.favFollowState == stateLoading {
		cloudySkeletonCardsLabeled(c, pageShimmer(c), 8, kind+"加载中")
		return
	}
	if stateView(c, s.favFollowState, s.favFollowErr,
		"还没有关注的"+kind, stateViewText{
			loading:     kind + "加载中…",
			errorMsg:    kind + "加载失败：" + s.favFollowErr,
			unavailable: s.favFollowErr,
		}) {
		return
	}
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
			for i := range rows {
				row := rows[i]
				subtitle := "用户"
				if row.Singer {
					subtitle = "歌手"
				}
				s.contentCard(c, t, ContentCard{
					Title:    row.Nickname,
					Subtitle: subtitle,
					CoverURL: row.AvatarURL,
					Width:    130,
					Cover:    CoverCircle,
					OnClick: func() {
						if row.Singer && row.ArtistID != 0 {
							s.openArtist(row.ArtistID, row.Nickname)
							return
						}
						s.notice = "用户主页暂未接入，无法在应用内打开"
						s.refresh()
					},
				})
			}
		})
	})
}

// favoritesAlbumsUnsupported 如实说明专辑收藏没有端点，不伪造空列表。
func (s *Shell) favoritesAlbumsUnsupported(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Padding(12).Background(t.Surface).Radius(CardRadius).Children(func() {
		cloudySectionTitle(c, "收藏专辑")
		ui.Text(c, "当前版本暂不支持查看收藏专辑：酷狗没有提供可用的收藏专辑列表端点。").
			TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	})
}

// favoritesVideosGrid 画收藏视频卡片网格（点击进入 MV 详情页）。
func (s *Shell) favoritesVideosGrid(c *ui.Context, t *ui.Theme) {
	if s.favVideoState == stateLoading {
		cloudySkeletonCardsLabeled(c, pageShimmer(c), 8, "收藏视频加载中")
		return
	}
	if stateView(c, s.favVideoState, s.favVideoErr,
		"还没有收藏的视频", stateViewText{
			loading:     "收藏视频加载中…",
			errorMsg:    "收藏视频加载失败：" + s.favVideoErr,
			unavailable: s.favVideoErr,
		}) {
		return
	}
	ui.Scroll(c).FillWidth().Grow(1).Children(func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
				for i := range s.favVideos {
					v := s.favVideos[i]
					subtitle := strings.TrimSpace(v.Artist)
					if subtitle == "" {
						subtitle = "视频"
					}
					vv := v
					s.contentCard(c, t, ContentCard{
						Title:    v.Title,
						Subtitle: subtitle,
						CoverURL: v.CoverURL,
						Width:    180,
						Cover:    CoverCard,
						OnClick: func() {
							if vv.ID == 0 {
								s.notice = "这个视频没有可用的 ID"
								return
							}
							id := vv.ID
							s.openMV(domain.MvSummary{ID: &id, Title: vv.Title, CoverURL: vv.CoverURL, DurationMS: vv.DurationMS})
						},
					})
				}
			})
			if s.favVideoMore {
				ui.Text(c, "加载更多…").TextColor(t.TextMuted).FontSize(CaptionSize)
			} else if s.favVideoTotal != nil && uint64(len(s.favVideos)) < *s.favVideoTotal {
				if iconButton(c, iconChevronDown, "加载更多", "加载更多视频").Clicked() {
					s.loadFavoritesVideos(s.favVideoPage + 1)
				}
			}
		})
	})
}
