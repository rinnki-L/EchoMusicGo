package services

// 「我的」页会员 / 资产编排：批量会员（user_batch_union_vipinfo）+ 已购单曲/专辑
// + 等级信息（user_grade_info）+ 听歌等级榜（youth_listen_level_rank）。
// 另有 user_grade_progress 作为写端点暴露给同步/播放层，不在本页自动触发。
//
// 五个区块互相独立：任一失败只写进 Failures，其余照常展示；全部失败才整体报错。
// 错误文案沿用 firstLine，只保留首行，不含 URL/query/token（apierr 也不带凭证）。

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"probe/api/user_batch_union_vipinfo"
	"probe/api/user_grade_info"
	"probe/api/user_grade_progress"
	"probe/api/user_purchased_albums"
	"probe/api/user_purchased_songs"
	"probe/api/youth_listen_level_rank"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// AssetEndpointCaller 是资产编排需要的传输面：普通端点用 RequestEndpoint，
// 等级/榜单端点走 request_grade / request_h5（cloud + clear_defaults）。
// *apiutil.Client 天然满足。
type AssetEndpointCaller interface {
	EndpointCaller
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// AssetMembership 是一条会员权益（DTO 新字段名：business/paid_code）。
type AssetMembership struct {
	Business string
	Product  string
	Active   *bool
	Paid     *bool
}

// AssetSong 是已购单曲的展示行。
type AssetSong struct {
	Title    string
	Artists  string
	CoverURL string
}

// AssetAlbum 是已购专辑的展示行。
type AssetAlbum struct {
	Title    string
	Artists  string
	CoverURL string
}

// AssetGrade 是账号等级信息（字段逐项来自 user_grade_info.ListeningGrade）。
type AssetGrade struct {
	Grade            *uint32
	ListeningSpeed   *float64
	ListeningSeconds *uint64
	CurrentPoints    *uint64
	GradePoints      *uint64
	NextGradePoints  *uint64
	NextGrade        *uint32
}

// AssetRankEntry 是等级榜的一行摘要。
type AssetRankEntry struct {
	Rank     *uint64
	Nickname string
	Points   *uint64
}

// AssetRank 是等级榜摘要（默认取 rank_type=2 的第一页）。
type AssetRank struct {
	RankType    *uint32
	Rank        *uint64
	RankPercent *float64
	Total       *uint64
	Entries     []AssetRankEntry
}

// AssetOverview 是「我的」页会员/资产区块的展示数据。
type AssetOverview struct {
	Memberships     []AssetMembership
	PurchasedSongs  []AssetSong
	PurchasedAlbums []AssetAlbum
	Grade           *AssetGrade
	Rank            *AssetRank
	Failures        []string
}

// AssetService 是资产编排入口。零值不可用，必须用 NewAsset。
type AssetService struct {
	st     *store.Store
	client AssetEndpointCaller
}

// NewAsset 构造资产服务。
func NewAsset(st *store.Store, client AssetEndpointCaller) *AssetService {
	return &AssetService{st: st, client: client}
}

func (s *AssetService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Overview 依次拉取五个只读端点并合并。未登录直接返回认证错误，不发请求。
func (s *AssetService) Overview(ctx context.Context) (*AssetOverview, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}

	out := &AssetOverview{}
	var firstErr error
	fail := func(section string, err error) {
		if firstErr == nil {
			firstErr = err
		}
		out.Failures = append(out.Failures, section+"："+firstLine(err.Error()))
	}

	// 会员：上游只认 user_ids，传当前账号；DTO 的 user_id 是十进制字符串。
	products, err := user_batch_union_vipinfo.Execute(ctx, s.client, id,
		user_batch_union_vipinfo.Query{UserIDs: []uint64{id.UserID}})
	if err != nil {
		fail("会员信息", err)
	} else {
		uid := strconv.FormatUint(id.UserID, 10)
		for _, account := range products {
			if account.UserID != uid {
				continue
			}
			for _, p := range account.Products {
				out.Memberships = append(out.Memberships, AssetMembership{
					Business: p.Business, Product: p.Product, Active: p.Active, Paid: p.Paid,
				})
			}
		}
	}

	// 已购：只取第一页做摘要，避免「我的」页一打开就拉大量音频元数据。
	songs, err := user_purchased_songs.Execute(ctx, s.client, id,
		user_purchased_songs.Query{Page: 1, PageSize: 10})
	if err != nil {
		fail("已购单曲", err)
	} else {
		for _, song := range songs.Items {
			out.PurchasedSongs = append(out.PurchasedSongs, AssetSong{
				Title: song.Title, Artists: joinArtistNames(song.Artists), CoverURL: song.CoverURL,
			})
		}
	}

	albums, err := user_purchased_albums.Execute(ctx, s.client, id,
		user_purchased_albums.Query{Page: 1, PageSize: 10})
	if err != nil {
		fail("已购专辑", err)
	} else {
		for _, album := range albums.Items {
			out.PurchasedAlbums = append(out.PurchasedAlbums, AssetAlbum{
				Title: album.Title, Artists: joinArtistNames(album.Artists), CoverURL: album.CoverURL,
			})
		}
	}

	grade, err := user_grade_info.Execute(ctx, s.client, id, user_grade_info.Query{})
	if err != nil {
		fail("等级信息", err)
	} else if grade != nil {
		out.Grade = &AssetGrade{
			Grade: grade.Grade, ListeningSpeed: grade.ListeningSpeed,
			ListeningSeconds: grade.ListeningSeconds, CurrentPoints: grade.CurrentPoints,
			GradePoints: grade.GradePoints, NextGradePoints: grade.NextGradePoints,
			NextGrade: grade.NextGrade,
		}
	}

	rank, err := youth_listen_level_rank.Execute(ctx, s.client, id,
		youth_listen_level_rank.Query{RankType: 2, Page: 1, PageSize: 10})
	if err != nil {
		fail("听歌等级榜", err)
	} else if rank != nil {
		out.Rank = &AssetRank{
			RankType: rank.RankType, Rank: rank.Rank, RankPercent: rank.RankPercent,
			Total: rank.Total,
		}
		for _, entry := range rank.Entries {
			out.Rank.Entries = append(out.Rank.Entries, AssetRankEntry{
				Rank: entry.Rank, Nickname: entry.Nickname, Points: entry.Points,
			})
		}
	}

	if len(out.Failures) == 5 {
		return nil, firstErr
	}
	return out, nil
}

// ReportGradeProgress 上报听歌时长（user_grade_progress 写端点）。
// 由播放/同步层在适当时机调用；「我的」页只展示等级，不自动上报，
// 以免把一次页面浏览误当真实听歌时长。
func (s *AssetService) ReportGradeProgress(ctx context.Context, baseline, increment uint64) error {
	if err := s.ready(); err != nil {
		return err
	}
	id, err := Identity(s.st)
	if err != nil {
		return err
	}
	if id.UserID == 0 || id.Token == "" {
		return apierr.New(apierr.KindAuthentication, "请先登录")
	}
	_, err = user_grade_progress.Execute(ctx, s.client, id, user_grade_progress.Query{
		BaselineSeconds: baseline, IncrementSeconds: increment,
	})
	return err
}

// joinArtistNames 把歌手引用拼成展示文本；空名字跳过，顺序沿用服务端返回。
func joinArtistNames(refs []domain.ArtistRef) string {
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		if ref.Name != "" {
			names = append(names, ref.Name)
		}
	}
	return strings.Join(names, "、")
}
