package ui

// 任务中心页：展示后台任务（当前主要来自歌单导入），按状态分组呈现
// 「进行中 / 失败可重试 / 已取消 / 已完成」，并提供取消、重试、移除与进度条。
//
// 数据只来自 deps.Tasks 的快照（每帧读取一次），任务本身在服务层后台运行；
// 服务层状态变化经 OnChange → 窗口 Update 触发重绘，本页不做轮询。三态纪律
// 同其它页：未接线显示「未接入」，无任务显示空态，动作按钮在依赖缺失时不出现。

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// TaskStatus 是任务中心界面用的任务状态（services/taskcenter.Status 的界面副本）。
type TaskStatus int

const (
	// TaskQueued 排队中。
	TaskQueued TaskStatus = iota
	// TaskRunning 进行中。
	TaskRunning
	// TaskSucceeded 已完成。
	TaskSucceeded
	// TaskFailed 失败，可重试。
	TaskFailed
	// TaskCanceled 已取消。
	TaskCanceled
)

// Active 报告任务是否仍在进行（排队/运行）。
func (s TaskStatus) Active() bool { return s == TaskQueued || s == TaskRunning }

// TaskRow 是一条后台任务的界面视图模型。由接线层把 taskcenter.Task 映射而来，
// 避免把服务层/内部包的类型泄漏进界面。
type TaskRow struct {
	ID         uint64
	Kind       string
	Title      string
	Subtitle   string
	Status     TaskStatus
	Done       uint64
	Total      uint64
	HasTotal   bool
	Message    string
	Err        string
	Cancelable bool
	Retryable  bool
}

// taskStatusLabel 返回状态的中文短标签。
func taskStatusLabel(st TaskStatus) string {
	switch st {
	case TaskQueued:
		return "排队中"
	case TaskRunning:
		return "进行中"
	case TaskSucceeded:
		return "已完成"
	case TaskFailed:
		return "失败"
	case TaskCanceled:
		return "已取消"
	}
	return ""
}

// taskKindLabel 把任务 kind 映射成中文类别名；未知 kind 原样返回。
func taskKindLabel(kind string) string {
	switch kind {
	case "playlist_import":
		return "歌单导入"
	default:
		return kind
	}
}

// taskTitleOr 返回任务标题，空标题时用类别名兜底。
func taskTitleOr(r TaskRow) string {
	if strings.TrimSpace(r.Title) != "" {
		return r.Title
	}
	if label := taskKindLabel(r.Kind); label != "" {
		return label
	}
	return "后台任务"
}

// activeTaskCount 是本帧进行中的任务数，供标题栏徽标/提示使用。
func (s *Shell) activeTaskCount() int {
	if s.deps.Tasks == nil {
		return 0
	}
	n := 0
	for _, r := range s.deps.Tasks() {
		if r.Status.Active() {
			n++
		}
	}
	return n
}

// tasksPage 画任务中心整页。
func (s *Shell) tasksPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "任务中心", "后台任务的进度、失败重试与取消", func() {
			if iconButton(c, iconRefresh, "刷新", "刷新任务列表").Clicked() {
				s.refresh()
			}
		})

		if s.deps.Tasks == nil {
			ui.Text(c, "未接入任务中心服务；接入后可在这里查看后台任务。").
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			return
		}

		s.taskStartBar(c, t)

		rows := s.deps.Tasks()
		if len(rows) == 0 {
			cloudyEmpty(c, "暂无后台任务。歌单导入等长任务会出现在这里。")
			return
		}

		pageScroll(c, pageGap, func() {
			s.taskSection(c, t, rows, "进行中", func(r TaskRow) bool { return r.Status.Active() })
			s.taskSection(c, t, rows, "失败，可重试", func(r TaskRow) bool { return r.Status == TaskFailed })
			s.taskSection(c, t, rows, "已取消", func(r TaskRow) bool { return r.Status == TaskCanceled })
			s.taskSection(c, t, rows, "已完成", func(r TaskRow) bool { return r.Status == TaskSucceeded })
		})
	})
}

// taskStartBar 是顶部的「从分享链接发起歌单导入」入口。未登录或未接线时不显示。
func (s *Shell) taskStartBar(c *ui.Context, t *ui.Theme) {
	if s.deps.StartImportTask == nil {
		return
	}
	if !s.loggedIn {
		ui.Text(c, "未登录：导入歌单需要酷狗账号。").TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		return
	}
	ui.Row(c).Gap(8).Children(func() {
		in := ui.TextInput(c, &s.taskImportURL).
			Placeholder("https://music.kugou.com/...").Label("歌单分享链接").Width(420)
		submit := primaryButton(c, "开始导入").Clicked() || in.Submitted()
		if submit {
			s.startImportTask()
		}
	})
}

// startImportTask 校验链接并创建一个后台导入任务。
func (s *Shell) startImportTask() {
	url := strings.TrimSpace(s.taskImportURL)
	if url == "" {
		s.notice = "请输入歌单分享链接"
		s.refresh()
		return
	}
	if !strings.Contains(url, "https://") {
		s.notice = "歌单分享链接需以 https:// 开头"
		s.refresh()
		return
	}
	if s.deps.StartImportTask == nil {
		s.notice = "未接入歌单导入服务"
		s.refresh()
		return
	}
	id := s.deps.StartImportTask(url)
	if id == 0 {
		s.notice = "无法创建导入任务"
		s.refresh()
		return
	}
	s.taskImportURL = ""
	s.notice = "已创建导入任务，可在任务中心查看进度"
	s.refresh()
}

// taskSection 画一组同状态的任务；该状态没有任务时整段不出现。
func (s *Shell) taskSection(c *ui.Context, t *ui.Theme, rows []TaskRow, title string, match func(TaskRow) bool) {
	group := make([]TaskRow, 0, len(rows))
	for _, r := range rows {
		if match(r) {
			group = append(group, r)
		}
	}
	if len(group) == 0 {
		return
	}
	cloudySectionTitle(c, title)
	for _, r := range group {
		s.taskCard(c, t, r)
	}
}

// taskCard 画一条任务卡片：标题 + 状态 + 副标题、进度条、消息/错误与动作按钮。
func (s *Shell) taskCard(c *ui.Context, t *ui.Theme, r TaskRow) {
	ui.Column(c).FillWidth().Gap(8).Padding(14, 16).Radius(CardRadius).
		Background(t.Surface).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, taskTitleOr(r)).FontSize(BodySize).FontWeight(600).MaxLines(1)
					if kind := taskKindLabel(r.Kind); kind != "" {
						ui.Text(c, kind).FontSize(CaptionSize).TextColor(t.TextMuted)
					}
					ui.Text(c, taskStatusLabel(r.Status)).FontSize(CaptionSize).
						TextColor(taskStatusColor(t, r.Status))
				})
				if sub := strings.TrimSpace(r.Subtitle); sub != "" {
					ui.Text(c, sub).FontSize(CaptionSize).TextColor(t.TextMuted).MaxLines(1)
				}
			})
			s.taskActions(c, t, r)
		})
		if r.Status.Active() {
			s.taskProgress(c, t, r)
		}
		if msg := strings.TrimSpace(r.Message); msg != "" {
			ui.Text(c, msg).FontSize(CaptionSize).TextColor(t.TextMuted).Wrap()
		}
		if errText := strings.TrimSpace(r.Err); errText != "" {
			ui.Text(c, "失败原因："+errText).FontSize(CaptionSize).TextColor(t.Danger).Wrap()
		}
	})
}

// taskProgress 画进度条：有总量时给百分比条，无总量时给「处理中…」。
func (s *Shell) taskProgress(c *ui.Context, t *ui.Theme, r TaskRow) {
	if !r.HasTotal || r.Total == 0 {
		ui.Text(c, "处理中…").FontSize(CaptionSize).TextColor(t.TextMuted)
		return
	}
	frac := float32(r.Done) / float32(r.Total)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	done := r.Done
	if done > r.Total {
		done = r.Total
	}
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
		bar := ui.Box(c).Grow(1).Height(6).Radius(999).Background(t.Border)
		bar.Draw(func(p *ui.Painter, rect ui.Rect) {
			p.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: rect.W * frac, H: rect.H}, t.Accent, 999)
		})
		ui.Text(c, fmt.Sprintf("%d/%d（%d%%）", done, r.Total, int(frac*100))).
			FontSize(CaptionSize).TextColor(t.TextMuted)
	})
}

// taskActions 按状态给出动作按钮：进行中可取消；失败/已取消可重试；结束可移除。
func (s *Shell) taskActions(c *ui.Context, t *ui.Theme, r TaskRow) {
	switch {
	case r.Status.Active():
		if r.Cancelable && s.deps.CancelTask != nil {
			if pillButton(c, nil, "取消", t.SurfaceHover, t.Text).Clicked() {
				s.deps.CancelTask(r.ID)
				s.refresh()
			}
		}
	case r.Status == TaskFailed:
		if r.Retryable && s.deps.RetryTask != nil {
			if primaryButton(c, "重试").Clicked() {
				s.deps.RetryTask(r.ID)
				s.refresh()
			}
		}
		if s.deps.RemoveTask != nil {
			if pillButton(c, nil, "移除", t.SurfaceHover, t.Text).Clicked() {
				s.deps.RemoveTask(r.ID)
				s.refresh()
			}
		}
	case r.Status == TaskCanceled:
		if r.Retryable && s.deps.RetryTask != nil {
			if primaryButton(c, "重试").Clicked() {
				s.deps.RetryTask(r.ID)
				s.refresh()
			}
		}
		if s.deps.RemoveTask != nil {
			if pillButton(c, nil, "移除", t.SurfaceHover, t.Text).Clicked() {
				s.deps.RemoveTask(r.ID)
				s.refresh()
			}
		}
	case r.Status == TaskSucceeded:
		if s.deps.RemoveTask != nil {
			if pillButton(c, nil, "移除", t.SurfaceHover, t.Text).Clicked() {
				s.deps.RemoveTask(r.ID)
				s.refresh()
			}
		}
	}
}

// taskStatusColor 是状态文字的颜色：失败红、成功强调色、其余次要色。
func taskStatusColor(t *ui.Theme, st TaskStatus) ui.Color {
	switch st {
	case TaskFailed:
		return t.Danger
	case TaskSucceeded:
		return t.Accent
	default:
		return t.TextMuted
	}
}
