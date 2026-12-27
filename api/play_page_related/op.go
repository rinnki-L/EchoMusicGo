// Package play_page_related 实现播放页「与我有关」端点（上游 module/play_page_related.rs）。
package play_page_related

import (
	"context"
	"strconv"
	"strings"
	"time"

	"probe/api"
	"probe/api/detail"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpPlayPageRelated, SnakeName: "play_page_related",
		Upstream: "module/play_page_related.rs", OriginHint: "gateway.kugou.com (web)",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "play_page_related 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct {
	SongID   uint64
	ArtistID uint64
}

type Related struct {
	Listeners         *uint64 `json:"listeners"`
	FirstListen       string  `json:"first_listen"`
	ListenNote        string  `json:"listen_note"`
	FirstLike         string  `json:"first_like"`
	LikeNote          string  `json:"like_note"`
	MeetDays          *uint64 `json:"meet_days"`
	MeetNote          string  `json:"meet_note"`
	Plays             *uint64 `json:"plays"`
	Minutes           *uint64 `json:"minutes"`
	PlayNote          string  `json:"play_note"`
	Artist            string  `json:"artist"`
	ArtistID          *string `json:"artist_id"`
	Avatar            string  `json:"avatar"`
	ArtistSongs       *uint64 `json:"artist_songs"`
	ArtistSeconds     *uint64 `json:"artist_seconds"`
	ProviderExtension any     `json:"provider_extension"`
}

func trimText(v any) string {
	return strings.TrimSpace(detail.Text(v))
}

// Convert 对齐 play_page_related.rs:11-57。
func Convert(raw []byte, song, artist uint64) (*Related, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	m := detail.Obj(d)

	var listeners *uint64
	if detail.Number(m["realtime_show"]) != nil && *detail.Number(m["realtime_show"]) != 0 {
		for _, r := range detail.Rows(detail.Obj(m["realtime"])["count_result"]) {
			rm := detail.Obj(r)
			if song > 0 && detail.Number(rm["mixsongid"]) != nil && *detail.Number(rm["mixsongid"]) == song {
				listeners = detail.Number(rm["count"])
				break
			}
		}
	}

	memory := detail.Obj(m["song_memory"])
	singer := detail.Obj(m["singer_memory"])
	songMatches := song > 0 && detail.Number(detail.Obj(memory["song_info"])["mixsongid"]) != nil &&
		*detail.Number(detail.Obj(memory["song_info"])["mixsongid"]) == song
	artistMatches := artist > 0 && detail.Number(detail.Obj(singer["singer_info"])["singer_id"]) != nil &&
		*detail.Number(detail.Obj(singer["singer_info"])["singer_id"]) == artist
	if !songMatches {
		memory = map[string]any{}
	}
	if !artistMatches {
		singer = map[string]any{}
	}
	info := detail.Obj(singer["singer_info"])

	out := &Related{
		Listeners:         listeners,
		FirstListen:       trimText(detail.Obj(memory["first_listen"])["date"]),
		ListenNote:        trimText(detail.Obj(memory["first_listen"])["text"]),
		FirstLike:         trimText(detail.Obj(memory["first_like"])["date"]),
		LikeNote:          trimText(detail.Obj(memory["first_like"])["text"]),
		MeetDays:          detail.Number(detail.Obj(memory["meet_days"])["days"]),
		MeetNote:          trimText(detail.Obj(memory["meet_days"])["text"]),
		Plays:             detail.Number(detail.Obj(memory["accumulate_play"])["total"]),
		Minutes:           detail.Number(detail.Obj(memory["accumulate_play"])["duration"]),
		PlayNote:          trimText(detail.Obj(memory["accumulate_play"])["text"]),
		Artist:            trimText(info["name"]),
		Avatar:            strings.ReplaceAll(trimText(info["avatar"]), "{size}", "240"),
		ArtistSongs:       detail.Number(singer["listen_total"]),
		ArtistSeconds:     detail.Number(singer["listen_duration"]),
		ProviderExtension: d,
	}
	if artistMatches {
		s := strconv.FormatUint(artist, 10)
		out.ArtistID = &s
	}
	return out, nil
}

// Execute 对齐 play_page_related.rs:59-99：需登录且至少给出歌曲或歌手。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*Related, error) {
	if (q.SongID == 0 && q.ArtistID == 0) || id.UserID == 0 || id.Token == "" {
		return nil, apierr.New(apierr.KindInput, "请登录后选择歌曲或歌手")
	}
	params := map[string]string{
		"play_quality": "1", "quality_bit_index": "2", "sound_eq_id": "A1", "sound_eq_type": "1",
		"plat": "1", "data_type": "0", "data_ver": "3", "system_return_all": "1",
		"immerse_package_version": "1", "change_version3": "0", "change_api_version2": "0",
		"immerse_version1": "0",
	}
	if q.SongID > 0 {
		params["mixsongid"] = strconv.FormatUint(q.SongID, 10)
	}
	if q.ArtistID > 0 {
		params["singerid"] = strconv.FormatUint(q.ArtistID, 10)
	}
	params["clienttime"] = strconv.FormatInt(time.Now().UnixMilli(), 10)
	raw, err := detail.Read(ctx, client, id, apiutil.OriginWebGateway, "/listeningc/play_page_left/v1/related_data", params, nil)
	if err != nil {
		return nil, err
	}
	return Convert(raw, q.SongID, q.ArtistID)
}
