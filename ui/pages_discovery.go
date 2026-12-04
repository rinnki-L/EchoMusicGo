package ui

import (
	"context"
	"fmt"
	"log"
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
			}, nil)
		}
	})
}

// dailyFeatureCard 是 Cloudy 的每日推荐大卡（ui_daily.go:dailyCard）：
// 212 高 / 24 圆角、封面取色 Oklab 渐层、240px 日期水印、左侧播放胶囊、
// 右侧三首歌与封面堆叠 + 黑胶。视觉主体按 Cloudy 源码尺寸实现。
func (s *Shell) dailyFeatureCard(c *ui.Context, _ *ui.Theme) {
	if len(s.daily) == 0 {
		return
	}
	now := time.Now()
	white := ui.Hex("#ffffff")
	var cover *ui.Bitmap
	base := ui.Hex("#aa2733")
	if s.covers != nil {
		cover = s.covers.get(s.daily[0].Song.CoverURL)
		if accent, ok := s.covers.accent(s.daily[0].Song.CoverURL); ok {
			base = accent
		} else if s.daily[0].Song.CoverURL != "" {
			s.covers.request(s.daily[0].Song.CoverURL)
		}
	}
	deep, rich, glow := dailyColors(base)
	card := ui.ButtonBase(c.Key("daily-feature")).FillWidth().
		Height(dailyCardHeight).Radius(dailyCardRadius).
		Label("每日推荐").TextColor(white).Clip()
	card.Shadow(0, 14, 34, -14, s.pal.cardShade)
	// 背景与日期水印画在卡片自身的 Draw 里，保证文字内容在其上。
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		paintDailyBackdrop(p, r, cover, deep, rich, glow)
		winW, _ := c.Size()
		if winW-232-2*PageInset >= 900 {
			p.Text(r.X+dailyPadX+300, r.Y+dailyCardHeight*0.22+180,
				fmt.Sprintf("%d", now.Day()), 240, white.Alpha(0.055))
		}
	})
	card.Children(func() {
		ui.Row(c).FillWidth().Height(dailyCardHeight).AlignItems(ui.Center).
			Padding(0, dailyPadX).Children(func() {
			// 左列：日期 / 大标题 / 歌手指要 / 播放胶囊。
			ui.Column(c).Width(300).Gap(4).Children(func() {
				ui.Textf(c, "%d月%d日 %s", int(now.Month()), now.Day(),
					[...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[int(now.Weekday())]).
					FontSize(12).FontWeight(600).TextColor(white.Alpha(0.66))
				ui.Text(c, "每日推荐").FontSize(32).FontWeight(800).
					LetterSpacing(-0.8).LineHeight(1.15).TextColor(white)
				ui.Text(c, fmt.Sprintf("%s 等 %d 首", s.daily[0].Artists, len(s.daily))).
					FontSize(13).TextColor(white.Alpha(0.8)).MaxLines(1)
				dailyPlayPill(c, false, func() { s.playRows(s.daily, 0) })
			})
			winW, _ := c.Size()
			if winW-232-2*PageInset >= 1040 {
				ui.Box(c).Width(24)
				dailySongList(c, s.daily, func(i int) { s.playRows(s.daily, i) })
			}
			ui.Spacer(c).Grow(1)
			dailyRecord(c, cover, base, false)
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
			}).ScrollbarStyle(sectionScrollbarStyle).FillWidth().Height(440)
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
