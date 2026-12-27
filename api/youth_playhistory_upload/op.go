// Package youth_playhistory_upload 对应上游 module/youth_playhistory_upload.rs：
// 采纳播放的新增与显式删除墓碑共用同一签名日志。批量、重试与「不确定写不重放」
// 由调用方（服务层）拥有；本端点只负责单批校验与提交。
package youth_playhistory_upload

import (
	"context"
	"encoding/json"
	"time"

	"probe/api"
	"probe/api/youthkit"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpYouthPlayhistoryUpload,
		SnakeName:  "youth_playhistory_upload",
		Upstream:   "module/youth_playhistory_upload.rs",
		OriginHint: "gateway.kugou.com /playhistory/youth/v1/upload_songs",
		NewQuery:   func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "youth_playhistory_upload 查询类型不匹配")
			}
			client, ok := c.(youthkit.Client)
			if !ok {
				return nil, apierr.New(apierr.KindInternal, "youth_playhistory_upload 缺少概念请求传输能力")
			}
			return Execute(ctx, client, id, *query)
		},
	})
}

// Query 对齐 youth_playhistory_upload.rs:12-21。Operation=1 为新增、0 为删除墓碑；
// 服务层必须显式填写（新增路径传 1，删除路径传 0），零值即墓碑。
type Query struct {
	SongID    uint64
	SongIDs   []uint64
	PlayedAt  uint64
	Operation uint8
}

// Acceptance 对齐 youth_playhistory_upload.rs:38-44。
type Acceptance struct {
	Accepted bool            `json:"accepted"`
	Cursor   *string         `json:"cursor"`
	Details  json.RawMessage `json:"details"`
}

// requestBody 对齐 youth_playhistory_upload.rs:22-42。
func requestBody(id apiutil.Identity, q Query) ([]byte, *apierr.ApiError) {
	op := q.Operation
	if q.PlayedAt == 0 || op > 1 || (q.SongID != 0 && len(q.SongIDs) > 0) {
		return nil, apierr.New(apierr.KindInput, "听歌记录无效")
	}
	ids := q.SongIDs
	if len(ids) == 0 {
		ids = []uint64{q.SongID}
	}
	if len(ids) == 0 || len(ids) > 100 {
		return nil, apierr.New(apierr.KindInput, "每批听歌记录须为1至100首有效歌曲")
	}
	seen := make(map[uint64]struct{}, len(ids))
	songs := make([]map[string]any, 0, len(ids))
	for _, songID := range ids {
		if songID == 0 {
			return nil, apierr.New(apierr.KindInput, "每批听歌记录须为1至100首有效歌曲")
		}
		if _, dup := seen[songID]; dup {
			continue
		}
		seen[songID] = struct{}{}
		songs = append(songs, map[string]any{
			"mxid": songID, "ot": q.PlayedAt, "pc": 1, "op": op,
		})
	}
	body, err := json.Marshal(map[string]any{
		"songs":  songs,
		"userid": id.UserID,
		"token":  id.Token,
		"type":   1,
	})
	if err != nil {
		return nil, apierr.Encoding()
	}
	return body, nil
}

// Execute 对齐 youth_playhistory_upload.rs:57-83。
func Execute(ctx context.Context, client youthkit.Client, id apiutil.Identity, q Query) (*Acceptance, error) {
	if id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindAuthentication, "请先登录")
	}
	body, apiErr := requestBody(id, q)
	if apiErr != nil {
		return nil, apiErr
	}
	now := uint64(time.Now().Unix())
	params := youthkit.Common(id, now)
	raw, apiErr := youthkit.Send(ctx, client, id, false, "/playhistory/youth/v1/upload_songs", "POST", params, body, "HistoryCloudUploadSongsProtocol")
	if apiErr != nil {
		return nil, apiErr
	}
	acc, cerr := Convert(raw)
	if cerr != nil {
		return nil, cerr
	}
	return acc, nil
}

// Convert 对齐 youth_playhistory_upload.rs:46-55。
func Convert(raw []byte) (*Acceptance, *apierr.ApiError) {
	data, apiErr := youthkit.Data(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	acc := &Acceptance{Accepted: true}
	if m, ok := data.(map[string]any); ok {
		acc.Cursor = youthkit.OptionalString(m["bp"])
	}
	if data != nil {
		if b, err := json.Marshal(data); err == nil {
			acc.Details = b
		}
	}
	return acc, nil
}
