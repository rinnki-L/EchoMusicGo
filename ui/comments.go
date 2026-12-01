package ui

// B4：歌曲资料页的评论区块（读一页 + 发评论 + 楼层回复 + 删除，删除二次确认）。
//
// 入口跟随「歌曲资料」页：当前曲目的 MixSongID 即评论资源 id。读用 comment_music，
// 写用 comment_music_send / comment_floor_send / comment_music_del 经 services 编排。
// 评论写是真实发帖/删帖，删除必须二次确认；错误/日志不写凭证。

import (
	"context"
	"log"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// CommentRow 是一条评论的界面 view model。
type CommentRow struct {
	ID         string
	ThreadID   string
	ParentID   string
	UserID     string
	UserName   string
	Content    string
	CreatedAt  string
	ReplyCount *uint64
	Mine       bool
}

const commentPageSize = 20

// loadComments 读一页当前曲目的评论（resource=music）。
func (s *Shell) loadComments(songID uint64) {
	s.commentGen++
	gen := s.commentGen
	s.commentErr = ""
	if s.deps.Comments == nil {
		s.commentState = stateUnavailable
		s.commentErr = "未接入评论服务"
		return
	}
	s.commentState = stateLoading
	fetch := s.deps.Comments
	id := strconv.FormatUint(songID, 10)
	go func() {
		rows, resourceID, total, err := fetch(context.Background(), "music", id, 1, commentPageSize)
		s.update(func() { s.applyComments(gen, rows, resourceID, total, err) })
	}()
}

func (s *Shell) applyComments(gen uint64, rows []CommentRow, resourceID string, total uint64, err error) {
	if gen != s.commentGen {
		return
	}
	if err != nil {
		log.Printf("ui: 评论加载失败: %v", err)
		s.commentState = stateError
		s.commentErr = briefReason(err)
		return
	}
	s.commentsResourceID = resourceID
	s.commentTotal = total
	if len(rows) == 0 {
		s.comments = nil
		s.commentState = stateEmpty
		return
	}
	s.comments = rows
	s.commentState = stateLoaded
}

// submitComment 发送一条当前曲目的评论。
func (s *Shell) submitComment() {
	if s.commentBusy {
		return
	}
	content := strings.TrimSpace(s.commentInput)
	if content == "" {
		s.notice = "评论不能为空"
		s.refresh()
		return
	}
	if s.deps.SendComment == nil {
		s.notice = "未接入评论服务"
		s.refresh()
		return
	}
	if s.songInfoSongID == 0 {
		s.notice = "当前曲目没有可用的评论标识"
		s.refresh()
		return
	}
	send := s.deps.SendComment
	songID := s.songInfoSongID
	name := songTitle(s.nowPlaying)
	s.commentBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := send(context.Background(), "music", "", songID, name, content)
		s.update(func() { s.applyCommentWrite("评论已提交，等待审核", err) })
	}()
}

// beginReply 打开某条评论的回复输入。
func (s *Shell) beginReply(row CommentRow) {
	s.commentReplyActive = true
	s.commentReplyTarget = row
	s.commentReplyInput = ""
	s.commentDeleteID = ""
	s.refresh()
}

func (s *Shell) cancelReply() {
	s.commentReplyActive = false
	s.commentReplyInput = ""
	s.refresh()
}

// submitReply 发送楼层回复。
func (s *Shell) submitReply() {
	if s.commentBusy {
		return
	}
	content := strings.TrimSpace(s.commentReplyInput)
	if content == "" {
		s.notice = "回复不能为空"
		s.refresh()
		return
	}
	if s.deps.ReplyComment == nil {
		s.notice = "未接入回复服务"
		s.refresh()
		return
	}
	if s.commentsResourceID == "" {
		s.notice = "评论资源标识缺失，暂时无法回复"
		s.refresh()
		return
	}
	target := s.commentReplyTarget
	resID := s.commentsResourceID
	name := songTitle(s.nowPlaying)
	reply := s.deps.ReplyComment
	s.commentBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := reply(context.Background(), "music", resID, target.ThreadID, target.ID, target.UserName, target.Content, name, content)
		s.update(func() { s.applyCommentWrite("回复已提交，等待审核", err) })
	}()
}

// requestDelete 进入删除二次确认。
func (s *Shell) requestDelete(commentID string) {
	if commentID == "" || s.commentBusy {
		return
	}
	s.commentDeleteID = commentID
	s.commentReplyActive = false
	s.refresh()
}

func (s *Shell) cancelDelete() {
	s.commentDeleteID = ""
	s.refresh()
}

// confirmDelete 二次确认后删除。
func (s *Shell) confirmDelete() {
	if s.commentBusy || s.deps.DeleteComment == nil {
		return
	}
	commentID := s.commentDeleteID
	if commentID == "" {
		return
	}
	if s.commentsResourceID == "" {
		s.notice = "评论资源标识缺失，暂时无法删除"
		s.refresh()
		return
	}
	var threadID string
	for _, row := range s.comments {
		if row.ID == commentID {
			threadID = row.ThreadID
			break
		}
	}
	resID := s.commentsResourceID
	del := s.deps.DeleteComment
	s.commentBusy = true
	s.commentDeleteID = ""
	s.notice = ""
	s.refresh()
	go func() {
		err := del(context.Background(), "music", resID, commentID, threadID)
		s.update(func() { s.applyCommentWrite("已删除评论", err) })
	}()
}

func (s *Shell) applyCommentWrite(okMessage string, err error) {
	s.commentBusy = false
	s.commentReplyActive = false
	s.commentReplyInput = ""
	if err != nil {
		log.Printf("ui: 评论写失败: %v", err)
		s.notice = "操作失败：" + briefReason(err)
		s.refresh()
		return
	}
	s.commentInput = ""
	s.notice = okMessage
	if s.songInfoSongID != 0 {
		s.loadComments(s.songInfoSongID)
	}
	s.refresh()
}

// commentsSection 画评论区块（标题 + 三态 + 列表 + 回复/删除控件 + 发送框）。
func (s *Shell) commentsSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			title := "评论"
			if s.commentTotal > 0 {
				title = "评论 · " + strconv.FormatUint(s.commentTotal, 10)
			}
			ui.Text(c, title).FontSize(SectionSize).Bold().Grow(1)
			if iconButton(c, iconRefresh, "刷新评论", "刷新评论").Clicked() && s.songInfoSongID != 0 {
				s.loadComments(s.songInfoSongID)
			}
		})

		if stateView(c, s.commentState, s.commentErr, "还没有评论，来发第一条吧",
			stateViewText{loading: "评论加载中…", errorMsg: "评论加载失败：" + s.commentErr, unavailable: s.commentErr}) {
			return
		}

		for _, row := range s.comments {
			comment := row
			ui.Row(c).FillWidth().Gap(6).Padding(4, 6).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					name := comment.UserName
					if name == "" {
						name = "匿名用户"
					}
					ui.Text(c, name+"："+comment.Content).FontSize(CaptionSize).Wrap()
					meta := comment.CreatedAt
					if comment.ReplyCount != nil && *comment.ReplyCount > 0 {
						if meta != "" {
							meta += " · "
						}
						meta += strconv.FormatUint(*comment.ReplyCount, 10) + " 回复"
					}
					if meta != "" {
						ui.Text(c, meta).TextColor(t.TextMuted).FontSize(CaptionSize)
					}
					if s.commentDeleteID == comment.ID {
						ui.Row(c).Gap(8).Children(func() {
							ui.Text(c, "确认删除该评论？").TextColor(t.TextMuted).FontSize(CaptionSize)
							if s.commentBusy {
								ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
								return
							}
							if ui.PrimaryButton(c, "确认删除").Clicked() {
								s.confirmDelete()
							}
							if iconButton(c, iconClose, "取消删除", "取消删除").Clicked() {
								s.cancelDelete()
							}
						})
					}
				})
				if s.commentBusy || s.commentDeleteID == comment.ID {
					return
				}
				if s.deps.ReplyComment != nil && s.commentsResourceID != "" {
					if iconButton(c, iconLyrics, "回复", "回复该评论").Clicked() {
						s.beginReply(comment)
					}
				}
				if comment.Mine && s.deps.DeleteComment != nil && s.commentsResourceID != "" {
					if iconButton(c, iconTrash, "删除", "删除该评论").Clicked() {
						s.requestDelete(comment.ID)
					}
				}
			})
		}

		if s.commentReplyActive {
			ui.Column(c).FillWidth().Gap(4).Padding(6, 8).Background(t.Surface).Radius(CardRadius).Children(func() {
				target := s.commentReplyTarget
				label := "回复 " + target.UserName + "："
				if target.UserName == "" {
					label = "回复："
				}
				ui.Text(c, label).TextColor(t.TextMuted).FontSize(CaptionSize)
				ui.Row(c).Gap(8).Children(func() {
					in := ui.TextInput(c, &s.commentReplyInput).Placeholder("写下你的回复…").Label("回复内容").Width(420)
					submit := ui.PrimaryButton(c, "发送回复").Clicked() || in.Submitted()
					if s.commentBusy {
						ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
						return
					}
					if submit {
						s.submitReply()
					}
					if iconButton(c, iconClose, "取消回复", "取消回复").Clicked() {
						s.cancelReply()
					}
				})
			})
		}

		if !s.loggedIn {
			ui.Text(c, "登录后才能发表评论").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		ui.Row(c).Gap(8).Children(func() {
			in := ui.TextInput(c, &s.commentInput).Placeholder("写评论…").Label("评论内容").Width(420)
			submit := ui.PrimaryButton(c, "发送").Clicked() || in.Submitted()
			if s.commentBusy {
				ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
				return
			}
			if submit {
				s.submitComment()
			}
		})
	})
}
