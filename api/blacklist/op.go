package blacklist

import (
	"context"
	"strconv"
	"time"

	"probe/api"
	"probe/api/blacklist_list"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op:         api.OpBlacklist,
		SnakeName:  "blacklist",
		Upstream:   "module/blacklist.rs",
		OriginHint: "relationuser.kugou.com /v1/edit_list_items (KG-TID=473)",
		NewQuery:   func() any { return &Query{Label: blacklist_list.LabelSong} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "blacklist 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

// Query 对齐 blacklist.rs:10-17（deny_unknown_fields）。
type Query struct {
	Label     blacklist_list.Label
	Key       string
	Name      string
	MixSongID *string
	Remove    bool
}

// Client 是 RequestEndpoint 的最小接口。
type Client interface {
	RequestEndpoint(ctx context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error)
}

// validKey 对齐 blacklist.rs:46-58：
//   - song：32 位 ASCII hex（大小写皆可），返回小写；
//   - singer：非空全数字且至少一个非 0 数字。
func validKey(label blacklist_list.Label, key string) (string, bool) {
	switch label {
	case blacklist_list.LabelSong:
		if len(key) != 32 {
			return "", false
		}
		for i := 0; i < len(key); i++ {
			c := key[i]
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return "", false
			}
		}
		return lowerASCII(key), true
	case blacklist_list.LabelSinger:
		if key == "" {
			return "", false
		}
		nonzero := false
		for i := 0; i < len(key); i++ {
			c := key[i]
			if c < '0' || c > '9' {
				return "", false
			}
			if c != '0' {
				nonzero = true
			}
		}
		return key, nonzero
	default:
		return "", false
	}
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// Execute 对齐 blacklist.rs:37-64：资源标识校验 → 组 value/items → Send(edit) → Convert。
func Execute(ctx context.Context, client Client, id apiutil.Identity, q Query, now ...uint64) (*Acknowledgement, error) {
	key, ok := validKey(q.Label, q.Key)
	if !ok {
		return nil, apierr.New(apierr.KindInput, "黑名单资源标识无效")
	}
	var timestamp uint64
	if len(now) > 0 {
		timestamp = now[0]
	} else {
		timestamp = uint64(time.Now().Unix())
	}
	value := map[string]any{
		"n": q.Name,
		"t": strconv.FormatUint(timestamp, 10),
	}
	if q.Label == blacklist_list.LabelSong {
		mix := ""
		if q.MixSongID != nil {
			mix = *q.MixSongID
		}
		value["m"] = mix
	}
	encoded, err := jsonString(value)
	if err != nil {
		return nil, err
	}
	action := "add"
	if q.Remove {
		action = "delete"
	}
	body := map[string]any{
		"items":  []any{map[string]any{"k": key, "v": encoded}},
		"action": action,
	}
	raw, err := blacklist_list.Send(ctx, client, id, q.Label, body, true, timestamp)
	if err != nil {
		return nil, err
	}
	ack, apiErr := Convert(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	return ack, nil
}
