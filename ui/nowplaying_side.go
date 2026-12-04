package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// npQueuePane 是待播清单：整队列列表，当前行高亮、点击切歌；与播放栏队列
// 抽屉共用同一套移出/清空/拖动排序。
func (s *Shell) npQueuePane(c *ui.Context, accent, white ui.Color) {
	items := []domain.SearchSong(nil)
	if s.queue != nil {
		items = s.queue.Items()
	}
	st := queueStageStyle(accent, white)
	ui.Column(c).FillWidth().FillHeight().Padding(24, max(float32(40), 0), 24, max(float32(40), 0)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, "待播清单 · "+strconv.Itoa(len(items))).
				FontSize(SectionSize).FontWeight(700).TextColor(white).Grow(1)
			s.queueClearEntry(c, st)
		})
		s.queueClearConfirmRow(c, st)
		if len(items) == 0 {
			cloudyEmpty(c, queueEmptyText())
			return
		}
		s.queueListBody(c, &s.npQueueList, st)
	})
}

// countLabel 把计数格式化成 0 / N / N万。
func countLabel(n uint64) string {
	if n == 0 {
		return "0"
	}
	if n >= 10000 {
		return fmt.Sprintf("%.1f万", float64(n)/10000)
	}
	return strconv.FormatUint(n, 10)
}

// openNpComments 打开评论抽屉并加载当前曲目评论。
func (s *Shell) openNpComments() {
	if !s.hasPlaying {
		return
	}
	mixID, ok := parseMixSongID(s.nowPlaying.ID)
	if !ok {
		s.notice = "这首歌没有可用的评论标识"
		s.refresh()
		return
	}
	s.npComments = true
	if s.songInfoSongID != mixID || len(s.comments) == 0 {
		s.songInfoSongID = mixID
		s.loadComments(mixID)
	}
	s.refresh()
}

// npCommentDrawer 是右侧评论抽屉：读一页 + 发 + 回复 + 删除（二次确认）。
func (s *Shell) npCommentDrawer(c *ui.Context, w, h float32, white ui.Color) {
	dw := npDrawerW(w)
	ui.Box(c.Key("np-drawer")).Absolute().Right(0).Top(52).Width(dw).Height(h - 52).
		Background(ui.RGBA(12, 12, 16, 0.72)).Children(func() {
		ui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				title := "评论"
				if s.commentTotal > 0 {
					title = "评论 · " + strconv.FormatUint(s.commentTotal, 10)
				}
				ui.Text(c, title).FontSize(16).FontWeight(700).TextColor(white).Grow(1)
				if iconButtonColor(c, iconClose, "关闭评论", "关闭评论", white.Alpha(0.8)).Clicked() {
					s.npComments = false
					s.refresh()
				}
			})
			ui.Box(c).Grow(1).Children(func() {
				s.npCommentList(c, white)
			})
			s.npCommentComposer(c, white)
		})
	})
}

// npCommentList 是评论列表（滚动）。
func (s *Shell) npCommentList(c *ui.Context, white ui.Color) {
	if stateView(c, s.commentState, s.commentErr, "还没有评论，来发第一条吧", stateViewText{
		loading:     "评论加载中…",
		errorMsg:    "评论加载失败：" + s.commentErr,
		unavailable: s.commentErr,
	}) {
		return
	}
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			for _, row := range s.comments {
				comment := row
				name := comment.UserName
				if name == "" {
					name = "匿名用户"
				}
				ui.Column(c).FillWidth().Gap(3).Padding(8).Radius(10).
					Background(white.Alpha(0.05)).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, name).FontSize(12).FontWeight(600).TextColor(white.Alpha(0.9)).MaxLines(1)
						if comment.CreatedAt != "" {
							ui.Text(c, comment.CreatedAt).FontSize(10).TextColor(white.Alpha(0.45)).MaxLines(1)
						}
					})
					if strings.TrimSpace(comment.ParentContent) != "" {
						ui.Text(c, "回复："+comment.ParentContent).FontSize(11).
							TextColor(white.Alpha(0.5)).MaxLines(1)
					}
					ui.Text(c, comment.Content).FontSize(13).TextColor(white.Alpha(0.88)).Wrap()
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						if comment.ReplyCount != nil && *comment.ReplyCount > 0 {
							ui.Text(c, strconv.FormatUint(*comment.ReplyCount, 10)+" 回复").
								FontSize(10).TextColor(white.Alpha(0.45))
						}
						if s.commentDeleteID == comment.ID {
							ui.Text(c, "确认删除？").FontSize(10).TextColor(white.Alpha(0.6))
							if s.commentBusy {
								return
							}
							if dangerButton(c, "删除").Clicked() {
								s.confirmDelete()
							}
							if pillButton(c, nil, "取消", white.Alpha(0.1), white).Clicked() {
								s.cancelDelete()
							}
							return
						}
						if s.commentBusy {
							return
						}
						if s.deps.ReplyComment != nil && s.commentsResourceID != "" {
							if pillButton(c, nil, "回复", white.Alpha(0.1), white).Clicked() {
								s.beginReply(comment)
								s.refresh()
							}
						}
						if comment.Mine && s.deps.DeleteComment != nil && s.commentsResourceID != "" {
							if pillButton(c, nil, "删除", white.Alpha(0.1), white).Clicked() {
								s.requestDelete(comment.ID)
							}
						}
					})
				})
			}
			if s.commentHasMore || s.commentLoadingMore {
				ui.Row(c).FillWidth().Justify(ui.Center).Padding(4, 4).Children(func() {
					if s.commentLoadingMore {
						ui.Text(c, "加载中…").FontSize(11).TextColor(white.Alpha(0.5))
					} else if pillButton(c, nil, "加载更多", white.Alpha(0.1), white).Clicked() {
						s.loadMoreComments()
					}
				})
			}
		})
	})
}

// npCommentComposer 是回复/发表输入框。
func (s *Shell) npCommentComposer(c *ui.Context, white ui.Color) {
	if !s.loggedIn {
		ui.Text(c, "登录后才能发表评论").FontSize(11).TextColor(white.Alpha(0.5))
		return
	}
	if s.commentReplyActive {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			target := s.commentReplyTarget
			label := "回复 " + target.UserName + "："
			ui.Text(c, label).FontSize(11).TextColor(white.Alpha(0.55))
			ui.Row(c).Gap(6).Children(func() {
				in := ui.TextInput(c, &s.commentReplyInput).Placeholder("写下你的回复…").Label("回复内容").Grow(1)
				submit := primaryButton(c, "发送回复").Clicked() || in.Submitted()
				if s.commentBusy {
					return
				}
				if submit {
					s.submitReply()
				}
				if iconButtonColor(c, iconClose, "取消回复", "取消回复", white.Alpha(0.7)).Clicked() {
					s.cancelReply()
				}
			})
		})
		return
	}
	ui.Row(c).Gap(6).Children(func() {
		in := ui.TextInput(c, &s.commentInput).Placeholder("写评论…").Label("评论内容").Grow(1)
		submit := primaryButton(c, "发送").Clicked() || in.Submitted()
		if s.commentBusy {
			return
		}
		if submit {
			s.submitComment()
		}
	})
}

// npSideMax 是封面列最大宽。
func npSideMax(w float32) float32 { return min(w*0.34, 540) }
