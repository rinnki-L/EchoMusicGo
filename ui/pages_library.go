package ui

import (
	"context"
	"fmt"
	"log"
	"sort"

	"github.com/egoist/mygo/ui"
)

// ---------------- 我的歌单 ----------------

func (s *Shell) loadLibrary() {
	s.libraryGen++
	gen := s.libraryGen
	s.libraryErr = ""
	if s.deps.MyPlaylists == nil {
		s.libraryState = stateUnavailable
		s.libraryErr = "未接入歌单服务"
		return
	}
	s.libraryState = stateLoading
	mine := s.deps.MyPlaylists
	go func() {
		rows, err := mine(context.Background())
		s.update(func() { s.applyLibrary(gen, rows, err) })
	}()
}

func (s *Shell) applyLibrary(gen uint64, rows []PlaylistRow, err error) {
	if gen != s.libraryGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌单加载失败: %v", err)
		s.libraryState = stateError
		s.libraryErr = s.briefReason(err)
		return
	}
	if len(rows) == 0 {
		s.libraryState = stateEmpty
		s.libraryErr = ""
		return
	}
	// 自建歌单优先显示，收藏歌单列在后面并标注；同组内保持服务端顺序。
	rows = append([]PlaylistRow(nil), rows...)
	sort.SliceStable(rows, func(i, j int) bool {
		return !rows[i].Collected() && rows[j].Collected()
	})
	s.playlists = rows
	s.libraryState = stateLoaded
	s.libraryList = ui.ListState{}
}

func (s *Shell) libraryPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "我的歌单", "自建与收藏歌单", func() {
			if !s.loggedIn {
				return
			}
			if s.deps.CreatePlaylist != nil {
				if iconButton(c, iconPlus, "新建歌单", "新建歌单").Clicked() {
					s.beginCreatePlaylist()
				}
			}
			if s.deps.ImportPlaylist != nil {
				if iconButton(c, iconImport, "导入", "导入歌单").Clicked() {
					s.importDialogOpen = true
					s.refresh()
				}
			}
			if s.deps.SortLibrary != nil && len(s.playlists) > 1 {
				tip := "调整歌单顺序"
				if s.librarySortMode {
					tip = "完成排序"
				}
				if iconButton(c, iconArrowUp, "歌单排序", tip).Clicked() {
					s.toggleLibrarySort()
				}
			}
			if iconButton(c, iconRefresh, "刷新", "刷新歌单、账号资料与会员资产").Clicked() {
				s.loadLibrary()
				s.loadAccount()
				s.loadAsset()
			}
		})

		if !s.loggedIn {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, "未登录：歌单需要酷狗账号。扫码登录后这里会列出你的自建与收藏歌单。").
					TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
				if primaryButton(c, "扫码登录").Clicked() {
					s.openLogin()
				}
			})
			return
		}

		// 账号卡片（资料 / 会员 / 身份标签）。三端点失败只影响这张卡。
		s.accountSection(c, t)
		// 会员 / 资产区块（批量会员 / 已购 / 等级 / 等级榜）。独立三态。
		s.assetSection(c, t)
		// item2：收藏智能分类卡片（youth_classify_version 服务端定义 + 计数）。
		s.ensureFavoriteClassify()
		s.libraryClassifySection(c, t)

		if s.libraryState == stateLoading {
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 6, "歌单加载中…")
			return
		}
		if msg, show := stateMessage(s.libraryState, s.libraryErr, "账号下没有歌单：可在酷狗 App 创建或收藏歌单，然后点「刷新」"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			return
		}

		rows := s.playlists
		ui.List(c, &s.libraryList, len(rows), func(i int) {
			row := rows[i]
			idx := i
			kind := "自建"
			if row.Collected() {
				kind = "收藏"
			}
			line := fmt.Sprintf("%s  ·  %s  ·  %d 首", row.Title, kind, row.SongCount)
			body := ui.Row(c).FillWidth().Gap(8).Padding(2, 6).
				Radius(CardRadius).Label(line)
			body = body.Background(body.AnimateColor("bg",
				rowHoverBackground(t, false, body.Hovered()), motionAnim(motionHover)))
			body = body.OnClick(func() { s.openPlaylist(rows[idx]) })
			body.Children(func() {
				s.coverElem(c, row.CoverURL, 40, 40, CoverMedia)
				ui.Text(c, line).FillWidth().Padding(6, 8)
			})
		}).Grow(1)
	})
}
