package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

func clampUnit(v float64) float64 {
	switch {
	case v != v: // NaN：回默认音量，绝不能放大到 150% 上限
		return 1.0
	case v < 0:
		return 0
	case v > volumeMax:
		return volumeMax
	default:
		return v
	}
}

// volumeMax 是音量滑杆/音量的上限（150%）；与 player.maxVolumeBoost、
// store.maxVolume 一致。超过 100% 的部分由播放器软件增益+软限幅实现。
const volumeMax = 1.5

func artistsOf(s domain.SearchSong) string {
	names := make([]string, 0, len(s.Artists))
	for _, a := range s.Artists {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	if len(names) == 0 {
		return "未知歌手"
	}
	return strings.Join(names, "、")
}

func songTitle(s domain.SearchSong) string {
	if strings.TrimSpace(s.Title) == "" {
		return "未知曲目"
	}
	return s.Title
}

func songsOf(rows []SearchRow) []domain.SearchSong {
	out := make([]domain.SearchSong, len(rows))
	for i := range rows {
		out[i] = rows[i].Song
	}
	return out
}

// stateMessage 把三态变成一句话：空态写原因+下一步，错误只给简要原因。
func stateMessage(st searchState, errText, emptyText string) (string, bool) {
	switch st {
	case stateLoading:
		return "加载中…", true
	case stateError:
		return "加载失败：" + errText + "。可点「刷新」重试", true
	case stateEmpty:
		return emptyText, true
	case stateUnavailable:
		return errText + "；接线后会显示内容", true
	case stateIdle:
		return "尚未加载。可点「刷新」开始", true
	default:
		return "", false
	}
}

// currentSongID 返回队列当前曲目的 ID，用于列表高亮；空队列返回 ""。
func (s *Shell) currentSongID() string {
	if s.queue == nil {
		return ""
	}
	song, ok := s.queue.Current()
	if !ok {
		return ""
	}
	return song.ID
}

func (s *Shell) isPlayingID(id string) bool {
	return id != "" && id == s.currentSongID()
}

// rowBackground 给当前播放项一个高亮底色。
// rowBackground 给当前播放行一层 accent × 0.12 的淡色（ThemeColors.qml:28）。
func rowBackground(t *ui.Theme, playing bool) ui.Color {
	if playing {
		return selectedTone(t.Accent)
	}
	return ui.Transparent
}

// rowHoverBackground 在播放高亮之外补一层 hover 反馈（列表行的 hover 态）。
func rowHoverBackground(t *ui.Theme, playing, hovered bool) ui.Color {
	if playing {
		return selectedTone(t.Accent)
	}
	if hovered {
		return t.Surface
	}
	return ui.Transparent
}

// syncQueueCurrent 让播放栏跟随队列当前项。自动续播/外部改队列时，
// 队列回调只触发重绘，标题与高亮在这里对齐。
