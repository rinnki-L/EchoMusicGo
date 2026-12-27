package ui

// 音效广场页（对照上游 EchoMusicNext PlaybackEffectPlaza.qml 的三分类：
// 歌手音效 / 耳机专属 / 音效市场）。协议见 api/effects_*，编排见
// services.EffectsService。
//
// 三态纪律（LESSON.md §五）：loading / empty / error / unavailable 显式区分，
// 空态写原因；错误给可重试入口，不把失败当空列表。
//
// 本页负责：目录浏览（三分类 + 市场排序 + 耳机品牌/型号下钻）、下载音效文件、
// 已下载文件管理（列表 + 删除）。真正的「应用音效」（卷积/VPF）需要播放器
// 解码出口的卷积 DSP 与 VPF 解析，属独立播放器任务，本页只用醒目标注说明，
// 不伪造「已应用」。

import (
	"context"
	"fmt"
	"log"
	"math"

	"github.com/egoist/mygo/ui"
)

// EffectRow 是音效卡片的界面视图（services.EffectsService 输出的界面副本）。
type EffectRow struct {
	ID                uint64
	Name              string
	Author            string
	Intro             string
	IconURL           string
	Labels            []string
	UserCount         *uint64
	Source            string // artist / headphone / market
	SoundURLs         []string
	VPFURLs           []string
	FileSize          *uint64
	UnavailableReason string
}

// EffectBrandRow 是耳机品牌卡片。
type EffectBrandRow struct {
	ID         uint64
	Name       string
	IconURL    string
	ModelCount *uint64
}

// EffectFileRow 是已下载音效文件的一条记录。
type EffectFileRow struct {
	ID           uint64
	Name         string
	Source       string
	Author       string
	SoundPath    string
	VPFPath      string
	SizeBytes    int64
	DownloadedAt string
}

// EffectListPage 是音效目录一页（行 + 分页元信息）。
type EffectListPage struct {
	Rows     []EffectRow
	Page     uint32
	PageSize uint32
	Total    *uint64
}

// EffectBrandPage 是耳机品牌一页。
type EffectBrandPage struct {
	Rows     []EffectBrandRow
	Page     uint32
	PageSize uint32
	Total    *uint64
}

// EffectDownloadRow 是下载请求（UI → 服务层）。
type EffectDownloadRow struct {
	ID        uint64
	Name      string
	Source    string
	Author    string
	SoundURLs []string
	VPFURLs   []string
}

// shellEffects 收纳「音效广场」领域字段（匿名嵌入，s.field 访问不变）。
type shellEffects struct {
	effCategory int // 0 歌手音效 / 1 耳机专属 / 2 音效市场
	effSort     int // 市场排序 2 推荐 / 3 最热 / 4 最新
	effArtist   pagedRows[EffectRow]
	effMarket   pagedRows[EffectRow]
	effBrands   pagedRows[EffectBrandRow]
	effModels   pagedRows[EffectRow]
	effBrandID  uint64
	effBrandNm  string
	effCommon   *EffectRow // 耳机匹配（effects_match），可空
	effGen      uint64

	effFiles      []EffectFileRow
	effFilesState searchState
	effFilesErr   string

	effDownloading uint64 // 正在下载的音效 ID（0 表示无）
	effDeleteID    uint64 // 待二次确认删除的文件 ID（0 表示无）
	// 音效卷积试听/应用：当前已应用的音效 ID（0=未应用）与干湿比（0..1）。
	effAppliedID  uint64
	effImpulseMix float64
}

// ensureEffects 进入音效广场时按需加载首屏与已下载文件列表。
// 目录是公开数据，不需要登录；空表是因首次进入才加载。
func (s *Shell) ensureEffects() {
	if s.effCategory == 0 && s.effArtist.state == stateIdle {
		s.loadEffectArtist()
	}
	if s.effCategory == 1 && s.effBrands.state == stateIdle && s.effModels.state == stateIdle {
		s.loadEffectBrands()
		s.loadEffectMatch()
	}
	if s.effCategory == 2 && s.effMarket.state == stateIdle {
		s.loadEffectMarket()
	}
	if s.effFilesState == stateIdle {
		s.loadEffectFiles()
	}
}

func (s *Shell) reloadEffects() {
	s.effGen++
	switch s.effCategory {
	case 0:
		s.effArtist.reset(stateIdle)
		s.loadEffectArtist()
	case 1:
		s.effBrands.reset(stateIdle)
		s.effModels.reset(stateIdle)
		s.effCommon = nil
		s.loadEffectBrands()
		s.loadEffectMatch()
	case 2:
		s.effMarket.reset(stateIdle)
		s.loadEffectMarket()
	}
	s.loadEffectFiles()
}

// ---------------- 目录加载 ----------------

func (s *Shell) loadEffectArtist() {
	if s.deps.EffectsArtist == nil {
		s.effArtist.reset(stateUnavailable)
		s.effArtist.err = "未接入音效目录服务"
		return
	}
	s.effArtist.reset(stateLoading)
	gen := s.effGen
	fetch := s.deps.EffectsArtist
	go func() {
		res, err := fetch(context.Background(), 1, 20)
		s.update(func() { s.applyEffectPage(gen, &s.effArtist, func() (*EffectListPage, error) { return res, err }) })
	}()
}

func (s *Shell) loadEffectMarket() {
	if s.deps.EffectsMarket == nil {
		s.effMarket.reset(stateUnavailable)
		s.effMarket.err = "未接入音效市场服务"
		return
	}
	s.effMarket.reset(stateLoading)
	gen := s.effGen
	sort := s.effSort
	fetch := s.deps.EffectsMarket
	go func() {
		res, err := fetch(context.Background(), 1, 20, uint32(sort))
		s.update(func() { s.applyEffectPage(gen, &s.effMarket, func() (*EffectListPage, error) { return res, err }) })
	}()
}

func (s *Shell) loadEffectBrands() {
	if s.deps.EffectsBrand == nil {
		s.effBrands.reset(stateUnavailable)
		s.effBrands.err = "未接入耳机品牌服务"
		return
	}
	s.effBrands.reset(stateLoading)
	gen := s.effGen
	fetch := s.deps.EffectsBrand
	go func() {
		res, err := fetch(context.Background(), 1, 50)
		s.update(func() {
			if gen != s.effGen {
				return
			}
			var rows []EffectBrandRow
			var ps *uint32
			var total *uint64
			if res != nil {
				rows, total = res.Rows, res.Total
				p := res.PageSize
				ps = &p
			}
			s.effBrands.apply(1, rows, ps, total, err)
		})
	}()
}

func (s *Shell) loadEffectMatch() {
	if s.deps.EffectsMatch == nil {
		return
	}
	gen := s.effGen
	fetch := s.deps.EffectsMatch
	go func() {
		row, err := fetch(context.Background())
		s.update(func() {
			if gen != s.effGen {
				return
			}
			if err == nil && row != nil {
				s.effCommon = row
			}
		})
	}()
}

func (s *Shell) loadEffectModels() {
	if s.effBrandID == 0 || s.deps.EffectsBrandModels == nil {
		s.effModels.reset(stateUnavailable)
		s.effModels.err = "未接入耳机型号服务"
		return
	}
	s.effModels.reset(stateLoading)
	gen := s.effGen
	brandID := s.effBrandID
	fetch := s.deps.EffectsBrandModels
	go func() {
		res, err := fetch(context.Background(), brandID, 1, 20)
		s.update(func() { s.applyEffectPage(gen, &s.effModels, func() (*EffectListPage, error) { return res, err }) })
	}()
}

// applyEffectPage 把异步结果写入一个 pagedRows[EffectRow]（首屏语义）。
func (s *Shell) applyEffectPage(gen uint64, p *pagedRows[EffectRow], get func() (*EffectListPage, error)) {
	if gen != s.effGen {
		return
	}
	res, err := get()
	var rows []EffectRow
	var ps *uint32
	var total *uint64
	if res != nil {
		rows, total = res.Rows, res.Total
		v := res.PageSize
		ps = &v
	}
	if err != nil {
		log.Printf("ui: 音效目录加载失败: %v", err)
	}
	p.apply(1, rows, ps, total, err)
}

func (s *Shell) loadEffectFiles() {
	if s.deps.EffectsDownloaded == nil {
		s.effFilesState = stateUnavailable
		s.effFilesErr = "未接入音效文件服务"
		return
	}
	s.effFilesState = stateLoading
	fetch := s.deps.EffectsDownloaded
	go func() {
		files, err := fetch()
		s.update(func() {
			if err != nil {
				log.Printf("ui: 读取音效文件失败: %v", err)
				s.effFilesState = stateError
				s.effFilesErr = s.briefReason(err)
				return
			}
			s.effFiles = files
			if len(files) == 0 {
				s.effFilesState = stateEmpty
			} else {
				s.effFilesState = stateLoaded
			}
		})
	}()
}

// ---------------- 下载 / 删除 ----------------

func (s *Shell) downloadEffect(row EffectRow) {
	if s.deps.EffectsDownload == nil || s.effDownloading != 0 || row.ID == 0 || row.UnavailableReason != "" {
		return
	}
	s.effDownloading = row.ID
	s.notice = ""
	s.refresh()
	req := EffectDownloadRow{
		ID: row.ID, Name: row.Name, Source: row.Source, Author: row.Author,
		SoundURLs: row.SoundURLs, VPFURLs: row.VPFURLs,
	}
	download := s.deps.EffectsDownload
	go func() {
		_, err := download(context.Background(), req)
		s.update(func() {
			s.effDownloading = 0
			if err != nil {
				log.Printf("ui: 下载音效失败: %v", err)
				s.notice = "下载音效失败：" + s.briefReason(err)
				s.refresh()
				return
			}
			s.notice = "已下载音效：" + row.Name
			s.loadEffectFiles()
			s.refresh()
		})
	}()
}

func (s *Shell) requestDeleteEffect(id uint64) {
	if s.deps.EffectsDelete == nil || id == 0 {
		return
	}
	s.effDeleteID = id
	s.refresh()
}

func (s *Shell) confirmDeleteEffect(id uint64) {
	if s.deps.EffectsDelete == nil {
		return
	}
	s.effDeleteID = 0
	del := s.deps.EffectsDelete
	go func() {
		err := del(id)
		s.update(func() {
			if err != nil {
				log.Printf("ui: 删除音效失败: %v", err)
				s.notice = "删除音效失败：" + s.briefReason(err)
			} else {
				s.notice = "已删除音效文件"
			}
			s.loadEffectFiles()
			s.refresh()
		})
	}()
}

// downloadedEffectIDs 返回已下载音效 ID 集合，供卡片显示「已下载」。
func (s *Shell) downloadedEffectIDs() map[uint64]bool {
	out := make(map[uint64]bool, len(s.effFiles))
	for _, f := range s.effFiles {
		out[f.ID] = true
	}
	return out
}

// ---------------- 页面渲染 ----------------

func (s *Shell) effectsPage(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Gap(pageGap).Children(func() {
		pageHeader(c, "音效广场", "歌手音效 · 耳机专属 · 创作者市场", func() {
			if iconButton(c, iconRefresh, "刷新", "刷新音效").Clicked() {
				s.reloadEffects()
			}
		})
		s.effectCategoryTabs(c, t)
		switch s.effCategory {
		case 1:
			if s.effBrandID == 0 {
				s.effectBrandSection(c, t)
			} else {
				s.effectModelSection(c, t)
			}
		default:
			if s.effCategory == 2 {
				s.effectSortTabs(c, t)
			}
			p := &s.effArtist
			if s.effCategory == 2 {
				p = &s.effMarket
			}
			s.effectRowsSection(c, t, p, "还没有音效：可点右上「刷新」重试")
		}
		s.effectFilesSection(c, t)
	})
}

func (s *Shell) effectCategoryTabs(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(6).Children(func() {
		labels := []string{"歌手音效", "耳机专属", "音效市场"}
		for i, label := range labels {
			idx := i
			s.effectTabButton(c, t, label, s.effCategory == idx, func() {
				if s.effCategory == idx {
					return
				}
				s.effCategory = idx
				s.effBrandID = 0
				s.ensureEffects()
				s.refresh()
			})
		}
	})
}

func (s *Shell) effectSortTabs(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(6).Children(func() {
		labels := []string{"推荐", "最热", "最新"}
		for i, label := range labels {
			sortVal := i + 2
			s.effectTabButton(c, t, label, s.effSort == sortVal, func() {
				if s.effSort == sortVal {
					return
				}
				s.effSort = sortVal
				s.loadEffectMarket()
				s.refresh()
			})
		}
	})
}

func (s *Shell) effectTabButton(c *ui.Context, t *ui.Theme, label string, active bool, do func()) {
	bg := t.SurfaceHover
	fg := t.Text
	if active {
		bg = t.Accent
		fg = ui.RGBA(255, 255, 255, 255)
	}
	if pillButton(c, nil, label, bg, fg).Clicked() {
		do()
	}
}

func (s *Shell) effectBrandSection(c *ui.Context, t *ui.Theme) {
	if s.effCommon != nil {
		ui.Text(c, "通用耳机").FontSize(CaptionSize).FontWeight(600).TextColor(t.TextMuted)
		s.effectCards(c, t, []EffectRow{*s.effCommon}, nil)
	}
	ui.Text(c, "按品牌查找").FontSize(CaptionSize).FontWeight(600).TextColor(t.TextMuted)
	p := &s.effBrands
	if p.state == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 6, "耳机品牌加载中…")
		return
	}
	if stateView(c, p.state, p.err, "暂无耳机品牌：可点右上「刷新」重试", stateViewText{
		loading:     "耳机品牌加载中…",
		errorMsg:    "耳机品牌加载失败：" + p.err + "。可点「刷新」重试",
		unavailable: p.err,
		idle:        "尚未加载：可点「刷新」开始",
	}) {
		return
	}
	ui.Row(c).Gap(6).Wrap().Children(func() {
		for i := range p.rows {
			row := p.rows[i]
			label := row.Name
			if row.ModelCount != nil {
				label = fmt.Sprintf("%s · %d 款", row.Name, *row.ModelCount)
			}
			if pillButton(c, nil, label, t.SurfaceHover, t.Text).Clicked() {
				s.effBrandID = row.ID
				s.effBrandNm = row.Name
				s.loadEffectModels()
				s.refresh()
			}
		}
	})
}

func (s *Shell) effectModelSection(c *ui.Context, t *ui.Theme) {
	ui.Row(c).Gap(6).Children(func() {
		if pillButton(c, nil, "全部品牌", t.SurfaceHover, t.Text).Clicked() {
			s.effBrandID = 0
			s.effBrandNm = ""
			s.refresh()
		}
		if s.effBrandNm != "" {
			ui.Text(c, s.effBrandNm).FontSize(CaptionSize).TextColor(t.TextMuted).AlignSelf(ui.Center)
		}
	})
	s.effectRowsSection(c, t, &s.effModels, "该品牌暂无可用音效：可点右上「刷新」重试")
}

func (s *Shell) effectRowsSection(c *ui.Context, t *ui.Theme, p *pagedRows[EffectRow], emptyText string) {
	if p.state == stateLoading {
		cloudySkeletonRowsLabeled(c, pageShimmer(c), 8, "音效加载中…")
		return
	}
	if stateView(c, p.state, p.err, emptyText, stateViewText{
		loading:     "音效加载中…",
		errorMsg:    "音效加载失败：" + p.err + "。可点「刷新」重试",
		unavailable: p.err,
		idle:        "尚未加载：可点「刷新」开始",
	}) {
		return
	}
	s.effectCards(c, t, p.rows, &p.list)
}

// effectCards 渲染音效卡列表；list 为 nil 时（如「通用耳机」单卡）不进入虚拟列表。
func (s *Shell) effectCards(c *ui.Context, t *ui.Theme, rows []EffectRow, list *ui.ListState) {
	downloaded := s.downloadedEffectIDs()
	render := func(i int) {
		row := rows[i]
		body := ui.Row(c).FillWidth().Gap(10).Padding(8, 10).Radius(ControlRadius)
		body = body.Background(body.AnimateColor("bg", rowHoverBackground(t, false, body.Hovered()), motionAnim(motionHover)))
		body.Children(func() {
			shape := CoverCard
			if row.Source == "artist" {
				shape = CoverCircle
			}
			s.coverElem(c, row.IconURL, 40, 40, shape)
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, row.Name).FontSize(14).FontWeight(600).TextColor(t.Text).MaxLines(1)
				sub := effectSourceLabel(row.Source)
				if row.Author != "" {
					sub = row.Author + " · " + sub
				}
				ui.Text(c, sub).FontSize(CaptionSize).TextColor(t.TextMuted).MaxLines(1)
				if row.UnavailableReason != "" {
					ui.Text(c, row.UnavailableReason).FontSize(CaptionSize).TextColor(t.TextMuted).MaxLines(2).Wrap()
				} else if row.UserCount != nil && *row.UserCount > 0 {
					ui.Text(c, effectUserText(*row.UserCount)).FontSize(CaptionSize).TextColor(t.TextMuted)
				}
			})
			s.effectActionButton(c, t, row, downloaded[row.ID])
		})
	}
	if list != nil {
		ui.List(c, list, len(rows), render).Grow(1)
		return
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		for i := range rows {
			render(i)
		}
	})
}

func (s *Shell) effectActionButton(c *ui.Context, t *ui.Theme, row EffectRow, downloaded bool) {
	switch {
	case row.UnavailableReason != "":
		ui.Text(c, "不可用").FontSize(CaptionSize).TextColor(t.TextMuted).AlignSelf(ui.Center)
	case s.effDownloading == row.ID:
		ui.Text(c, "下载中…").FontSize(CaptionSize).TextColor(t.TextMuted).AlignSelf(ui.Center)
	case downloaded:
		if s.effAppliedID == row.ID {
			ui.Text(c, "已应用").FontSize(CaptionSize).TextColor(t.Accent).AlignSelf(ui.Center)
			if pillButton(c, nil, "关闭", t.SurfaceHover, t.Text).Clicked() {
				s.clearEffectImpulse()
			}
			return
		}
		ui.Text(c, "已下载").FontSize(CaptionSize).TextColor(t.Accent).AlignSelf(ui.Center)
		if pillButton(c, nil, "试听/应用", t.SurfaceHover, t.Text).Clicked() {
			s.applyEffectImpulse(row)
		}
	default:
		if pillButton(c, nil, "下载", t.SurfaceHover, t.Text).Clicked() {
			s.downloadEffect(row)
		}
	}
}

// applyEffectImpulse 对已下载音效施加卷积试听/应用：找到本地 .irs/.wav 脉冲
// 响应交给播放内核；只有 VPF 参数包或未接入时给诚实提示，绝不假装生效。
func (s *Shell) applyEffectImpulse(row EffectRow) {
	if s.deps.EffectsApplyImpulse == nil {
		s.notice = "未接入音效应用能力"
		s.refresh()
		return
	}
	var soundPath string
	for _, f := range s.effFiles {
		if f.ID == row.ID {
			soundPath = f.SoundPath
			break
		}
	}
	if soundPath == "" {
		s.notice = "该音效只有 VPF 参数包，暂不支持（VPF 为闭源参数格式，无法忠实解析）；仅 .irs/.wav 脉冲响应可卷积试听"
		s.refresh()
		return
	}
	mix := s.effImpulseMix
	if mix <= 0 {
		mix = 1
	}
	s.effAppliedID = row.ID
	s.notice = ""
	apply := s.deps.EffectsApplyImpulse
	go func() {
		err := apply(soundPath, mix)
		s.update(func() {
			if err != nil {
				s.effAppliedID = 0
				log.Printf("ui: 应用音效卷积失败: %v", err)
				s.notice = "应用音效失败：" + s.briefReason(err)
			} else {
				s.notice = "已应用音效（卷积试听）：" + row.Name
			}
			s.refresh()
		})
	}()
}

// clearEffectImpulse 关闭当前卷积试听。
func (s *Shell) clearEffectImpulse() {
	s.effAppliedID = 0
	if s.deps.EffectsClearImpulse != nil {
		s.deps.EffectsClearImpulse()
	}
	s.notice = "已关闭音效卷积"
	s.refresh()
}

// effectFilesSection 是「我的音效」文件管理：列出已下载文件并可删除。
func (s *Shell) effectFilesSection(c *ui.Context, t *ui.Theme) {
	ui.Text(c, "我的音效（已下载文件）").FontSize(CaptionSize).FontWeight(600).TextColor(t.TextMuted)
	if s.effFilesState == stateLoading {
		ui.Text(c, "读取音效文件…").FontSize(CaptionSize).TextColor(t.TextMuted)
		return
	}
	if stateView(c, s.effFilesState, s.effFilesErr, "还没有下载的音效文件：在上方点「下载」后出现在这里", stateViewText{
		loading:     "读取音效文件…",
		errorMsg:    "读取音效文件失败：" + s.effFilesErr,
		unavailable: s.effFilesErr,
		idle:        "尚未读取音效文件",
	}) {
		return
	}
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		for i := range s.effFiles {
			f := s.effFiles[i]
			ui.Row(c).FillWidth().Gap(6).Padding(4, 8).Radius(ControlRadius).Children(func() {
				line := fmt.Sprintf("%s · %s · %s", f.Name, effectSourceLabel(f.Source), formatBytes(uint64(f.SizeBytes)))
				ui.Text(c, line).Grow(1).MaxLines(1).TextColor(t.Text).FontSize(13)
				if s.effDeleteID == f.ID {
					if dangerButton(c, "确认删除").Clicked() {
						s.confirmDeleteEffect(f.ID)
					}
					if pillButton(c, nil, "取消", t.SurfaceHover, t.Text).Clicked() {
						s.effDeleteID = 0
						s.refresh()
					}
					return
				}
				if iconButton(c, iconTrash, "删除", "删除已下载音效").Clicked() {
					s.requestDeleteEffect(f.ID)
				}
			})
		}
	})
	if s.effAppliedID != 0 {
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, "试听强度（干湿比）").FontSize(CaptionSize).TextColor(t.TextMuted).AlignSelf(ui.Center)
			mix := s.effImpulseMix
			sl := ui.Slider(c, &mix, 0, 1).Width(160).Label("干湿比")
			if sl.Changed() {
				s.effImpulseMix = clampUnit(mix)
				// 重应用以更新干湿比（对已加载 IR 热更新）。
				for _, f := range s.effFiles {
					if f.ID == s.effAppliedID && f.SoundPath != "" && s.deps.EffectsApplyImpulse != nil {
						_ = s.deps.EffectsApplyImpulse(f.SoundPath, s.effImpulseMix)
						break
					}
				}
			}
			ui.Text(c, fmt.Sprintf("%d%%", int(math.Round(s.effImpulseMix*100)))).
				TextColor(t.TextMuted).FontSize(CaptionSize)
		})
	}
	ui.Text(c, "卷积试听：对已下载的 .irs/.wav 脉冲响应做实时卷积并叠加到播放。VPF 为闭源参数包，无法忠实解析，暂不支持。").
		FontSize(CaptionSize).TextColor(t.TextMuted).Wrap()
}

func effectSourceLabel(source string) string {
	switch source {
	case "artist":
		return "歌手音效"
	case "headphone":
		return "耳机音效"
	case "market":
		return "音效市场"
	default:
		return "音效"
	}
}

func effectUserText(n uint64) string {
	if n >= 10000 {
		if n >= 100000 {
			return fmt.Sprintf("%d 万人使用", n/10000)
		}
		return fmt.Sprintf("%.1f 万人使用", float64(n)/10000)
	}
	return fmt.Sprintf("%d 人使用", n)
}
