// Package ui 实现 MyGo 自绘界面。S3 起提供三段式外壳 Shell（侧栏 / 内容 /
// 播放栏 + 队列抽屉 + 歌词面板 + 登录遮罩），见 NewShell/ShellView；
// S17 起增加全屏播放页（stage.go，UI 方向试点，从播放栏曲目信息进入）。
// 旧的 New/AppView 保留为单页搜索播放界面，供现有 main.go 接线。
// 仍不做：频谱、EQ、插件；MV/云盘/评论等已由后续阶段接入。
//
// 依赖注入：search/resolve/player 全部由构造函数传入，Tester 测试注入假实现，
// 不碰网络、不碰真实播放器。update 钩子由接线层提供（真实窗口传 win.Update），
// 用于后台回调里安全地改 UI 状态；默认直接执行，便于无窗口的 Tester 测试。
package ui

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
	"probe/player"
)

// SearchRow 是结果列表的展示用 DTO，从 domain.SearchSong 映射而来。
type SearchRow struct {
	Title    string
	Artists  string
	Album    string
	Duration string
	// Trailing 是行尾可选的附加文本（如最近播放的相对时间）；空则不显示。
	Trailing string
	Song     domain.SearchSong
}

// searchState 区分「还没搜 / 搜索中 / 已加载为空 / 出错 / 已加载有结果」
// 五种状态；不靠空 slice 初值推断加载完成。
type searchState int

const (
	stateIdle searchState = iota
	stateLoading
	stateLoaded
	stateEmpty
	stateError
	// stateUnavailable 表示依赖未接线（deps 里对应函数为 nil），
	// 与「加载完成但为空」区分，界面显示「未接入」而不是空态。
	stateUnavailable
)

// MusicPlayer 是界面需要的播放器能力，*player.Player 天然满足。
// 用接口而非具体类型，让 Tester 注入假实现，不碰真实播放器。
type MusicPlayer interface {
	Open(ctx context.Context, src player.Source) error
	Play()
	Pause()
	Stop()
	Playing() bool
	SetVolume(v float64)
	Position() time.Duration
	Duration() time.Duration
}

// App 是界面状态。View 每帧从这些字段构建 UI。
type App struct {
	Query   string
	Results []SearchRow
	Status  string

	list    ui.ListState // 滚动位置/选择
	player  MusicPlayer
	search  func(ctx context.Context, kw string) ([]domain.SearchSong, error)
	resolve func(ctx context.Context, s domain.SearchSong) (player.Source, error)
	update  func(fn func())

	state  searchState
	volume float64
}

// New 构造 App。search/resolve/player 为必填依赖；updater 可为 nil（默认直接执行 fn）。
func New(
	search func(ctx context.Context, kw string) ([]domain.SearchSong, error),
	resolve func(ctx context.Context, s domain.SearchSong) (player.Source, error),
	p MusicPlayer,
	updater func(func()),
) *App {
	if updater == nil {
		updater = func(fn func()) { fn() }
	}
	a := &App{
		search: search, resolve: resolve, player: p, update: updater,
		state: stateIdle, volume: 1,
		Status: "输入歌名，回车或点「搜索」开始",
	}
	p.SetVolume(a.volume)
	return a
}

// AppView 返回给 mygo.NewWindow.Content 的视图（便于接线）。
func AppView(a *App) func(c *ui.Context) { return a.View }

// View 构建界面：搜索栏 + 状态/结果列表 + 播放控制条。
func (a *App) View(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Padding(16).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			input := ui.TextInput(c, &a.Query).Placeholder("输入歌名").Label("搜索关键词").Width(260)
			if input.Submitted() || ui.PrimaryButton(c, "搜索").Clicked() {
				a.doSearch()
			}
		})

		ui.Text(c, a.Status).TextColor(t.TextMuted)

		switch a.state {
		case stateLoading:
			// “搜索中…” 已写入 Status；加载态不渲染列表。
		case stateEmpty:
			// 空态文案已写入 Status（含原因 + 下一步），不写「暂无数据」。
		case stateError:
			// 错误态文案已写入 Status（可操作提示 + 简要原因，不含堆栈）。
		case stateLoaded:
			a.resultsList(c)
		case stateIdle:
			// 还没搜：无列表。
		}

		a.controls(c)
	})
}

func (a *App) resultsList(c *ui.Context) {
	ui.List(c, &a.list, len(a.Results), func(i int) {
		row := a.Results[i]
		label := ui.Text(c, fmt.Sprintf("%s  ·  %s  ·  %s  ·  %s",
			row.Title, row.Artists, row.Album, row.Duration)).FillWidth()
		if label.RowClicked() {
			a.playRow(i)
		}
	}).Grow(1)
}

func (a *App) doSearch() {
	keyword := strings.TrimSpace(a.Query)
	if keyword == "" {
		a.state = stateIdle
		a.Status = "请输入歌名再搜索"
		return
	}
	// 加载态立即可见：真实窗口里 updater 会重绘一帧显示“搜索中…”。
	a.state = stateLoading
	a.Status = "搜索中…"
	a.update(func() {})

	ctx := context.Background()
	songs, err := a.search(ctx, keyword)
	if err != nil {
		// 堆栈/内部细节不进 UI，只写简要原因；详细错误进日志。
		log.Printf("ui: 搜索失败: %v", err)
		a.state = stateError
		a.Status = fmt.Sprintf("搜索失败：%s。请检查网络或稍后重试", briefReason(err))
		a.update(func() {})
		return
	}
	if len(songs) == 0 {
		a.state = stateEmpty
		a.Status = fmt.Sprintf("没找到《%s》，换个关键词或检查网络", keyword)
		a.update(func() {})
		return
	}
	a.Results = mapRows(songs)
	a.state = stateLoaded
	a.Status = fmt.Sprintf("找到 %d 首，点一行播放", len(a.Results))
	a.list = ui.ListState{} // 换数据集时重置滚动位置/选择
	a.update(func() {})
}

func mapRows(songs []domain.SearchSong) []SearchRow {
	rows := make([]SearchRow, 0, len(songs))
	for _, s := range songs {
		artists := make([]string, 0, len(s.Artists))
		for _, artist := range s.Artists {
			artists = append(artists, artist.Name)
		}
		album := ""
		if s.AlbumTitle != nil {
			album = *s.AlbumTitle
		}
		duration := ""
		if s.DurationMS != nil {
			duration = formatDuration(time.Duration(*s.DurationMS) * time.Millisecond)
		}
		rows = append(rows, SearchRow{
			Title: s.Title, Artists: strings.Join(artists, "、"),
			Album: album, Duration: duration, Song: s,
		})
	}
	return rows
}

func (a *App) playRow(i int) {
	if i < 0 || i >= len(a.Results) {
		return
	}
	ctx := context.Background()
	src, err := a.resolve(ctx, a.Results[i].Song)
	if err != nil {
		log.Printf("ui: 解析音源失败: %v", err)
		a.Status = fmt.Sprintf("播放失败：%s。可换一首或检查网络", briefReason(err))
		a.update(func() {})
		return
	}
	if err := a.player.Open(ctx, src); err != nil {
		log.Printf("ui: 打开音源失败: %v", err)
		a.Status = fmt.Sprintf("播放失败：%s。可换一首或检查网络", briefReason(err))
		a.update(func() {})
		return
	}
	a.player.Play()
	a.Status = "正在播放：" + a.Results[i].Title
	a.update(func() {})
}

func (a *App) controls(c *ui.Context) {
	ui.Row(c).Gap(8).Children(func() {
		if ui.PrimaryButton(c, "播放/暂停").Clicked() {
			if a.player != nil {
				if a.player.Playing() {
					a.player.Pause()
					a.Status = "已暂停"
				} else {
					a.player.Play()
					a.Status = "正在播放"
				}
			}
		}
		if ui.Button(c, "停止").Clicked() {
			if a.player != nil {
				a.player.Stop()
				a.Status = "已停止"
			}
		}
		if ui.Slider(c, &a.volume, 0, 1).Label("音量").Changed() {
			if a.player != nil {
				a.player.SetVolume(a.volume)
			}
		}
		ui.Text(c, formatPosition(a.player))
	})
}

func formatPosition(p MusicPlayer) string {
	if p == nil {
		return "0:00 / 0:00"
	}
	return formatDuration(p.Position()) + " / " + formatDuration(p.Duration())
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

// briefReason 只保留错误首行，剥离堆栈/多行内部细节。
func briefReason(err error) string {
	if err == nil {
		return ""
	}
	first := strings.SplitN(err.Error(), "\n", 2)[0]
	const max = 80
	if len(first) > max {
		return first[:max] + "…"
	}
	return first
}
