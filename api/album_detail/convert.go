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
		Category: a.Type, Heat: uintPtr(parseU(a.Heat)), Quality: uint32Ptr(parseU(a.Quality)),
		Exclusive: flag(a.Exclusive), Published: flag(a.IsPublish),
	}, nil
}

func parseU(s string) uint64 { v, _ := strconv.ParseUint(s, 10, 64); return v }
func uintPtr(v uint64) *uint64 {
	if v == 0 {
		return nil
	}
	return &v
}
func uint32Ptr(v uint64) *uint32 {
	if v == 0 {
		return nil
	}
	u := uint32(v)
	return &u
}
func flag(s string) *bool {
	v, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	b := v == 1
	return &b
}
