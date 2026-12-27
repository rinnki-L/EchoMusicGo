package ui

// item2：「收藏智能分类」卡片（youth_classify_version 的服务端分类定义 + 计数）。
// 挂在「我的歌单 / 我最喜爱」页（libraryPage）。分类规则本身在 services 的
// FavoriteClassificationRules 本地规则里（需要收藏曲目 + 歌曲事实才能重算计数），
// 这里展示服务端返回的分类卡片定义与计数，不造假。

import (
	"context"
	"log"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// ensureFavoriteClassify 首次进入（且已登录）时拉一次分类定义。
func (s *Shell) ensureFavoriteClassify() {
	if s.deps.FavoriteClassify == nil || s.classifyState != stateIdle || !s.loggedIn {
		return
	}
	s.classifyGen++
	gen := s.classifyGen
	s.classifyState = stateLoading
	s.classifyErr = ""
	fetch := s.deps.FavoriteClassify
	go func() {
		view, err := fetch(context.Background())
		s.update(func() {
			if gen != s.classifyGen {
				return
			}
			if err != nil {
				log.Printf("ui: 智能分类加载失败: %v", err)
				s.classifyState = stateError
				s.classifyErr = s.briefReason(err)
				return
			}
			if view == nil || len(view.Cards) == 0 || !view.Visible {
				s.classifyState = stateEmpty
				return
			}
			s.classify = view
			s.classifyState = stateLoaded
		})
	}()
}

// libraryClassifySection 画收藏智能分类卡片；未接入时整块省略。
func (s *Shell) libraryClassifySection(c *ui.Context, t *ui.Theme) {
	if s.deps.FavoriteClassify == nil {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "收藏智能分类")
		switch s.classifyState {
		case stateLoading, stateIdle:
			cloudySkeletonRowsLabeled(c, pageShimmer(c), 2, "智能分类加载中…")
			return
		}
		if stateView(c, s.classifyState, s.classifyErr,
			"暂无智能分类：多收藏一些歌曲后会自动归类", stateViewText{
				loading: "智能分类加载中…", errorMsg: "智能分类加载失败：" + s.classifyErr,
				unavailable: s.classifyErr,
			}) {
			return
		}
		view := s.classify
		if view == nil {
			return
		}
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			for _, card := range view.Cards {
				label := card.Name
				if card.Count > 0 {
					label = card.Name + " · " + strconv.Itoa(card.Count)
				}
				if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
					// 分类歌曲端点只返回 id/scid，缺标题解析；此处不打开假列表，
					// 只提示数量口径，避免造数据。
					s.notice = "该分类共 " + strconv.Itoa(card.Count) + " 首收藏（点歌单可在「我的歌单」查看曲目）"
				}
			}
		})
	})
}
