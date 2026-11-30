package ui

// 各页面：发现 / 搜索 / 我的歌单 / 歌单详情。
//
// 每个数据区块有自己的 generation；apply* 先比对代号，迟到的响应直接丢弃。
// 页面文案遵守三态纪律：空态写原因 + 下一步，错误只给简要原因。

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/api/playlistcard"
	"probe/api/rankcatalog"
	"probe/domain"
)

// ---------------- 发现 ----------------

func (s *Shell) loadRanks() {
	s.rankGen++
	gen := s.rankGen
	s.rankErr = ""
	if s.deps.Ranks == nil {
		s.rankState = stateUnavailable
		s.rankErr = "未接入榜单服务"
		return
	}
	s.rankState = stateLoading
	ranks := s.deps.Ranks
	go func() {
		data, err := ranks(context.Background())
		s.update(func() { s.applyRanks(gen, data, err) })
	}()
}

func (s *Shell) applyRanks(gen uint64, ranks []rankcatalog.Rank, err error) {
	if gen != s.rankGen {
		return
	}
	if err != nil {
		log.Printf("ui: 榜单加载失败: %v", err)
		s.rankState = stateError
		s.rankErr = briefReason(err)
		return
	}
	if len(ranks) == 0 {
		s.rankState = stateEmpty
		s.rankErr = ""
		return
	}
	s.ranks = ranks
	s.rankState = stateLoaded
}

func (s *Shell) loadDaily() {
	s.dailyGen++
	gen := s.dailyGen
	s.dailyErr = ""
	if !s.loggedIn {
		// 每日推荐需要登录；先给可执行的下一步，不拿预期中的认证错误恶心用户。
		s.dailyState = stateEmpty
		return
	}
	if s.deps.DailyRecommend == nil {
		s.dailyState = stateUnavailable
		s.dailyErr = "未接入每日推荐服务"
		return
	}
	s.dailyState = stateLoading
	daily := s.deps.DailyRecommend
	go func() {
		songs, err := daily(context.Background())
		s.update(func() { s.applyDaily(gen, songs, err) })
	}()
}

func (s *Shell) applyDaily(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.dailyGen {
		return
	}
	if err != nil {
		log.Printf("ui: 每日推荐加载失败: %v", err)
		s.dailyState = stateError
		s.dailyErr = briefReason(err)
		return
	}
	if len(songs) == 0 {
		s.dailyState = stateEmpty
		s.dailyErr = ""
		return
	}
	s.daily = mapRows(songs)
	s.dailyState = stateLoaded
}

func (s *Shell) loadTopPlaylists() {
	s.topGen++
	gen := s.topGen
	s.topErr = ""
	if s.deps.TopPlaylists == nil {
		s.topState = stateUnavailable
		s.topErr = "未接入推荐歌单服务"
		return
	}
	s.topState = stateLoading
	top := s.deps.TopPlaylists
	go func() {
		cards, err := top(context.Background())
		s.update(func() { s.applyTopPlaylists(gen, cards, err) })
	}()
}

func (s *Shell) applyTopPlaylists(gen uint64, cards []playlistcard.PlaylistCard, err error) {
	if gen != s.topGen {
		return
	}
	if err != nil {
		log.Printf("ui: 推荐歌单加载失败: %v", err)
		s.topState = stateError
		s.topErr = briefReason(err)
		return
	}
	if len(cards) == 0 {
		s.topState = stateEmpty
		s.topErr = ""
		return
	}
	s.topCards = cards
	s.topState = stateLoaded
	s.topPick = -1
	s.topGrid = ui.GridState{}
}

func (s *Shell) discoveryPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(12).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, "发现").FontSize(22).Bold()
			ui.Spacer(c).Grow(1)
			if ui.Button(c, "刷新").Clicked() {
				s.reloadDiscovery()
			}
		})
		ui.Scroll(c).Fill().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(18).Children(func() {
				s.ranksSection(c, t)
				s.newSongsSection(c, t)
				s.newAlbumsSection(c, t)
				s.dailySection(c, t)
				s.topPlaylistsSection(c, t)
			})
		})
	})
}

func (s *Shell) ranksSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "排行榜").FontSize(15).Bold()
		if msg, show := stateMessage(s.rankState, s.rankErr, "榜单列表为空：服务端没有返回榜单。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(12)
			return
		}
		ui.ScrollHorizontal(c).FillWidth().Height(96).Gap(8).Children(func() {
			for _, rank := range s.ranks {
				freq := rank.UpdateFrequency
				if freq == "" {
					freq = "更新频率未知"
				}
				ui.Column(c).Width(200).Height(92).Padding(10).Gap(4).
					Background(t.Surface).Radius(t.Radius).
					OnClick(func() {
						s.openRank(rank)
					}).Children(func() {
					ui.Text(c, rank.Title).Bold().MaxLines(1)
					ui.Text(c, freq).TextColor(t.TextMuted).FontSize(11).MaxLines(1)
					ui.Text(c, rank.Description).TextColor(t.TextMuted).FontSize(11).MaxLines(2)
				})
			}
		})
	})
}

func (s *Shell) dailySection(c *ui.Context, t *ui.Theme) {
	empty := "今天没有每日推荐：可点「刷新」重试，或稍后再看"
	if !s.loggedIn {
		empty = "每日推荐需要登录酷狗账号：点左下角「扫码登录」后即可查看"
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "每日推荐").FontSize(15).Bold()
		if msg, show := stateMessage(s.dailyState, s.dailyErr, empty); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(12)
			return
		}
		playingID := s.currentSongID()
		for i, row := range s.daily {
			idx := i
			// 与「新歌」区块同一纪律：不在 ui.List 里，RowClicked 永不触发，
			// 整行用 OnClick（LESSON §五）。
			ui.Row(c).FillWidth().Background(rowBackground(t, row.Song.ID == playingID)).
				Radius(t.Radius).OnClick(func() {
				s.playRows(s.daily, idx)
			}).Children(func() {
				line := fmt.Sprintf("%d. %s  ·  %s", i+1, row.Title, row.Artists)
				if row.Duration != "" {
					line += "  ·  " + row.Duration
				}
				ui.Text(c, line).FillWidth().Padding(6, 8)
			})
		}
	})
}

func (s *Shell) topPlaylistsSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "推荐歌单").FontSize(15).Bold()
		if msg, show := stateMessage(s.topState, s.topErr, "推荐歌单为空：服务端没有返回歌单。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(12)
			return
		}
		s.topGrid.Selected = &s.topPick
		grid := ui.GridView(c, &s.topGrid, len(s.topCards), 150, 196, func(i int) {
			card := s.topCards[i]
			ui.Column(c).FillWidth().Gap(4).Padding(6).Background(t.Surface).
				Radius(t.Radius).Children(func() {
				s.coverElem(c, card.CoverURL, 138, 138)
				ui.Text(c, card.Title).Bold().MaxLines(1)
				meta := card.Creator
				if card.SongCount != nil {
					if meta != "" {
						meta += " · "
					}
					meta += fmt.Sprintf("%d 首", *card.SongCount)
				}
				if meta == "" {
					meta = "歌单"
				}
				ui.Text(c, meta).TextColor(t.TextMuted).FontSize(11).MaxLines(1)
			})
		}).FillWidth().Height(420)
		if grid.Changed() && s.topPick >= 0 && s.topPick < len(s.topCards) {
			s.openTopPlaylist(s.topCards[s.topPick])
		}
	})
}

// ---------------- 新歌 / 新碟 ----------------

// NewAlbumRegionRow 是新碟区块的界面 view model：一个地区分组。
// 服务层用 chn/eur/jpn/kor 作 key，中文文案留在界面层。
type NewAlbumRegionRow struct {
	Key   string
	Cards []NewAlbumCardRow
}

// NewAlbumCardRow 是一张新碟卡片。AlbumID 已解析成数字，0 表示不可点
// （服务端给了空/非数字 ID，点进去必然失败）。
type NewAlbumCardRow struct {
	AlbumID     uint64
	Title       string
	Creator     string
	CoverURL    string
	SongCount   *uint64
	PublishedAt string
}

func (s *Shell) loadNewSongs() {
	s.newSongGen++
	gen := s.newSongGen
	s.newSongErr = ""
	if s.deps.TopNewSongs == nil {
		s.newSongState = stateUnavailable
		s.newSongErr = "未接入新歌服务"
		return
	}
	s.newSongState = stateLoading
	fetch := s.deps.TopNewSongs
	go func() {
		songs, err := fetch(context.Background())
		s.update(func() { s.applyNewSongs(gen, songs, err) })
	}()
}

func (s *Shell) applyNewSongs(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.newSongGen {
		return
	}
	if err != nil {
		log.Printf("ui: 新歌加载失败: %v", err)
		s.newSongState = stateError
		s.newSongErr = briefReason(err)
		return
	}
	if len(songs) == 0 {
		s.newSongState = stateEmpty
		s.newSongErr = ""
		return
	}
	s.newSongs = mapRows(songs)
	s.newSongState = stateLoaded
}

func (s *Shell) loadNewAlbums() {
	s.newAlbumGen++
	gen := s.newAlbumGen
	s.newAlbumErr = ""
	if s.deps.TopNewAlbums == nil {
		s.newAlbumState = stateUnavailable
		s.newAlbumErr = "未接入新碟服务"
		return
	}
	s.newAlbumState = stateLoading
	fetch := s.deps.TopNewAlbums
	go func() {
		regions, err := fetch(context.Background())
		s.update(func() { s.applyNewAlbums(gen, regions, err) })
	}()
}

func (s *Shell) applyNewAlbums(gen uint64, regions []NewAlbumRegionRow, err error) {
	if gen != s.newAlbumGen {
		return
	}
	if err != nil {
		log.Printf("ui: 新碟加载失败: %v", err)
		s.newAlbumState = stateError
		s.newAlbumErr = briefReason(err)
		return
	}
	if len(regions) == 0 {
		s.newAlbumState = stateEmpty
		s.newAlbumErr = ""
		return
	}
	s.newAlbumRegions = regions
	s.newAlbumState = stateLoaded
	s.newAlbumPick = -1
	s.newAlbumGrid = ui.GridState{}
}

// newAlbumVisibleCards 返回当前地区选择下的卡片：0 = 全部（按 chn/eur/jpn/kor
// 顺序拼接），其余下标对应单个地区（上游 ExploreService.cpp:352-355 的
// projectAlbums 同一口径）。
func (s *Shell) newAlbumVisibleCards() []NewAlbumCardRow {
	if s.newAlbumRegion <= 0 {
		out := make([]NewAlbumCardRow, 0)
		for _, region := range s.newAlbumRegions {
			out = append(out, region.Cards...)
		}
		return out
	}
	idx := s.newAlbumRegion - 1
	if idx >= len(s.newAlbumRegions) {
		return nil
	}
	return s.newAlbumRegions[idx].Cards
}

// newAlbumRegionLabel 返回地区名；未知 key 原样显示，不吞掉服务端新地区。
func newAlbumRegionLabel(key string) string {
	switch key {
	case "chn":
		return "华语"
	case "eur":
		return "欧美"
	case "jpn":
		return "日本"
	case "kor":
		return "韩国"
	default:
		return key
	}
}

// newAlbumRegionLabels 按服务端返回的地区顺序生成选择器文案，首项固定是
// 「全部」；未知地区原样显示，不因为不认识就把它藏起来。
func (s *Shell) newAlbumRegionLabels() []string {
	labels := make([]string, 0, len(s.newAlbumRegions)+1)
	labels = append(labels, "全部")
	for _, region := range s.newAlbumRegions {
		labels = append(labels, newAlbumRegionLabel(region.Key))
	}
	return labels
}

func (s *Shell) newSongsSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, "新歌").FontSize(15).Bold()
		if msg, show := stateMessage(s.newSongState, s.newSongErr,
			"新歌列表为空：服务端没有返回新歌。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(12)
			return
		}
		// 发现页区块不在 ui.List 里，RowClicked 永远不触发（LESSON §五），
		// 所以整行用 OnClick 挂点击。
		playingID := s.currentSongID()
		for i, row := range s.newSongs {
			idx := i
			ui.Row(c).FillWidth().Background(rowBackground(t, row.Song.ID == playingID)).
				Radius(t.Radius).OnClick(func() {
				s.playRows(s.newSongs, idx)
			}).Children(func() {
				line := fmt.Sprintf("%d. %s  ·  %s", i+1, row.Title, row.Artists)
				if row.Duration != "" {
					line += "  ·  " + row.Duration
				}
				ui.Text(c, line).FillWidth().Padding(6, 8)
			})
		}
	})
}

func (s *Shell) newAlbumsSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "新碟").FontSize(15).Bold()
		if msg, show := stateMessage(s.newAlbumState, s.newAlbumErr,
			"新碟列表为空：服务端没有返回新碟。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(12)
			return
		}
		// 地区选择：0 = 全部。选中项只在本地筛选，不重新请求
		// （端点一次返回四个地区，见 api/top_album/convert.go:11-40）。
		// 文案按服务端返回的地区顺序生成，未知地区原样显示。
		labels := s.newAlbumRegionLabels()
		if s.newAlbumRegion >= len(labels) {
			s.newAlbumRegion = 0
		}
		if ui.Segmented(c, &s.newAlbumRegion, labels...).Changed() {
			s.newAlbumPick = -1
			s.newAlbumGrid = ui.GridState{}
		}
		cards := s.newAlbumVisibleCards()
		if len(cards) == 0 {
			ui.Text(c, "这个地区暂时没有新碟：换个地区看看").TextColor(t.TextMuted).FontSize(12)
			return
		}
		s.newAlbumGrid.Selected = &s.newAlbumPick
		grid := ui.GridView(c, &s.newAlbumGrid, len(cards), 150, 196, func(i int) {
			card := cards[i]
			ui.Column(c).FillWidth().Gap(4).Padding(6).Background(t.Surface).
				Radius(t.Radius).Children(func() {
				s.coverElem(c, card.CoverURL, 138, 138)
				title := card.Title
				if title == "" {
					title = "未知专辑"
				}
				ui.Text(c, title).Bold().MaxLines(1)
				meta := card.Creator
				if card.SongCount != nil {
					if meta != "" {
						meta += " · "
					}
					meta += fmt.Sprintf("%d 首", *card.SongCount)
				}
				if meta == "" {
					meta = "专辑"
				}
				ui.Text(c, meta).TextColor(t.TextMuted).FontSize(11).MaxLines(1)
			})
		}).FillWidth().Height(420)
		if grid.Changed() && s.newAlbumPick >= 0 && s.newAlbumPick < len(cards) {
			s.openNewAlbum(cards[s.newAlbumPick])
		}
	})
}

// openNewAlbum 从新碟卡进入专辑详情页。AlbumID 无效时只提示，不切页
// （与 openRank/openTopPlaylist 同一纪律）。
func (s *Shell) openNewAlbum(card NewAlbumCardRow) {
	if card.AlbumID == 0 {
		s.notice = "这张专辑没有可用的 ID：换一张，或点「刷新」重试"
		return
	}
	s.openAlbum(card.AlbumID, card.Title)
}

// ---------------- 搜索 ----------------

func (s *Shell) doSearch() {
	keyword := strings.TrimSpace(s.query)
	if keyword == "" {
		s.searchGen++ // 作废在途搜索
		s.searchState = stateIdle
		s.searchStatus = "请输入歌名再搜索"
		s.results = nil
		s.searchCommitted = false
		return
	}
	gen := s.beginSearch(keyword)
	if s.deps.Search == nil {
		s.applySearch(gen, nil, fmt.Errorf("未接入搜索服务"))
		return
	}
	search := s.deps.Search
	go func() {
		songs, err := search(context.Background(), keyword)
		s.update(func() { s.applySearch(gen, songs, err) })
	}()
}

// beginSearch 立即进入加载态并返回请求代号；测试直接调用它。
func (s *Shell) beginSearch(keyword string) uint64 {
	s.searchGen++
	s.searchKeyword = keyword
	s.searchState = stateLoading
	s.searchStatus = "搜索中…"
	s.results = nil
	s.searchList = ui.ListState{}
	// 提交后收起联想区；同时作废在途联想，迟到的联想词不再显示。
	// suggestInput 一并对齐，避免下一帧把「刚提交的关键词」当成新输入重新防抖。
	s.searchCommitted = true
	s.suggestInput = keyword
	s.suggestGen++
	s.suggestPending = ""
	s.suggestWords = nil
	s.suggestState = stateIdle
	return s.searchGen
}

func (s *Shell) applySearch(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.searchGen {
		return
	}
	if err != nil {
		log.Printf("ui: 搜索失败: %v", err)
		s.searchState = stateError
		s.searchStatus = "搜索失败：" + briefReason(err) + "。请检查网络后重试"
		return
	}
	// 搜索成功即写历史（空结果也算成功）：去重、最新在前、上限由 store 统一。
	s.recordSearch(s.searchKeyword)
	if len(songs) == 0 {
		s.searchState = stateEmpty
		s.searchStatus = fmt.Sprintf("没找到《%s》：换个关键词，或检查网络后重试", s.searchKeyword)
		return
	}
	s.results = mapRows(songs)
	s.searchState = stateLoaded
	s.searchStatus = fmt.Sprintf("找到 %d 首，点一行播放", len(s.results))
}

func (s *Shell) searchPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Text(c, "搜索").FontSize(22).Bold()
		ui.Row(c).Gap(8).Children(func() {
			input := ui.TextInput(c, &s.query).Placeholder("输入歌名").
				Label("搜索关键词").Width(320)
			if input.Submitted() || ui.PrimaryButton(c, "搜索歌曲").Clicked() {
				s.doSearch()
			}
		})
		// 输入框已在上面写回 s.query：这里比对才能看到本帧的最新值。
		s.syncSuggestions(c)
		if s.searchStatus != "" {
			ui.Text(c, s.searchStatus).TextColor(t.TextMuted).FontSize(12).Wrap()
		}
		// 热搜 / 历史 / 联想三选一；三者都不碰曲目列表。
		s.searchTopBlocks(c, t)
		if s.searchState != stateLoaded {
			return
		}
		s.searchRows(c, t)
	})
}

// searchRows 渲染搜索结果：整行点击播放，行内的歌手名/专辑名单独可点，
// 分别进入歌手详情与专辑详情。其余曲目列表仍走 trackRows（整行一个标签）。
//
// 点击归属依赖 MyGo 的命中链（LESSON.md §五）：行容器只挂 RowClicked，
// 可点的名字用独立 Text + Clicked；点击可点名字时容器不再收到行点击，
// 所以「点名字进详情、点别处播放」不会同时触发。
func (s *Shell) searchRows(c *ui.Context, t *ui.Theme) {
	playingID := s.currentSongID()
	ui.List(c, &s.searchList, len(s.results), func(i int) {
		row := s.results[i]
		idx := i
		body := ui.Row(c).FillWidth().Gap(2).Padding(6, 8).
			Background(rowBackground(t, row.Song.ID == playingID)).Radius(t.Radius)
		body.Children(func() {
			ui.Text(c, row.Title).MaxLines(1)
			ui.Text(c, "  ·  ").TextColor(t.TextMuted)
			s.searchArtistLinks(c, t, row)
			if row.Album != "" {
				ui.Text(c, "  ·  ").TextColor(t.TextMuted)
				s.searchAlbumLink(c, t, row)
			}
			if row.Duration != "" {
				ui.Text(c, "  ·  "+row.Duration).TextColor(t.TextMuted)
			}
		})
		if body.RowClicked() {
			s.playRows(s.results, idx)
		}
	}).Grow(1)
}

// searchArtistLinks 渲染行内歌手名；有 ID 的可点，没有的保持纯文本。
func (s *Shell) searchArtistLinks(c *ui.Context, t *ui.Theme, row SearchRow) {
	artists := row.Song.Artists
	if len(artists) == 0 {
		ui.Text(c, "未知歌手").TextColor(t.TextMuted)
		return
	}
	for i, a := range artists {
		if i > 0 {
			ui.Text(c, "、").TextColor(t.TextMuted)
		}
		name := a.Name
		if name == "" {
			name = "未知歌手"
		}
		el := ui.Text(c, name)
		if a.ID != nil && *a.ID != 0 {
			el.TextColor(t.Accent)
			id := *a.ID
			if el.Clicked() {
				s.openArtist(id, name)
			}
		} else {
			el.TextColor(t.TextMuted)
		}
	}
}

// searchAlbumLink 渲染行内专辑名；AlbumID 可解析且非 0 时可点。
func (s *Shell) searchAlbumLink(c *ui.Context, t *ui.Theme, row SearchRow) {
	albumID, ok := parseAlbumID(row.Song.AlbumID)
	el := ui.Text(c, row.Album)
	if !ok {
		el.TextColor(t.TextMuted)
		return
	}
	el.TextColor(t.Accent)
	if el.Clicked() {
		s.openAlbum(albumID, row.Album)
	}
}

// ---------------- 我的歌单 ----------------

func (s *Shell) loadLibrary() {
	s.libraryGen++
	gen := s.libraryGen
	s.libraryErr = ""
	if s.deps.MyPlaylists == nil {
		s.libraryState = stateUnavailable
		s.libraryErr = "未接入歌单服务"
		return
	}
	s.libraryState = stateLoading
	mine := s.deps.MyPlaylists
	go func() {
		rows, err := mine(context.Background())
		s.update(func() { s.applyLibrary(gen, rows, err) })
	}()
}

func (s *Shell) applyLibrary(gen uint64, rows []PlaylistRow, err error) {
	if gen != s.libraryGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌单加载失败: %v", err)
		s.libraryState = stateError
		s.libraryErr = briefReason(err)
		return
	}
	if len(rows) == 0 {
		s.libraryState = stateEmpty
		s.libraryErr = ""
		return
	}
	// 自建歌单优先显示，收藏歌单列在后面并标注；同组内保持服务端顺序。
	rows = append([]PlaylistRow(nil), rows...)
	sort.SliceStable(rows, func(i, j int) bool {
		return !rows[i].Collected() && rows[j].Collected()
	})
	s.playlists = rows
	s.libraryState = stateLoaded
	s.libraryList = ui.ListState{}
}

func (s *Shell) libraryPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, "我的歌单").FontSize(22).Bold()
			ui.Spacer(c).Grow(1)
			if s.loggedIn {
				if ui.Button(c, "刷新").Clicked() {
					s.loadLibrary()
				}
			}
		})

		if !s.loggedIn {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, "未登录：歌单需要酷狗账号。扫码登录后这里会列出你的自建与收藏歌单。").
					TextColor(t.TextMuted).FontSize(12).Wrap()
				if ui.PrimaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}

		if msg, show := stateMessage(s.libraryState, s.libraryErr, "账号下没有歌单：可在酷狗 App 创建或收藏歌单，然后点「刷新」"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(12).Wrap()
			return
		}

		rows := s.playlists
		ui.List(c, &s.libraryList, len(rows), func(i int) {
			row := rows[i]
			idx := i
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				s.coverElem(c, row.CoverURL, 40, 40)
				kind := "自建"
				if row.Collected() {
					kind = "收藏"
				}
				line := fmt.Sprintf("%s  ·  %s  ·  %d 首", row.Title, kind, row.SongCount)
				if ui.Text(c, line).FillWidth().Padding(6, 8).RowClicked() {
					s.openPlaylist(rows[idx])
				}
			})
		}).Grow(1)
	})
}

// trackRows 渲染一组曲目并处理点播。歌单详情、发现页曲目详情、搜索结果共用
// 同一份行渲染与播放路径（s.playRows），避免三处复制。
// numbered 为 true 时行首带序号（歌单/榜单类列表）。
func (s *Shell) trackRows(c *ui.Context, t *ui.Theme, list *ui.ListState, rows []SearchRow, numbered bool) {
	playingID := s.currentSongID()
	ui.List(c, list, len(rows), func(i int) {
		row := rows[i]
		idx := i
		ui.Row(c).FillWidth().Background(rowBackground(t, row.Song.ID == playingID)).
			Radius(t.Radius).Children(func() {
			line := fmt.Sprintf("%s  ·  %s", row.Title, row.Artists)
			if numbered {
				line = fmt.Sprintf("%d. %s  ·  %s", i+1, row.Title, row.Artists)
			}
			if row.Album != "" {
				line += "  ·  " + row.Album
			}
			if row.Duration != "" {
				line += "  ·  " + row.Duration
			}
			if row.Trailing != "" {
				line += "  ·  " + row.Trailing
			}
			if ui.Text(c, line).FillWidth().Padding(6, 8).RowClicked() {
				s.playRows(rows, idx)
			}
		})
	}).Grow(1)
}

// ---------------- 发现页曲目详情（榜单 / 推荐歌单）----------------

// beginTracks 切到曲目详情页并进入加载态，返回请求代号；测试直接调用它。
func (s *Shell) beginTracks(kind, title, subtitle string) uint64 {
	s.tracksKind = kind
	s.tracksTitle = title
	s.tracksSubtitle = subtitle
	s.tracksRows = nil
	s.tracksState = stateLoading
	s.tracksErr = ""
	s.tracksList = ui.ListState{}
	s.tracksGen++
	s.tracksBack = pageDiscover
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

	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			if ui.Button(c, "返回发现").Clicked() {
				s.navigate(s.tracksBack)
			}
			ui.Column(c).Gap(4).Grow(1).Children(func() {
				ui.Text(c, title).FontSize(20).Bold().MaxLines(1)
				ui.Text(c, count).TextColor(t.TextMuted).FontSize(12)
			})
			if s.tracksState == stateLoaded {
				if ui.PrimaryButton(c, "播放全部").Clicked() {
					s.playRows(s.tracksRows, 0)
				}
			}
		})
		ui.Divider(c)

		switch s.tracksState {
		case stateLoading:
			ui.Text(c, "曲目加载中…").TextColor(t.TextMuted).FontSize(12)
			return
		case stateError:
			ui.Text(c, "曲目加载失败："+s.tracksErr+"。可返回发现页重进，或检查网络").
				TextColor(t.TextMuted).FontSize(12).Wrap()
			return
		case stateEmpty:
			ui.Text(c, "这个"+s.tracksKind+"没有曲目：可以返回换一个，或稍后再看").
				TextColor(t.TextMuted).FontSize(12).Wrap()
			return
		case stateUnavailable:
			ui.Text(c, "未接入曲目服务").TextColor(t.TextMuted).FontSize(12)
			return
		}
		if s.tracksState != stateLoaded {
			return
		}
		s.trackRows(c, t, &s.tracksList, s.tracksRows, true)
	})
}

// ---------------- 歌单详情 ----------------

// beginPlaylist 切到详情页并进入加载态，返回请求代号；测试直接调用它。
func (s *Shell) beginPlaylist(row PlaylistRow) uint64 {
	s.detailRow = row
	s.detailTracks = nil
	s.detailState = stateLoading
	s.detailErr = ""
	s.detailList = ui.ListState{}
	s.detailGen++
	s.page = pagePlaylist
	return s.detailGen
}

func (s *Shell) openPlaylist(row PlaylistRow) {
	gen := s.beginPlaylist(row)
	if s.deps.PlaylistTracks == nil {
		s.applyPlaylist(gen, nil, fmt.Errorf("未接入歌单曲目服务"))
		return
	}
	tracks := s.deps.PlaylistTracks
	go func() {
		songs, err := tracks(context.Background(), row.CloudListID)
		s.update(func() { s.applyPlaylist(gen, songs, err) })
	}()
}

func (s *Shell) applyPlaylist(gen uint64, songs []domain.SearchSong, err error) {
	if gen != s.detailGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌单曲目加载失败: %v", err)
		s.detailState = stateError
		s.detailErr = briefReason(err)
		return
	}
	if len(songs) == 0 {
		s.detailState = stateEmpty
		s.detailErr = ""
		return
	}
	s.detailTracks = mapRows(songs)
	s.detailState = stateLoaded
	s.detailList = ui.ListState{}
}

func (s *Shell) playlistPage(c *ui.Context) {
	t := c.Theme()
	row := s.detailRow
	kind := "自建歌单"
	if row.Collected() {
		kind = "收藏歌单"
	}
	count := row.SongCount
	if s.detailState == stateLoaded {
		count = len(s.detailTracks)
	}

	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			if ui.Button(c, "返回我的歌单").Clicked() {
				s.navigate(pageLibrary)
			}
			s.coverElem(c, row.CoverURL, 72, 72)
			ui.Column(c).Gap(4).Grow(1).Children(func() {
				title := row.Title
				if title == "" {
					title = "歌单"
				}
				ui.Text(c, title).FontSize(20).Bold().MaxLines(1)
				ui.Text(c, fmt.Sprintf("%s · %d 首", kind, count)).
					TextColor(t.TextMuted).FontSize(12)
			})
			if s.detailState == stateLoaded {
				if ui.PrimaryButton(c, "播放全部").Clicked() {
					s.playRows(s.detailTracks, 0)
				}
			}
		})
		ui.Divider(c)

		switch s.detailState {
		case stateLoading:
			ui.Text(c, "曲目加载中…").TextColor(t.TextMuted).FontSize(12)
			return
		case stateError:
			ui.Text(c, "曲目加载失败："+s.detailErr+"。可返回后重进，或检查网络").
				TextColor(t.TextMuted).FontSize(12).Wrap()
			return
		case stateEmpty:
			msg := "这个歌单没有曲目：可以返回换一个歌单。"
			if row.Collected() {
				msg = "收藏歌单没有返回曲目：服务端对该类歌单只返回 0 首（已知行为）。请换一个自建歌单。"
			}
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(12).Wrap()
			return
		case stateUnavailable:
			ui.Text(c, "未接入歌单曲目服务").TextColor(t.TextMuted).FontSize(12)
			return
		}
		if s.detailState != stateLoaded {
			return
		}
		s.trackRows(c, t, &s.detailList, s.detailTracks, true)
	})
}
