package services

// 歌手分类目录编排（artist_lists）：按性别 / 类型（曲风）筛选的歌手榜。
//
// 端点契约见 api/artist_lists（对齐上游 module/artist_lists.rs）：一次请求同时
// 返回歌手分组与两组筛选项（sextypes / types）。筛选项来自服务端，本层不写死
// 分类表——界面点哪一项，就把该项的 key 原样回传。
//
// 逐字对齐（api/artist_lists/op.go:41-56）：
//   - sex 取 sextypes 的 key（0..3）；category 取 types 的 key（0..8）；
//   - musician 取 types[].musician（0 或 3），非这两个值 api 层会拒绝；
//   - 其余参数（showtype/hotsize）由 api 层按上游填，本层不碰。

import (
	"context"
	"fmt"

	"probe/api/artist_lists"
	"probe/store"
)

// ArtistCardRow 是歌手卡：ID 已解析成数字，0 表示服务端给了不可用 ID（不可点）。
type ArtistCardRow struct {
	ID           uint64
	Name         string
	CoverURL     string
	SongCount    *uint64
	Fans         *uint64
	Introduction string
}

// ArtistGroupRow 是服务端返回的一个歌手分组（如「华语男歌手」）。
type ArtistGroupRow struct {
	Label   string
	Artists []ArtistCardRow
}

// ArtistFilterRow 是一条筛选条件。Sex/Category/Musician 直接作为下一次
// Directory 的入参，界面只需保存「选中了第几项」。
type ArtistFilterRow struct {
	Label    string
	Sex      uint32
	Category uint32
	Musician uint32
}

// ArtistDirectory 是一页歌手目录：分组 + 两组筛选项。
type ArtistDirectory struct {
	Groups      []ArtistGroupRow
	SexFilters  []ArtistFilterRow
	TypeFilters []ArtistFilterRow
}

// ArtistDirectoryService 是歌手分类目录的编排入口。零值不可用，必须用 NewArtistDirectory。
type ArtistDirectoryService struct {
	st     *store.Store
	client EndpointCaller
}

// NewArtistDirectory 构造歌手目录服务。st 用于合成身份，client 是端点传输。
func NewArtistDirectory(st *store.Store, client EndpointCaller) *ArtistDirectoryService {
	return &ArtistDirectoryService{st: st, client: client}
}

func (s *ArtistDirectoryService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Directory 拉一页歌手目录。sex/category/musician 非法时由 api 层返回 input 错误，
// 本层不另立一套默认值或校验区间。
func (s *ArtistDirectoryService) Directory(ctx context.Context, sex, category, musician uint32) (*ArtistDirectory, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	dir, err := artist_lists.Execute(ctx, s.client, id, artist_lists.Query{
		Sex: sex, Category: category, Musician: musician,
	})
	if err != nil {
		return nil, err
	}
	if dir == nil {
		return &ArtistDirectory{}, nil
	}
	out := &ArtistDirectory{
		Groups:      make([]ArtistGroupRow, 0, len(dir.Groups)),
		SexFilters:  make([]ArtistFilterRow, 0, len(dir.SexFilters)),
		TypeFilters: make([]ArtistFilterRow, 0, len(dir.TypeFilters)),
	}
	for _, group := range dir.Groups {
		row := ArtistGroupRow{Label: group.Label, Artists: make([]ArtistCardRow, 0, len(group.Artists))}
		for _, card := range group.Artists {
			name := card.Title
			if name == "" {
				continue // 没有名字的卡点了也没用，直接丢弃
			}
			artistID, _ := parseDecimal(card.ID)
			intro := card.Metadata.Introduction
			if card.Metadata.Description != nil && *card.Metadata.Description != "" {
				intro = *card.Metadata.Description
			}
			row.Artists = append(row.Artists, ArtistCardRow{
				ID:           artistID,
				Name:         name,
				CoverURL:     card.CoverURL,
				SongCount:    card.Metadata.SongCount,
				Fans:         card.Metadata.FansCount,
				Introduction: intro,
			})
		}
		if len(row.Artists) > 0 {
			out.Groups = append(out.Groups, row)
		}
	}
	for _, filter := range dir.SexFilters {
		out.SexFilters = append(out.SexFilters, ArtistFilterRow{
			Label: filter.Label, Sex: filter.Category,
		})
	}
	for _, filter := range dir.TypeFilters {
		var musician uint32
		if filter.Musician != nil {
			musician = *filter.Musician
		}
		out.TypeFilters = append(out.TypeFilters, ArtistFilterRow{
			Label: filter.Label, Category: filter.Category, Musician: musician,
		})
	}
	return out, nil
}
