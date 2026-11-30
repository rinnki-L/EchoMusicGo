// Package personal_fm 实现私人 FM 端点（上游 module/personal_fm.rs）。
package personal_fm

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"probe/api"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpPersonalFm, SnakeName: "personal_fm",
		Upstream: "module/personal_fm.rs", OriginHint: "persnfm.service.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "personal_fm 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Mode 对齐 personal_fm.rs:20-28 的 snake_case 枚举。
type Mode string

const (
	ModeNormal Mode = "normal"
	ModeSmall  Mode = "small"
	ModePeak   Mode = "peak"
	ModeRadio  Mode = "radio"
)

// Action 对齐 personal_fm.rs:29-44。
type Action string

const (
	ActionPlay                  Action = "play"
	ActionLogin                 Action = "login"
	ActionGarbage               Action = "garbage"
	ActionCancelGarbage         Action = "cancel_garbage"
	ActionClickRed              Action = "click_red"
	ActionCancelRed             Action = "cancel_red"
	ActionDownload              Action = "download"
	ActionBlackSinger           Action = "black_singer"
	ActionCancelBlackSinger     Action = "cancel_black_singer"
	ActionUpdateRecommendSource Action = "update_recommend_source"
	ActionChangeSongPool        Action = "change_song_pool"
)

// Query 对齐 personal_fm.rs:45-66（mode=normal、action=play 为缺省值）。
type Query struct {
	Mode          Mode
	Action        Action
	SongPoolID    uint32
	RemainSongCnt uint32
	IsOverplay    bool
	Hash          string
	SongID        *uint64
	Playtime      *uint64
	CurMark       string
}

type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// buildBody 对齐 personal_fm.rs:322-347。时间由参数注入，便于固定向量测试。
func buildBody(id apiutil.Identity, q Query, now uint64) ([]byte, error) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	if q.SongPoolID > 2 {
		return nil, apierr.New(apierr.KindInput, "无效的 FM 歌曲范围")
	}
	mode := q.Mode
	if mode == "" {
		mode = ModeNormal
	}
	action := q.Action
	if action == "" {
		action = ActionPlay
	}
	overplay := uint32(0)
	if q.IsOverplay {
		overplay = 1
	}
	body := map[string]any{
		"appid":                   3116,
		"clienttime":              now,
		"mid":                     id.MID,
		"action":                  action,
		"recommend_source_locked": 0,
		"song_pool_id":            q.SongPoolID,
		"callerid":                0,
		"m_type":                  1,
		"platform":                "ios",
		"area_code":               1,
		"remain_songcnt":          q.RemainSongCnt,
		"clientver":               11440,
		"is_overplay":             overplay,
		"mode":                    mode,
		"fakem":                   "ca981cfc583a4c37f28d2d49000013c16a0a",
		"key":                     apiutil.TimestampKey(now),
		"userid":                  id.UserID,
		"kguid":                   id.UserID,
		"token":                   id.Token,
	}
	if q.Hash != "" {
		body["hash"] = q.Hash
	}
	if q.CurMark != "" {
		body["cur_mark"] = q.CurMark
	}
	if q.SongID != nil && *q.SongID != 0 {
		body["songid"] = *q.SongID
	}
	if q.Playtime != nil && *q.Playtime != 0 {
		body["playtime"] = *q.Playtime
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return nil, apierr.Encoding()
	}
	return encoded, nil
}

// Execute 对齐 personal_fm.rs:348-365。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*PersonalFmSongs, error) {
	body, err := buildBody(id, q, uint64(time.Now().UnixMilli()))
	if err != nil {
		return nil, err
	}
	ep := apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/v2/personal_recommend",
		Router: "persnfm.service.kugou.com",
		Method: http.MethodPost,
		Body:   body,
	}
	raw, reqErr := client.RequestEndpoint(ctx, id, ep)
	if reqErr != nil {
		return nil, reqErr
	}
	return Convert(raw)
}
