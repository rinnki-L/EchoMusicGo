package main

// main.go 的独立小工具：ID 解析、版本串、云盘大小、辅助窗落位、Wayland
// overlay 提示、开发期开窗、导入任务/评论资源的映射。都不依赖
// 应用状态，从 main.go 单独拆出来保持入口文件干净。

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/egoist/mygo"

	"probe/api/comment"
	"probe/api/import_playlist"
	"probe/internal/taskcenter"
	"probe/internal/version"
	appui "probe/ui"
)

// parseUintID 把上游的十进制文本 ID 解析成数字；空/非数字/0 都按不可用处理
// （与 ui 层 parseAlbumID 同一口径，但这里用于接线层，不引入 ui 的展示类型）。
func parseUintID(raw string) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || id == 0 {
		return 0, false
	}
	return id, true
}

func aboutString() string {
	return version.Display()
}

// formatCloudSize 把云盘文件字节数渲染成 B/KB/MB/GB（1024 进制，一位小数）。
// nil 或 0 返回空串，界面上不显示「0 B」这种噪声。
func formatCloudSize(size *uint64) string {
	if size == nil || *size == 0 {
		return ""
	}
	n := *size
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

// 窗口落位：Wayland 下应用不能自己定位窗口（合成器决定），但 X11/Windows/
// macOS 能。这里按主屏工作区给出初始位置，Wayland 会忽略 X/Y。
// 辅助窗口不设 StateKey：尺寸由这里决定，旧状态会把它覆盖回旧值。
//
// 辅助窗口尺寸。迷你窗按内容高度给足（标题 24 + 主体 56 + 进度 18 + 内边距），
// 否则进度条会被裁掉。
const (
	miniWidth    = 380
	miniHeight   = 168
	lyricsWidth  = 900
	lyricsHeight = 160
)

type windowAnchor int

const (
	anchorBottomRight windowAnchor = iota
	anchorBottomCenter
)

func placeWindow(width, height int, anchor windowAnchor) (int, int) {
	area := mygo.Screen.PrimaryDisplay().WorkArea
	x := area.X + (area.Width-width)/2
	y := area.Y + area.Height - height - 24
	if anchor == anchorBottomRight {
		x = area.X + area.Width - width - 24
		// 迷你窗叠在歌词窗上方：两者都在底部时默认会完全重叠。
		y = area.Y + area.Height - height - 24 - lyricsHeight - 12
	}
	if x < area.X {
		x = area.X
	}
	if y < area.Y {
		y = area.Y
	}
	return x, y
}

// isWaylandSession 判断当前会话是否为 Wayland（WAYLAND_DISPLAY 或 XDG_SESSION_TYPE）。
func isWaylandSession() bool {
	return os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("XDG_SESSION_TYPE") == "wayland"
}

// warnOverlaySupport 在 Wayland 且缺少 gtk-layer-shell 时提示一次：
// 没有它，桌面歌词/迷你窗的“置顶”会被合成器忽略（MyGo 只有 overlay 层能压住其他窗口）。
func warnOverlaySupport() {
	isWayland := isWaylandSession()
	if msg, ok := overlaySupportHint(isWayland, layerShellPresent()); ok {
		log.Printf("%s", msg)
	}
}

// layerShellPresent 检查常见发行版路径下是否存在 gtk-layer-shell 动态库
// （Arch/Cachy 在 /usr/lib，Debian/Ubuntu 在 /usr/lib/<triplet>）。
func layerShellPresent() bool {
	for _, p := range []string{
		"/usr/lib/libgtk-layer-shell.so.0",
		"/usr/lib/x86_64-linux-gnu/libgtk-layer-shell.so.0",
		"/usr/lib/aarch64-linux-gnu/libgtk-layer-shell.so.0",
	} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// overlaySupportHint 是纯函数：仅当「Wayland 且缺库」时返回提示与 true。
func overlaySupportHint(isWayland, libPresent bool) (string, bool) {
	if !isWayland || libPresent {
		return "", false
	}
	return "提示：Wayland 下未找到 libgtk-layer-shell.so.0，桌面歌词/迷你窗无法真正置顶" +
		"（会退化为普通窗口）；安装后重启即可——Arch/Cachy: sudo pacman -S gtk-layer-shell；" +
		"Debian/Ubuntu: sudo apt install libgtk-layer-shell0", true
}

// openDevWindows 让开发期用环境变量直接开辅助窗口，免去每次点托盘：
//
//	ECHO_DEV_WINDOWS=mini,lyrics go run .
//
// 生产使用不设该变量，行为不变。
func openDevWindows(toggleMini, toggleLyrics func()) {
	spec := os.Getenv("ECHO_DEV_WINDOWS")
	if spec == "" {
		return
	}
	for _, name := range strings.Split(spec, ",") {
		switch strings.TrimSpace(name) {
		case "mini":
			toggleMini()
			log.Printf("开发模式：已打开迷你播放器")
		case "lyrics", "desktop-lyrics":
			toggleLyrics()
			log.Printf("开发模式：已打开桌面歌词")
		}
	}
}

// importTaskRow 把 import_playlist.ImportTask 映射成界面 view model。
func importTaskRow(t *import_playlist.ImportTask) *appui.ImportTaskRow {
	if t == nil {
		return nil
	}
	row := &appui.ImportTaskRow{
		Title: t.Title, Message: t.Message,
		Status: t.Status, Total: t.Total, Matched: t.Matched,
		Imported: t.Imported, Missed: t.Missed,
	}
	if t.TaskID != nil {
		row.TaskID = *t.TaskID
	}
	if t.CloudListID != nil {
		row.CloudListID = *t.CloudListID
	}
	return row
}

// taskRows 把后台任务快照映射成界面行（ui.TaskRow）。
func taskRows(tasks []taskcenter.Task) []appui.TaskRow {
	rows := make([]appui.TaskRow, 0, len(tasks))
	for _, t := range tasks {
		rows = append(rows, appui.TaskRow{
			ID:         t.ID,
			Kind:       t.Kind,
			Title:      t.Title,
			Subtitle:   t.Subtitle,
			Status:     taskStatus(t.Status),
			Done:       t.Done,
			Total:      t.Total,
			HasTotal:   t.HasTotal,
			Message:    t.Message,
			Err:        t.Err,
			Cancelable: t.Cancelable,
			Retryable:  t.Retryable,
		})
	}
	return rows
}

// taskStatus 把内部任务状态映射成界面状态。
func taskStatus(st taskcenter.Status) appui.TaskStatus {
	switch st {
	case taskcenter.StatusRunning:
		return appui.TaskRunning
	case taskcenter.StatusSucceeded:
		return appui.TaskSucceeded
	case taskcenter.StatusFailed:
		return appui.TaskFailed
	case taskcenter.StatusCanceled:
		return appui.TaskCanceled
	default:
		return appui.TaskQueued
	}
}

// commentResource 把界面用的资源字符串映射成 api/comment.Resource。
func commentResource(resource string) comment.Resource {
	switch resource {
	case "album":
		return comment.ResourceAlbum
	case "playlist":
		return comment.ResourcePlaylist
	default:
		return comment.ResourceMusic
	}
}
