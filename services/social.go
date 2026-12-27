package services

// 「社交关系」编排：关注 / 粉丝 / 好友 / 访客 / 黑名单 / 私信。
//
// 对齐上游 12 个社交端点（feat/t7-social）。所有操作都要求登录态：本层先用
// authenticatedIdentity 挡住未登录，再调用对应端点 Execute（端点内部仍会再校验，
// 本层只负责给出统一的「请先登录」与最小传输面选择）。
//
// 依赖方向：services → api/{user_follow,...,blacklist,blacklist_list} + domain + store。

import (
	"context"
	"fmt"

	"probe/api/artist_follow"
	"probe/api/artist_unfollow"
	"probe/api/blacklist"
	"probe/api/blacklist_list"
	"probe/api/user_fans"
	"probe/api/user_follow"
	"probe/api/user_follow_add"
	"probe/api/user_follow_chat"
	"probe/api/user_follow_del"
	"probe/api/user_follow_message"
	"probe/api/user_friends"
	"probe/api/user_video_collect"
	"probe/api/user_visitors"
	"probe/apiutil"
	"probe/domain"
	"probe/store"
)

// SocialService 是社交关系编排入口。零值不可用，必须用 NewSocial。
type SocialService struct {
	st     *store.Store
	client SocialClient
}

// SocialClient 是社交端点需要的传输面：普通 RequestEndpoint（关注列表/私信/黑名单）
// 与 request_relation / request_grade 的模式化请求（粉丝/好友/访客/关注/取关）。
// *apiutil.Client 天然满足。
type SocialClient interface {
	EndpointCaller
	RequestEndpointMode(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error)
}

// NewSocial 构造社交关系服务。
func NewSocial(st *store.Store, client SocialClient) *SocialService {
	return &SocialService{st: st, client: client}
}

func (s *SocialService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Following 拉当前账号「关注」列表。
func (s *SocialService) Following(ctx context.Context) (*domain.SocialPage, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return user_follow.Execute(ctx, s.client, id, user_follow.Query{})
}

// Fans 拉当前账号「粉丝」列表。
func (s *SocialService) Fans(ctx context.Context) (*domain.SocialPage, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return user_fans.Execute(ctx, s.client, id, user_fans.Query{})
}

// Friends 拉当前账号「好友」（互关）列表。
func (s *SocialService) Friends(ctx context.Context) (*domain.SocialPage, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return user_friends.Execute(ctx, s.client, id, user_friends.Query{})
}

// Visitors 拉当前账号「访客」首页。
func (s *SocialService) Visitors(ctx context.Context) (*domain.SocialPage, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return user_visitors.Execute(ctx, s.client, id, user_visitors.Query{})
}

// Follow 关注用户 target。
func (s *SocialService) Follow(ctx context.Context, target uint64) (*user_follow_add.FollowChange, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return user_follow_add.Execute(ctx, s.client, id, user_follow_add.Query{Target: target})
}

// Unfollow 取消关注用户 target。
func (s *SocialService) Unfollow(ctx context.Context, target uint64) (*user_follow_del.FollowChange, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return user_follow_del.Execute(ctx, s.client, id, user_follow_del.Query{Target: target})
}

// FollowArtist 关注歌手 singerID。
func (s *SocialService) FollowArtist(ctx context.Context, singerID uint64) (*artist_follow.FollowState, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return artist_follow.Execute(ctx, s.client, id, artist_follow.Query{ID: singerID})
}

// UnfollowArtist 取关歌手 singerID。
func (s *SocialService) UnfollowArtist(ctx context.Context, singerID uint64) (*artist_unfollow.FollowState, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return artist_unfollow.Execute(ctx, s.client, id, artist_unfollow.Query{ID: singerID})
}

// BlacklistLabel 是黑名单资源类型（对齐上游 song/singer）。
type BlacklistLabel string

const (
	BlacklistSong   BlacklistLabel = "song"
	BlacklistSinger BlacklistLabel = "singer"
)

func (l BlacklistLabel) toAPILabel() (blacklist_list.Label, error) {
	switch l {
	case BlacklistSong:
		return blacklist_list.LabelSong, nil
	case BlacklistSinger:
		return blacklist_list.LabelSinger, nil
	default:
		return "", fmt.Errorf("services: 黑名单类型无效")
	}
}

// Blacklist 拉黑名单分页。
func (s *SocialService) Blacklist(ctx context.Context, label BlacklistLabel, page, pageSize uint32) (*blacklist_list.BlacklistPage, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	apiLabel, err := label.toAPILabel()
	if err != nil {
		return nil, err
	}
	return blacklist_list.Execute(ctx, s.client, id, blacklist_list.Query{Label: apiLabel, Page: page, PageSize: pageSize})
}

// BlacklistEntry 是加入/移出黑名单的入参。
type BlacklistEntry struct {
	Label     BlacklistLabel
	Key       string
	Name      string
	MixSongID *string
}

// AddBlacklist 把资源加入黑名单。
func (s *SocialService) AddBlacklist(ctx context.Context, e BlacklistEntry) (*blacklist.Acknowledgement, error) {
	return s.editBlacklist(ctx, e, false)
}

// RemoveBlacklist 把资源移出黑名单。
func (s *SocialService) RemoveBlacklist(ctx context.Context, e BlacklistEntry) (*blacklist.Acknowledgement, error) {
	return s.editBlacklist(ctx, e, true)
}

func (s *SocialService) editBlacklist(ctx context.Context, e BlacklistEntry, remove bool) (*blacklist.Acknowledgement, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	apiLabel, err := e.Label.toAPILabel()
	if err != nil {
		return nil, err
	}
	return blacklist.Execute(ctx, s.client, id, blacklist.Query{
		Label:     apiLabel,
		Key:       e.Key,
		Name:      e.Name,
		MixSongID: e.MixSongID,
		Remove:    remove,
	})
}

// SendMessage 发送私信文本。tag 非空时按会话 tag 发送，否则按 target 发送。
func (s *SocialService) SendMessage(ctx context.Context, target uint64, tag *string, text, nickname string) (*user_follow_chat.Data, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return user_follow_chat.Execute(ctx, s.client, id, user_follow_chat.Query{
		Target: target, Tag: tag, Text: text, Nickname: nickname,
	})
}

// Messages 拉与 target 的私信历史（tag 为空时双向合并）。
func (s *SocialService) Messages(ctx context.Context, target uint64, tag *string) (*user_follow_message.History, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return user_follow_message.Execute(ctx, s.client, id, user_follow_message.Query{Target: target, Tag: tag})
}

// identity 读取登录态身份；未登录返回统一的 authentication 错误。
func (s *SocialService) identity() (apiutil.Identity, error) {
	if err := s.ready(); err != nil {
		return apiutil.Identity{}, err
	}
	return authenticatedIdentity(s.st)
}

// CollectedVideos 拉当前账号收藏的视频（user_video_collect），供「我喜爱」视频页签用。
func (s *SocialService) CollectedVideos(ctx context.Context, page, pageSize uint32) (*user_video_collect.VideoPage, error) {
	id, err := s.identity()
	if err != nil {
		return nil, err
	}
	return user_video_collect.Execute(ctx, s.client, id, user_video_collect.Query{Page: page, PageSize: pageSize})
}
