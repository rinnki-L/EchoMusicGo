// Package artist_song_hotword_songs 实现歌手热词找歌的歌曲端点（上游 module/artist_song_hotword_songs.rs）。
package artist_song_hotword_songs

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"probe/api"
	"probe/api/detail"
	"probe/apierr"
	"probe/apiutil"
)

func init() {
	api.Register(api.Entry{
		Op: api.OpArtistSongHotwordSongs, SnakeName: "artist_song_hotword_songs",
		Upstream: "module/artist_song_hotword_songs.rs", OriginHint: "miniyueku.kugou.com",
		NewQuery: func() any { return &Query{} },
		Handler: func(ctx context.Context, c api.Client, id apiutil.Identity, q any) (any, error) {
			query, ok := q.(*Query)
			if !ok {
				return nil, apierr.New(apierr.KindInput, "artist_song_hotword_songs 查询类型不匹配")
			}
			return Execute(ctx, c, id, *query)
		},
	})
}

type Query struct {
	ArtistID uint64
	Word     string
	Page     uint32
	PageSize uint32
}

type Artist struct {
	Name json.RawMessage `json:"name"`
	ID   *uint64         `json:"id"`
}

type Resource struct {
	Quality   string          `json:"quality"`
	Hash      json.RawMessage `json:"hash"`
	SizeBytes *uint64         `json:"size_bytes"`
	Privilege *uint32         `json:"privilege"`
}

type Metadata struct {
	SourceFileName    json.RawMessage `json:"source_file_name"`
	Resources         []Resource      `json:"resources"`
	ProviderExtension json.RawMessage `json:"provider_extension"`
}

type HotSong struct {
	ID         string          `json:"id"`
	Title      json.RawMessage `json:"title"`
	Hash       json.RawMessage `json:"hash"`
	Artists    []Artist        `json:"artists"`
	AlbumID    string          `json:"album_id"`
	DurationMS *uint64         `json:"duration_ms"`
	Metadata   Metadata        `json:"metadata"`
}

type HotSongs struct {
	Items []HotSong `json:"items"`
	Total *uint64   `json:"total"`
}

// Convert 对齐 artist_song_hotword_songs.rs:15-52。
func Convert(raw []byte) (*HotSongs, error) {
	d, err := detail.Data(raw)
	if err != nil {
		return nil, err
	}
	m := detail.Obj(d)
	items := make([]HotSong, 0)
	for _, v := range detail.Rows(m["list"]) {
		vm := detail.Obj(v)
		resources := make([]Resource, 0, 3)
		for _, slot := range []struct {
			quality, hash, size, priv string
		}{{"128", "hash", "filesize", "privilege_128"}, {"320", "hash_320", "filesize_320", "privilege_320"}, {"flac", "hash_flac", "filesize_flac", "privilege_flac"}} {
			resources = append(resources, Resource{
				Quality: slot.quality, Hash: detail.Raw(vm[slot.hash]),
				SizeBytes: detail.Number(vm[slot.size]), Privilege: detail.U32(vm[slot.priv]),
			})
		}
		items = append(items, HotSong{
			ID: detail.Text(vm["album_audio_id"]), Title: detail.Raw(vm["songname"]), Hash: detail.Raw(vm["hash"]),
			Artists: []Artist{{Name: detail.Raw(vm["author_name"]), ID: nil}},
			AlbumID: detail.Text(vm["album_id"]), DurationMS: detail.Number(vm["timelength"]),
			Metadata: Metadata{
				SourceFileName: detail.Raw(vm["filename"]), Resources: resources, ProviderExtension: detail.Raw(vm),
			},
		})
	}
	return &HotSongs{Items: items, Total: detail.Number(m["total"])}, nil
}

// Execute 对齐 artist_song_hotword_songs.rs:54-83：POST /v1/singer/word_song（MiniYueku，空 body）。
func Execute(ctx context.Context, client detail.Client, id apiutil.Identity, q Query) (*HotSongs, error) {
	if strings.TrimSpace(q.Word) == "" || q.Page == 0 || q.PageSize == 0 {
		return nil, apierr.New(apierr.KindInput, "热词或分页参数无效")
	}
	pageSize := q.PageSize
	if pageSize > 100 {
		pageSize = 100
	}
	params := map[string]string{
		"singer_id": strconv.FormatUint(q.ArtistID, 10), "word": q.Word,
		"page": strconv.FormatUint(uint64(q.Page), 10), "pagesize": strconv.FormatUint(uint64(pageSize), 10),
	}
	raw, err := detail.Read(ctx, client, id, apiutil.OriginMiniYueku, "/v1/singer/word_song", params, []byte{})
	if err != nil {
		return nil, err
	}
	return Convert(raw)
}
