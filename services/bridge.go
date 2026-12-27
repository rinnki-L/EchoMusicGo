// Package services 是业务编排层：把 api 的强类型端点适配成 ui/player 需要的函数签名。
// 依赖方向：ui → services → api → apiutil/domain（见 docs/architecture/01-architecture.md）。
// 本文件是 L0 接线用的最小编排：搜索适配 + 取址适配 + 匿名设备身份。
package services

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"probe/api/playback"
	"probe/api/search"
	"probe/apiutil"
	"probe/domain"
	"probe/player"
)

// AnonymousIdentity 返回匿名设备态身份（仅 L0 联调，禁止进入生产配置）。
// MID/DFID 非空以过 validateIdentity（apiutil/request.go:266-273）；
// UserID=0/Token/T1 空表示未登录。
// 注意：固定 MID + userID=0 会让所有匿名实例共享同一 tracker key
// （apiutil/signature.go:41-46），服务端可能统一限流/封禁；L1 落地
// RegisterDev 端点后必须替换为真实设备 ID。
//
// Deprecated: 生产路径改用 store 里持久化的设备身份（services.Identity /
// LoadOrRegister）；本函数仅保留给 main.go 的旧接线，勿在新代码使用。
func AnonymousIdentity() apiutil.Identity {
	return apiutil.Identity{
		MID:  "00000000000000000000000000000000",
		DFID: "0",
	}
}

// SearchFunc 返回 ui.New 需要的搜索函数签名。
// 调 search.ExecuteDTO 直接拿强类型结果，省去 JSON 序列化往返。
func SearchFunc(c search.Client, id apiutil.Identity) func(context.Context, string) ([]domain.SearchSong, error) {
	return func(ctx context.Context, kw string) ([]domain.SearchSong, error) {
		res, err := search.ExecuteDTO(ctx, c, id, domain.SearchQuery{
			Keyword: kw, Kind: domain.KindSong, Page: 1, PageSize: 30,
		})
		if err != nil {
			return nil, err
		}
		page, ok := res.Value.(*domain.Page[domain.SearchSong])
		if !ok || res.Kind != domain.ResultsSongs {
			return nil, fmt.Errorf("搜索结果类型异常: %q", res.Kind)
		}
		return page.Items, nil
	}
}

// SearchPageFunc 返回带分页的搜索函数签名：page 从 1 开始，按服务端 total
// 计算是否还有更多（total 缺失时退回「本页是否满页」的近似判断）。
// 与 SearchFunc 共用 search.ExecuteDTO，只是把 page/pageSize 透传出去。
func SearchPageFunc(c search.Client, id apiutil.Identity) func(context.Context, string, uint32, uint32) ([]domain.SearchSong, bool, error) {
	return func(ctx context.Context, kw string, page, pageSize uint32) ([]domain.SearchSong, bool, error) {
		if page == 0 {
			page = 1
		}
		if pageSize == 0 {
			pageSize = 30
		}
		res, err := search.ExecuteDTO(ctx, c, id, domain.SearchQuery{
			Keyword: kw, Kind: domain.KindSong, Page: page, PageSize: pageSize,
		})
		if err != nil {
			return nil, false, err
		}
		pg, ok := res.Value.(*domain.Page[domain.SearchSong])
		if !ok || res.Kind != domain.ResultsSongs {
			return nil, false, fmt.Errorf("搜索结果类型异常: %q", res.Kind)
		}
		hasMore := false
		if pg.Total != nil {
			hasMore = uint64(page)*uint64(pageSize) < *pg.Total
		} else {
			hasMore = len(pg.Items) == int(pageSize)
		}
		return pg.Items, hasMore, nil
	}
}

// 搜索分页默认值与上限，对齐 api/search 的 buildEndpoint 校验
// （page>=1、1<=pageSize<=100，见 api/search/search.go）。上层传 0 按默认补齐，
// 越界（>100）收敛到上限，不把 UI 的越界输入当错误。
const (
	searchDefaultPageSize = 30
	searchMaxPageSize     = 100
)

// normalizeSearchPage 把分页参数收敛到 api/search 接受的范围：0→默认，超上限→上限。
func normalizeSearchPage(page, pageSize uint32) (uint32, uint32) {
	if page == 0 {
		page = 1
	}
	if pageSize == 0 {
		pageSize = searchDefaultPageSize
	}
	if pageSize > searchMaxPageSize {
		pageSize = searchMaxPageSize
	}
	return page, pageSize
}

// searchResultsKind 返回某个 SearchKind 对应的结果种类（domain.SearchResults.Kind），
// 用于校验 ExecuteDTO 返回的类型与请求的 kind 一致。
func searchResultsKind(kind domain.SearchKind) (string, bool) {
	switch kind {
	case domain.KindSong:
		return domain.ResultsSongs, true
	case domain.KindAlbum:
		return domain.ResultsAlbums, true
	case domain.KindAuthor:
		return domain.ResultsArtists, true
	case domain.KindSpecial:
		return domain.ResultsPlaylists, true
	case domain.KindLyric:
		return domain.ResultsLyrics, true
	case domain.KindMv:
		return domain.ResultsMvs, true
	}
	return "", false
}

// SearchKindPageFunc 返回按 SearchKind 分页的搜索函数：与 SearchPageFunc 共用
// search.ExecuteDTO，但保留服务端的 page/page_size/total（strongly typed
// domain.Page[T]），供搜索页各页签判断是否还有下一页。旧 SearchPageFunc 继续
// 服务歌曲单页回退，不受影响。
func SearchKindPageFunc[T any](c search.Client, id apiutil.Identity, kind domain.SearchKind) func(context.Context, string, uint32, uint32) (*domain.Page[T], error) {
	want, ok := searchResultsKind(kind)
	return func(ctx context.Context, kw string, page, pageSize uint32) (*domain.Page[T], error) {
		if !ok {
			return nil, fmt.Errorf("搜索类型无效")
		}
		page, pageSize = normalizeSearchPage(page, pageSize)
		res, err := search.ExecuteDTO(ctx, c, id, domain.SearchQuery{
			Keyword: kw, Kind: kind, Page: page, PageSize: pageSize,
		})
		if err != nil {
			return nil, err
		}
		if res == nil || res.Kind != want {
			kindName := ""
			if res != nil {
				kindName = res.Kind
			}
			return nil, fmt.Errorf("搜索结果类型异常: %q", kindName)
		}
		pg, ok := res.Value.(*domain.Page[T])
		if !ok {
			return nil, fmt.Errorf("搜索结果类型异常: %q", res.Kind)
		}
		return pg, nil
	}
}

// SearchAlbumsPageFunc 返回专辑分页搜索（KindAlbum → /v1/search/album）。
func SearchAlbumsPageFunc(c search.Client, id apiutil.Identity) func(context.Context, string, uint32, uint32) (*domain.Page[domain.AlbumSummary], error) {
	return SearchKindPageFunc[domain.AlbumSummary](c, id, domain.KindAlbum)
}

// SearchArtistsPageFunc 返回歌手分页搜索（KindAuthor → /v1/search/author）。
func SearchArtistsPageFunc(c search.Client, id apiutil.Identity) func(context.Context, string, uint32, uint32) (*domain.Page[domain.ArtistSummary], error) {
	return SearchKindPageFunc[domain.ArtistSummary](c, id, domain.KindAuthor)
}

// SearchPlaylistsPageFunc 返回歌单分页搜索（KindSpecial → /v1/search/special）。
func SearchPlaylistsPageFunc(c search.Client, id apiutil.Identity) func(context.Context, string, uint32, uint32) (*domain.Page[domain.PlaylistSummary], error) {
	return SearchKindPageFunc[domain.PlaylistSummary](c, id, domain.KindSpecial)
}

// SearchLyricsPageFunc 返回歌词分页搜索（KindLyric → /v1/search/lyric）。
func SearchLyricsPageFunc(c search.Client, id apiutil.Identity) func(context.Context, string, uint32, uint32) (*domain.Page[domain.LyricHit], error) {
	return SearchKindPageFunc[domain.LyricHit](c, id, domain.KindLyric)
}

// SearchMvsPageFunc 返回 MV 分页搜索（KindMv → /v1/search/mv）。
func SearchMvsPageFunc(c search.Client, id apiutil.Identity) func(context.Context, string, uint32, uint32) (*domain.Page[domain.MvSummary], error) {
	return SearchKindPageFunc[domain.MvSummary](c, id, domain.KindMv)
}

// ResolveFunc 返回 ui.New 需要的取址函数签名。
// 把 SearchSong 映射成 playback.Query（domain/playback.go:61-69），
// 再把 PlaybackSource 映射成 player.Source。与 PlaybackService 共用
// resolveSource（services/playback.go），标准音质是这里的固定选择。
func ResolveFunc(c playback.Client, id apiutil.Identity) func(context.Context, domain.SearchSong) (player.Source, error) {
	return func(ctx context.Context, s domain.SearchSong) (player.Source, error) {
		return resolveSource(ctx, c, id, s, domain.QualityStandard, domain.EffectNone)
	}
}

// parseID 把上游文本 ID 解析为 uint64，错误信息固定文案（不回显原始输入）。
func parseID(field, value string) (uint64, error) {
	id, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s ID 无效", field)
	}
	return id, nil
}
