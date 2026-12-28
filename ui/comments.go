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
	ID            string
	ThreadID      string
	ParentID      string
	ParentUserID  string
	ParentContent string
	UserID        string
	UserName      string
	AvatarURL     string
	Content       string
	CreatedAt     string
	Likes         *uint64
	ReplyCount    *uint64
	Images        []CommentImage
	Mine          bool
}

const commentPageSize = 20

// commentTargetOrDefault 返回当前评论资源 id：优先 commentTargetID（歌曲资料页
// 与 MV 页都显式设置）；为空时回落到 songInfoSongID，兼容直接设置该字段的路径。
func (s *Shell) commentTargetOrDefault() uint64 {
	if s.commentTargetID != 0 {
		return s.commentTargetID
	}
	return s.songInfoSongID
}

// commentResourceOrDefault 返回当前评论资源类型，空时回落到 music。
func (s *Shell) commentResourceOrDefault() string {
	if r := strings.TrimSpace(s.commentResource); r != "" {
		return r
	}
	return "music"
}

// setCommentTarget 切换当前评论目标；目标变化时清空已上传配图，避免把
// 上一首歌/MV 的图片带进新目标。
func (s *Shell) setCommentTarget(resource string, id uint64) {
	resource = strings.TrimSpace(resource)
	if resource == "" {
		resource = "music"
	}
	if s.commentResource == resource && s.commentTargetID == id {
		return
	}
	s.commentResource = resource
	s.commentTargetID = id
	// 新目标作废旧目标的评论写结果；旧回调不能清空新目标的输入/忙碌态。
	s.commentGen++
	s.commentWriteGen++
	s.commentBusy = false
	s.commentReplyActive = false
	s.commentDeleteID = ""
	s.resetCommentAttach()
}

// loadComments 读一页歌曲（music 资源）的评论。targetID 是当前曲目 MixSongID，
// hash 是歌曲 hash（comment_music_main 主路径的 extdata）。
func (s *Shell) loadComments(songID uint64, hash string) {
	s.setCommentTarget("music", songID)
	s.commentHash = strings.TrimSpace(hash)
	s.loadCommentPage()
}

// loadVideoComments 读 MV 关联歌曲的评论：评论资源仍是 music，id 用视频详情的
// 关联歌曲 album_audio_id（video_detail 的 SongID），因为酷狗无视频评论资源。
func (s *Shell) loadVideoComments(id uint64) {
	s.setCommentTarget("music", id)
	s.commentHash = ""
	s.loadCommentPage()
}

func (s *Shell) loadCommentPage() {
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
	resource := s.commentResourceOrDefault()
	id := strconv.FormatUint(s.commentTargetOrDefault(), 10)
	hash := s.commentHash
	go func() {
		rows, resourceID, total, err := fetch(context.Background(), resource, id, hash, 1, commentPageSize)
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
		s.commentErr = s.briefReason(err)
		return
	}
	s.commentsResourceID = resourceID
	s.commentTotal = total
	s.commentPage = 1
	if len(rows) == 0 {
		s.comments = nil
		s.commentHasMore = false
		s.commentState = stateEmpty
		return
	}
	s.comments = rows
	s.commentHasMore = uint64(len(rows)) < total
	s.commentState = stateLoaded
}

// loadMoreComments 追加下一页评论（分页）；用同一 generation 丢弃过期结果。
func (s *Shell) loadMoreComments() {
	if s.commentLoadingMore || !s.commentHasMore || s.deps.Comments == nil || s.commentTargetOrDefault() == 0 {
		return
	}
	gen := s.commentGen
	fetch := s.deps.Comments
	resource := s.commentResourceOrDefault()
	id := strconv.FormatUint(s.commentTargetOrDefault(), 10)
	hash := s.commentHash
	next := s.commentPage + 1
	s.commentLoadingMore = true
	s.refresh()
	go func() {
		rows, resourceID, total, err := fetch(context.Background(), resource, id, hash, next, commentPageSize)
		s.update(func() { s.applyMoreComments(gen, next, rows, resourceID, total, err) })
	}()
}

func (s *Shell) applyMoreComments(gen uint64, page uint32, rows []CommentRow, resourceID string, total uint64, err error) {
	if gen != s.commentGen {
		return
	}
	s.commentLoadingMore = false
	if err != nil {
		log.Printf("ui: 加载更多评论失败: %v", err)
		s.notice = "加载更多评论失败：" + s.briefReason(err)
		s.refresh()
		return
	}
	if resourceID != "" {
		s.commentsResourceID = resourceID
	}
	s.commentTotal = total
	s.commentPage = page
	s.comments = append(s.comments, rows...)
	s.commentHasMore = uint64(len(s.comments)) < total
	s.refresh()
}

// submitComment 发送一条当前曲目的评论（可带已上传配图）。
func (s *Shell) submitComment() {
	if s.commentBusy {
		return
	}
	content := strings.TrimSpace(s.commentInput)
	images := append([]CommentImage(nil), s.commentAttach...)
	if content == "" && len(images) == 0 {
		s.notice = "评论不能为空"
		s.refresh()
		return
	}
	if s.deps.SendComment == nil {
		s.notice = "未接入评论服务"
		s.refresh()
		return
	}
	if s.commentTargetOrDefault() == 0 {
		s.notice = "当前内容没有可用的评论标识"
		s.refresh()
		return
	}
	send := s.deps.SendComment
	songID := s.commentTargetOrDefault()
	name := songTitle(s.nowPlaying)
	writeGen := s.commentWriteGen
	s.commentBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := send(context.Background(), s.commentResourceOrDefault(), "", songID, name, content, images)
		s.update(func() { s.applyCommentWrite(writeGen, "评论已提交，等待审核", err) })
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
	writeGen := s.commentWriteGen
	s.commentBusy = true
	s.notice = ""
	s.refresh()
	go func() {
		err := reply(context.Background(), s.commentResourceOrDefault(), resID, target.ThreadID, target.ID, target.UserName, target.Content, name, content)
		s.update(func() { s.applyCommentWrite(writeGen, "回复已提交，等待审核", err) })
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
	writeGen := s.commentWriteGen
	s.commentBusy = true
	s.commentDeleteID = ""
	s.notice = ""
	s.refresh()
	go func() {
		err := del(context.Background(), s.commentResourceOrDefault(), resID, commentID, threadID)
		s.update(func() { s.applyCommentWrite(writeGen, "已删除评论", err) })
	}()
}

func (s *Shell) applyCommentWrite(writeGen uint64, okMessage string, err error) {
	if writeGen != s.commentWriteGen {
		return // 评论目标已切换：旧目标的结果不落到新目标
	}
	s.commentBusy = false
	s.commentReplyActive = false
	s.commentReplyInput = ""
	if err != nil {
		log.Printf("ui: 评论写失败: %v", err)
		s.notice = "操作失败：" + s.briefReason(err)
		s.refresh()
		return
	}
	s.commentInput = ""
	s.commentAttach = nil
	s.notice = okMessage
	if s.commentTargetOrDefault() != 0 {
		s.loadCommentPage()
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
			s.rollCount(c, title, SectionSize, 700, t.Text).
				LetterSpacing(-0.3).Margin(0, 0, 8, 0)
			ui.Spacer(c).Grow(1)
			if s.deps.CommentsRank != nil && s.page != pageMV {
				hotBg := t.SurfaceHover
				if !s.commentSortNewest {
					hotBg = t.Accent
				}
				newBg := t.SurfaceHover
				if s.commentSortNewest {
					newBg = t.Accent
				}
				if pillButton(c, nil, "热门", hotBg, t.Text).Clicked() {
					s.loadRankedComments(false)
				}
				if pillButton(c, nil, "最新", newBg, t.Text).Clicked() {
					s.loadRankedComments(true)
				}
			}
			if iconButton(c, iconRefresh, "刷新评论", "刷新评论").Clicked() && s.commentTargetOrDefault() != 0 {
				s.loadCommentPage()
			}
		})

		if s.commentState == stateLoading {
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 4, "评论加载中…")
			return
		}
		if stateView(c, s.commentState, s.commentErr, "还没有评论，来发第一条吧",
			stateViewText{errorMsg: "评论加载失败：" + s.commentErr, unavailable: s.commentErr}) {
			return
		}

		for _, row := range s.comments {
			comment := row
			name := comment.UserName
			if name == "" {
				name = "匿名用户"
			}
			ui.Row(c).FillWidth().Gap(10).Padding(6, 8).
				Background(t.Surface).Radius(CardRadius).Children(func() {
				// 头像：有图用圆封面，无图用首字母头像。
				if comment.AvatarURL != "" {
					s.coverElem(c, comment.AvatarURL, 36, 36, CoverCircle)
				} else {
					ui.Avatar(c, name, nil)
				}
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					// 昵称 + 时间 + 点赞数
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, name).FontSize(CaptionSize).Bold().MaxLines(1)
						if comment.CreatedAt != "" {
							ui.Text(c, comment.CreatedAt).TextColor(t.TextMuted).
								FontSize(CaptionSize).MaxLines(1)
						}
						ui.Spacer(c).Grow(1)
						if comment.Likes != nil && *comment.Likes > 0 {
							ui.Text(c, "赞 "+strconv.FormatUint(*comment.Likes, 10)).
								TextColor(t.TextMuted).FontSize(CaptionSize)
						}
					})
					// 楼层回复引用
					if strings.TrimSpace(comment.ParentContent) != "" {
						ui.Text(c, "回复："+comment.ParentContent).
							TextColor(t.TextMuted).FontSize(CaptionSize).MaxLines(1).Wrap()
					}
					ui.Text(c, comment.Content).FontSize(BodySize).Wrap()
					s.commentImagesRow(c, comment.Images)
					// 元信息 + 操作
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						if comment.ReplyCount != nil && *comment.ReplyCount > 0 {
							ui.Text(c, strconv.FormatUint(*comment.ReplyCount, 10)+" 回复").
								TextColor(t.TextMuted).FontSize(CaptionSize)
						}
						if s.commentDeleteID == comment.ID {
							ui.Text(c, "确认删除该评论？").TextColor(t.TextMuted).FontSize(CaptionSize)
							if s.commentBusy {
								ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
								return
							}
							if dangerButton(c, "确认删除").Clicked() {
								s.confirmDelete()
							}
							if pillButton(c, nil, "取消", t.SurfaceHover, t.Text).Clicked() {
								s.cancelDelete()
							}
							return
						}
						if s.commentBusy {
							ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
							return
						}
						if s.deps.ReplyComment != nil && s.commentsResourceID != "" {
							if pillButton(c, nil, "回复", t.SurfaceHover, t.Text).Clicked() {
								s.beginReply(comment)
							}
						}
						if comment.Mine && s.deps.DeleteComment != nil && s.commentsResourceID != "" {
							if pillButton(c, nil, "删除", t.SurfaceHover, t.Text).Clicked() {
								s.requestDelete(comment.ID)
							}
						}
					})
				})
			})
		}

		// 分页：还有更多时提供「加载更多评论」。
		if s.commentHasMore || s.commentLoadingMore {
			ui.Row(c).FillWidth().Justify(ui.Center).Padding(4, 4).Children(func() {
				if s.commentLoadingMore {
					ui.Text(c, "加载中…").TextColor(t.TextMuted).FontSize(CaptionSize)
				} else if pillButton(c, nil, "加载更多评论", t.SurfaceHover, t.Text).Clicked() {
					s.loadMoreComments()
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
					submit := primaryButton(c, "发送回复").Clicked() || in.Submitted()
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
		if s.deps.UploadCommentImage != nil && s.deps.PickCommentImageFile != nil {
			s.commentAttachRow(c, t)
		}
		ui.Row(c).Gap(8).Children(func() {
			in := ui.TextInput(c, &s.commentInput).Placeholder("写评论…").Label("评论内容").Width(420)
			submit := primaryButton(c, "发送").Clicked() || in.Submitted()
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
