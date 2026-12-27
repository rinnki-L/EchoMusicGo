package services

// 概念听歌排行 / 云历史（PR300）编排：youth_listen_rank / youth_listen_rank_total
// 与 youth_playhistory_get / youth_playhistory_upload。
//
// 与 CloudHistoryService（user_history）互补：user_history 是主站最近播放，
// 这里的概念云历史支持显式新增/删除墓碑，且带「听歌排行 + 累计」视图。
//
// 端点走 RequestDiscovery（cloud+clear_defaults），所以本服务单独依赖
// DiscoveryCaller，不塞进 EndpointCaller。

import (
	"context"
	"fmt"
	"time"

	"probe/api/youth_listen_rank"
	"probe/api/youth_listen_rank_total"
	"probe/api/youth_playhistory_get"
	"probe/api/youth_playhistory_upload"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// DiscoveryCaller 是概念端点所需的传输（apiutil.Client 天然满足）。
type DiscoveryCaller interface {
	RequestDiscovery(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// YouthListenRank 是一页听歌排行 + 累计统计。
type YouthListenRank struct {
	DataDate     *uint64
	ServerTime   *uint64
	ListenTotal  *uint64
	TotalWeek    *uint64
	TotalHistory *uint64
	Songs        []domain.SearchSong
}

// YouthListenTotal 是累计听歌数 + 封面。
type YouthListenTotal struct {
	ListenTotal *uint64
	Cover       string
}

// YouthPlayHistoryItem 是一条概念云历史。
type YouthPlayHistoryItem struct {
	Song      domain.SearchSong
	PlayCount *uint64
	PlayedAt  time.Time
	Operation *uint32
}

// YouthPlayHistoryPage 是一页概念云历史。
type YouthPlayHistoryPage struct {
	Items   []YouthPlayHistoryItem
	Cursor  string
	HasMore bool
}

// YouthHistoryService 是概念听歌排行/云历史的编排入口。
type YouthHistoryService struct {
	st     *store.Store
	client DiscoveryCaller
}

// NewYouthHistory 构造服务。
func NewYouthHistory(st *store.Store, client DiscoveryCaller) *YouthHistoryService {
	return &YouthHistoryService{st: st, client: client}
}

func (s *YouthHistoryService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// ListenRank 拉取听歌排行（kind: 0=周 1=全部）。
func (s *YouthHistoryService) ListenRank(ctx context.Context, kind uint32) (*YouthListenRank, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	page, apiErr := youth_listen_rank.Execute(ctx, s.client, id, youth_listen_rank.Query{Kind: kind})
	if apiErr != nil {
		return nil, apiErr
	}
	out := &YouthListenRank{
		DataDate:     page.DataDate,
		ServerTime:   page.ServerTime,
		ListenTotal:  page.ListenTotal,
		TotalWeek:    page.TotalWeek,
		TotalHistory: page.TotalHistory,
	}
	for _, song := range page.Items {
		out.Songs = append(out.Songs, youthSearchSong(song))
	}
	return out, nil
}

// ListenTotal 拉取累计听歌数 + 封面。
func (s *YouthHistoryService) ListenTotal(ctx context.Context) (*YouthListenTotal, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	total, apiErr := youth_listen_rank_total.Execute(ctx, s.client, id)
	if apiErr != nil {
		return nil, apiErr
	}
	return &YouthListenTotal{ListenTotal: total.ListenTotal, Cover: total.Cover}, nil
}

// PlayHistory 拉一页概念云历史；cursor 为空表示首页。
func (s *YouthHistoryService) PlayHistory(ctx context.Context, cursor string) (*YouthPlayHistoryPage, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	id, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	var bp *string
	if cursor != "" {
		v := cursor
		bp = &v
	}
	page, apiErr := youth_playhistory_get.Execute(ctx, s.client, id, youth_playhistory_get.Query{BP: bp})
	if apiErr != nil {
		return nil, apiErr
	}
	out := &YouthPlayHistoryPage{}
	if page.Cursor != nil {
		out.Cursor = *page.Cursor
	}
	if page.HasMore != nil {
		out.HasMore = *page.HasMore
	}
	if out.Cursor == "" {
		out.HasMore = false
	}
	for _, item := range page.Items {
		entry := YouthPlayHistoryItem{
			Song:      youthSearchSong(item.Song),
			PlayCount: item.PlayCount,
			Operation: item.CloudOperation,
		}
		if item.PlayedAt != nil && *item.PlayedAt > 0 {
			entry.PlayedAt = time.Unix(int64(*item.PlayedAt/1000), 0)
		}
		out.Items = append(out.Items, entry)
	}
	return out, nil
}

// UploadPlayed 上报一批「已采纳播放」（operation=1）。
func (s *YouthHistoryService) UploadPlayed(ctx context.Context, songIDs []uint64, playedAt uint64) error {
	if len(songIDs) == 0 {
		return apierr.New(apierr.KindInput, "听歌记录为空")
	}
	return s.upload(ctx, youth_playhistory_upload.Query{SongIDs: songIDs, PlayedAt: playedAt, Operation: 1})
}

// DeletePlayed 提交一批删除墓碑（operation=0）；playedAt=0 时用当前时间。
func (s *YouthHistoryService) DeletePlayed(ctx context.Context, songIDs []uint64, playedAt uint64) error {
	if len(songIDs) == 0 {
		return apierr.New(apierr.KindInput, "听歌记录为空")
	}
	if playedAt == 0 {
		playedAt = uint64(time.Now().Unix())
	}
	return s.upload(ctx, youth_playhistory_upload.Query{SongIDs: songIDs, PlayedAt: playedAt, Operation: 0})
}

func (s *YouthHistoryService) upload(ctx context.Context, q youth_playhistory_upload.Query) error {
	if err := s.ready(); err != nil {
		return err
	}
	id, err := Identity(s.st)
	if err != nil {
		return err
	}
	_, apiErr := youth_playhistory_upload.Execute(ctx, s.client, id, q)
	if apiErr != nil {
		return apiErr
	}
	return nil
}

// youthSearchSong 把概念歌曲映射成与搜索/歌单一致的 SearchSong。
func youthSearchSong(s domain.DiscoverySong) domain.SearchSong {
	facts := domain.CatalogSongFacts{
		PaymentType:      s.Metadata.PaymentType,
		FailureCode:      s.Metadata.FailureCode,
		OldCopyrightCode: s.Metadata.OldCopyrightCode,
		Resources:        s.Metadata.Resources,
	}
	rights := s.Metadata.Rights
	facts.Rights = &rights
	summary := s.SongSummary
	summary.HasAccompaniment = s.Metadata.HasAccompaniment
	return domain.SearchSong{
		AudioID:     s.Metadata.AudioID,
		SongSummary: summary,
		Metadata:    facts,
	}
}
