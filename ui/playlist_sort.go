package ui

// 歌单详情的视图排序：默认顺序 / 按收藏时间 / 按歌名 / 按歌手。
//
// 排序只重排界面上的行，不写回云端（云端顺序仍由拖动排序或「默认顺序」维持）。
// 「按收藏时间」用服务端下发的 collected_at_seconds，倒序（新收藏在前）；
// 歌名/歌手用 collate 的中文排序，纯 codepoint 比较会把「阿」排到「不」后面。

import (
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// 详情页排序模式。detailSortDefault 是云端原顺序。
const (
	detailSortDefault = iota
	detailSortCollected
	detailSortTitle
	detailSortArtist
)

// playlistSortLabels 与上面的常量一一对应，菜单与胶囊按钮共用。
var playlistSortLabels = []string{"默认顺序", "按收藏时间", "按歌名", "按歌手"}

// playlistSortLabel 返回排序模式的显示名；越界时回落到默认。
func playlistSortLabel(mode int) string {
	if mode < 0 || mode >= len(playlistSortLabels) {
		return playlistSortLabels[detailSortDefault]
	}
	return playlistSortLabels[mode]
}

// playlistCollator 是歌名/歌手排序用的中文排序器；懒建，避免包初始化开销。
var playlistCollator *collate.Collator

func collateString(a, b string) int {
	if playlistCollator == nil {
		playlistCollator = collate.New(language.Chinese)
	}
	return playlistCollator.CompareString(a, b)
}

// sortPlaylistRows 按 mode 返回 base 的重排副本；detailSortDefault 原样返回。
// 排序稳定：同键时保持云端顺序，避免同名歌曲来回跳。
func sortPlaylistRows(base []PlaylistTrackRow, mode int) []PlaylistTrackRow {
	out := append([]PlaylistTrackRow(nil), base...)
	switch mode {
	case detailSortCollected:
		// 收藏时间倒序；没给时间的（0）排最后，仍按云端顺序。
		sort.SliceStable(out, func(i, j int) bool {
			a, b := out[i].CollectedAt, out[j].CollectedAt
			if (a == 0) != (b == 0) {
				return a != 0
			}
			return a > b
		})
	case detailSortTitle:
		sort.SliceStable(out, func(i, j int) bool {
			if c := collateString(out[i].Row.Title, out[j].Row.Title); c != 0 {
				return c < 0
			}
			return collateString(out[i].Row.Artists, out[j].Row.Artists) < 0
		})
	case detailSortArtist:
		sort.SliceStable(out, func(i, j int) bool {
			a, b := out[i].Row.Artists, out[j].Row.Artists
			// 没有歌手的行排最后，而不是排在空串最前。
			if (strings.TrimSpace(a) == "") != (strings.TrimSpace(b) == "") {
				return strings.TrimSpace(a) != ""
			}
			if c := collateString(a, b); c != 0 {
				return c < 0
			}
			return collateString(out[i].Row.Title, out[j].Row.Title) < 0
		})
	}
	return out
}

// setDetailSort 切换详情页排序并重建派生行；滚动位置回到顶部，因为整份
// 顺序变了，保留旧锚点只会落在不相干的位置。
func (s *Shell) setDetailSort(mode int) {
	if mode < 0 || mode >= len(playlistSortLabels) {
		mode = detailSortDefault
	}
	if s.detailSort == mode {
		return
	}
	s.detailSort = mode
	s.rebuildDetailRows()
	s.detailList = ui.ListState{}
	s.saveUiPrefs()
	s.refresh()
}

// rebuildDetailRows 按当前 detailSort 从 detailBase 重建 detailTracks 与
// detailFiles；两份切片始终等长且下标对齐。
//
// detailBase 为空但 detailTracks 有内容时（测试直接塞行、或旧路径只给了
// 派生切片），先按当前顺序回填一份 base，排序才不会把列表清空。
func (s *Shell) rebuildDetailRows() {
	if len(s.detailBase) == 0 && len(s.detailTracks) > 0 {
		base := make([]PlaylistTrackRow, len(s.detailTracks))
		for i, row := range s.detailTracks {
			base[i].Row = row
			if i < len(s.detailFiles) {
				base[i].FileID = s.detailFiles[i]
			}
		}
		s.detailBase = base
	}
	base := sortPlaylistRows(s.detailBase, s.detailSort)
	if len(base) == 0 {
		s.detailTracks = nil
		s.detailFiles = nil
		return
	}
	tracks := make([]SearchRow, len(base))
	files := make([]uint64, len(base))
	for i, r := range base {
		tracks[i] = r.Row
		files[i] = r.FileID
	}
	s.detailTracks = tracks
	s.detailFiles = files
}
