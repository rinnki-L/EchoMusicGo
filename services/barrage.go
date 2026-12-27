package services

// 弹幕编排：歌曲弹幕 / MV 弹幕的读取与发送。
//
// 协议细节在 api/song_barrage、api/song_barrage_send、api/video_barrage、
// api/video_barrage_send；本层只做登录身份合成、默认分页（1/100，对齐上游
// SocialClient.cpp:143-173）、内容空串过滤与「是否我发」标注。发送成功只
// 表示平台已受理，不代表审核通过。

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"probe/api/comment"
	"probe/api/commentwrite"
	"probe/api/song_barrage"
	"probe/api/song_barrage_send"
	"probe/api/video_barrage"
	"probe/api/video_barrage_send"
	"probe/apiutil"
	"probe/store"
)

// BarrageClient 需要列表（RequestEndpoint）与评论（RequestComment）两种传输。
type BarrageClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// BarrageComment 是一条可上屏的弹幕。
type BarrageComment struct {
	Content string
	UserID  string
	Mine    bool
}

// BarragePage 是弹幕池的一页；Total 是服务端总数（可能为 0）。
type BarragePage struct {
	ResourceID string
	Total      uint64
	Comments   []BarrageComment
}

// BarrageService 是弹幕读取/发送的编排入口。
type BarrageService struct {
	st     *store.Store
	client BarrageClient
}

// NewBarrage 构造弹幕服务。
func NewBarrage(st *store.Store, client BarrageClient) *BarrageService {
	return &BarrageService{st: st, client: client}
}

func (s *BarrageService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Song 读取歌曲弹幕第一页（1/100）。空文本行会被过滤；Mine 按当前账号标注。
func (s *BarrageService) Song(ctx context.Context, hash string) (*BarragePage, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	page, apiErr := song_barrage.Execute(ctx, s.client, identity, song_barrage.Query{
		Hash: hash, Page: 1, PageSize: 100,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	return barragePage(page.ResourceID, page.Total, page.Comments, identity.UserID), nil
}

// Video 读取 MV 弹幕第一页（1/100）。
func (s *BarrageService) Video(ctx context.Context, hash string) (*BarragePage, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	page, apiErr := video_barrage.Execute(ctx, s.client, identity, video_barrage.Query{
		Hash: hash, Page: 1, PageSize: 100,
	})
	if apiErr != nil {
		return nil, apiErr
	}
	return barragePage(page.ResourceID, page.Total, page.Comments, identity.UserID), nil
}

// SendSong 发送歌曲弹幕（单次提交，不做重试）。
func (s *BarrageService) SendSong(ctx context.Context, hash, name, content string) (*commentwrite.Acknowledgement, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return song_barrage_send.Execute(ctx, s.client, identity, song_barrage_send.Query{
		Hash: hash, Name: name, Content: content,
	})
}

// SendVideo 发送 MV 弹幕（单次提交，不做重试）。
func (s *BarrageService) SendVideo(ctx context.Context, hash, name, content string) (*commentwrite.Acknowledgement, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return video_barrage_send.Execute(ctx, s.client, identity, video_barrage_send.Query{
		Hash: hash, Name: name, Content: content,
	})
}

// barragePage 把评论 DTO 转成上屏条目：跳过空内容，标注当前账号。
func barragePage(resourceID string, total *uint64, comments []comment.Comment, uid uint64) *BarragePage {
	out := &BarragePage{ResourceID: resourceID, Comments: make([]BarrageComment, 0, len(comments))}
	if total != nil {
		out.Total = *total
	}
	uidText := strconv.FormatUint(uid, 10)
	for _, c := range comments {
		text := strings.TrimSpace(c.Content)
		if text == "" {
			continue
		}
		out.Comments = append(out.Comments, BarrageComment{
			Content: text, UserID: c.UserID, Mine: uid != 0 && c.UserID == uidText,
		})
	}
	return out
}
