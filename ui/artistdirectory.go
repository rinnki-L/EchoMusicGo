package ui

// 「歌手」分类目录页（artist_lists）：按性别 / 曲风浏览歌手，点卡进歌手详情。
//
// 筛选条件全部来自服务端（SexFilters / TypeFilters）——界面不写死分类表，
// 只保存「选中第几项」，把该选项的原始 key 交给服务层。筛选变化即重新请求，
// 与专辑/歌手页同一套请求代号纪律，迟到响应丢弃。
//
// 依赖方向不变：ui 只认识本文件的展示模型（ArtistDirectoryPage），
// services.ArtistDirectoryService 由 main.go 适配进来。

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"
)

// ArtistCardRow 是歌手卡；ID=0 表示服务端给了不可用 ID（点了给提示）。
type ArtistCardRow struct {
	ID           uint64
	Name         string
	CoverURL     string
	SongCount    *uint64
	Fans         *uint64
	Introduction string
}

// ArtistGroupRow 是服务端返回的一个歌手分组。
type ArtistGroupRow struct {
	Label   string
	Artists []ArtistCardRow
}

// ArtistFilterRow 是一条筛选项；三个字段原样作为下一次查询的入参。
type ArtistFilterRow struct {
	Label    string
	Sex      uint32
	Category uint32
	Musician uint32
}

// ArtistDirectoryPage 是一页歌手目录。
type ArtistDirectoryPage struct {
	Groups      []ArtistGroupRow
	SexFilters  []ArtistFilterRow
	TypeFilters []ArtistFilterRow
}

// ensureArtistDirectory 只在第一次进入「歌手」页时加载。
func (s *Shell) ensureArtistDirectory() {
	if s.artistDirState == stateIdle {
		s.loadArtistDirectory()
	}
}

// loadArtistDirectory 按当前筛选下标重新请求一页目录。
func (s *Shell) loadArtistDirectory() {
	s.artistDirGen++
	gen := s.artistDirGen
	s.artistDirErr = ""
	if s.deps.ArtistDirectory == nil {
		s.artistDirState = stateUnavailable
		s.artistDirErr = "未接入歌手目录服务"
		return
	}
	sex, category, musician := s.artistDirectoryQuery()
	s.artistDirState = stateLoading
	fetch := s.deps.ArtistDirectory
	go func() {
		dir, err := fetch(context.Background(), sex, category, musician)
		s.update(func() { s.applyArtistDirectory(gen, dir, err) })
	}()
}

// artistDirectoryQuery 把「选中第几项」翻译成端点入参；越界一律退回 0（全部）。
func (s *Shell) artistDirectoryQuery() (sex, category, musician uint32) {
	if s.artistDir == nil {
		return 0, 0, 0
	}
	if s.artistDirSex >= 0 && s.artistDirSex < len(s.artistDir.SexFilters) {
		sex = s.artistDir.SexFilters[s.artistDirSex].Sex
	}
	if s.artistDirType >= 0 && s.artistDirType < len(s.artistDir.TypeFilters) {
		filter := s.artistDir.TypeFilters[s.artistDirType]
		category = filter.Category
		musician = filter.Musician
	}
	return sex, category, musician
}

func (s *Shell) applyArtistDirectory(gen uint64, dir *ArtistDirectoryPage, err error) {
	if gen != s.artistDirGen {
		return
	}
	if err != nil {
		log.Printf("ui: 歌手目录加载失败: %v", err)
		s.artistDirState = stateError
		s.artistDirErr = briefReason(err)
		return
	}
	s.artistDir = dir
	s.clampArtistFilters()
	if dir == nil || len(dir.Groups) == 0 {
		s.artistDirState = stateEmpty
		return
	}
	s.artistDirState = stateLoaded
}

// defaultSexFilterIndex / defaultTypeFilterIndex 选「全部」项（key 0）作为默认，
// 与首次请求 0/0/0 对齐；服务端没有「全部」项时退回第一项。
func defaultSexFilterIndex(filters []ArtistFilterRow) int {
	for i, filter := range filters {
		if filter.Sex == 0 {
			return i
		}
	}
	return 0
}

func defaultTypeFilterIndex(filters []ArtistFilterRow) int {
	for i, filter := range filters {
		if filter.Category == 0 && filter.Musician == 0 {
			return i
		}
	}
	return 0
}

// clampArtistFilters 让筛选项下标落在新返回的选项表范围内。
func (s *Shell) clampArtistFilters() {
	if s.artistDir == nil {
		s.artistDirSex = 0
		s.artistDirType = 0
		return
	}
	if s.artistDirSex < 0 || s.artistDirSex >= len(s.artistDir.SexFilters) {
		s.artistDirSex = defaultSexFilterIndex(s.artistDir.SexFilters)
	}
	if s.artistDirType < 0 || s.artistDirType >= len(s.artistDir.TypeFilters) {
		s.artistDirType = defaultTypeFilterIndex(s.artistDir.TypeFilters)
	}
}

func (s *Shell) artistDirectoryPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Row(c).FillWidth().Children(func() {
			ui.Text(c, "歌手").FontSize(TitleSize).Bold()
			ui.Spacer(c).Grow(1)
			if ui.Button(c, "刷新").Clicked() {
				s.loadArtistDirectory()
			}
		})

		if msg, show := stateMessage(s.artistDirState, s.artistDirErr,
			"这个筛选组合没有歌手：换个性别或曲风试试"); show {
			ui.Text(c, msg).TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
			return
		}

		dir := s.artistDir
		if dir == nil {
			return
		}
		s.artistFilterControls(c, t, dir)

		ui.List(c, &s.artistDirList, len(dir.Groups), func(i int) {
			group := dir.Groups[i]
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, group.Label).FontSize(SectionSize).Bold()
				ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
					for _, artist := range group.Artists {
						card := artist
						ui.Column(c).Width(150).Gap(4).Padding(6).
							Background(t.Surface).Radius(CardRadius).
							OnClick(func() { s.openArtistCard(card) }).Children(func() {
							s.coverElem(c, card.CoverURL, 96, 96, MediaRadius)
							ui.Text(c, card.Name).Bold().MaxLines(1)
							ui.Text(c, artistCardMeta(card)).TextColor(t.TextMuted).
								FontSize(CaptionSize).MaxLines(1)
						})
					}
				})
			})
		}).Grow(1)
	})
}

// artistFilterControls 画两排筛选项；任一排变化都按新下标重新请求。
func (s *Shell) artistFilterControls(c *ui.Context, t *ui.Theme, dir *ArtistDirectoryPage) {
	changed := false
	if len(dir.SexFilters) > 1 {
		labels := artistFilterLabels(dir.SexFilters)
		if ui.Segmented(c, &s.artistDirSex, labels...).Changed() {
			changed = true
		}
	}
	if len(dir.TypeFilters) > 1 {
		labels := artistFilterLabels(dir.TypeFilters)
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, "曲风").TextColor(t.TextMuted).FontSize(CaptionSize)
			if ui.Segmented(c, &s.artistDirType, labels...).Changed() {
				changed = true
			}
		})
	}
	if changed {
		s.loadArtistDirectory()
	}
}

// artistFilterLabels 取筛选项文案。
func artistFilterLabels(filters []ArtistFilterRow) []string {
	labels := make([]string, len(filters))
	for i, filter := range filters {
		label := strings.TrimSpace(filter.Label)
		if label == "" {
			label = fmt.Sprintf("选项 %d", i+1)
		}
		labels[i] = label
	}
	return labels
}

// artistCardMeta 行尾小字：「N 首 · N 粉丝」，缺失时退回「歌手」。
func artistCardMeta(card ArtistCardRow) string {
	parts := make([]string, 0, 2)
	if card.SongCount != nil && *card.SongCount > 0 {
		parts = append(parts, fmt.Sprintf("%d 首", *card.SongCount))
	}
	if card.Fans != nil && *card.Fans > 0 {
		parts = append(parts, fmt.Sprintf("%d 粉丝", *card.Fans))
	}
	if len(parts) == 0 {
		return "歌手"
	}
	return strings.Join(parts, " · ")
}

// openArtistCard 从歌手卡进歌手详情；ID 无效只提示，不切页。
func (s *Shell) openArtistCard(card ArtistCardRow) {
	if card.ID == 0 {
		s.notice = "这个歌手没有可用的 ID：换一个，或点「刷新」重试"
		return
	}
	s.openArtist(card.ID, card.Name)
}
