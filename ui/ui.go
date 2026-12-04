// Package ui 实现 MyGo 自绘界面：三段式外壳 Shell（侧栏 / 内容 / 播放栏 +
// 队列抽屉 + 歌词面板 + 登录遮罩），见 NewShell/ShellView。
// 早期单页搜索播放界面（App/New/AppView/MusicPlayer）已随「发现」页一并删除。
//
// 依赖注入：search/resolve/player 全部由构造函数传入，Tester 测试注入假实现，
// 不碰网络、不碰真实播放器。update 钩子由接线层提供（真实窗口传 win.Update），
// 用于后台回调里安全地改 UI 状态；默认直接执行，便于无窗口的 Tester 测试。
package ui

import (
	"fmt"
	"strings"
	"time"

	"probe/domain"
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
