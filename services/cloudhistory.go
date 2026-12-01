package services

// 云端播放历史编排（user_history）：账号维度的最近听歌记录，与本机 SQLite
// 播放历史互补——换机器/重装后本机历史为空，云端仍保留。
//
// 端点契约见 api/user_history（对齐上游 module/user_history.rs）：一页最多 100 行
// 加一个不透明的 bp 游标；游标原样回显，本层不解析、不拼接（user_history.rs:1-3）。
//
// 逐字对齐的语义：
//   - bp 只在调用方给出非空游标时写入 body；首页不带（空串在上游也算 Some，
//     会把 "" 当游标回显，这里统一收敛成 nil）。
//   - 账号校验交给 api 层（requireAccount 固定文案「请先登录」）。
//
// 展示映射：SongID 是 MixSongID（convert.go 的 mxid → 缺省 mixsongid），
// 播放时与搜索结果同一身份；封面按 domain.CoverURL 约定替换 {size}
// （api 层保留原始字符串，见 api/user_history/convert.go:126）。

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"probe/api/user_history"
	"probe/apierr"
	"probe/domain"
	"probe/store"
)

// CloudHistoryItem 是一条云端播放历史。Song 已映射成与搜索/歌单一致的
// domain.SearchSong，可直接进队列播放。
type CloudHistoryItem struct {
	Song      domain.SearchSong
	PlayCount *uint64
	PlayedAt  time.Time
}

// CloudHistoryPage 是云端播放历史的一页。Cursor 为空表示没有下一页。
type CloudHistoryPage struct {
	Items   []CloudHistoryItem
	Cursor  string
	HasMore bool
}

// CloudHistoryService 是云端播放历史的编排入口。零值不可用，必须用 NewCloudHistory。
type CloudHistoryService struct {
	st     *store.Store
	client EndpointCaller
}

// NewCloudHistory 构造云端历史服务。st 用于合成身份，client 是端点传输。
func NewCloudHistory(st *store.Store, client EndpointCaller) *CloudHistoryService {
	return &CloudHistoryService{st: st, client: client}
}

func (s *CloudHistoryService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Page 拉一页云端历史。cursor 为空表示首页；返回的 Cursor 可直接作为下次的入参。
func (s *CloudHistoryService) Page(ctx context.Context, cursor string) (*CloudHistoryPage, error) {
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
	var bp *string
	if strings.TrimSpace(cursor) != "" {
		v := cursor
		bp = &v
	}
	res, err := user_history.Execute(ctx, s.client, id, user_history.Query{BP: bp})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return &CloudHistoryPage{}, nil
	}
	page := &CloudHistoryPage{Items: make([]CloudHistoryItem, 0, len(res.Items))}
	for _, item := range res.Items {
		page.Items = append(page.Items, cloudHistoryItem(item))
	}
	if res.Cursor != nil {
		page.Cursor = *res.Cursor
	}
	if res.HasMore != nil {
		page.HasMore = *res.HasMore
	}
	// 没有游标就没有下一页：has_more 与游标不一致时按「无下一页」收敛，
	// 避免界面用空游标重复请求同一页。
	if page.Cursor == "" {
		page.HasMore = false
	}
	return page, nil
}

// cloudHistoryItem 把端点行映射成可播放的歌曲摘要。
func cloudHistoryItem(item user_history.HistoryItem) CloudHistoryItem {
	album := strings.TrimSpace(item.Album)
	song := domain.SearchSong{
		SongSummary: domain.SongSummary{
			ID:         item.SongID,
			Hash:       item.Hash,
			Title:      item.Name,
			AlbumID:    derefString(item.AlbumID),
			DurationMS: item.DurationMS,
			CoverURL:   domain.CoverURL(derefString(item.Cover)),
		},
	}
	if album != "" {
		song.AlbumTitle = &album
	}
	artist := strings.TrimSpace(item.Artist)
	if artist != "" {
		song.Artists = []domain.ArtistRef{{Name: artist}}
	}
	if item.AudioID != nil {
		if audioID, ok := parseDecimal(*item.AudioID); ok {
			song.AudioID = &audioID
		}
	}
	entry := CloudHistoryItem{Song: song, PlayCount: item.PlayCount}
	if item.LastPlayedAt != nil && *item.LastPlayedAt > 0 {
		entry.PlayedAt = time.Unix(int64(*item.LastPlayedAt), 0)
	}
	return entry
}

// parseDecimal 解析十进制字符串 ID；空/非法/0 都按未知处理（与界面同一口径）。
func parseDecimal(raw string) (uint64, bool) {
	value, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	if err != nil || value == 0 {
		return 0, false
	}
	return value, true
}

// derefString 取可选字符串，nil 返回空串。
func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
