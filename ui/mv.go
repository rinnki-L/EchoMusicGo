package ui

// 「MV 详情 / 播放」页：从搜索页 MV 页签点进（见 search_tabs.go openMvHit）。
//
// 视频播放用 MyGo 的系统媒体框架（github.com/egoist/mygo/ui/video）：
// Linux 走 GStreamer，macOS 走 AVFoundation，Windows 走 Media Foundation。
// 地址来自 video_url（按 MV hash 取直链），详情来自 video_detail（按视频 ID）。
// 无视频能力（例如 Linux 缺 GStreamer）时降级为「详情 + 展示地址」，不造假播放。

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"

	"probe/domain"
)

// MvDetail 是 MV 详情页需要的元数据（services.MvService.Detail 的适配目标）。
type MvDetail struct {
	ID              string
	Title           string
	Artists         []string
	CoverURL        string
	Description     string
	PublishedAt     string
	DurationMS      *uint64
	PlayCount       *uint64
	CollectionCount *uint64
	// CommentID 是关联歌曲的 album_audio_id（video_detail 的 SongID）。酷狗无视频
	// 评论资源，评论挂在关联歌曲的 music 资源上；0 表示无关联歌曲、不可评论。
	CommentID uint64
}

// MvStream 是 MV 直链（services.MvService.Stream 的适配目标）。
type MvStream struct {
	URL        string
	BackupURLs []string
	SizeBytes  *uint64
}

// shellMV 是 MV 页的状态。字段经匿名嵌入提升到 Shell（s.mvTitle 等）。
type shellMV struct {
	mvID         string
	mvHash       string
	mvTitle      string
	mvCoverURL   string
	mvArtists    []string
	mvDurationMS *uint64

	mvDetail      *MvDetail
	mvDetailState searchState
	mvDetailErr   string
	mvGen         uint64

	mvStream      *MvStream
	mvStreamState searchState
	mvStreamErr   string

	mvPlayer    *ui.VideoPlayer
	mvPlayerErr string

	mvCollecting bool
	mvCollected  bool
	mvCollectErr string
}

// openMV 从任意页面进入 MV 页（压返回栈）。
func (s *Shell) openMV(m domain.MvSummary) {
	idStr := ""
	if m.ID != nil && *m.ID != 0 {
		idStr = strconv.FormatUint(*m.ID, 10)
	}
	if idStr == "" && strings.TrimSpace(m.Hash) == "" {
		s.notice = "这条 MV 没有可用的 ID 或 hash：换一个结果试试"
		return
	}
	s.pushBack()
	s.showMV(m, idStr)
}

// showMV 切到 MV 页并开始加载（不压栈，供返回栈恢复）。
func (s *Shell) showMV(m domain.MvSummary, idStr string) {
	s.closeMVPlayer()
	s.mvID = idStr
	s.mvHash = strings.TrimSpace(m.Hash)
	s.mvTitle = m.Title
	s.mvCoverURL = mvCoverURL(m)
	s.mvArtists = mvArtistNames(m.Artists)
	s.mvDurationMS = m.DurationMS
	s.mvDetail = nil
	s.mvDetailErr = ""
	s.mvStream = nil
	s.mvStreamErr = ""
	s.mvStreamState = stateIdle
	s.mvPlayerErr = ""
	s.mvCollected = false
	s.mvCollectErr = ""
	s.barragePanel = false
	s.barrageClearFlights()
	s.mvGen++
	// 评论跟随 MV 关联歌曲：清空旧评论态，等详情回来后再加载。代数必须递增，
	// 否则上一支 MV/歌曲的评论迟到响应会套到新页面上。
	s.commentGen++
	s.comments = nil
	s.commentsResourceID = ""
	s.setCommentTarget("", 0)
	s.commentHash = ""
	s.commentState = stateIdle
	s.commentErr = ""
	s.commentInput = ""
	s.commentReplyActive = false
	s.commentDeleteID = ""
	s.commentTotal = 0
	s.commentHasMore = false
	s.commentLoadingMore = false
	s.page = pageMV
	s.notice = ""
	switch {
	case idStr == "":
		s.mvDetailState = stateEmpty
	case s.deps.MvDetail == nil:
		s.mvDetailState = stateUnavailable
		s.mvDetailErr = "未接入 MV 详情服务"
	default:
		s.mvDetailState = stateLoading
		s.loadMVDetail(s.mvGen)
	}
}

func (s *Shell) loadMVDetail(gen uint64) {
	if s.deps.MvDetail == nil {
		s.mvDetailState = stateUnavailable
		return
	}
	fetch := s.deps.MvDetail
	id := s.mvID
	go func() {
		detail, err := fetch(context.Background(), id)
		s.update(func() { s.applyMVDetail(gen, detail, err) })
	}()
}

func (s *Shell) applyMVDetail(gen uint64, detail *MvDetail, err error) {
	if gen != s.mvGen {
		return
	}
	if err != nil {
		log.Printf("ui: MV 详情加载失败: %v", err)
		s.mvDetailState = stateError
		s.mvDetailErr = s.briefReason(err)
		return
	}
	if detail == nil {
		s.mvDetailState = stateEmpty
		return
	}
	s.mvDetail = detail
	s.mvDetailState = stateLoaded
	if strings.TrimSpace(detail.Title) != "" {
		s.mvTitle = detail.Title
	}
	if strings.TrimSpace(detail.CoverURL) != "" {
		s.mvCoverURL = detail.CoverURL
	}
	if len(detail.Artists) > 0 {
		s.mvArtists = detail.Artists
	}
	if detail.DurationMS != nil {
		s.mvDurationMS = detail.DurationMS
	}
	if detail.CommentID != 0 && s.page == pageMV {
		s.loadVideoComments(detail.CommentID)
	}
}

// toggleMVPlay：已有播放器则播放/暂停，否则取址后打开。
func (s *Shell) toggleMVPlay() {
	if s.mvPlayer != nil {
		if s.mvPlayer.Playing() {
			s.mvPlayer.Pause()
		} else {
			s.mvPlayer.Play()
		}
		return
	}
	s.startMVPlayback()
}

func (s *Shell) startMVPlayback() {
	if s.mvHash == "" {
		s.mvStreamErr = "这条 MV 没有可用的播放 hash"
		s.mvStreamState = stateError
		return
	}
	if s.deps.MvStream == nil {
		s.mvStreamErr = "未接入 MV 取址服务"
		s.mvStreamState = stateUnavailable
		return
	}
	s.mvStreamState = stateLoading
	s.mvStreamErr = ""
	s.mvPlayerErr = ""
	fetch := s.deps.MvStream
	hash := s.mvHash
	go func() {
		stream, err := fetch(context.Background(), hash)
		s.update(func() { s.applyMVStream(stream, err) })
	}()
}

func (s *Shell) applyMVStream(stream *MvStream, err error) {
	if err != nil {
		log.Printf("ui: MV 取址失败: %v", err)
		s.mvStreamState = stateError
		s.mvStreamErr = s.briefReason(err)
		return
	}
	if stream == nil || strings.TrimSpace(stream.URL) == "" {
		s.mvStreamState = stateEmpty
		s.mvStreamErr = "没有取到可播放的地址"
		return
	}
	s.mvStream = stream
	s.mvStreamState = stateLoaded
	s.openMVPlayer(stream.URL)
}

func (s *Shell) openMVPlayer(url string) {
	player, err := video.OpenURL(url)
	if err != nil {
		if errors.Is(err, video.ErrUnsupported) {
			s.mvPlayerErr = "当前系统缺少视频解码组件（Linux 需 GStreamer 1.x）"
		} else {
			s.mvPlayerErr = "打开视频失败：" + s.briefReason(err)
		}
		log.Printf("ui: 打开 MV 视频失败: %v", err)
		return
	}
	s.mvPlayerErr = ""
	s.mvPlayer = player.SetMuted(false)
	player.Play()
}

func (s *Shell) closeMVPlayer() {
	if s.mvPlayer != nil {
		s.mvPlayer.Close()
		s.mvPlayer = nil
	}
}

func (s *Shell) toggleMVCollect() {
	if s.mvCollecting {
		return
	}
	if s.mvID == "" {
		s.mvCollectErr = "这条 MV 没有可用的视频 ID，无法收藏"
		return
	}
	if s.deps.MvCollect == nil {
		s.mvCollectErr = "未接入 MV 收藏服务"
		return
	}
	id, err := strconv.ParseUint(s.mvID, 10, 64)
	if err != nil || id == 0 {
		s.mvCollectErr = "视频 ID 无效"
		return
	}
	target := !s.mvCollected
	fn := s.deps.MvCollect
	s.mvCollecting = true
	s.mvCollectErr = ""
	go func() {
		cerr := fn(context.Background(), id, target)
		s.update(func() {
			s.mvCollecting = false
			if cerr != nil {
				log.Printf("ui: MV 收藏失败: %v", cerr)
				s.mvCollectErr = s.briefReason(cerr)
				return
			}
			s.mvCollected = target
		})
	}()
}

// mvPage 画 MV 详情/播放页。
func (s *Shell) mvPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if iconButton(c, iconBack, s.backLabel(), s.backLabel()).Clicked() {
				s.goBack()
			}
		})
		s.mvHeaderCard(c, t)
		s.mvVideoSection(c, t)
		s.mvBarragePanel(c, t)
		if s.mvDetail != nil {
			if s.mvDetail.CommentID != 0 {
				s.commentsSection(c, t)
			} else {
				ui.Text(c, "这条 MV 没有关联歌曲，暂不支持评论").
					TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			}
		}
	})
}

func (s *Shell) mvHeaderCard(c *ui.Context, t *ui.Theme) {
	title := s.mvTitle
	if strings.TrimSpace(title) == "" {
		title = "MV"
	}
	cloudyCard(c, func() {
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			s.coverElem(c, s.mvCoverURL, 160, 90, CoverMedia)
			ui.Column(c).Gap(6).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, title).FontSize(cloudySectionLargeSize).FontWeight(700).MaxLines(2).Wrap()
				if a := strings.Join(s.mvArtists, "、"); a != "" {
					ui.Text(c, a).TextColor(t.TextMuted).FontSize(13).MaxLines(1)
				}
				if meta := s.mvMeta(); meta != "" {
					ui.Text(c, meta).TextColor(t.TextMuted).FontSize(12.5).MaxLines(1)
				}
				if d := s.mvDescription(); d != "" {
					ui.Text(c, d).TextColor(t.TextMuted).FontSize(12.5).MaxLines(3).Wrap()
				}
				if s.mvDetailState == stateError && s.mvDetailErr != "" {
					ui.Text(c, "详情加载失败："+s.mvDetailErr+"（仍可尝试播放）").
						TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				}
			})
		})
		ui.Box(c).FillWidth().Height(10)
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			label := "播放"
			if s.mvPlayer != nil && s.mvPlayer.Playing() {
				label = "暂停"
			}
			if primaryButton(c, label).Clicked() {
				s.toggleMVPlay()
			}
			heart := iconHeart
			collectLabel := "收藏"
			if s.mvCollected {
				heart = iconHeartFilled
				collectLabel = "已收藏"
			}
			if s.mvCollecting {
				collectLabel = "处理中…"
			}
			if pillButton(c, heart, collectLabel, t.SurfaceHover, t.Text).Clicked() {
				s.toggleMVCollect()
			}
			bLabel := "弹幕"
			if s.barrageMVEnabled {
				bLabel = "弹幕 · 开"
			}
			if pillButton(c, nil, bLabel, t.SurfaceHover, t.Text).Clicked() {
				s.toggleBarragePanel(barrageModeMV)
			}
		})
		if s.mvStreamErr != "" {
			ui.Text(c, "播放失败："+s.mvStreamErr).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
		}
		if s.mvCollectErr != "" {
			ui.Text(c, "收藏失败："+s.mvCollectErr).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
		}
	})
}

func (s *Shell) mvVideoSection(c *ui.Context, t *ui.Theme) {
	if s.mvPlayer != nil {
		ui.Box(c).FillWidth().AspectRatio(16.0 / 9.0).Background(t.Surface).Children(func() {
			ui.Video(c, s.mvPlayer).Fill().Fit(ui.Contain)
			s.barrageLayer(c, barrageModeMV, s.mvHash)
		})
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			label := "暂停"
			if !s.mvPlayer.Playing() {
				label = "播放"
			}
			if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
				s.toggleMVPlay()
			}
			bLabel := "弹幕"
			if s.barrageMVEnabled {
				bLabel = "弹幕 · 开"
			}
			if pillButton(c, nil, bLabel, t.SurfaceHover, t.Text).Clicked() {
				s.toggleBarragePanel(barrageModeMV)
			}
			ui.Text(c, fmt.Sprintf("%s / %s",
				formatDuration(s.mvPlayer.Position()), formatDuration(s.mvPlayer.Duration()))).
				TextColor(t.TextMuted).FontSize(CaptionSize)
		})
		return
	}
	if s.mvPlayerErr != "" {
		ui.Text(c, "无法在此应用内播放："+s.mvPlayerErr).
			TextColor(t.Danger).FontSize(CaptionSize).Wrap()
		if s.mvStream != nil && strings.TrimSpace(s.mvStream.URL) != "" {
			ui.Text(c, "可在浏览器打开直链：").TextColor(t.TextMuted).FontSize(CaptionSize)
			ui.Text(c, s.mvStream.URL).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		return
	}
	if s.mvStreamState == stateLoading {
		ui.Text(c, "正在获取视频地址…").TextColor(t.TextMuted).FontSize(CaptionSize)
		return
	}
	ui.Text(c, "点击「播放」加载 MV 视频").TextColor(t.TextMuted).FontSize(CaptionSize)
}

func (s *Shell) mvMeta() string {
	parts := make([]string, 0, 4)
	if s.mvDetail != nil {
		if s.mvDetail.PublishedAt != "" {
			parts = append(parts, s.mvDetail.PublishedAt)
		}
		if s.mvDetail.PlayCount != nil {
			parts = append(parts, fmt.Sprintf("播放 %d", *s.mvDetail.PlayCount))
		}
		if s.mvDetail.CollectionCount != nil {
			parts = append(parts, fmt.Sprintf("收藏 %d", *s.mvDetail.CollectionCount))
		}
	}
	if s.mvDurationMS != nil {
		parts = append(parts, formatDuration(time.Duration(*s.mvDurationMS)*time.Millisecond))
	}
	return strings.Join(parts, " · ")
}

func (s *Shell) mvDescription() string {
	if s.mvDetail != nil {
		return strings.TrimSpace(s.mvDetail.Description)
	}
	return ""
}

func mvArtistNames(artists []domain.ArtistRef) []string {
	out := make([]string, 0, len(artists))
	for _, a := range artists {
		if name := strings.TrimSpace(a.Name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// mvCoverURL 返回 MV 封面地址：优先 search 计算出的 CoverURL（上游
// mvhdpic/400 拼接），为空时回退原始 ThumbnailFile（Pic），两者都可能为空。
func mvCoverURL(m domain.MvSummary) string {
	if m.CoverURL != "" {
		return m.CoverURL
	}
	return m.ThumbnailFile
}
