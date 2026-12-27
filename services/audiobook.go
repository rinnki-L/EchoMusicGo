package services

// 有声书支持：识别（专辑分类 category==2）、搜索（search KindAudiobook，category=2）、
// 收藏专辑分类（longaudio_album_detail 批量取 category）。

import (
	"context"
	"fmt"

	"probe/api/longaudio_album_detail"
	"probe/api/search"
	"probe/apierr"
	"probe/domain"
	"probe/store"
)

// AudiobookCategory 是专辑内容分类里的有声书类别码（上游 QML 以 category=="2" 判定）。
const AudiobookCategory uint32 = 2

// AudiobookService 是有声书编排入口。
type AudiobookService struct {
	st     *store.Store
	client EndpointCaller
}

func NewAudiobook(st *store.Store, client EndpointCaller) *AudiobookService {
	return &AudiobookService{st: st, client: client}
}

// IsAudiobook 判定给定专辑内容分类是否为有声书。
func IsAudiobook(category uint32) bool { return category == AudiobookCategory }

// Categories 批量解析专辑内容分类（longaudio_album_detail），供收藏专辑分类。
func (s *AudiobookService) Categories(ctx context.Context, albumIDs []uint64) (map[string]uint32, error) {
	if s == nil || s.st == nil {
		return nil, fmt.Errorf("services: 缺少存储")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return longaudio_album_detail.Execute(ctx, s.client, id, longaudio_album_detail.Query{IDs: albumIDs})
}

// SearchAlbums 用有声书类别（category=2）搜索专辑，返回专辑分页。
func (s *AudiobookService) SearchAlbums(ctx context.Context, keyword string, page, pageSize uint32) (*domain.Page[domain.AlbumSummary], error) {
	if s == nil || s.st == nil {
		return nil, fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return nil, fmt.Errorf("services: 缺少传输客户端")
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	page, pageSize = normalizePage(page, pageSize, albumSongPageSize, albumSongMaxPageSize)
	results, err := search.ExecuteDTO(ctx, s.client, id, search.SearchQuery{
		Keyword: keyword, Kind: search.KindAudiobook, Page: page, PageSize: pageSize,
	})
	if err != nil {
		return nil, err
	}
	albums, ok := results.Value.(*domain.Page[domain.AlbumSummary])
	if !ok {
		return nil, apierr.New(apierr.KindDecode, "有声书搜索结果类型异常")
	}
	return albums, nil
}
