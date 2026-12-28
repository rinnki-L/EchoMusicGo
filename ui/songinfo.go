package ui

// 「歌曲资料」页：krm_audio（语言 / 词曲 / BPM / 发行）+ song_ranking（上榜记录）。
//
// 入口在播放栏的「资料」按钮：对当前播放曲目查一次资料。歌曲身份用 MixSongID
// （搜索/队列里的 Song.ID），与 krm_audio 的 entity_id、song_ranking 的
// album_audio_id 同源（services/songinfo.go）。
//
// 两区块互相独立：资料失败只隐藏资料区，上榜记录照常显示；两区都失败时
// 服务层返回错误，这里显示可重试的原因。返回走 Shell.back（与专辑/歌手页同栈）。

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// SongInfoFacts 是歌曲资料（services.SongFacts 的适配目标）。
type SongInfoFacts struct {
	Title            string
	AlbumTitle       string
	CoverURL         string
	Artists          []string
	PublishedAt      string
	AlbumPublishedAt string
	Language         string
	Lyricist         string
	Composer         string
	BPM              *float64
	TempoDescription string
}

// SongInfoRankingEntry 是一条上榜记录。
type SongInfoRankingEntry struct {
	PlatformName string
	Position     *uint64
	Times        *uint64
	LastTime     string
}

// SongInfoRanking 是上榜汇总。
type SongInfoRanking struct {
	PlatformNum   *uint64
	PlatformTotal *uint64
	Entries       []SongInfoRankingEntry
}

// SongInfo 是「歌曲资料」页的数据（services.SongInfo 的适配目标）。
type SongInfo struct {
	Facts    *SongInfoFacts
	Ranking  *SongInfoRanking
	Failures []string
}

// ensureSongInfo 不做懒加载：进入本页前 openSongInfo 已带着歌曲 ID 开始请求；
// 这里保留函数只为与其它页的 ensureXxx 命名一致（View 每帧调用）。
func (s *Shell) ensureSongInfo() {}

// openSongInfo 打开指定歌曲的资料页；ID 不可用时只给提示，不切页。
func (s *Shell) openSongInfo(song domain.SearchSong) {
	songID, ok := parseMixSongID(song.ID)
	if !ok {
		s.notice = "这首歌没有可用的歌曲标识（MixSongID）：换一首播放后再试"
		return
	}
	s.pushBack()
	s.songInfoSongID = songID
	s.songInfoSong = song
	s.songInfo = nil
	s.songInfoErr = ""
	s.page = pageSongInfo
	s.notice = ""
	s.loadSongInfo(songID)
	// 评论跟随当前曲目：清空旧歌曲的评论态后重读一页。
	s.comments = nil
	s.commentsResourceID = ""
	s.commentState = stateIdle
	s.commentErr = ""
	s.commentInput = ""
	s.commentReplyActive = false
	s.commentDeleteID = ""
	s.loadComments(songID, song.Hash)
}

// loadSongInfo 拉一次资料；请求代号保证快速切歌时旧响应不覆盖新页面。
func (s *Shell) loadSongInfo(songID uint64) {
	s.songInfoGen++
	gen := s.songInfoGen
	s.songInfoErr = ""
	if s.deps.SongInfo == nil {
		s.songInfoState = stateUnavailable
		s.songInfoErr = "未接入歌曲资料服务"
		return
	}
	s.songInfoState = stateLoading
	fetch := s.deps.SongInfo
	go func() {
		info, err := fetch(context.Background(), songID)
		s.update(func() { s.applySongInfo(gen, info, err) })
	}()
}

func (s *Shell) applySongInfo(gen uint64, info *SongInfo, err error) {
	if gen != s.songInfoGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌曲资料加载失败: %v", err)
		s.songInfoState = stateError
		s.songInfoErr = s.briefReason(err)
		return
	}
	s.songInfo = info
	s.songInfoState = stateLoaded
}

// songInfoTarget 返回资料页当前目标的歌曲元数据。优先用 openSongInfo 保存的
// 完整行；返回/前进栈只剩 ID 时，若当前曲目就是它则复用当前曲目元数据，否则
// 至少保留正确 ID，绝不拿别的正在播放歌曲冒充标题/歌手。
func (s *Shell) songInfoTarget() domain.SearchSong {
	if s.songInfoSongID == 0 {
		return s.songInfoSong
	}
	if id := parseSongMixID(s.songInfoSong); id != 0 && id == s.songInfoSongID {
		return s.songInfoSong
	}
	if id := parseSongMixID(s.nowPlaying); id != 0 && id == s.songInfoSongID {
		return s.nowPlaying
	}
	return domain.SearchSong{SongSummary: domain.SongSummary{ID: strconv.FormatUint(s.songInfoSongID, 10)}}
}

func (s *Shell) songInfoPage(c *ui.Context) {
	t := c.Theme()
	target := s.songInfoTarget()
	s.ensureSongExponent()
	s.ensureSongExtrasForSong(target)
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		cloudyHeadingActions(c, "歌曲资料", "当前查看歌曲的资料", func() {
			if iconButton(c, iconRefresh, "刷新", "重新加载歌曲资料").Clicked() {
				if s.songInfoSongID != 0 {
					s.loadSongInfo(s.songInfoSongID)
					s.loadComments(s.songInfoSongID, s.commentHash)
				}
			}
			if s.deps.ShareCopy != nil {
				row := SearchRow{Song: target}
				if _, ok := songShareTarget(row); ok {
					if iconButton(c, iconShare, "分享", "分享当前歌曲").Clicked() {
						s.shareSongRow(row)
					}
				}
			}
		})

		if s.songInfoState == stateLoading {
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 4, "歌曲资料加载中")
			return
		}
		if stateView(c, s.songInfoState, s.songInfoErr,
			"服务端没有返回这首歌的资料") {
			return
		}
		if s.songInfo == nil {
			ui.Text(c, "歌曲资料为空：服务端没有返回内容").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		s.songInfoHeader(c, t, s.songInfo)
		s.songQualityBadges(c, t)
		s.songClimaxLine(c, t)
		s.songInfoFactsSection(c, t, s.songInfo.Facts)
		s.songInfoRankingSection(c, t, s.songInfo.Ranking)
		s.songRankingDetailSection(c, t)
		s.songExponentSection(c, t)
		if len(s.songInfo.Failures) > 0 {
			ui.Text(c, "部分资料不可用："+strings.Join(s.songInfo.Failures, "；")).
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		s.commentsSection(c, t)
	})
}

// songInfoHeader 画封面 + 标题/歌手/专辑（Cloudy 表面卡片）。
func (s *Shell) songInfoHeader(c *ui.Context, t *ui.Theme, info *SongInfo) {
	facts := info.Facts
	cover := ""
	target := s.songInfoTarget()
	title := songTitle(target)
	artists := artistsOf(target)
	album := ""
	if facts != nil {
		if strings.TrimSpace(facts.CoverURL) != "" {
			cover = facts.CoverURL
		}
		if strings.TrimSpace(facts.Title) != "" {
			title = facts.Title
		}
		if len(facts.Artists) > 0 {
			artists = strings.Join(facts.Artists, "、")
		}
		album = strings.TrimSpace(facts.AlbumTitle)
	}
	cloudyCard(c, func() {
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			s.coverElem(c, cover, 120, 120, CoverMedia)
			ui.Column(c).Gap(6).Grow(1).Children(func() {
				ui.Text(c, title).FontSize(cloudySectionLargeSize).FontWeight(700).
					LetterSpacing(-0.4).MaxLines(2).Wrap()
				if artists != "" {
					ui.Text(c, artists).TextColor(t.TextMuted).FontSize(13).MaxLines(1)
				}
				if album != "" {
					ui.Text(c, "专辑："+album).TextColor(t.TextMuted).FontSize(12.5).MaxLines(1)
				}
			})
		})
	})
}

// songInfoFactsSection 画「发行 / 语言 / 词曲 / BPM」事实行；空值不占行。
func (s *Shell) songInfoFactsSection(c *ui.Context, t *ui.Theme, facts *SongInfoFacts) {
	if facts == nil {
		return
	}
	type fact struct{ label, value string }
	rows := make([]fact, 0, 7)
	add := func(label, value string) {
		if strings.TrimSpace(value) != "" {
			rows = append(rows, fact{label: label, value: strings.TrimSpace(value)})
		}
	}
	add("发行", facts.PublishedAt)
	add("专辑发行", facts.AlbumPublishedAt)
	add("语言", facts.Language)
	add("作词", facts.Lyricist)
	add("作曲", facts.Composer)
	if facts.BPM != nil {
		add("BPM", fmt.Sprintf("%g", *facts.BPM))
	}
	add("速度", facts.TempoDescription)
	if len(rows) == 0 {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "基本信息")
		cloudyCard(c, func() {
			for i, row := range rows {
				cloudyInfoRow(c, row.label, row.value, i == 0)
			}
		})
	})
}

// songInfoRankingSection 画上榜记录（Cloudy 表面卡片）。
func (s *Shell) songInfoRankingSection(c *ui.Context, t *ui.Theme, ranking *SongInfoRanking) {
	if ranking == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		summary := "上榜记录"
		if ranking.PlatformNum != nil && ranking.PlatformTotal != nil {
			summary = fmt.Sprintf("上榜记录：%d / %d 个平台", *ranking.PlatformNum, *ranking.PlatformTotal)
		}
		cloudySectionTitle(c, summary)
		if len(ranking.Entries) == 0 {
			ui.Text(c, "这首歌还没有上榜记录").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		cloudyCard(c, func() {
			for i, entry := range ranking.Entries {
				line := strings.TrimSpace(entry.PlatformName)
				if line == "" {
					line = "未知平台"
				}
				if entry.Position != nil {
					line += fmt.Sprintf(" · 第 %d 名", *entry.Position)
				}
				if entry.Times != nil && *entry.Times > 0 {
					line += fmt.Sprintf(" · 上榜 %d 次", *entry.Times)
				}
				if last := strings.TrimSpace(entry.LastTime); last != "" {
					line += " · 最近 " + last
				}
				if i > 0 {
					ui.Box(c).FillWidth().Height(1).Background(t.Border)
				}
				ui.Text(c, line).FontSize(13.5).TextColor(t.TextMuted).Wrap().Padding(10, 0)
			}
		})
	})
}

// parseMixSongID 解析十进制 MixSongID；与 parseAlbumID 同一口径（空/非数字/0 不可用）。
func parseMixSongID(raw string) (uint64, bool) {
	return parseAlbumID(raw)
}
