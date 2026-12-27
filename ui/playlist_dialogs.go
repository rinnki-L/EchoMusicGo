package ui

// 歌单相关模态对话框：新建 / 重命名 / 删除确认 / 导入 / 排序。
//
// 对照上游 Library/PlaylistCreateDialog.qml、PlaylistEditDialog.qml、
// PlaylistRemoveDialog.qml、PlaylistImportDialog.qml、PlaylistOrderDialog.qml：
// 用居中卡片遮罩承载，复用各写操作既有的 submit/cancel 处理，避免重复逻辑。
//
// 状态旗标：libraryCreating / detailRenaming / detailDeleteConfirm /
// importDialogOpen / librarySortMode；同一时刻只显示一个（按此优先级）。

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// dialogActive 表示有模态对话框正在显示（登录遮罩或歌单对话框之一）。
func (s *Shell) dialogActive() bool {
	return s.loginOpen || s.libraryCreating || s.detailRenaming ||
		s.detailDeleteConfirm || s.importDialogOpen || s.librarySortMode ||
		s.lyricSourceOpen || s.cloudUpload.open ||
		s.sel.dialog != selectionDialogNone
}

func (s *Shell) playlistDialogs(c *ui.Context) {
	t := c.Theme()
	switch {
	case s.libraryCreating:
		s.playlistDialog(c, t, "新建歌单", func() { s.createDialogBody(c, t) })
	case s.detailRenaming:
		s.playlistDialog(c, t, "重命名歌单", func() { s.renameDialogBody(c, t) })
	case s.detailDeleteConfirm:
		s.playlistDialog(c, t, "删除歌单", func() { s.deleteDialogBody(c, t) })
	case s.importDialogOpen:
		s.playlistDialog(c, t, "导入歌单", func() { s.importDialogBody(c, t) })
	case s.librarySortMode:
		s.playlistDialog(c, t, "歌单排序", func() { s.sortDialogBody(c, t) })
	}
}

// playlistDialog 画居中卡片遮罩：标题 + 关闭 + 内容（点击遮罩关闭）。
func (s *Shell) playlistDialog(c *ui.Context, t *ui.Theme, title string, body func()) {
	w, h := c.Size()
	const cardW float32 = 460
	x := (w - cardW) / 2
	if x < 8 {
		x = 8
	}
	y := h * 0.16
	if y < 16 {
		y = 16
	}
	ui.Overlay(c, func() {
		ui.Box(c).Absolute().Left(0).Top(0).Width(w).Height(h).
			Background(ui.RGBA(0, 0, 0, 0.45)).
			OnClick(func() { s.closePlaylistDialogs() })

		dialog := ui.Column(c).Absolute().Left(x).Top(y).Width(cardW).
			Padding(20).Gap(12)
		s.dialogPane(dialog, DialogRadius, false).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(SectionSize).Bold().Grow(1)
				if iconButton(c, iconClose, "关闭", "关闭对话框").Clicked() {
					s.closePlaylistDialogs()
				}
			})
			body()
		})
	})
}

func (s *Shell) createDialogBody(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "为你的账号新建一个歌单。").
		TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	in := ui.TextInput(c, &s.newPlaylistTitle).Placeholder("歌单标题").Label("新歌单标题").Width(380)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if s.libraryBusy {
			ui.Text(c, "正在创建歌单…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if primaryButton(c, "创建").Clicked() || in.Submitted() {
			s.submitCreatePlaylist()
		}
		if ui.Button(c, "取消").Clicked() {
			s.cancelCreatePlaylist()
		}
	})
}

func (s *Shell) renameDialogBody(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "修改歌单标题（其它元数据保持不变）。").
		TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	in := ui.TextInput(c, &s.detailRenameInput).Placeholder("新标题").Label("歌单标题").Width(380)
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if s.detailBusy {
			ui.Text(c, "提交中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if primaryButton(c, "确定重命名").Clicked() || in.Submitted() {
			s.submitRename()
		}
		if ui.Button(c, "取消").Clicked() {
			s.cancelRename()
		}
	})
}

func (s *Shell) deleteDialogBody(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "确认删除歌单「"+s.detailRow.Title+"」？删除后不可恢复。").
		TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if s.detailBusy {
			ui.Text(c, "删除中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if primaryButton(c, "确认删除").Clicked() {
			s.confirmDeletePlaylist()
		}
		if ui.Button(c, "取消").Clicked() {
			s.cancelDeletePlaylist()
		}
	})
}

func (s *Shell) importDialogBody(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "粘贴酷狗歌单分享链接，导入到我的歌单。").
		TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	in := ui.TextInput(c, &s.importURL).Placeholder("https://...").
		Label("歌单分享链接").Width(380)
	if s.importState == stateError && s.importErr != "" {
		ui.Text(c, s.importErr).TextColor(t.Danger).FontSize(CaptionSize).Wrap()
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if s.importBusy {
			ui.Text(c, "提交中…").TextColor(t.TextMuted).FontSize(CaptionSize)
			return
		}
		if primaryButton(c, "导入").Clicked() || in.Submitted() {
			s.submitImport()
		}
		if ui.Button(c, "取消").Clicked() {
			s.importDialogOpen = false
			s.importURL = ""
			s.refresh()
		}
	})
}

func (s *Shell) sortDialogBody(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "调整自建歌单在列表中的顺序；收藏歌单不参与排序。当前展示顺序即保存顺序。").
		TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
	if s.librarySortBusy {
		ui.Text(c, "处理中…").TextColor(t.TextMuted).FontSize(CaptionSize)
	}
	ui.Scroll(c).FillWidth().Height(260).Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			rows := s.playlists
			shown := 0
			for i := range rows {
				if rows[i].Collected() {
					continue
				}
				idx := i
				shown++
				ui.Row(c).FillWidth().Gap(8).Padding(4, 6).Children(func() {
					title := rows[idx].Title
					if strings.TrimSpace(title) == "" {
						title = "未命名歌单"
					}
					ui.Text(c, fmt.Sprintf("%d. %s", shown, title)).Grow(1).MaxLines(1)
					if !s.librarySortBusy {
						if idx > 0 && !rows[idx-1].Collected() {
							if iconButton(c, iconArrowUp, "上移歌单", "上移歌单").Clicked() {
								s.moveLibrary(idx, -1)
							}
						}
						if idx < len(rows)-1 && !rows[idx+1].Collected() {
							if iconButton(c, iconArrowDown, "下移歌单", "下移歌单").Clicked() {
								s.moveLibrary(idx, 1)
							}
						}
					}
				})
			}
			if shown == 0 {
				ui.Text(c, "没有可排序的自建歌单。").TextColor(t.TextMuted).FontSize(CaptionSize)
			}
		})
	})
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		if primaryButton(c, "完成").Clicked() {
			s.librarySortMode = false
			s.refresh()
		}
	})
}

// closePlaylistDialogs 关闭全部歌单对话框与多选批量弹窗并清空临时输入。
func (s *Shell) closePlaylistDialogs() {
	s.libraryCreating = false
	s.newPlaylistTitle = ""
	s.detailRenaming = false
	s.detailRenameInput = ""
	s.detailDeleteConfirm = false
	s.importDialogOpen = false
	s.importURL = ""
	s.librarySortMode = false
	s.sel.dialog = selectionDialogNone
	s.sel.targetPlaylist = 0
	s.refresh()
}
