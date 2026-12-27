package album_detail

import (
	"encoding/json"
	"strconv"
	"strings"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Option<AlbumDetail>。对齐 album_detail.rs:74-118。
func Convert(raw []byte) (*AlbumDetail, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	if len(w.Data) == 0 || strings.TrimSpace(string(w.Data[0])) == "{}" {
		return nil, nil
	}
	return FromAlbum(w.Data[0])
}

// FromAlbum 是 album_detail.rs:74-118 from_album 的导出实现，供 album_audios 的
// 联合响应复用（raw 为单条 album_info 对象）。
func FromAlbum(raw json.RawMessage) (*AlbumDetail, error) {
	var a wireAlbum
	if err := jsonutil.Decode(raw, &a); err != nil {
		return nil, apierr.Decode()
	}
	id, _ := strconv.ParseUint(a.AlbumID, 10, 64)
	artists := make([]domain.ArtistRef, 0, len(a.Authors))
	for _, au := range a.Authors {
		aid, _ := strconv.ParseUint(au.AuthorID, 10, 64)
		artists = append(artists, domain.ArtistRef{ID: &aid, Name: au.AuthorName})
	}
	return &AlbumDetail{
		ID: uintPtr(id), Title: a.AlbumName, Artists: artists,
		CoverURL: domain.CoverURL(a.SizableCover), PublishedAt: a.PublishDate,
		Publisher: a.PublishCompany, Description: a.Intro, Language: a.Language,
		Category: a.Type, Heat: parseOptU64(a.Heat), Quality: parseOptU32(a.Quality),
		Exclusive: flag(a.Exclusive), Published: flag(a.IsPublish),
	}, nil
}

// parseOptU64 对齐 album_detail.rs:107 `album.heat.parse().ok()`：解析成功即
// Some（含 0），仅解析失败/越界为 None。不 trim（Rust FromStr 不跳空白）。
func parseOptU64(s string) *uint64 {
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return nil
	}
	return &v
}

// parseOptU32 对齐 album_detail.rs:108 `album.quality.parse().ok()`：成功即
// Some（含 0），越界（>u32）或非数字为 None。
func parseOptU32(s string) *uint32 {
	v, err := strconv.ParseUint(s, 10, 32)
	if err != nil {
		return nil
	}
	u := uint32(v)
	return &u
}

func uintPtr(v uint64) *uint64 {
	if v == 0 {
		return nil
	}
	return &v
}
func flag(s string) *bool {
	v, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	b := v == 1
	return &b
}
