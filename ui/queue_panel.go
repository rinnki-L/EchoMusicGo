package ui

// 播放队列编辑：播放栏队列抽屉与 Now Playing「待播清单」共用同一套行渲染、
// 当前曲高亮、移出、清空二次确认与拖动排序。两处都只读写同一个 Queue，
// 因此一处编辑后另一处下一帧即为新顺序。
//
// 拖动沿用 MyGo ui.ListState.Reorder（滚动列表内置手势），松手后调用
// Queue.Move，索引/随机已播集合/历史由队列层跟随原曲目移动。

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// queueStyle 是队列行在浅色抽屉/深色 Now Playing 上的配色。
type queueStyle struct {
	text       ui.Color
	muted      ui.Color
	accent     ui.Color
	accentText ui.Color
	surface    ui.Color
	danger     ui.Color
	dark       bool
}

func queueDrawerStyle(t *ui.Theme) queueStyle {
	return queueStyle{
		text: t.Text, muted: t.TextMuted, accent: t.Accent,
		accentText: t.AccentText, surface: t.Surface, danger: t.Danger,
	}
}

func queueStageStyle(accent, white ui.Color) queueStyle {
	return queueStyle{
		text: white, muted: white.Alpha(0.62), accent: accent,
		accentText: white, surface: white.Alpha(0.07),
		danger: ui.Hex("#ff5b6e"), dark: true,
	}
}

// queueListBody 渲染队列列表本身（调用方负责标题/空态/清空确认）。
// list 由抽屉和 Now Playing 各自持有，避免同一帧两个 List 共用一个状态。
// 行按 Cloudy ui_queue.go：封面 + 歌名/歌手两行 + 时长 + 移出；当前曲用
// accent 底色高亮，点行切歌，按住行拖动排序。
func (s *Shell) queueListBody(c *ui.Context, list *ui.ListState, st queueStyle) {
	items := s.queue.Items()
	idx := s.queue.Index()
	detached := s.queue.Detached()
	s.prepareQueueReorder(list, items)
	ui.List(c, list, len(items), func(i int) {
		song := items[i]
		j := i
		playing := !detached && i == idx
		row := mapRows([]domain.SearchSong{song})[0]
		body := ui.ButtonBase(c.Key(queueItemKey(items, i))).Height(58).FillWidth().
			Padding(2, 10).Gap(14).Radius(14).AlignItems(ui.Center).FocusRing(false).
			Label(row.Title)
		bg := st.surface.Alpha(0)
		switch {
		case playing && st.dark:
			bg = st.text.Alpha(0.12)
		case playing:
			bg = selectedTone(st.accent)
		case body.Hovered():
			bg = st.surface
		}
		body = body.Background(body.AnimateColor("bg", bg, motionAnim(motionHover)))
		body.Children(func() {
			s.coverElem(c, song.CoverURL, 42, 42, CoverMedia)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				titleColor := st.text
				weight := 600
				if playing {
					weight = 700
					if !st.dark {
						titleColor = st.accent
					}
				}
				ui.Text(c, row.Title).FontSize(14).FontWeight(weight).TextColor(titleColor).
					SingleLine().MinWidth(0)
				if row.Artists != "" {
					ui.Text(c, row.Artists).FontSize(12.5).TextColor(st.muted).SingleLine().MinWidth(0)
				}
			})
			if row.Duration != "" {
				ui.Text(c, row.Duration).FontSize(12).FontFeatures("tnum").
					TextColor(st.muted).Shrink(0)
			}
			if iconButtonColor(c, iconClose, "从待播清单移除", "从待播清单移除（当前曲继续播）", st.muted.Alpha(0.7)).Clicked() {
				s.removeQueueRow(j)
			}
		})
		if body.RowClicked() && !playing {
			s.jumpQueue(j)
		}
	}).Grow(1).Padding(6, 0, 32, 0).Gap(2)
}

// prepareQueueReorder 给队列列表挂上拖动排序；少于两首或依赖不可用时只读。
func (s *Shell) prepareQueueReorder(list *ui.ListState, items []domain.SearchSong) {
	list.Reorder = nil
	list.Key = nil
	if s.queue == nil || len(items) < 2 {
		return
	}
	snapshot := append([]domain.SearchSong(nil), items...)
	list.Key = func(i int) any { return queueItemKey(snapshot, i) }
	list.Reorder = func(rows []int, to int) {
		if s.queue.Move(rows, to) {
			s.queueClearConfirm = false
			s.notice = "已调整播放队列顺序"
			s.refresh()
		}
	}
}

// queueItemKey 给列表一个稳定且唯一的 key（同 ID 重复时按出现次序区分）。
func queueItemKey(items []domain.SearchSong, i int) any {
	if i < 0 || i >= len(items) {
		return i
	}
	id := items[i].ID
	if id == "" {
		return fmt.Sprintf("idx:%d", i)
	}
	occurrence := 0
	for j := 0; j < i; j++ {
		if items[j].ID == id {
			occurrence++
		}
	}
	return fmt.Sprintf("%s#%d", id, occurrence)
}

// removeQueueRow 移出第 i 首。移出当前曲时音频不中断（队列层 detached），
// 抽屉/待播清单的当前行随之取消高亮，下一首在曲末自动接上。
func (s *Shell) removeQueueRow(i int) {
	if s.queue == nil {
		return
	}
	items := s.queue.Items()
	if i < 0 || i >= len(items) {
		return
	}
	title := items[i].Title
	current := i == s.queue.Index() && !s.queue.Detached()
	hasNext := i < len(items)-1
	if !s.queue.RemoveAt(i) {
		return
	}
	if len(items) == 1 {
		s.queueClearConfirm = false
	}
	switch {
	case current && hasNext:
		s.notice = "已移出当前曲；音频继续，播完接下一首"
	case current:
		s.notice = "已移出当前曲；音频继续，播完即停"
	default:
		if title != "" {
			s.notice = "已从队列移出《" + title + "》"
		} else {
			s.notice = "已从队列移出一首"
		}
	}
	s.refresh()
}

// queueClearEntry 是标题栏里的「清空待播」胶囊；确认态时把入口收进下方确认行。
func (s *Shell) queueClearEntry(c *ui.Context, st queueStyle) {
	if s.queue == nil || s.queue.Len() == 0 {
		s.queueClearConfirm = false
		return
	}
	if s.queueClearConfirm {
		return
	}
	bg, fg := st.surface, st.muted
	if st.dark {
		bg, fg = ui.RGBA(255, 255, 255, 0.1), st.text.Alpha(0.85)
	}
	if pillButton(c, nil, "清空待播", bg, fg).
		Tooltip("清空整个播放列表；当前音频继续播完，之后不再自动续播").Clicked() {
		s.queueClearConfirm = true
		s.refresh()
	}
}

// queueClearConfirmRow 是清空队列的二次确认行（抽屉与待播清单共用）。
func (s *Shell) queueClearConfirmRow(c *ui.Context, st queueStyle) {
	if s.queue == nil || s.queue.Len() == 0 {
		s.queueClearConfirm = false
		return
	}
	if !s.queueClearConfirm {
		return
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "确认清空队列？").FontSize(CaptionSize).TextColor(st.muted).Grow(1)
		if st.dark {
			if pillButton(c, nil, "清空", ui.RGBA(255, 91, 110, 0.18), st.danger).Clicked() {
				s.confirmClearQueue()
			}
			if pillButton(c, nil, "取消", st.surface, st.text).Clicked() {
				s.queueClearConfirm = false
				s.refresh()
			}
			return
		}
		if dangerButton(c, "清空").Clicked() {
			s.confirmClearQueue()
		}
		if ui.Button(c, "取消").Clicked() {
			s.queueClearConfirm = false
			s.refresh()
		}
	})
}

// confirmClearQueue 清空本地队列；不停止当前音频，之后自动续播因队列为空而停止。
func (s *Shell) confirmClearQueue() {
	if s.queue == nil {
		return
	}
	s.queue.Clear()
	s.queueClearConfirm = false
	s.notice = "已清空播放队列；当前曲播完即停"
	s.refresh()
}

// queueEmptyText 是两处面板共用的空态文案。
func queueEmptyText() string {
	return "还没有要播放的歌曲：搜索或打开歌单后点一首歌，就会出现在这里。"
}
