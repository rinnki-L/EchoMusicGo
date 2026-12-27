package ui

// 搜索页顶部的三个区块：热搜 / 输入联想 / 搜索历史。
//
// 三者各自带 generation：输入一变就作废在途联想；热搜/历史各有自己的
// 加载代号，迟到的响应不会覆盖新状态。任何一个区块失败都只隐藏自己并给
// 一句提示，搜索本身照常可用（requirements: 失败不阻塞搜索）。
//
// 联想防抖用 UI 时钟（c.Now/c.After）而不是 time.Sleep，Tester 的
// Advance 能精确推进；这样测试不靠真实等待，真实窗口也只在截止时发请求。

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"probe/domain"
)

// suggestDebounce 是输入联想的防抖时长。
const suggestDebounce = 250 * time.Millisecond

// hotKeywordsPerGroup 是每个热搜分组最多展示的词数：热搜可能很长，整段铺开
// 会把搜索结果挤出屏幕；超出部分不展示（热搜只是入口，不是完整榜单）。
const hotKeywordsPerGroup = 15

// suggestWordsShown 是联想区最多展示的词数：四个分组各 10 条，全铺开会占满
// 一屏；只取前面的部分，够点即可。
const suggestWordsShown = 20

// ensureSearch 只在第一次进入搜索页时加载热搜与历史。
func (s *Shell) ensureSearch() {
	if s.searchStarted {
		return
	}
	s.searchStarted = true
	s.loadDefaultSearch()
	s.loadHotSearches()
	s.loadSearchHistory()
}

// ---------------- 默认搜索词 ----------------

// DefaultSearchWords 是搜索框默认词（services.DefaultSearchWords 的适配目标）。
// Main 兼作输入框占位文案；Words 是推荐入口。
type DefaultSearchWords struct {
	Main  string
	Words []string
}

func (s *Shell) loadDefaultSearch() {
	s.searchDefaultGen++
	gen := s.searchDefaultGen
	s.searchDefaultErr = ""
	if s.deps.DefaultSearch == nil {
		s.searchDefaultState = stateUnavailable
		return
	}
	s.searchDefaultState = stateLoading
	fetch := s.deps.DefaultSearch
	go func() {
		words, err := fetch(context.Background())
		s.update(func() { s.applyDefaultSearch(gen, words, err) })
	}()
}

func (s *Shell) applyDefaultSearch(gen uint64, words *DefaultSearchWords, err error) {
	if gen != s.searchDefaultGen {
		return
	}
	if err != nil {
		// 默认词只是入口提示，失败不挡搜索：留一句原因即可。
		log.Printf("ui: 默认搜索词加载失败: %v", err)
		s.searchDefaultState = stateError
		s.searchDefaultErr = s.briefReason(err)
		return
	}
	if words == nil || len(words.Words) == 0 {
		s.searchDefaultState = stateEmpty
		s.searchDefaultMain = ""
		s.searchDefaultWords = nil
		return
	}
	s.searchDefaultWords = words.Words
	s.searchDefaultMain = strings.TrimSpace(words.Main)
	s.searchDefaultState = stateLoaded
}

// defaultSearchSection 画推荐搜索词；点一个即搜索。
func (s *Shell) defaultSearchSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		cloudySectionTitle(c, "推荐搜索")
		if stateView(c, s.searchDefaultState, s.searchDefaultErr,
			"服务端没有推荐搜索词：可直接输入关键词", stateViewText{
				loading:     "推荐搜索加载中…",
				errorMsg:    "推荐搜索暂时不可用：" + s.searchDefaultErr,
				unavailable: "未接入推荐搜索服务",
			}) {
			return
		}
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			for _, word := range s.searchDefaultWords {
				keyword := word
				searchChip(c, keyword, func() { s.searchKeywordClicked(keyword) })
			}
		})
	})
}

// searchChip 是搜索页的热搜/历史/推荐词小胶囊：尺寸与 cloudyChip 一致
// （30 高、左右 14、999 圆角），但它们是动作入口而不是多选筛选，所以
// 未选中态用 Surface 底 + 普通字色，hover 抬一层 SurfaceHover。
func searchChip(c *ui.Context, label string, onClick func()) ui.Element {
	t := c.Theme()
	b := ui.ButtonBase(c).Height(30).PaddingX(14).Radius(999).
		AlignItems(ui.Center).Center().FocusRing(false).Label(label)
	bg, fg := t.Surface, t.Text
	if b.Hovered() {
		bg, fg = t.SurfaceHover, t.Text
	}
	b = b.Background(b.AnimateColor("bg", bg, motionAnim(motionHover))).TextColor(fg)
	b.Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(fg).SingleLine()
	})
	if onClick != nil {
		b = b.OnClick(onClick)
	}
	return b
}

// ---------------- 热搜 ----------------

func (s *Shell) loadHotSearches() {
	s.hotGen++
	gen := s.hotGen
	s.hotErr = ""
	if s.deps.HotSearches == nil {
		s.hotState = stateUnavailable
		s.hotErr = "未接入热搜服务"
		return
	}
	s.hotState = stateLoading
	hot := s.deps.HotSearches
	go func() {
		groups, err := hot(context.Background())
		s.update(func() { s.applyHotSearches(gen, groups, err) })
	}()
}

func (s *Shell) applyHotSearches(gen uint64, groups []domain.HotSearchGroup, err error) {
	if gen != s.hotGen {
		return
	}
	if err != nil {
		// 热搜失败不影响搜索：只隐藏该区块并留一句提示。
		log.Printf("ui: 热搜加载失败: %v", err)
		s.hotState = stateError
		s.hotErr = s.briefReason(err)
		return
	}
	if len(groups) == 0 {
		s.hotState = stateEmpty
		s.hotErr = ""
		return
	}
	s.hotGroups = groups
	s.hotState = stateLoaded
}

// ---------------- 搜索历史 ----------------

func (s *Shell) loadSearchHistory() {
	s.historyGen++
	gen := s.historyGen
	s.historyErr = ""
	if s.deps.LoadSearchHistory == nil {
		s.historyState = stateUnavailable
		s.historyErr = "未接入搜索历史"
		return
	}
	s.historyState = stateLoading
	load := s.deps.LoadSearchHistory
	go func() {
		terms, err := load()
		s.update(func() { s.applySearchHistory(gen, terms, err) })
	}()
}

func (s *Shell) applySearchHistory(gen uint64, terms []string, err error) {
	if gen != s.historyGen {
		return
	}
	if err != nil {
		log.Printf("ui: 搜索历史读取失败: %v", err)
		s.historyState = stateError
		s.historyErr = s.briefReason(err)
		return
	}
	s.history = terms
	if len(terms) == 0 {
		s.historyState = stateEmpty
		s.historyErr = ""
		return
	}
	s.historyState = stateLoaded
}

// clearSearchHistory 清空历史：先清界面状态，再落盘删除。
func (s *Shell) clearSearchHistory() {
	if s.deps.ClearSearchHistory == nil {
		s.historyState = stateUnavailable
		s.historyErr = "未接入搜索历史"
		return
	}
	if err := s.deps.ClearSearchHistory(); err != nil {
		log.Printf("ui: 清空搜索历史失败: %v", err)
		s.historyState = stateError
		s.historyErr = s.briefReason(err)
		return
	}
	s.historyGen++ // 作废在途读取，避免清空后被旧结果填回
	s.history = nil
	s.historyState = stateEmpty
	s.historyErr = ""
}

// recordSearch 在搜索成功后把关键词写进历史（去重、最新在前、上限由
// store 侧统一为 20 条）。写失败只记日志，不影响搜索结果展示。
func (s *Shell) recordSearch(keyword string) {
	if s.deps.RecordSearch == nil {
		return
	}
	terms, err := s.deps.RecordSearch(keyword)
	if err != nil {
		log.Printf("ui: 写入搜索历史失败: %v", err)
		return
	}
	s.history = terms
	s.historyErr = ""
	if len(terms) == 0 {
		s.historyState = stateEmpty
		return
	}
	s.historyState = stateLoaded
}

// ---------------- 输入联想 ----------------

// syncSuggestions 在每帧比对输入框：文本变了就作废在途联想、重置防抖，
// 到截止时间才发请求。点击热搜/历史/联想时会先把 suggestInput 对齐，避免
// 把「点击即搜索」当成一次新输入。
func (s *Shell) syncSuggestions(c *ui.Context) {
	keyword := strings.TrimSpace(s.query)
	if keyword != s.suggestInput {
		s.suggestInput = keyword
		s.suggestGen++ // 作废在途联想：旧关键词的结果不再落地
		s.suggestWords = nil
		s.suggestErr = ""
		s.searchCommitted = false
		s.suggestPending = ""
		s.suggestClosed = false
		s.resetSuggestNav(true)
		// 输入已经不同于上一次搜索的关键词：旧结果不再对应当前输入，
		// 收起列表，让位给热搜/历史/联想。
		if s.searchKeyword != "" && keyword != s.searchKeyword {
			s.searchGen++ // 作废在途搜索
			s.searchState = stateIdle
			s.searchStatus = ""
			s.results = nil
			s.resetSearchTabs() // 关键词已变：各页签旧结果作废
		}
		if keyword == "" {
			s.suggestState = stateIdle
		} else {
			// 防抖期内先显示加载态，避免旧联想词在屏幕上闪回。
			s.suggestState = stateLoading
			s.suggestPending = keyword
			s.suggestDeadline = c.Now().Add(suggestDebounce)
		}
	}
	if s.suggestPending != "" {
		remaining := s.suggestDeadline.Sub(c.Now())
		if remaining > 0 {
			c.After(remaining)
		} else {
			s.startSuggest(s.suggestPending)
		}
	}
}

func (s *Shell) startSuggest(keyword string) {
	s.suggestPending = ""
	s.suggestGen++
	gen := s.suggestGen
	s.suggestState = stateLoading
	s.suggestErr = ""
	if s.deps.Suggest == nil {
		s.applySuggest(gen, nil, fmt.Errorf("未接入联想服务"))
		return
	}
	suggest := s.deps.Suggest
	go func() {
		words, err := suggest(context.Background(), keyword)
		s.update(func() { s.applySuggest(gen, words, err) })
	}()
}

func (s *Shell) applySuggest(gen uint64, words []string, err error) {
	if gen != s.suggestGen {
		return
	}
	if err != nil {
		log.Printf("ui: 联想加载失败: %v", err)
		s.suggestState = stateError
		s.suggestErr = s.briefReason(err)
		return
	}
	if len(words) == 0 {
		s.suggestState = stateEmpty
		s.suggestErr = ""
		s.resetSuggestNav(true)
		return
	}
	s.suggestWords = words
	s.suggestState = stateLoaded
	s.resetSuggestNav(true)
}

// ---------------- 渲染 ----------------

// searchTopBlocks 渲染搜索框下方的三选一区块：空输入看热搜+历史，
// 正在输入看联想，已提交搜索则什么都不显示（把空间留给结果）。
func (s *Shell) searchTopBlocks(c *ui.Context, t *ui.Theme) {
	keyword := strings.TrimSpace(s.query)
	if keyword == "" {
		s.defaultSearchSection(c, t)
		s.hotSection(c, t)
		s.historySection(c, t)
		return
	}
	if s.searchCommitted {
		return
	}
	s.suggestSection(c, t)
}

// searchKeywordClicked 是热搜/历史/联想共用的点击路径：写入输入框并立即搜索。
// 先把 suggestInput 对齐到新关键词，避免下一帧把它当成「用户新输入」而重新防抖。
func (s *Shell) searchKeywordClicked(keyword string) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return
	}
	s.query = keyword
	s.suggestInput = keyword
	s.suggestClosed = false
	s.resetSuggestNav(true)
	// 点击即搜索：清掉可能残留的防抖，避免下一帧再为同一关键词发一次联想。
	s.suggestPending = ""
	s.suggestGen++
	s.suggestWords = nil
	s.suggestState = stateIdle
	s.suggestErr = ""
	s.doSearch()
}

func (s *Shell) hotSection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		cloudySectionTitle(c, "热搜")
		// 错误态只提示一句；搜索框与历史照常可用。
		if stateView(c, s.hotState, s.hotErr, "热搜暂无内容：可直接输入关键词搜索", stateViewText{
			loading:     "热搜加载中…",
			errorMsg:    "热搜暂时不可用：" + s.hotErr,
			unavailable: "未接入热搜服务",
		}) {
			return
		}
		for _, group := range s.hotGroups {
			if len(group.Keywords) == 0 {
				continue
			}
			if group.Title != "" {
				ui.Text(c, group.Title).FontSize(12.5).FontWeight(600).
					TextColor(t.TextMuted).Margin(0, 0, 4, 0)
			}
			keywords := group.Keywords
			if len(keywords) > hotKeywordsPerGroup {
				keywords = keywords[:hotKeywordsPerGroup]
			}
			ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
				for _, item := range keywords {
					keyword := item.Keyword
					if strings.TrimSpace(keyword) == "" {
						continue
					}
					searchChip(c, keyword, func() { s.searchKeywordClicked(keyword) })
				}
			})
		}
	})
}

func (s *Shell) historySection(c *ui.Context, t *ui.Theme) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			cloudySectionTitle(c, "搜索历史")
			ui.Spacer(c).Grow(1)
			if s.historyState == stateLoaded {
				if iconButton(c, iconTrash, "清空历史", "清空搜索历史").Clicked() {
					s.clearSearchHistory()
				}
			}
		})
		if stateView(c, s.historyState, s.historyErr,
			"还没有搜索历史：搜一首歌后会出现在这里", stateViewText{
				loading:     "搜索历史加载中…",
				errorMsg:    "搜索历史暂时不可用：" + s.historyErr,
				unavailable: "未接入搜索历史",
			}) {
			return
		}
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			for _, term := range s.history {
				keyword := term
				searchChip(c, keyword, func() { s.searchKeywordClicked(keyword) })
			}
		})
	})
}

func (s *Shell) suggestSection(c *ui.Context, t *ui.Theme) {
	if s.suggestClosed {
		return
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		cloudySectionTitle(c, "联想")
		if stateView(c, s.suggestState, s.suggestErr, "没有匹配的联想词：可直接回车搜索", stateViewText{
			loading:     "联想中…",
			errorMsg:    "联想暂时不可用：" + s.suggestErr + "。可直接回车搜索",
			unavailable: "未接入联想服务：可直接回车搜索",
		}) {
			return
		}
		words := s.visibleSuggestions()
		if len(words) == 0 {
			return
		}
		// 联想是搜索框的候选列表：改成 Cloudy 的命令面板式竖排（卡片 +
		// 36 高行），既便于键盘上下选，也不会像胶囊那样换行后找不到高亮。
		card := ui.Column(c).FillWidth().Background(t.Surface).
			Radius(PaneRadius).Border(0.5, t.Border).Padding(5)
		card.Children(func() {
			height := float32(min(len(words), 8)) * 38
			ui.List(c, &s.suggestList, len(words), func(i int) {
				word := words[i]
				selected := s.suggestNav && i == s.suggestHighlight
				row := ui.ButtonBase(c).FillWidth().Height(38).PaddingX(12).
					Radius(ControlRadius).AlignItems(ui.Center).Justify(ui.Start).Label(word)
				bg := ui.Transparent
				switch {
				case selected:
					bg = selectedTone(t.Accent)
				case row.Hovered():
					bg = t.SurfaceHover
				}
				row = row.Background(row.AnimateColor("bg", bg, motionAnim(motionHover)))
				row.Children(func() {
					weight := 400
					if selected {
						weight = 500
					}
					ui.Text(c, word).FontSize(13.5).FontWeight(weight).
						MaxLines(1).TextColor(t.Text)
				})
				if row.Clicked() {
					s.searchKeywordClicked(word)
				}
			}).Height(height)
		})
		ui.Text(c, "↑↓ 选择 · Enter 搜索 · Esc 收起").
			FontSize(11.5).TextColor(t.TextMuted)
	})
}

// mergedSuggestions 合并服务端联想、搜索历史与热搜中匹配当前输入的词，
// 去重后按「服务端在前、历史次之、热搜最后」排列。服务端联想失败或为
// 空时，本地的历史/热搜仍能给出可用建议。
func (s *Shell) mergedSuggestions(keyword string) []string {
	kw := strings.TrimSpace(keyword)
	low := strings.ToLower(kw)
	seen := make(map[string]bool)
	out := make([]string, 0, suggestWordsShown)
	add := func(w string) {
		w = strings.TrimSpace(w)
		if w == "" || seen[w] {
			return
		}
		seen[w] = true
		out = append(out, w)
	}
	for _, w := range s.suggestWords {
		add(w)
	}
	for _, w := range s.history {
		if strings.Contains(strings.ToLower(w), low) {
			add(w)
		}
	}
	for _, g := range s.hotGroups {
		for _, it := range g.Keywords {
			if strings.Contains(strings.ToLower(it.Keyword), low) {
				add(it.Keyword)
			}
		}
	}
	return out
}

// sidebarSuggestions 是侧栏搜索框下方的就地建议列表；点一条即进搜索页并搜索。
func (s *Shell) sidebarSuggestions(c *ui.Context, t *ui.Theme) {
	if s.suggestClosed {
		return
	}
	words := s.sidebarSuggestionWords()
	if len(words) == 0 {
		if s.suggestState == stateLoading {
			ui.Text(c, "联想中…").TextColor(t.TextMuted).FontSize(CaptionSize).Padding(0, 6)
		}
		return
	}
	// 侧栏输入框在 shell_view 里，键盘动作只能挂窗口级 shortcut；这里注册
	// 与搜索页同一套 ↑↓ 手感，Enter 由 doSearch 读取同一个高亮状态。
	s.bindSidebarSuggestKeyboard(c)
	ui.Column(c).FillWidth().Gap(1).Padding(4).Background(t.Surface).
		Radius(RadiusSmall).Border(0.5, t.Border).Children(func() {
		for i, word := range words {
			keyword := word
			selected := s.suggestNav && i == s.suggestHighlight
			row := ui.ButtonBase(c).FillWidth().Height(30).Padding(0, 8).
				Radius(RadiusSmall).AlignItems(ui.Center).Justify(ui.Start).Label(keyword)
			bg := ui.Transparent
			switch {
			case selected:
				bg = selectedTone(t.Accent)
			case row.Hovered():
				bg = t.SurfaceHover
			}
			row = row.Background(row.AnimateColor("bg", bg, motionAnim(motionHover)))
			row = row.Children(func() {
				ui.Text(c, keyword).FontSize(13).MaxLines(1).TextColor(t.Text)
			})
			if row.Clicked() {
				s.sideSearchPick(keyword)
			}
		}
	})
}

// sideSearchPick 在侧栏选了一条建议：进搜索页并立即搜索该词。
func (s *Shell) sideSearchPick(keyword string) {
	s.navigate(pageSearch)
	s.searchKeywordClicked(keyword)
}
