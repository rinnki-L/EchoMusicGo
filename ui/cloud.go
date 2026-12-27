package ui

// 云盘页：读侧列表 + 云盘自己的取址播放。
//
// 与其它曲目列表的关键区别：云盘文件不是普通 SearchSong，取址走
// user_cloud_url 的普通签名 GET，**不走** playback 三段链。因此本页不使用
// trackRows / playRows / deps.Play，而是走 deps.PlayCloud（main.go 里接
// services.Cloud.Resolve + 播放器 Open/Play），避免把云盘 hash 误塞进
// playback.Resolve。
//
// 三态纪律（LESSON.md §五）：loading / empty / error / unavailable 显式区分，
// 空态写原因 + 下一步；未登录先给登录引导，不发必然失败的匿名请求。
//
// 分页：首屏决定三态，后续页追加，复用 pagedRows（与专辑/歌手同一套「加载
// 更多」语义），总容量/已用来自 CloudCounters 映射的 CloudQuota。

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// CloudQuota 是云盘配额展示数据（services.CloudQuota 的界面副本）。
type CloudQuota struct {
	UsedBytes      uint64
	TotalBytes     uint64
	AvailableBytes uint64
	FileCount      uint64
}

// CloudTrack 是一条云盘文件的界面视图：播放需要的歌曲摘要 + 取址/删除身份。
// 由 main.go 从 services.CloudFile 映射而来，避免把 api DTO 泄漏进界面。
type CloudTrack struct {
	Song         domain.SearchSong
	FileID       uint64
	AlbumAudioID uint64
	AudioID      uint64
	Hash         string
	Name         string
	Extension    string
	SizeText     string
}

// CloudPage 是一页云盘文件 + 配额（services.CloudPage 的界面副本）。
type CloudPage struct {
	Tracks   []CloudTrack
	Page     uint32
	PageSize uint32
	Total    *uint64
	Quota    CloudQuota
}

// ensureCloud 在进入云盘页时按需加载首屏。未登录时把状态归零并提示登录；
// 登录成功后下一帧 loggedIn 为真且状态仍是 idle，会自动加载。
func (s *Shell) ensureCloud() {
	if !s.loggedIn {
		s.cloudRows.reset(stateIdle)
		s.cloudQuota = CloudQuota{}
		s.cloudDeleteConfirm = 0
		s.cloudPlaying = false
		return
	}
	if s.cloudRows.state != stateIdle {
		return
	}
	s.loadCloudFirst()
}

// loadCloudFirst 从第 1 页重载并进入加载态。
func (s *Shell) loadCloudFirst() {
	s.cloudGen++
	gen := s.cloudGen
	s.cloudRows.reset(stateLoading)
	s.cloudRows.err = ""
	s.cloudDeleteConfirm = 0
	s.loadCloud(1, gen)
}

// reloadCloud 清空配额并重新拉第一页（「刷新」与删除成功后调用）。
func (s *Shell) reloadCloud() {
	s.cloudQuota = CloudQuota{}
	s.loadCloudFirst()
}

// loadCloud 拉取一页云盘文件；page>1 时进入「加载更多」态。
// pageSize 传 0，由服务层归一化成默认值。
func (s *Shell) loadCloud(page uint32, gen uint64) {
	if s.deps.CloudList == nil {
		if page <= 1 {
			s.cloudRows.reset(stateUnavailable)
			s.cloudRows.err = "未接入云盘服务"
		} else {
			s.cloudRows.more = false
			s.cloudRows.moreErr = "未接入云盘服务"
		}
		return
	}
	if page > 1 {
		s.cloudRows.more = true
		s.cloudRows.moreErr = ""
	}
	fetch := s.deps.CloudList
	go func() {
		res, err := fetch(context.Background(), page, 0)
		s.update(func() { s.applyCloud(gen, page, res, err) })
	}()
}

func (s *Shell) applyCloud(gen uint64, page uint32, res *CloudPage, err error) {
	if gen != s.cloudGen {
		return
	}
	if page <= 1 && err != nil {
		log.Printf("ui: 云盘加载失败: %v", err)
	}
	var items []CloudTrack
	var pageSize *uint32
	var total *uint64
	var quota CloudQuota
	if res != nil {
		items = res.Tracks
		ps := res.PageSize
		pageSize = &ps
		total = res.Total
		quota = res.Quota
	}
	s.cloudRows.apply(page, items, pageSize, total, err)
	if res != nil {
		s.cloudQuota = quota
	}
}

// loadMoreCloud 追加下一页；已有请求在途或没有下一页时不动。
func (s *Shell) loadMoreCloud() {
	if s.cloudRows.more || !s.cloudRows.hasMore() {
		return
	}
	s.loadCloud(s.cloudRows.page+1, s.cloudGen)
}

// playCloudRows 用云盘自己的取址播放第 i 首。不进 playback 队列：云盘 hash
// 不能走三段链，自动续播（main.go 的 SetNext）也只认 playback，混进队列会
// 在歌播完时错误取址。这里只更新「正在播放」状态供播放栏/列表高亮。
func (s *Shell) playCloudRows(rows []CloudTrack, i int) {
	if i < 0 || i >= len(rows) {
		return
	}
	track := rows[i]
	s.cloudPlaying = true
	// 云盘播放不进入播放队列：清空当前队列，避免这一首播完时 main.go 的
	// SetNext 从旧队列（例如刚听过的歌单）取下一首、用 playback 三段链错误
	// 续播。语义是「云盘单曲播完即停」——云盘列表本来就不是播放队列。
	// 仅在队列非空时清，避免无谓的 OnChange 重绘。
	if s.queue != nil && s.queue.Len() > 0 {
		s.queue.Replace(nil)
	}
	gen := s.beginPlay(track.Song)
	s.refresh()
	if s.deps.PlayCloud == nil {
		s.applyPlay(gen, fmt.Errorf("未接入云盘播放服务"))
		return
	}
	play := s.deps.PlayCloud
	go func() {
		err := play(context.Background(), track)
		s.update(func() { s.applyPlay(gen, err) })
	}()
}

// ---------------- 删除（可选，二次确认）----------------

func (s *Shell) requestDeleteCloudTrack(fileID uint64) {
	if s.deps.DeleteCloud == nil || s.cloudBusy || fileID == 0 {
		return
	}
	s.cloudDeleteConfirm = fileID
	s.refresh()
}

func (s *Shell) cancelDeleteCloudTrack() {
	s.cloudDeleteConfirm = 0
	s.refresh()
}

func (s *Shell) confirmDeleteCloudTrack(fileID, albumAudioID uint64) {
	if s.deps.DeleteCloud == nil || s.cloudBusy {
		return
	}
	del := s.deps.DeleteCloud
	s.cloudDeleteConfirm = 0
	s.cloudBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := del(context.Background(), fileID, albumAudioID)
		s.update(func() { s.applyDeleteCloud(err) })
	}()
}

func (s *Shell) applyDeleteCloud(err error) {
	s.cloudBusy = false
	if err != nil {
		log.Printf("ui: 删除云盘文件失败: %v", err)
		s.notice = "删除云盘文件失败：" + s.briefReason(err)
		s.refresh()
		return
	}
	s.notice = "已删除云盘文件"
	s.reloadCloud()
}

// ---------------- 页面渲染 ----------------

func (s *Shell) cloudPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "云盘", "音乐云盘里的歌曲", func() {
			if s.loggedIn {
				if iconButton(c, iconRefresh, "刷新", "刷新云盘").Clicked() {
					s.reloadCloud()
				}
			}
		}, func() {
			if s.loggedIn {
				s.cloudUploadAction(c)
			}
		})

		if !s.loggedIn {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, "未登录：云盘需要酷狗账号。扫码登录后这里会列出你云盘里的歌曲。").
					TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				if primaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}

		if line := s.cloudQuotaLine(); line != "" {
			s.cloudQuotaCard(c, t, line)
		}

		p := &s.cloudRows
		if p.state == stateLoading {
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "云盘加载中…")
			return
		}
		if stateView(c, p.state, p.err, "云盘里还没有歌曲：可在酷狗 App 上传后点「刷新」", stateViewText{
			loading:     "云盘加载中…",
			errorMsg:    "云盘加载失败：" + p.err + "。可点「刷新」重试",
			unavailable: p.err,
			idle:        "尚未加载：可点「刷新」开始",
		}) {
			return
		}
		s.cloudTrackRows(c, t, &p.list, p.rows)
		if p.moreErr != "" {
			ui.Text(c, "加载更多失败："+p.moreErr+"。可再点一次重试").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
		if p.hasMore() {
			if p.more {
				ui.Text(c, "加载更多…").TextColor(t.TextMuted).FontSize(CaptionSize)
			} else if pillButton(c, iconChevronDown, "加载更多", t.SurfaceHover, t.Text).Clicked() {
				s.loadMoreCloud()
			}
		}
	})
}

// cloudQuotaCard 是 Cloudy 的配额卡：一行说明 + 6 高圆角用量条。
// 没有总量时只显示文字，不画一条会误导的满格进度。
func (s *Shell) cloudQuotaCard(c *ui.Context, t *ui.Theme, line string) {
	ui.Column(c).FillWidth().Gap(8).Padding(14, 16).Radius(CardRadius).
		Background(t.Surface).Children(func() {
		ui.Text(c, line).TextColor(t.TextMuted).FontSize(CaptionSize)
		q := s.cloudQuota
		if q.TotalBytes > 0 {
			used := float32(q.UsedBytes) / float32(q.TotalBytes)
			if used < 0 {
				used = 0
			}
			if used > 1 {
				used = 1
			}
			bar := ui.Box(c).FillWidth().Height(6).Radius(999).Background(t.Border)
			bar.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * used, H: r.H}, t.Accent, 999)
			})
		}
	})
}

// cloudQuotaLine 拼「已用 X / Y · N 个文件」；缺哪项跳过哪项，全缺返回空串。
func (s *Shell) cloudQuotaLine() string {
	q := s.cloudQuota
	parts := make([]string, 0, 2)
	switch {
	case q.TotalBytes > 0:
		parts = append(parts, "已用 "+formatBytes(q.UsedBytes)+" / "+formatBytes(q.TotalBytes))
	case q.UsedBytes > 0:
		parts = append(parts, "已用 "+formatBytes(q.UsedBytes))
	}
	if q.FileCount > 0 {
		parts = append(parts, fmt.Sprintf("%d 个文件", q.FileCount))
	}
	return strings.Join(parts, " · ")
}

// cloudTrackRows 渲染云盘文件行：整行点击用云盘取址播放；右侧可选「删除」，
// 点一次进入二次确认。删除按钮是行内独立元素，不触发整行 RowClicked。
func (s *Shell) cloudTrackRows(c *ui.Context, t *ui.Theme, list *ui.ListState, rows []CloudTrack) {
	playingID := ""
	if s.cloudPlaying && s.nowPlaying.ID != "" {
		playingID = s.nowPlaying.ID
	}
	ui.List(c, list, len(rows), func(i int) {
		track := rows[i]
		idx := i
		playing := playingID != "" && track.Song.ID == playingID
		body := ui.Row(c).FillWidth().Gap(6).Padding(4, 8).Radius(ControlRadius)
		body = body.Background(body.AnimateColor("bg",
			rowHoverBackground(t, playing, body.Hovered()), motionAnim(motionHover)))
		body.Children(func() {
			line := fmt.Sprintf("%d. %s  ·  %s", i+1, songTitle(track.Song), artistsOf(track.Song))
			if track.Song.AlbumTitle != nil && *track.Song.AlbumTitle != "" {
				line += "  ·  " + *track.Song.AlbumTitle
			}
			if track.Song.DurationMS != nil {
				line += "  ·  " + formatDuration(time.Duration(*track.Song.DurationMS)*time.Millisecond)
			}
			if track.SizeText != "" {
				line += "  ·  " + track.SizeText
			}
			if ui.Text(c, line).Grow(1).MaxLines(1).RowClicked() {
				s.playCloudRows(rows, idx)
			}
			if s.deps.DeleteCloud != nil && track.FileID != 0 {
				s.cloudDeleteControls(c, t, track)
			}
		})
	}).Grow(1)
}

// cloudDeleteControls 渲染行内删除按钮；确认态就地换成「确认删除/取消」。
func (s *Shell) cloudDeleteControls(c *ui.Context, t *ui.Theme, track CloudTrack) {
	if s.cloudDeleteConfirm == track.FileID {
		if s.cloudBusy {
			ui.Text(c, "删除中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if dangerButton(c, "确认删除").Clicked() {
			s.confirmDeleteCloudTrack(track.FileID, track.AlbumAudioID)
		}
		if pillButton(c, nil, "取消", c.Theme().SurfaceHover, c.Theme().Text).Clicked() {
			s.cancelDeleteCloudTrack()
		}
		return
	}
	if s.cloudBusy {
		return
	}
	if iconButton(c, iconTrash, "删除", "删除云盘文件").Clicked() {
		s.requestDeleteCloudTrack(track.FileID)
	}
}

// formatBytes 把字节数渲染成 B/KB/MB/GB/...（1024 进制，保留一位小数）。
func formatBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
