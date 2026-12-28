package services

// 评论写编排：读一页评论 + 发歌/专辑/歌单评论 + 楼层回复 + 删除。
//
// 上游 util/comment_write.rs 的协议细节在 api/commentwrite；读侧复用 api/comment.Fetch。
// 本层只做：合成登录身份、映射入参、透传错误；凭证/TypedNil 纪律与其它 service 一致。
// 评论写是真实发帖/删帖，调用方需二次确认；本层不做任何“成功=已发布”的推断。

import (
	"context"
	"fmt"
	"strconv"

	"probe/api/comment"
	"probe/api/commentwrite"
	"probe/apiutil"
	"probe/store"
)

// CommentWriteClient 需要评论列表（RequestEndpoint）与评论写（RequestComment）。
type CommentWriteClient interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
	RequestComment(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// CommentEntry 是一条评论 + 是否属于当前账号（界面据此决定是否显示删除）。
type CommentEntry struct {
	Comment comment.Comment
	Mine    bool
}

// CommentWriteService 是评论写与评论列表的编排入口。
type CommentWriteService struct {
	st     *store.Store
	client CommentWriteClient
}

// NewCommentWrite 构造评论服务。
func NewCommentWrite(st *store.Store, client CommentWriteClient) *CommentWriteService {
	return &CommentWriteService{st: st, client: client}
}

func (s *CommentWriteService) ready() error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if s.client == nil {
		return fmt.Errorf("services: 缺少传输客户端")
	}
	return nil
}

// Comments 读一页评论，附带资源 childrenid（回复/删除时作为 id）与总数。
// 歌曲评论主路径（comment_music_main）需要歌曲 hash 作为 extdata，由调用方传入；
// 其它资源忽略 hash。
func (s *CommentWriteService) Comments(ctx context.Context, resource comment.Resource, id, hash string, page, pageSize uint32) ([]CommentEntry, string, uint64, error) {
	if err := s.ready(); err != nil {
		return nil, "", 0, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, "", 0, err
	}
	// 歌曲评论 All 默认走上游 comment_music_main 的 GET /commentmain/v1/cmtlist；
	// 专辑/歌单没有该主路径，继续走 legacy POST /mcomment/v1/cmtlist。
	mode := comment.ModeList
	if resource == comment.ResourceMusic {
		mode = comment.ModeAll
	}
	pageResult, apiErr := comment.Fetch(ctx, s.client, identity, comment.Query{
		ID: id, Hash: hash, Page: page, PageSize: pageSize, Resource: &resource,
	}, resource, mode)
	if apiErr != nil {
		return nil, "", 0, apiErr
	}
	uid := strconv.FormatUint(identity.UserID, 10)
	entries := make([]CommentEntry, 0, len(pageResult.Comments))
	for _, c := range pageResult.Comments {
		entries = append(entries, CommentEntry{Comment: c, Mine: identity.UserID != 0 && c.UserID == uid})
	}
	var total uint64
	if pageResult.Total != nil {
		total = *pageResult.Total
	}
	return entries, pageResult.ResourceID, total, nil
}

// RankedComments 读一页「最热/最新」评论排行（comment_rank_topliked / newest）。
// newest=true 走 /r/v1/rank/newest，否则 /r/v1/rank/topliked；必须带歌曲 hash。
func (s *CommentWriteService) RankedComments(ctx context.Context, id, hash string, page, pageSize uint32, newest bool) ([]CommentEntry, uint64, error) {
	if err := s.ready(); err != nil {
		return nil, 0, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, 0, err
	}
	path := "/r/v1/rank/topliked"
	if newest {
		path = "/r/v1/rank/newest"
	}
	pageResult, apiErr := comment.FetchRank(ctx, s.client, identity, comment.RankQuery{
		ID: id, Hash: hash, Page: page, PageSize: pageSize,
	}, path)
	if apiErr != nil {
		return nil, 0, apiErr
	}
	uid := strconv.FormatUint(identity.UserID, 10)
	entries := make([]CommentEntry, 0, len(pageResult.Comments))
	for _, c := range pageResult.Comments {
		entries = append(entries, CommentEntry{Comment: c, Mine: identity.UserID != 0 && c.UserID == uid})
	}
	var total uint64
	if pageResult.Total != nil {
		total = *pageResult.Total
	}
	return entries, total, nil
}

// Send 发评论（mode=0）。music 传 mix 非 nil、id 可空（服务内解析 childrenid）；
// album/playlist 传 id 且 mix 为 nil。images 是已上传的评论配图（可空）。
func (s *CommentWriteService) Send(ctx context.Context, resource comment.Resource, id string, mix *uint64, name, content string, images ...commentwrite.Attachment) (*commentwrite.Acknowledgement, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return commentwrite.Execute(ctx, s.client, identity, commentwrite.Query{
		Resource: resource, ID: id, MixSongID: mix, Name: name, Content: content, Images: images,
	}, 0)
}

// Reply 楼层回复（mode=1）。threadID 是楼层，parentID 是被回复评论（顶层传空）。
func (s *CommentWriteService) Reply(ctx context.Context, resource comment.Resource, id, threadID, parentID, replyUserName, replyContent, name, content string) (*commentwrite.Acknowledgement, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return commentwrite.Execute(ctx, s.client, identity, commentwrite.Query{
		Resource: resource, ID: id, ThreadID: threadID, ParentID: parentID,
		ReplyUserName: replyUserName, ReplyContent: replyContent, Name: name, Content: content,
	}, 1)
}

// Delete 删除评论（mode=2）。
func (s *CommentWriteService) Delete(ctx context.Context, resource comment.Resource, id, commentID, threadID string) (*commentwrite.Acknowledgement, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	return commentwrite.Execute(ctx, s.client, identity, commentwrite.Query{
		Resource: resource, ID: id, CommentID: commentID, ThreadID: threadID,
	}, 2)
}
