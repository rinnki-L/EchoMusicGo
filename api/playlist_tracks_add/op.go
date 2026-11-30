// Package playlist_tracks_add 对应上游 crates/echo-api/src/module/playlist_tracks_add.rs：
// 云歌单加歌。顶层成功可能含逐条 code=206/fileid=0；重复添加会替换 file ID，
// 因此保留 del_fileids 且绝不自动重放写操作（playlist_tracks_add.rs:1-2）。
package playlist_tracks_add

import (
	"context"
	"encoding/json"
	"net/http"

	"probe/api"
	"probe/api/cloudlist"
	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpPlaylistTracksAdd,
		SnakeName:  "playlist_tracks_add",
		Upstream:   "module/playlist_tracks_add.rs",
		OriginHint: "gateway.kugou.com /cloudlist.service/v6/add_song",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "playlist_tracks_add 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Track 对齐 playlist_tracks_add.rs:12-19。
type Track struct {
	Title   string
	Hash    string
	AlbumID uint64
	SongID  uint64
}

// Query 对齐 playlist_tracks_add.rs:20-25。
type Query struct {
	CloudListID uint64
	Tracks      []Track
}

// Client 是 RequestEndpoint 的最小接口（apiutil.Client 天然满足）。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// 请求体字段逐项对齐 playlist_tracks_add.rs:106-108。
type requestBody struct {
	UserID     uint64       `json:"userid"`
	Token      string       `json:"token"`
	ListID     uint64       `json:"listid"`
	ListVer    uint32       `json:"list_ver"`
	Type       uint32       `json:"type"`
	SlowUpload uint32       `json:"slow_upload"`
	Scene      string       `json:"scene"`
	Data       []trackEntry `json:"data"`
}

type trackEntry struct {
	Number    uint32 `json:"number"`
	Name      string `json:"name"`
	Hash      string `json:"hash"`
	Size      uint32 `json:"size"`
	Sort      uint32 `json:"sort"`
	TimeLen   uint32 `json:"timelen"`
	Bitrate   uint32 `json:"bitrate"`
	AlbumID   uint64 `json:"album_id"`
	MixSongID uint64 `json:"mixsongid"`
}

// Execute 对齐 playlist_tracks_add.rs:89-120：账号/ID/数量/文本/hash 校验 →
// 明文写请求（write_params）→ Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query) (*domain.CloudTrackChange, error) {
	if apiErr := cloudlist.Account(id); apiErr != nil {
		return nil, apiErr
	}
	if apiErr := cloudlist.ValidID(q.CloudListID); apiErr != nil {
		return nil, apiErr
	}
	// 1..=300（playlist_tracks_add.rs:96-98）。
	if len(q.Tracks) == 0 || len(q.Tracks) > 300 {
		return nil, apierr.New(apierr.KindInput, "加歌数量无效")
	}
	data := make([]trackEntry, 0, len(q.Tracks))
	for _, track := range q.Tracks {
		if apiErr := cloudlist.Text(track.Title, 4096, false); apiErr != nil {
			return nil, apiErr
		}
		if !validHash(track.Hash) {
			return nil, apierr.New(apierr.KindInput, "歌曲 hash 无效")
		}
		data = append(data, trackEntry{
			Number:    1,
			Name:      track.Title,
			Hash:      track.Hash,
			Size:      0,
			Sort:      0,
			TimeLen:   0,
			Bitrate:   0,
			AlbumID:   track.AlbumID,
			MixSongID: track.SongID,
		})
	}
	body, err := json.Marshal(requestBody{
		UserID:     id.UserID,
		Token:      id.Token,
		ListID:     q.CloudListID,
		ListVer:    0,
		Type:       0,
		SlowUpload: 1,
		Scene:      "false;null",
		Data:       data,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	raw, err := client.RequestEndpoint(ctx, id, apiutil.Endpoint{
		Origin: apiutil.OriginGateway,
		Path:   "/cloudlist.service/v6/add_song",
		Method: http.MethodPost,
		Params: cloudlist.WriteParams(id),
		Body:   body,
	})
	if err != nil {
		return nil, asApiError(err)
	}
	change, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return change, nil
}

// validHash 对齐 playlist_tracks_add.rs:103-105：32 位 ASCII hex。
func validHash(hash string) bool {
	if len(hash) != 32 {
		return false
	}
	for i := 0; i < len(hash); i++ {
		b := hash[i]
		if (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F') {
			continue
		}
		return false
	}
	return true
}

func asApiError(err error) *apierr.ApiError {
	if e, ok := err.(*apierr.ApiError); ok {
		return e
	}
	return apierr.New(apierr.KindTransport, "网络请求失败")
}
