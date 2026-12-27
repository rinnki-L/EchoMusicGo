// Package comment 提供评论读端点共享的 Query / Resource / DTO / Fetch 底座
// （util/comment.rs 的 7 个 legacy 端点 + comment_music_main 歌曲评论主路径）。
//
// 对齐上游 crates/echo-api/src/util/comment.rs（Query :24、Resource :8、
// list/fetch :374/:383、Path 分派 :405-436）与 module/comment_music_main.rs。
// 本包不注册 operation；Fetch 的 client 通过参数注入（纯函数式，无全局状态）。
package comment

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"probe/apierr"
	"probe/apiutil"
)

// Resource 对齐 comment.rs:8-23 的 enum Resource（snake_case）。
type Resource int

const (
	ResourceMusic Resource = iota
	ResourceAlbum
	ResourcePlaylist
)

// Code 对齐 comment.rs:16-22：协议常量字符串（真实十六进制值，非占位符）。
func (r Resource) Code() string {
	switch r {
	case ResourceMusic:
		return "fc4be23b4e972707f36b8a828a93ba8a"
	case ResourceAlbum:
		return "94f1792ced1df89aa68a7939eaf2efca"
	case ResourcePlaylist:
		return "ca53b96fe5a1d9c22d71c8f522ef7c4f"
	default:
		return ""
	}
}

// ResourceCode 常量表，供端点直接引用。
const (
	ResourceCodeMusic    = "fc4be23b4e972707f36b8a828a93ba8a"
	ResourceCodeAlbum    = "94f1792ced1df89aa68a7939eaf2efca"
	ResourceCodePlaylist = "ca53b96fe5a1d9c22d71c8f522ef7c4f"
)

// Query 对齐 comment.rs:24-42（code/id/page/page_size/category_id/hot_word/
// thread_id/mix_song_id/resource）。字段全部可选指针/字符串，交给 Fetch 校验。
// Hash 对齐 comment_music_main.rs:13-21 的 hash：仅 ModeAll 主路径使用，
// 作为 extdata 传给 /commentmain/v1/cmtlist；为空时不写 extdata。
type Query struct {
	Code       string
	ID         string
	Page       uint32
	PageSize   uint32
	CategoryID *uint64
	HotWord    *string
	ThreadID   *string
	MixSongID  *uint64
	Resource   *Resource
	Hash       string
}

// Fetch 的 mode。0-3 对齐 util/comment.rs:405-436；ModeAll 对齐
// comment_music_main.rs:22-96 的歌曲评论「全部」主路径，与 legacy 0 并存。
const (
	ModeList     uint8 = 0
	ModeClassify uint8 = 1
	ModeHotWord  uint8 = 2
	ModeFloor    uint8 = 3
	ModeAll      uint8 = 4
)

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// Fetch 对齐 comment.rs:383-470 的 7 个 legacy 端点（只传不同的 resource/mode/path）
// 与 comment_music_main.rs:22-96 的歌曲评论主路径。
// 校验 id 非空、page>0、page_size>0（:390）；组装公共参数并按 mode 分派路径；
// 公共传输走 Gateway（need_show_image=1 + pagesize），最后 convert 成 Page。
//
// mode: 0=列表，1=分类，2=热词，3=热回复（floor），4=歌曲评论「全部」主路径
// （comment_music_main.rs:22-96，仅 Music）。上游客户端 SocialClient.cpp:57-61
// 把歌曲评论 All 页签默认路由到 comment_music_main；legacy mode0 仍保留给
// 资料页取分类/热词那一行（CommentsController.cpp:435-453）。
func Fetch(ctx context.Context, client Client, id apiutil.Identity, q Query, resource Resource, mode uint8) (*Page, error) {
	if err := validate(q); err != nil {
		return nil, err
	}
	if mode == ModeAll {
		if resource != ResourceMusic {
			return nil, apierr.New(apierr.KindInput, "仅歌曲评论支持主路径")
		}
		return fetchMusicMain(ctx, client, id, q)
	}

	params := map[string]string{
		"need_show_image": "1",
		"pagesize":        strconv.FormatUint(uint64(q.PageSize), 10),
	}
	code := resource.Code()
	if mode == 3 && q.Code != "" {
		code = q.Code // :398-402 仅 mode3 允许调用方覆盖 code
	}
	params["code"] = code

	path, err := dispatchPath(mode, resource, q, params)
	if err != nil {
		return nil, err
	}

	if mode != 1 {
		params["p"] = strconv.FormatUint(uint64(q.Page), 10)
	}
	if mode == 0 || mode == 3 {
		params["show_classify"] = "1"
		params["show_hotword_list"] = "1"
	}
	if resource == ResourceMusic && mode != 3 {
		params["mixsongid"] = q.ID
	} else {
		params["childrenid"] = q.ID
	}
	if resource == ResourceMusic && mode != 3 {
		params["extdata"] = "0"
	}
	if resource == ResourceMusic && mode == 0 {
		params["ver"] = "6"
	}
	if resource == ResourcePlaylist && mode == 0 {
		params["content_type"] = "0"
		params["tag"] = "5"
	}

	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   path,
		Method: http.MethodPost,
		Params: params,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err // 传输错误原样透传，不拼接 URL/凭证
	}
	return convertPage(raw)
}

// fetchMusicMain 对齐 comment_music_main.rs:29-96 的 list(_, rank=None)：
// GET /commentmain/v1/cmtlist，歌曲评论 All 主路径。与 util/comment.rs 的
// legacy POST /mcomment/v1/cmtlist 并存；参数逐项对齐（含 gitversion/fakem
// 两个协议常量）。rank 分支见 FetchRank。
func fetchMusicMain(ctx context.Context, client Client, id apiutil.Identity, q Query) (*Page, error) {
	params := map[string]string{
		"mixsongid":            q.ID,
		"code":                 ResourceCodeMusic,
		"p":                    strconv.FormatUint(uint64(q.Page), 10),
		"pagesize":             strconv.FormatUint(uint64(q.PageSize), 10),
		"ver":                  "10",
		"reply_version":        "3",
		"hidden_cmt":           "1",
		"ret_images":           "1",
		"ret_relativity_label": "1",
	}
	if id.Token != "" {
		params["clienttoken"] = id.Token
	}
	if id.UserID != 0 {
		params["kugouid"] = strconv.FormatUint(id.UserID, 10)
	}
	if q.Hash != "" {
		params["extdata"] = q.Hash
	}
	for _, key := range []string{
		"ret_cmt_card_media_info", "show_star_cmts", "show_diversion", "empty_local_cache",
		"page_source", "area_code", "config_version", "show_subject",
	} {
		params[key] = "1"
	}
	firstPage := "0"
	if q.Page == 1 {
		firstPage = "1"
	}
	params["show_classify"] = firstPage
	params["is_show_hot_word"] = firstPage
	params["tag"] = "5"
	params["gitversion"] = "d7fd3be"
	params["fakem"] = "47f1cb11c3d74985969f48b7100013916b04"

	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/commentmain/v1/cmtlist",
		Method: http.MethodGet,
		Params: params,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return convertPage(raw)
}

// Convert 导出 comment.rs:343-373 的 Page 转换，供复用同一响应协议的端点
// 直接解码，避免复制整套 DTO 与容错逻辑（原 song_barrage / video_barrage 端点已删除）。
// 纯函数：不访问网络、文件、时钟或全局状态。
func Convert(raw []byte) (*Page, error) { return convertPage(raw) }

// RankQuery 是评论排行（热门/最新）的入参。对齐 comment_music_main.rs:29-95 的 rank
// 分支：必须带歌曲 hash，用作 schash + extdata。
type RankQuery struct {
	ID       string
	Hash     string
	Page     uint32
	PageSize uint32
}

// FetchRank 对齐 comment_music_main.rs:29-95 的 list(_, rank=Some(path))：GET 排行路径，
// router=m.comment.service.kugou.com；参数 ver=10/reply_version=3 + 图片/相对标签开关，
// 歌曲身份 mask（mixsongid）+ schash/extdata；返回与普通评论相同的 Page。
func FetchRank(ctx context.Context, client Client, id apiutil.Identity, q RankQuery, rankPath string) (*Page, error) {
	if q.ID == "" || q.Page == 0 || q.PageSize == 0 {
		return nil, apierr.New(apierr.KindInput, "评论资源或分页无效")
	}
	if strings.TrimSpace(q.Hash) == "" {
		return nil, apierr.New(apierr.KindInput, "缺少歌曲 hash，无法读取评论排行")
	}
	params := map[string]string{
		"mixsongid":            q.ID,
		"code":                 ResourceCodeMusic,
		"p":                    strconv.FormatUint(uint64(q.Page), 10),
		"pagesize":             strconv.FormatUint(uint64(q.PageSize), 10),
		"ver":                  "10",
		"reply_version":        "3",
		"hidden_cmt":           "1",
		"ret_images":           "1",
		"ret_relativity_label": "1",
		"schash":               q.Hash,
	}
	if id.Token != "" {
		params["clienttoken"] = id.Token
	}
	if id.UserID != 0 {
		params["kugouid"] = strconv.FormatUint(id.UserID, 10)
	}
	if strings.TrimSpace(q.Hash) != "" {
		params["extdata"] = q.Hash
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway, Path: rankPath, Router: "m.comment.service.kugou.com",
		Method: http.MethodGet, Params: params,
	}
	raw, err := client.RequestEndpoint(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return convertPage(raw)
}

// validate 对齐 comment.rs:390 的入参校验。
func validate(q Query) error {
	if q.ID == "" || q.Page == 0 || q.PageSize == 0 {
		return apierr.New(apierr.KindInput, "评论资源或分页无效")
	}
	return nil
}

// dispatchPath 对齐 comment.rs:405-436 的 mode 路径分派，并插入 mode 专属参数。
// 08 文档第三节表格：mode0/1/2/3 对应不同 path。
func dispatchPath(mode uint8, resource Resource, q Query, params map[string]string) (string, error) {
	switch mode {
	case 1:
		if q.CategoryID == nil {
			return "", apierr.New(apierr.KindInput, "评论分类无效") // 对齐 comment.rs:412
		}
		params["page"] = strconv.FormatUint(uint64(q.Page), 10)
		params["type_id"] = strconv.FormatUint(*q.CategoryID, 10)
		params["sort_method"] = "2"
		return "/mcomment/v1/cmt_classify_list", nil
	case 2:
		if q.HotWord != nil {
			params["hot_word"] = *q.HotWord
		} else {
			params["hot_word"] = ""
		}
		return "/mcomment/v1/get_hot_word", nil
	case 3:
		if q.ThreadID != nil {
			params["tid"] = *q.ThreadID
		} else {
			params["tid"] = ""
		}
		if q.MixSongID != nil {
			params["mixsongid"] = strconv.FormatUint(*q.MixSongID, 10)
		}
		if resource == ResourceMusic {
			return "/mcomment/v1/hot_replylist", nil
		}
		return "/m.comment.service/v1/hot_replylist", nil
	default: // mode 0
		if resource == ResourceMusic {
			return "/mcomment/v1/cmtlist", nil
		}
		return "/m.comment.service/v1/cmtlist", nil
	}
}
