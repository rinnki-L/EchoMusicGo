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
	"strconv"
	"strings"
	"time"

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
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "发现", s.discoverySubtitle(), func() {
			if iconButton(c, iconRefresh, "刷新", "刷新发现页").Clicked() {
				s.reloadDiscovery()
			}
		})
		// 区块间距对齐上游 HomePage.qml/ExplorePage.qml 的 spacing:32。
		// 顺序按上游分组：先「歌曲推荐」（每日/为你/风格），再 Explore 的
		// 推荐歌单 → 编辑精选 → 新碟，最后补 新歌 / 排行榜。
		pageScroll(c, 24, func() {
			// Cloudy 首页的日历式问候（时段 + 昵称 + 日期），再进入各区块。
			s.discoveryGreeting(c)
			s.dailySection(c, t)
			s.homeSection(c, t)
			s.styleSection(c, t)
			s.topPlaylistsSection(c, t)
			s.editorSection(c, t)
			s.newAlbumsSection(c, t)
			s.newSongsSection(c, t)
			s.ranksSection(c, t)
		})
	})
}

// discoverySubtitle 对齐上游 HomePage.qml:142 的
// `greeting + "，发现下一首心动好歌"`；Go 版没有时段问候，用登录昵称。
func (s *Shell) discoverySubtitle() string {
	if s.loggedIn {
		if name := strings.TrimSpace(s.nickname); name != "" {
			return name + "，发现下一首心动好歌"
		}
	}
	return "发现下一首心动好歌"
}

func (s *Shell) ranksSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "排行榜")
		if msg, show := stateMessage(s.rankState, s.rankErr, "榜单列表为空：服务端没有返回榜单。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		// 榜单卡与其它区块同一形态：封面 + 两行标题 + 副文本（更新频率），
		// 榜单简介放进 tooltip，不挤占卡面（上游把简介放在榜单详情页）。
		horizontalCards(c, len(s.ranks), 150, func(i int) {
			rank := s.ranks[i]
			freq := rank.UpdateFrequency
			if freq == "" {
				freq = "更新频率未知"
			}
			s.contentCard(c, t, ContentCard{
				Title:    rank.Title,
				Subtitle: freq,
				Hint:     rank.Description,
				CoverURL: rank.CoverURL,
				Width:    150,
				Cover:    CoverCard,
				OnClick: func() {
					s.openRank(rank)
				},
			})
		})
	})
}

func (s *Shell) dailySection(c *ui.Context, t *ui.Theme) {
	empty := "今天没有每日推荐：可点「刷新」重试，或稍后再看"
	if !s.loggedIn {
		empty = "每日推荐需要登录酷狗账号：点左下角「扫码登录」后即可查看"
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "每日推荐")
		if msg, show := stateMessage(s.dailyState, s.dailyErr, empty); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		// Cloudy 首页的日历式头条卡：当日封面氛围 + 大号日期 + 一首歌。
		s.dailyFeatureCard(c, t)
		playingID := s.currentSongID()
		for i, row := range s.daily {
			idx := i
			// 不在 ui.List 里：整行用 OnClick，避免 RowClicked 永假（LESSON §五）。
			s.songRow(c, t, row, idx, true, row.Song.ID == playingID, func() {
				s.playRows(s.daily, idx)
			})
		}
	})
}

// dailyFeatureCard 是 Cloudy 每日推荐卡（ui_daily.go:dailyCard）：当日封面
// 铺满卡片 + 暗色渐层 + 大号日期，右侧一张唱片，点整卡播放当日推荐。
// 不做 Cloudy 的翻页叠层/液体动效（依赖 backdrop 位图与 shader），但封面
// 与唱片是它最显眼的两件，这里按真实 Kugou 封面做出来。
func (s *Shell) dailyFeatureCard(c *ui.Context, t *ui.Theme) {
	if len(s.daily) == 0 {
		return
	}
	now := time.Now()
	row := s.daily[0]
	white := ui.Hex("#ffffff")
	base := t.Accent
	if s.covers != nil {
		if accent, ok := s.covers.accent(row.Song.CoverURL); ok {
			base = accent
		}
	}
	card := ui.ButtonBase(c.Key("daily-feature")).FillWidth().Height(196).
		Radius(PaneRadius).Label("每日推荐").TextColor(white).Clip()
	card.Shadow(0, 12, 30, -12, s.pal.cardShade)
	card = card.Background(base.Mix(ui.Hex("#000000"), 0.45))
	if card.Hovered() {
		card = card.Background(base.Mix(ui.Hex("#000000"), 0.35))
	}
	card.Children(func() {
		// 封面铺满：用真实 Kugou 封面代替 Cloudy 的模糊 backdrop；
		// 上面再压一层渐层保证白字可读。
		if s.covers != nil {
			if bm := s.covers.get(row.Song.CoverURL); bm != nil {
				ui.Image(c, bm).Absolute().Left(0).Top(0).Right(0).Bottom(0).
					Fit(ui.Cover).Radius(PaneRadius).Opacity(0.78)
			} else if row.Song.CoverURL != "" {
				s.covers.request(row.Song.CoverURL)
			}
		}
		ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(PaneRadius).
			LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.05), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0.30), At: 0.38},
				{Color: ui.RGBA(0, 0, 0, 0.72), At: 1},
			}})
		// 唱片：封面中心伸出的圆片 + 中心孔，Cloudy dailyCard 的视觉锚点。
		disc := ui.Box(c).Absolute().Right(90).Top(-44).Size(240, 240).
			Radius(999).Background(ui.Hex("#111114")).
			Border(1, white.Alpha(0.16))
		disc.Children(func() {
			ui.Box(c).Absolute().Left(74).Top(74).Size(92, 92).Radius(999).
				Background(base.Mix(ui.Hex("#000000"), 0.25))
			ui.Box(c).Absolute().Left(112).Top(112).Size(16, 16).Radius(999).
				Background(ui.Hex("#0b0b0d"))
		})
		ui.Column(c).Absolute().Left(PageInset - 12).Bottom(24).Gap(2).Children(func() {
			ui.Textf(c, "%d", now.Day()).FontSize(58).FontWeight(300).
				LetterSpacing(-1.5).LineHeight(1).TextColor(white)
			ui.Textf(c, "%d月 · %s", int(now.Month()),
				[...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[int(now.Weekday())]).
				FontSize(12).FontWeight(600).TextColor(white.Alpha(0.85))
		})
		ui.Column(c).Absolute().Right(PageInset - 12).Bottom(30).
			AlignItems(ui.End).Gap(6).MaxWidth(260).Children(func() {
			ui.Text(c, row.Title).FontSize(19).FontWeight(700).TextColor(white).MaxLines(2)
			ui.Text(c, row.Artists).FontSize(12.5).TextColor(white.Alpha(0.8)).MaxLines(1)
			ui.Text(c, "点此播放今日推荐").FontSize(11.5).TextColor(white.Alpha(0.7))
		})
	})
	if card.Clicked() {
		s.playRows(s.daily, 0)
	}
}

func (s *Shell) topPlaylistsSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "推荐歌单")
		if msg, show := stateMessage(s.topState, s.topErr, "推荐歌单为空：服务端没有返回歌单。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		s.topGrid.Selected = &s.topPick
		grid := ui.GridView(c, &s.topGrid, len(s.topCards), 150,
			contentCardHeight(150, CoverCard), func(i int) {
				card := s.topCards[i]
				idx := i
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
				s.contentCard(c, t, ContentCard{
					Title:    card.Title,
					Subtitle: meta,
					CoverURL: card.CoverURL,
					Width:    150,
					Cover:    CoverCard,
					Selected: idx == s.topPick,
				})
			}).FillWidth().Height(440)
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
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "新歌")
		if msg, show := stateMessage(s.newSongState, s.newSongErr,
			"新歌列表为空：服务端没有返回新歌。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		// 新歌改成与其它区块同形的卡片带：封面 + 歌名 + 歌手。
		// 区块不在 ui.List 里，整卡用 OnClick（LESSON §五）。
		horizontalCards(c, len(s.newSongs), 150, func(i int) {
			idx := i
			s.songCard(c, t, s.newSongs[i], 150, func() {
				s.playRows(s.newSongs, idx)
			})
		})
	})
}

func (s *Shell) newAlbumsSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "新碟")
		if msg, show := stateMessage(s.newAlbumState, s.newAlbumErr,
			"新碟列表为空：服务端没有返回新碟。可点「刷新」重试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		// 地区选择：0 = 全部。选中项只在本地筛选，不重新请求
		// （端点一次返回四个地区，见 api/top_album/convert.go:11-40）。
		// 文案按服务端返回的地区顺序生成，未知地区原样显示。
		labels := s.newAlbumRegionLabels()
		if s.newAlbumRegion >= len(labels) {
			s.newAlbumRegion = 0
		}
		if cloudySegmented(c, &s.newAlbumRegion, labels...) {
			s.newAlbumPick = -1
			s.newAlbumGrid = ui.GridState{}
		}
		cards := s.newAlbumVisibleCards()
		if len(cards) == 0 {
			ui.Text(c, "这个地区暂时没有新碟：换个地区看看").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		s.newAlbumGrid.Selected = &s.newAlbumPick
		grid := ui.GridView(c, &s.newAlbumGrid, len(cards), 150,
			contentCardHeight(150, CoverCard), func(i int) {
				card := cards[i]
				idx := i
				title := card.Title
				if title == "" {
					title = "未知专辑"
				}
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
				s.contentCard(c, t, ContentCard{
					Title:    title,
					Subtitle: meta,
					CoverURL: card.CoverURL,
					Width:    150,
					Cover:    CoverCard,
					Selected: idx == s.newAlbumPick,
				})
			}).FillWidth().Height(440)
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

// searchPageSize 是搜索结果每页条数（对齐上游默认分页；与服务层 SearchFunc 一致）。
const searchPageSize = 30

func (s *Shell) doSearch() {
	keyword := strings.TrimSpace(s.query)
	if keyword == "" {
		s.searchGen++ // 作废在途搜索
		s.searchState = stateIdle
		s.searchStatus = "请输入歌名再搜索"
		s.results = nil
		s.searchCommitted = false
		s.searchHasMore = false
		return
	}
	gen := s.beginSearch(keyword)
	// 优先走分页搜索；旧的单页 Search 仅作回退（测试与未接线时）。
	if s.deps.SearchPage != nil {
		fetch := s.deps.SearchPage
		go func() {
			songs, hasMore, err := fetch(context.Background(), keyword, 1, searchPageSize)
			s.update(func() { s.applySearchPage(gen, songs, hasMore, err) })
		}()
		return
	}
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
	// 新搜索：清空分页，作废在途「加载更多」响应。
	s.searchPageNum = 0
	s.searchHasMore = false
	s.searchLoadingMore = false
	s.searchMoreGen++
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
	s.searchPageNum = 1
	s.searchState = stateLoaded
	s.searchStatus = fmt.Sprintf("找到 %d 首，点一行播放", len(s.results))
}

// applySearchPage 处理分页搜索的首屏结果（page 1）。
func (s *Shell) applySearchPage(gen uint64, songs []domain.SearchSong, hasMore bool, err error) {
	if gen != s.searchGen {
		return
	}
	if err != nil {
		log.Printf("ui: 搜索失败: %v", err)
		s.searchState = stateError
		s.searchStatus = "搜索失败：" + briefReason(err) + "。请检查网络后重试"
		return
	}
	s.recordSearch(s.searchKeyword)
	if len(songs) == 0 {
		s.searchState = stateEmpty
		s.searchStatus = fmt.Sprintf("没找到《%s》：换个关键词，或检查网络后重试", s.searchKeyword)
		s.searchHasMore = false
		return
	}
	s.results = mapRows(songs)
	s.searchPageNum = 1
	s.searchHasMore = hasMore
	s.searchState = stateLoaded
	s.searchStatus = fmt.Sprintf("找到 %d 首，点一行播放", len(s.results))
}

// loadMoreSearch 追加下一页搜索结果（仅 SearchPage 接入时可用）。
func (s *Shell) loadMoreSearch() {
	if s.deps.SearchPage == nil || !s.searchHasMore || s.searchLoadingMore {
		return
	}
	s.searchLoadingMore = true
	s.searchMoreGen++
	gen := s.searchMoreGen
	keyword := s.searchKeyword
	nextPage := s.searchPageNum + 1
	fetch := s.deps.SearchPage
	go func() {
		songs, hasMore, err := fetch(context.Background(), keyword, nextPage, searchPageSize)
		s.update(func() { s.applyMoreSearch(gen, nextPage, songs, hasMore, err) })
	}()
}

// applyMoreSearch 把下一页结果追加到现有列表；过期响应（用户已改搜索）丢弃。
func (s *Shell) applyMoreSearch(gen uint64, page uint32, songs []domain.SearchSong, hasMore bool, err error) {
	if gen != s.searchMoreGen {
		return
	}
	s.searchLoadingMore = false
	if err != nil {
		log.Printf("ui: 加载更多搜索结果失败: %v", err)
		// 保留已加载结果，只在状态行给一句原因，不冲掉整页。
		s.searchStatus = "加载更多失败：" + briefReason(err) + "。可重试或换个关键词"
		return
	}
	s.results = append(s.results, mapRows(songs)...)
	s.searchPageNum = page
	s.searchHasMore = hasMore
	s.searchStatus = fmt.Sprintf("找到 %d 首，点一行播放", len(s.results))
}

func (s *Shell) searchPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "搜索", "搜索歌曲、歌手与专辑")
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			placeholder := "输入歌名"
			// 服务端默认词兼作占位提示（搜什么会被推荐）；没有就退回通用文案。
			if strings.TrimSpace(s.searchDefaultMain) != "" {
				placeholder = s.searchDefaultMain
			}
			// Cloudy 的搜索框：圆角搜索字段 + 清除按钮，右侧胶囊执行搜索。
			input := ui.SearchField(c.Key("search-field"), &s.query).
				Placeholder(placeholder).Label("搜索关键词").Width(360)
			if input.Submitted() || primaryButton(c, "搜索歌曲").Clicked() {
				s.doSearch()
			}
			// 清除按钮：仅有输入时出现（对齐上游 SearchBox.qml 的「清除搜索」）。
			if strings.TrimSpace(s.query) != "" {
				if iconButton(c, iconClose, "清除", "清除搜索框").Clicked() {
					s.clearSearchQuery()
				}
			}
		})
		// 输入框已在上面写回 s.query：这里比对才能看到本帧的最新值。
		s.syncSuggestions(c)
		if s.searchStatus != "" {
			ui.Text(c, s.searchStatus).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		// 热搜 / 历史 / 联想三选一；三者都不碰曲目列表。
		s.searchTopBlocks(c, t)
		if s.searchState == stateLoaded && strings.TrimSpace(s.searchKeyword) != "" {
			// Cloudy 搜索结果头："关键词" 30/700 + 命中数（searchHeader）。
			cloudyHeading(c, "“"+s.searchKeyword+"”",
				fmt.Sprintf("搜索 · 找到 %d 首歌曲", len(s.results)))
		}
		if s.searchState == stateLoading {
			// 加载中给 Cloudy 扫光骨架占位，避免结果区一片空白。
			cloudySkeletonRows(c, pageShimmer(c), 6)
			return
		}
		if s.searchState != stateLoaded {
			return
		}
		if len(s.results) == 0 {
			cloudyEmpty(c, "没有找到相关结果")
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
		playing := row.Song.ID == playingID
		body := ui.Row(c).FillWidth().Gap(2).Padding(6, 8).Radius(ControlRadius)
		body = body.Background(rowHoverBackground(t, playing, body.Hovered()))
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
	// 分页：还有下一页时给 Cloudy 胶囊「加载更多」。
	if s.searchHasMore {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			label := "加载更多"
			if s.searchLoadingMore {
				label = "加载中…"
			}
			if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
				s.loadMoreSearch()
			}
		})
	}
}

// clearSearchQuery 清空搜索框并复位搜索/联想状态（清除按钮）。
func (s *Shell) clearSearchQuery() {
	s.query = ""
	s.suggestInput = ""
	s.suggestPending = ""
	s.suggestGen++
	s.suggestWords = nil
	s.suggestState = stateIdle
	s.suggestErr = ""
	s.searchGen++
	s.searchMoreGen++
	s.searchState = stateIdle
	s.searchStatus = "输入歌名，回车或点「搜索歌曲」开始"
	s.results = nil
	s.searchCommitted = false
	s.searchHasMore = false
	s.searchLoadingMore = false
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
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "我的歌单", "自建与收藏歌单", func() {
			if !s.loggedIn {
				return
			}
			if s.deps.CreatePlaylist != nil {
				if iconButton(c, iconPlus, "新建歌单", "新建歌单").Clicked() {
					s.beginCreatePlaylist()
				}
			}
			if s.deps.ImportPlaylist != nil {
				if iconButton(c, iconImport, "导入", "导入歌单").Clicked() {
					s.importDialogOpen = true
					s.refresh()
				}
			}
			if s.deps.SortLibrary != nil && len(s.playlists) > 1 {
				tip := "调整歌单顺序"
				if s.librarySortMode {
					tip = "完成排序"
				}
				if iconButton(c, iconArrowUp, "歌单排序", tip).Clicked() {
					s.toggleLibrarySort()
				}
			}
			if iconButton(c, iconRefresh, "刷新", "刷新歌单、账号资料与会员资产").Clicked() {
				s.loadLibrary()
				s.loadAccount()
				s.loadAsset()
			}
		})

		if !s.loggedIn {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, "未登录：歌单需要酷狗账号。扫码登录后这里会列出你的自建与收藏歌单。").
					TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				if primaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}

		// 账号卡片（资料 / 会员 / 身份标签）。三端点失败只影响这张卡。
		s.accountSection(c, t)
		// 会员 / 资产区块（批量会员 / 已购 / 等级 / 等级榜）。独立三态。
		s.assetSection(c, t)

		if msg, show := stateMessage(s.libraryState, s.libraryErr, "账号下没有歌单：可在酷狗 App 创建或收藏歌单，然后点「刷新」"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			return
		}

		rows := s.playlists
		ui.List(c, &s.libraryList, len(rows), func(i int) {
			row := rows[i]
			idx := i
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				s.coverElem(c, row.CoverURL, 40, 40, CoverMedia)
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
		s.songRow(c, t, row, idx, numbered, row.Song.ID == playingID, func() {
			s.playRows(rows, idx)
		}, true)
	}).Grow(1)
}

// songRow 是 Cloudy 风格的歌曲行：54 高、封面 40、圆角 14；标题 600，
// 其余信息次要色。整行保留一条完整文本作为可见文字与无障碍标签，
// 旧测试的 “1. 歌名 · 歌手” 查找路径不变。
func (s *Shell) songRow(c *ui.Context, t *ui.Theme, row SearchRow, index int, numbered, playing bool, onClick func(), withMenu ...bool) {
	prefix := ""
	if numbered {
		prefix = fmt.Sprintf("%d. ", index+1)
	}
	line := prefix + row.Title + "  ·  " + row.Artists
	if row.Album != "" {
		line += "  ·  " + row.Album
	}
	if row.Duration != "" {
		line += "  ·  " + row.Duration
	}
	if row.Trailing != "" {
		line += "  ·  " + row.Trailing
	}

	body := ui.Row(c).FillWidth().Height(54).Gap(10).Padding(0, 8).
		Radius(CardRadius).Label(line)
	body = body.Background(rowHoverBackground(t, playing, body.Hovered()))
	if onClick != nil {
		body = body.OnClick(onClick)
	}
	body.Children(func() {
		s.coverElem(c, row.Song.CoverURL, 40, 40, CoverMedia)
		titleColor := t.Text
		if playing {
			titleColor = t.Accent
		}
		spans := []ui.Span{{Text: prefix + row.Title, Weight: 600, Color: titleColor}}
		if row.Artists != "" {
			spans = append(spans, ui.Span{Text: "  ·  " + row.Artists, Color: t.TextMuted})
		}
		if row.Album != "" {
			spans = append(spans, ui.Span{Text: "  ·  " + row.Album, Color: t.TextMuted})
		}
		if row.Duration != "" {
			spans = append(spans, ui.Span{Text: "  ·  " + row.Duration, Color: t.TextMuted})
		}
		if row.Trailing != "" {
			spans = append(spans, ui.Span{Text: "  ·  " + row.Trailing, Color: t.TextMuted})
		}
		ui.RichText(c, spans...).Grow(1).MinWidth(0).FontSize(BodySize).MaxLines(1)
		if len(withMenu) > 0 && withMenu[0] {
			more := iconButton(c, iconMore, "更多", "歌曲菜单")
			if more.Clicked() {
				b := more.Bounds()
				s.openSongMenu(b.X, b.Y+b.H+4, row, onClick)
			}
		}
	})
}

// openSongMenu 是 Cloudy 的歌曲行菜单：图标行一致、删除类动作在末组且红色。
// 「下一首播放」用队列 Append（当前实现没有指定位置的插入，追加到末尾
// 后由顺序播放接上），不假装支持插入到任意位置。
func (s *Shell) openSongMenu(x, y float32, row SearchRow, onClick func()) {
	items := []cloudyMenuItem{
		{Label: "立即播放", Icon: iconPlay, Do: onClick},
		{Label: "下一首播放", Icon: iconNext, Do: func() {
			if s.queue != nil {
				s.queue.Append(row.Song)
			}
		}},
	}
	if len(row.Song.Artists) > 0 && row.Song.Artists[0].ID != nil {
		id, name := *row.Song.Artists[0].ID, row.Song.Artists[0].Name
		items = append(items, cloudyMenuItem{Label: "查看歌手", Icon: iconArtists, Do: func() { s.openArtist(id, name) }})
	}
	if albumID, err := strconv.ParseUint(row.Song.AlbumID, 10, 64); err == nil {
		title := ""
		if row.Song.AlbumTitle != nil {
			title = *row.Song.AlbumTitle
		}
		id := albumID
		items = append(items, cloudyMenuItem{Label: "查看专辑", Icon: iconLibrary, Do: func() { s.openAlbum(id, title) }})
	}
	s.openCloudyMenu(x, y, items)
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

	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconBack, "返回发现", "返回发现页").Clicked() {
				s.navigate(s.tracksBack)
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
				errorMsg:    "曲目加载失败：" + s.tracksErr + "。可返回发现页重进，或检查网络",
				unavailable: "未接入曲目服务",
			}) {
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
	s.detailFiles = nil
	s.detailRevision = 0
	s.detailState = stateLoading
	s.detailErr = ""
	s.detailList = ui.ListState{}
	s.detailBusy = false
	s.detailRenaming = false
	s.detailRenameInput = ""
	s.detailDeleteConfirm = false
	s.detailGen++
	s.page = pagePlaylist
	return s.detailGen
}

func (s *Shell) openPlaylist(row PlaylistRow) {
	gen := s.beginPlaylist(row)
	s.loadPlaylistTracks(gen, row)
}

// loadPlaylistTracks 选一条读取路径：自建歌单且有带 file_id 的读取依赖时走
// PlaylistTracksDetailed（写操作需要 file_id/revision），否则退回只读的
// PlaylistTracks（收藏歌单不提供写操作，详情页照旧只读展示）。
func (s *Shell) loadPlaylistTracks(gen uint64, row PlaylistRow) {
	if !row.Collected() && s.deps.PlaylistTracksDetailed != nil {
		load := s.deps.PlaylistTracksDetailed
		go func() {
			rows, rev, err := load(context.Background(), row.CloudListID)
			s.update(func() { s.applyPlaylistDetailed(gen, rows, rev, err) })
		}()
		return
	}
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
	s.detailFiles = nil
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

// applyPlaylistDetailed 接收带 file_id/revision 的曲目读取结果。
func (s *Shell) applyPlaylistDetailed(gen uint64, rows []PlaylistTrackRow, revision uint64, err error) {
	if gen != s.detailGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌单曲目加载失败: %v", err)
		s.detailState = stateError
		s.detailErr = briefReason(err)
		return
	}
	s.detailRevision = revision
	if len(rows) == 0 {
		s.detailState = stateEmpty
		s.detailErr = ""
		s.detailTracks = nil
		s.detailFiles = nil
		return
	}
	tracks := make([]SearchRow, len(rows))
	files := make([]uint64, len(rows))
	for i, r := range rows {
		tracks[i] = r.Row
		files[i] = r.FileID
	}
	s.detailTracks = tracks
	s.detailFiles = files
	s.detailState = stateLoaded
	s.detailList = ui.ListState{}
}

// reloadPlaylistTracks 写操作成功后重新读取当前歌单曲目（新 revision / file_id，
// 排序或移出后的顺序与数量以服务端为准）。
func (s *Shell) reloadPlaylistTracks() {
	if s.page != pagePlaylist {
		return
	}
	s.detailGen++
	gen := s.detailGen
	s.detailState = stateLoading
	s.detailErr = ""
	s.detailTracks = nil
	s.detailFiles = nil
	s.detailList = ui.ListState{}
	s.loadPlaylistTracks(gen, s.detailRow)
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

	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		// 头部对齐上游 Playlists/PlaylistDetailHeader.qml：返回 + 150 大封面 +
		// 24 标题 + 统计 + 播放全部/重命名/删除。
		ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Start).Children(func() {
			if iconButton(c, iconBack, "返回我的歌单", "返回我的歌单").Clicked() {
				s.navigate(pageLibrary)
			}
			s.coverElem(c, row.CoverURL, 150, 150, CoverMedia)
			ui.Column(c).Grow(1).Gap(10).Children(func() {
				title := row.Title
				if title == "" {
					title = "歌单"
				}
				ui.Text(c, title).FontSize(TitleSize).FontWeight(700).
					LetterSpacing(-0.6).MaxLines(2).Wrap()
				ui.Text(c, fmt.Sprintf("%s · %d 首歌曲", kind, count)).
					TextColor(t.TextMuted).FontSize(CaptionSize)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if s.detailState == stateLoaded && len(s.detailTracks) > 0 {
						if pillButton(c, iconPlay, "播放全部", t.Accent, t.AccentText).Clicked() {
							s.playRows(s.detailTracks, 0)
						}
					}
					if s.canManagePlaylist() && !s.detailBusy {
						if s.deps.RenamePlaylist != nil {
							if iconButton(c, iconPencil, "重命名", "重命名歌单").Clicked() {
								s.beginRename()
							}
						}
						if s.deps.UploadPlaylistCover != nil && s.deps.PickImageFile != nil {
							if pillButton(c, nil, "更换封面", t.SurfaceHover, t.Text).Clicked() {
								s.beginUploadCover()
							}
						}
						if s.deps.DeletePlaylist != nil {
							if iconButton(c, iconTrash, "删除歌单", "删除歌单").Clicked() {
								s.requestDeletePlaylist()
							}
						}
					}
				})
			})
		})
		ui.Divider(c)

		empty := "这个歌单没有曲目：可以返回换一个歌单。"
		if row.Collected() {
			empty = "收藏歌单没有返回曲目：服务端对该类歌单只返回 0 首（已知行为）。请换一个自建歌单。"
		}
		if stateView(c, s.detailState, s.detailErr, empty, stateViewText{
			loading:     "曲目加载中…",
			errorMsg:    "曲目加载失败：" + s.detailErr + "。可返回后重进，或检查网络",
			unavailable: "未接入歌单曲目服务",
		}) {
			return
		}
		if s.canEditTracks() {
			s.editableTrackRows(c, t, &s.detailList, s.detailTracks, s.detailFiles)
			return
		}
		s.trackRows(c, t, &s.detailList, s.detailTracks, true)
	})
}

// canManagePlaylist 报告当前详情页是否可做歌单级写操作（改名/删除）：
// 只看是否收藏歌单，与曲目是否加载成功无关（空歌单也应能改名/删除）。
func (s *Shell) canManagePlaylist() bool {
	return !s.detailRow.Collected()
}

// canEditTracks 报告曲目行是否可做行级写操作（移出/上移下移）：
// 需要 file_id 与曲目数量对齐，且至少接入一个行级写依赖。
func (s *Shell) canEditTracks() bool {
	if !s.canManagePlaylist() {
		return false
	}
	if len(s.detailFiles) != len(s.detailTracks) || len(s.detailTracks) == 0 {
		return false
	}
	return s.deps.RemovePlaylistTracks != nil || s.deps.SortPlaylistTracks != nil
}

// editableTrackRows 渲染可写歌单的曲目行：整行点击播放，右侧「上移/下移/移出」。
// 与 trackRows 共用播放路径（s.playRows）；写操作期间禁用按钮并显示「处理中…」。
func (s *Shell) editableTrackRows(c *ui.Context, t *ui.Theme, list *ui.ListState, rows []SearchRow, files []uint64) {
	playingID := s.currentSongID()
	ui.List(c, list, len(rows), func(i int) {
		row := rows[i]
		idx := i
		playing := row.Song.ID == playingID
		body := ui.Row(c).FillWidth().Gap(6).Padding(4, 8).Radius(ControlRadius)
		body = body.Background(rowHoverBackground(t, playing, body.Hovered()))
		body.Children(func() {
			line := fmt.Sprintf("%d. %s  ·  %s", i+1, row.Title, row.Artists)
			if row.Duration != "" {
				line += "  ·  " + row.Duration
			}
			if ui.Text(c, line).Grow(1).MaxLines(1).RowClicked() {
				s.playRows(rows, idx)
			}
			if s.detailBusy {
				ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
				return
			}
			if s.deps.SortPlaylistTracks != nil {
				if i > 0 {
					if iconButton(c, iconArrowUp, "上移", "上移一首").Clicked() {
						s.moveTrack(idx, -1)
					}
				}
				if i < len(rows)-1 {
					if iconButton(c, iconArrowDown, "下移", "下移一首").Clicked() {
						s.moveTrack(idx, 1)
					}
				}
			}
			if s.deps.RemovePlaylistTracks != nil && files[idx] != 0 {
				if iconButton(c, iconMinus, "移出", "从歌单移出").Clicked() {
					s.removeTrack(idx)
				}
			}
		})
	}).Grow(1)
}

// ---------------- 歌单写操作（改名 / 删除 / 移出 / 排序）----------------

// beginRename 打开重命名输入，预填当前标题。
func (s *Shell) beginRename() {
	if !s.canManagePlaylist() || s.deps.RenamePlaylist == nil || s.detailBusy {
		return
	}
	s.detailRenaming = true
	s.detailRenameInput = s.detailRow.Title
	s.detailDeleteConfirm = false
	s.refresh()
}

// cancelRename 取消重命名。
func (s *Shell) cancelRename() {
	s.detailRenaming = false
	s.refresh()
}

// requestDeletePlaylist 进入删除二次确认（不直接删除）。
func (s *Shell) requestDeletePlaylist() {
	if !s.canManagePlaylist() || s.deps.DeletePlaylist == nil || s.detailBusy {
		return
	}
	s.detailDeleteConfirm = true
	s.detailRenaming = false
	s.refresh()
}

// cancelDeletePlaylist 取消删除。
func (s *Shell) cancelDeletePlaylist() {
	s.detailDeleteConfirm = false
	s.refresh()
}

// submitRename 校验标题并异步提交改名。成功后更新标题并刷新歌单列表。
func (s *Shell) submitRename() {
	if s.detailBusy {
		return
	}
	title := strings.TrimSpace(s.detailRenameInput)
	if title == "" {
		s.notice = "歌单标题不能为空"
		s.refresh()
		return
	}
	if s.deps.RenamePlaylist == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	cloudListID := s.detailRow.CloudListID
	revision := s.detailRevision
	if revision == 0 {
		revision = s.detailRow.Revision
	}
	sortIndex := s.detailRow.SortIndex
	rename := s.deps.RenamePlaylist
	s.detailRenaming = false
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := rename(context.Background(), cloudListID, title, revision, sortIndex)
		s.update(func() { s.applyRename(cloudListID, title, err) })
	}()
}

func (s *Shell) applyRename(cloudListID uint64, title string, err error) {
	s.detailBusy = false
	if err != nil {
		log.Printf("ui: 重命名歌单失败: %v", err)
		s.notice = "重命名失败：" + briefReason(err)
		s.refresh()
		return
	}
	if s.detailRow.CloudListID == cloudListID {
		s.detailRow.Title = title
	}
	s.notice = "已重命名为「" + title + "」"
	s.loadLibrary()
	s.refresh()
}

// beginUploadCover 选文件→上传→更新封面一步走完。文件选择走系统对话框，
// 必须在后台 goroutine 里调用（Dialog.Open 会 postMain 再回传结果），避免阻塞 UI 主线程。
func (s *Shell) beginUploadCover() {
	if !s.canManagePlaylist() || s.detailBusy ||
		s.deps.UploadPlaylistCover == nil || s.deps.PickImageFile == nil {
		return
	}
	cloudListID := s.detailRow.CloudListID
	revision := s.detailRevision
	if revision == 0 {
		revision = s.detailRow.Revision
	}
	sortIndex := s.detailRow.SortIndex
	pick := s.deps.PickImageFile
	upload := s.deps.UploadPlaylistCover
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		path, err := pick()
		if err != nil {
			s.update(func() { s.applyUploadCover("", false, err) })
			return
		}
		if strings.TrimSpace(path) == "" {
			s.update(func() { s.applyUploadCover("", true, nil) }) // 用户取消
			return
		}
		url, err := upload(context.Background(), cloudListID, revision, sortIndex, path)
		s.update(func() { s.applyUploadCover(url, false, err) })
	}()
}

func (s *Shell) applyUploadCover(newURL string, canceled bool, err error) {
	s.detailBusy = false
	if err != nil {
		log.Printf("ui: 上传歌单封面失败: %v", err)
		s.notice = "上传封面失败：" + briefReason(err)
		s.refresh()
		return
	}
	if canceled {
		s.refresh()
		return
	}
	if newURL != "" {
		s.detailRow.CoverURL = newURL
	}
	s.notice = "封面已更新"
	s.loadLibrary()
	s.refresh()
}

// confirmDeletePlaylist 二次确认后异步删除；成功后返回「我的歌单」并刷新。
func (s *Shell) confirmDeletePlaylist() {
	if s.detailBusy {
		return
	}
	if s.deps.DeletePlaylist == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	cloudListID := s.detailRow.CloudListID
	del := s.deps.DeletePlaylist
	s.detailDeleteConfirm = false
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := del(context.Background(), cloudListID)
		s.update(func() { s.applyDeletePlaylist(err) })
	}()
}

func (s *Shell) applyDeletePlaylist(err error) {
	s.detailBusy = false
	if err != nil {
		log.Printf("ui: 删除歌单失败: %v", err)
		s.notice = "删除歌单失败：" + briefReason(err)
		s.refresh()
		return
	}
	s.navigate(pageLibrary)
	s.notice = "已删除歌单"
	s.loadLibrary()
	s.refresh()
}

// removeTrack 移出第 idx 首（file_id 来自 PlaylistTracksDetailed）。
func (s *Shell) removeTrack(idx int) {
	if s.detailBusy {
		return
	}
	if idx < 0 || idx >= len(s.detailFiles) || idx >= len(s.detailTracks) {
		return
	}
	if s.deps.RemovePlaylistTracks == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	fileID := s.detailFiles[idx]
	title := s.detailTracks[idx].Title
	cloudListID := s.detailRow.CloudListID
	remove := s.deps.RemovePlaylistTracks
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := remove(context.Background(), cloudListID, []uint64{fileID})
		s.update(func() { s.applyTrackWrite(cloudListID, "移出《"+title+"》", err) })
	}()
}

// moveTrack 把第 idx 首上移(delta=-1)/下移(delta=+1)一格，然后按新顺序提交排序。
func (s *Shell) moveTrack(idx, delta int) {
	if s.detailBusy {
		return
	}
	j := idx + delta
	if idx < 0 || idx >= len(s.detailFiles) || j < 0 || j >= len(s.detailFiles) {
		return
	}
	if s.deps.SortPlaylistTracks == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	files := append([]uint64(nil), s.detailFiles...)
	files[idx], files[j] = files[j], files[idx]
	s.sortTracks(files)
}

// sortTracks 按 files 的给定顺序提交一次完整排序（position 由下标决定）。
func (s *Shell) sortTracks(files []uint64) {
	if s.deps.SortPlaylistTracks == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	cloudListID := s.detailRow.CloudListID
	revision := s.detailRevision
	if revision == 0 {
		revision = s.detailRow.Revision
	}
	sort := s.deps.SortPlaylistTracks
	s.detailBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := sort(context.Background(), cloudListID, revision, files)
		s.update(func() { s.applyTrackWrite(cloudListID, "调整曲序", err) })
	}()
}

// applyTrackWrite 处理行级写操作的结果：成功后重读曲目并刷新歌单列表；
// 失败给可读提示，绝不静默。detailBusy 一定复位，避免按钮永久卡死。
func (s *Shell) applyTrackWrite(cloudListID uint64, action string, err error) {
	s.detailBusy = false
	if err != nil {
		log.Printf("ui: %s失败: %v", action, err)
		s.notice = action + "失败：" + briefReason(err)
		s.refresh()
		return
	}
	s.notice = action + "成功"
	if s.page == pagePlaylist && s.detailRow.CloudListID == cloudListID {
		s.reloadPlaylistTracks()
	}
	s.loadLibrary()
	s.refresh()
}

// ---------------- 新建歌单 ----------------

// beginCreatePlaylist 打开「新建歌单」输入行。
func (s *Shell) beginCreatePlaylist() {
	if s.deps.CreatePlaylist == nil || s.libraryBusy {
		return
	}
	s.libraryCreating = true
	s.newPlaylistTitle = ""
	s.refresh()
}

// cancelCreatePlaylist 关闭创建输入行。
func (s *Shell) cancelCreatePlaylist() {
	s.libraryCreating = false
	s.newPlaylistTitle = ""
	s.refresh()
}

// submitCreatePlaylist 校验标题并异步创建；成功后刷新歌单列表并提示。
func (s *Shell) submitCreatePlaylist() {
	if s.libraryBusy {
		return
	}
	title := strings.TrimSpace(s.newPlaylistTitle)
	if title == "" {
		s.notice = "歌单标题不能为空"
		s.refresh()
		return
	}
	if s.deps.CreatePlaylist == nil {
		s.notice = "未接入歌单服务"
		s.refresh()
		return
	}
	create := s.deps.CreatePlaylist
	s.libraryBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		_, err := create(context.Background(), title, false)
		s.update(func() { s.applyCreatePlaylist(title, err) })
	}()
}

func (s *Shell) applyCreatePlaylist(title string, err error) {
	s.libraryBusy = false
	if err != nil {
		log.Printf("ui: 新建歌单失败: %v", err)
		s.notice = "新建歌单失败：" + briefReason(err)
		s.refresh()
		return
	}
	s.libraryCreating = false
	s.newPlaylistTitle = ""
	s.notice = "已创建歌单「" + title + "」"
	s.loadLibrary()
	s.refresh()
}

// submitRename 校验标题并异步提交改名。成功后更新标题并刷新歌单列表。
