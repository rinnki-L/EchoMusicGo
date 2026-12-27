package ui

// 「我的」页会员 / 资产区块：会员卡 + 已购单曲/专辑 + 等级与等级榜。
//
// 数据来自 services.AssetService.Overview（5 个 B1 端点合并）。与账号卡片
// 同一纪律：loading / error / empty / unavailable / idle 五态显式区分，
// 区块内部分区失败只在底部留一行提示，不整页失败。
// 只在登录后加载，登录/刷新时按代号作废在途结果（见 account.go 同款处理）。

import (
	"context"
	"log"
	"strings"

	"github.com/egoist/mygo/ui"
)

// AssetMembership 是一条会员权益（business/paid 是上游 6635fda 的新字段名）。
type AssetMembership struct {
	Business string
	Product  string
	Active   *bool
	Paid     *bool
}

// AssetSong 是已购单曲展示行。
type AssetSong struct {
	Title    string
	Artists  string
	CoverURL string
}

// AssetAlbum 是已购专辑展示行。
type AssetAlbum struct {
	Title    string
	Artists  string
	CoverURL string
}

// AssetGrade 是等级信息展示。
type AssetGrade struct {
	Grade            *uint32
	ListeningSpeed   *float64
	ListeningSeconds *uint64
	CurrentPoints    *uint64
	GradePoints      *uint64
	NextGradePoints  *uint64
	NextGrade        *uint32
}

// AssetRankEntry 是等级榜摘要行。
type AssetRankEntry struct {
	Rank     *uint64
	Nickname string
	Points   *uint64
}

// AssetRank 是等级榜摘要。
type AssetRank struct {
	RankType    *uint32
	Rank        *uint64
	RankPercent *float64
	Total       *uint64
	Entries     []AssetRankEntry
}

// AssetInfo 是 services.AssetOverview 的界面镜像（ui 不 import services）。
type AssetInfo struct {
	Memberships     []AssetMembership
	PurchasedSongs  []AssetSong
	PurchasedAlbums []AssetAlbum
	Grade           *AssetGrade
	Rank            *AssetRank
	Failures        []string
}

func (s *Shell) ensureAsset() {
	if !s.loggedIn || s.assetState != stateIdle {
		return
	}
	s.loadAsset()
}

// loadAsset 进入加载态并异步拉取会员资产。
func (s *Shell) loadAsset() {
	s.assetGen++
	gen := s.assetGen
	s.assetErr = ""
	if s.deps.Asset == nil {
		s.assetState = stateUnavailable
		s.assetErr = "未接入会员资产服务"
		return
	}
	s.assetState = stateLoading
	fetch := s.deps.Asset
	go func() {
		info, err := fetch(context.Background())
		s.update(func() { s.applyAsset(gen, info, err) })
	}()
}

func (s *Shell) applyAsset(gen uint64, info *AssetInfo, err error) {
	if gen != s.assetGen {
		return
	}
	if err != nil {
		log.Printf("ui: 会员资产加载失败: %v", err)
		s.assetState = stateError
		s.assetErr = s.briefReason(err)
		return
	}
	if info == nil {
		s.assetState = stateEmpty
		s.assetErr = ""
		return
	}
	s.assetInfo = info
	s.assetState = stateLoaded
}

// assetSection 画会员资产卡。未登录时不渲染（登录引导在歌单区）。
func (s *Shell) assetSection(c *ui.Context, t *ui.Theme) {
	if !s.loggedIn {
		return
	}
	ui.Column(c).FillWidth().Gap(6).Padding(12).Background(t.Surface).
		Radius(CardRadius).Children(func() {
		cloudySectionTitle(c, "会员与资产")
		if stateView(c, s.assetState, s.assetErr, "暂无可显示的会员资产", stateViewText{
			loading:     "会员资产加载中…",
			errorMsg:    "会员资产暂时不可用：" + s.assetErr,
			unavailable: s.assetErr,
			idle:        "会员资产尚未加载，可点「刷新」",
		}) {
			return
		}
		if s.assetInfo == nil {
			return
		}
		assetMembershipRows(c, t, s.assetInfo.Memberships)
		assetPurchasedRows(c, t, s.assetInfo)
		if len(s.assetInfo.PurchasedSongs) > 0 || len(s.assetInfo.PurchasedAlbums) > 0 {
			if pillButton(c, iconBag, "查看全部已购音乐", t.SurfaceHover, t.Text).Clicked() {
				s.openPurchased()
			}
		}
		assetGradeRows(c, t, s.assetInfo)
		if len(s.assetInfo.Failures) > 0 {
			ui.Text(c, "部分数据不可用："+strings.Join(s.assetInfo.Failures, "；")).
				TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		}
	})
}

func assetMembershipRows(c *ui.Context, t *ui.Theme, memberships []AssetMembership) {
	if len(memberships) == 0 {
		ui.Text(c, "会员：暂无会员权益").TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		return
	}
	for _, m := range memberships {
		line := strings.TrimSpace(m.Business + " · " + m.Product)
		if line == "" {
			line = "会员权益"
		}
		if state := membershipState(m); state != "" {
			line += "（" + state + "）"
		}
		ui.Text(c, line).FontSize(CaptionSize).Wrap()
	}
}

func membershipState(m AssetMembership) string {
	parts := make([]string, 0, 2)
	if m.Active != nil {
		if *m.Active {
			parts = append(parts, "生效")
		} else {
			parts = append(parts, "未生效")
		}
	}
	if m.Paid != nil {
		if *m.Paid {
			parts = append(parts, "付费")
		} else {
			parts = append(parts, "非付费")
		}
	}
	return strings.Join(parts, " · ")
}

func assetPurchasedRows(c *ui.Context, t *ui.Theme, info *AssetInfo) {
	if len(info.PurchasedSongs) == 0 && len(info.PurchasedAlbums) == 0 {
		ui.Text(c, "已购：暂无已购单曲或专辑").TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		return
	}
	if len(info.PurchasedSongs) > 0 {
		titles := make([]string, 0, 3)
		for i, song := range info.PurchasedSongs {
			if i >= 3 {
				break
			}
			titles = append(titles, song.Title)
		}
		ui.Text(c, "已购单曲 "+assetCount(uint64(len(info.PurchasedSongs)))+" 首："+strings.Join(titles, "、")).
			FontSize(CaptionSize).Wrap()
	}
	if len(info.PurchasedAlbums) > 0 {
		titles := make([]string, 0, 3)
		for i, album := range info.PurchasedAlbums {
			if i >= 3 {
				break
			}
			titles = append(titles, album.Title)
		}
		ui.Text(c, "已购专辑 "+assetCount(uint64(len(info.PurchasedAlbums)))+" 张："+strings.Join(titles, "、")).
			FontSize(CaptionSize).Wrap()
	}
}

func assetGradeRows(c *ui.Context, t *ui.Theme, info *AssetInfo) {
	if info.Grade == nil && info.Rank == nil {
		ui.Text(c, "等级：暂无等级信息").TextColor(t.TextMuted).FontSize(CaptionSize).Wrap()
		return
	}
	if g := info.Grade; g != nil {
		parts := make([]string, 0, 4)
		if g.Grade != nil {
			parts = append(parts, "Lv."+assetCount(uint64(*g.Grade)))
		}
		if g.ListeningSeconds != nil {
			parts = append(parts, "听歌 "+formatAssetDuration(*g.ListeningSeconds))
		}
		if g.CurrentPoints != nil {
			text := "积分 " + assetCount(*g.CurrentPoints)
			if g.GradePoints != nil && g.NextGradePoints != nil {
				text += "/" + assetCount(*g.NextGradePoints)
			}
			parts = append(parts, text)
		}
		if len(parts) == 0 {
			parts = append(parts, "等级数据为空")
		}
		ui.Text(c, "等级："+strings.Join(parts, " · ")).FontSize(CaptionSize).Wrap()
	}
	if r := info.Rank; r != nil {
		line := "听歌等级榜"
		if r.Rank != nil {
			line += " 第 " + assetCount(*r.Rank) + " 名"
		}
		if r.RankPercent != nil {
			line += "（超过 " + formatAssetPercent(*r.RankPercent) + "%）"
		}
		if len(r.Entries) > 0 {
			line += " · 榜首 " + strings.TrimSpace(r.Entries[0].Nickname)
		}
		ui.Text(c, line).FontSize(CaptionSize).Wrap()
	}
}

func assetCount(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func formatAssetDuration(seconds uint64) string {
	minutes := seconds / 60
	if minutes < 60 {
		return assetCount(minutes) + " 分"
	}
	return assetCount(minutes/60) + " 小时 " + assetCount(minutes%60) + " 分"
}

func formatAssetPercent(v float64) string {
	if v <= 0 {
		return "0"
	}
	percent := v * 100
	if percent > 100 {
		percent = 100
	}
	return assetCount(uint64(percent))
}
