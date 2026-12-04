package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// npQueuePane 是待播清单（Cloudy ui_queue.go 的移植）：表头计数 + 添加歌单 +
// 清空；两行歌曲行（封面/歌名/歌手/时长/移出）、当前曲 accent 高亮、点行切歌、
// 拖动排序；空队列时列出我的歌单，点一个从第一首开始播。
func (s *Shell) npQueuePane(c *ui.Context, accent, white ui.Color) {
	if s.queue == nil {
		cloudyEmpty(c, "未接入播放队列")
		return
	}
	items := s.queue.Items()
	st := queueStageStyle(accent, white)
	ui.Column(c).FillWidth().FillHeight().Padding(22, max(float32(40), 0), 22, max(float32(40), 0)).
		Children(func() {
			if len(items) > 0 {
				s.queueHead(c, st, items)
				s.queueClearConfirmRow(c, st)
			}
			if s.queueAdding {
				s.queueAddDrawer(c, st)
			}
			if len(items) == 0 {
				s.npQueueEmpty(c, st, white)
				return
			}
			s.queueListBody(c, &s.npQueueList, st)
		})
}

// queueHead 是待播清单的表头：共 N 首、接下来 N 首，添加歌单与清空。
func (s *Shell) queueHead(c *ui.Context, st queueStyle, items []domain.SearchSong) {
	cur := s.queue.Index()
	left := len(items) - max(cur, 0) - 1
	if s.queue.Detached() {
		left = len(items) - max(cur, 0)
	}
	left = max(left, 0)
	ui.Row(c).FillWidth().Height(40).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, fmt.Sprintf("共 %d 首 · 接下来 %d 首", len(items), left)).
			FontSize(13).TextColor(st.muted).Grow(1).MinWidth(0).SingleLine().
			Tooltip("拖动歌曲可调整顺序")
		add := iconButtonColor(c, iconPlus, "添加歌单", "添加歌单到播放队列", st.text)
		if s.queueAdding {
			add = add.Background(st.surface)
		}
		if add.Clicked() {
			if !s.loggedIn {
				s.queueAdding = false
				s.notice = "登录后才能添加歌单"
				s.refresh()
			} else {
				s.queueAdding = !s.queueAdding
				if s.queueAdding {
					s.ensureQueueLists()
				}
				s.refresh()
			}
		}
		s.queueClearEntry(c, st)
	})
}

// queueAddDrawer 是表头下的「添加歌单到播放列表」抽屉：只列我的歌单，
// 选中一个就把它全部歌曲追加到队列末尾。
func (s *Shell) queueAddDrawer(c *ui.Context, st queueStyle) {
	s.ensureQueueLists()
	ui.Box(c).FillWidth().Radius(14).Background(st.surface).Padding(10).Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "添加歌单到播放列表").FontSize(12).FontWeight(600).
					TextColor(st.muted).Grow(1)
				if iconButtonColor(c, iconClose, "关闭添加歌单", "关闭", st.muted).Clicked() {
					s.queueAdding = false
					s.refresh()
				}
			})
			switch s.queueListsState {
			case stateLoading:
				ui.Text(c, "正在载入我的歌单…").FontSize(12).TextColor(st.muted)
				return
			case stateError:
				ui.Text(c, "歌单载入失败："+s.queueListsErr).FontSize(12).TextColor(st.muted)
				return
			case stateUnavailable:
				ui.Text(c, "未接入歌单服务").FontSize(12).TextColor(st.muted)
				return
			}
			if len(s.queueLists) == 0 {
				ui.Text(c, "没有可添加的歌单").FontSize(12).TextColor(st.muted)
				return
			}
			height := min(float32(210), float32(len(s.queueLists))*42+8)
			ui.Box(c).FillWidth().Height(height).Children(func() {
				ui.Scroll(c).FillWidth().FillHeight().Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for _, row := range s.queueLists {
							s.queuePlaylistRow(c, st, row, false)
						}
					})
				})
			})
		})
	})
}

// npQueueEmpty 是空队列：登录后列出我的歌单，点一个从第一首开始播。
func (s *Shell) npQueueEmpty(c *ui.Context, st queueStyle, white ui.Color) {
	if !s.loggedIn {
		cloudyEmpty(c, queueEmptyText())
		return
	}
	s.ensureQueueLists()
	switch s.queueListsState {
	case stateLoading:
		cloudyEmpty(c, "正在载入我的歌单…")
		return
	case stateError:
		cloudyEmpty(c, "歌单载入失败："+s.queueListsErr)
		return
	case stateUnavailable:
		cloudyEmpty(c, queueEmptyText())
		return
	}
	if len(s.queueLists) == 0 {
		cloudyEmpty(c, queueEmptyText())
		return
	}
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Padding(20, 8, 12, 8).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "还没有要播放的歌曲").FontSize(13).TextColor(st.muted)
			ui.Text(c, "从你的歌单开始播放").FontSize(12).TextColor(st.muted.Alpha(0.7))
		})
		ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				for _, row := range s.queueLists {
					s.queuePlaylistRow(c, st, row, true)
				}
			})
		})
	})
}

// queuePlaylistRow 是一行歌单：添加抽屉里追加到队尾，空队列里整张开始播放。
func (s *Shell) queuePlaylistRow(c *ui.Context, st queueStyle, row PlaylistRow, play bool) {
	busy := s.queuePlaylistID == row.CloudListID && row.CloudListID != 0
	label := "加入播放队列 " + row.Title
	if play {
		label = "播放歌单 " + row.Title
	}
	b := ui.ButtonBase(c).Height(if32(play, 52, 40)).FillWidth().Padding(2, 10).Gap(10).
		Radius(12).AlignItems(ui.Center).Label(label)
	sub := st.surface
	if b.Hovered() {
		sub = st.surface.Alpha(0.9)
	}
	b.Background(b.AnimateColor("bg", sub, motionAnim(motionHover)))
	b.Children(func() {
		size := if32(play, 38, 28)
		ui.Box(c).Size(size, size).Radius(8).Shrink(0).Children(func() {
			s.coverElem(c, row.CoverURL, size, size, CoverMedia)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, row.Title).FontSize(if32(play, 13.5, 13)).FontWeight(600).
				TextColor(st.text).SingleLine().MinWidth(0)
			n := row.SongCount
			txt := fmt.Sprintf("%d 首", n)
			if busy {
				txt = "正在载入…"
			}
			ui.Text(c, txt).FontSize(12).TextColor(st.muted).SingleLine()
		})
		ui.Icon(c, iconPlay).Size(14, 14).TextColor(st.muted.Alpha(0.8)).Shrink(0)
	})
	if b.Clicked() && !busy {
		if play {
			s.playQueuePlaylist(row)
		} else {
			s.queueAdding = false
			s.addPlaylistToQueue(row)
		}
	}
}

// ensureQueueLists 拉一次我的歌单（含喜欢），供添加抽屉与空队列共用。
func (s *Shell) ensureQueueLists() {
	if !s.loggedIn || s.queueListsState == stateLoading || s.queueListsState == stateLoaded {
		return
	}
	fetch := s.deps.MyPlaylists
	if fetch == nil {
		s.queueListsState = stateUnavailable
		return
	}
	s.queueListsState = stateLoading
	s.queueListsGen++
	gen := s.queueListsGen
	go func() {
		rows, err := fetch(context.Background())
		s.update(func() {
			if gen != s.queueListsGen {
				return
			}
			if err != nil {
				s.queueListsState, s.queueListsErr = stateError, briefReason(err)
				s.refresh()
				return
			}
			s.queueLists, s.queueListsState = rows, stateLoaded
			s.refresh()
		})
	}()
}

// addPlaylistToQueue 把歌单全部歌曲追加到队列末尾（不打断当前音频）。
func (s *Shell) addPlaylistToQueue(row PlaylistRow) {
	fetch := s.deps.PlaylistTracks
	if fetch == nil {
		s.notice = "未接入歌单曲目服务"
		s.refresh()
		return
	}
	if s.queuePlaylistID != 0 {
		return
	}
	s.queuePlaylistID = row.CloudListID
	title, id := row.Title, row.CloudListID
	s.refresh()
	go func() {
		songs, err := fetch(context.Background(), id)
		s.update(func() {
			if s.queuePlaylistID != id {
				return
			}
			s.queuePlaylistID = 0
			switch {
			case err != nil:
				s.notice = "歌单载入失败：" + briefReason(err)
			case len(songs) == 0:
				s.notice = "歌单里没有歌曲"
			default:
				s.queue.Append(songs...)
				s.notice = fmt.Sprintf("已添加歌单《%s》的 %d 首到播放队列", title, len(songs))
			}
			s.refresh()
		})
	}()
}

// playQueuePlaylist 用歌单全部歌曲替换队列并从第一首开始播放。
func (s *Shell) playQueuePlaylist(row PlaylistRow) {
	fetch := s.deps.PlaylistTracks
	if fetch == nil {
		s.notice = "未接入歌单曲目服务"
		s.refresh()
		return
	}
	if s.queuePlaylistID != 0 {
		return
	}
	s.queuePlaylistID = row.CloudListID
	id := row.CloudListID
	s.refresh()
	go func() {
		songs, err := fetch(context.Background(), id)
		s.update(func() {
			if s.queuePlaylistID != id {
				return
			}
			s.queuePlaylistID = 0
			if err != nil {
				s.notice = "歌单载入失败：" + briefReason(err)
				s.refresh()
				return
			}
			if len(songs) == 0 {
				s.notice = "歌单里没有歌曲"
				s.refresh()
				return
			}
			s.playRows(mapRows(songs), 0)
		})
	}()
}

// if32 在 bool 为真时返回 a，否则 b（行尺寸/字号二选一）。
func if32(cond bool, a, b float32) float32 {
	if cond {
		return a
	}
	return b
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
