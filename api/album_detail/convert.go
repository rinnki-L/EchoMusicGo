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
	artists := make([]domain.ArtistRef, 0, len(a.Authors))
	for _, au := range a.Authors {
		// album_detail.rs:92-100 `author_id.parse().ok()`：解析失败为 None，
		// 解析成功含 0 为 Some(0)。
		artists = append(artists, domain.ArtistRef{ID: parseOptU64(au.AuthorID), Name: au.AuthorName})
	}
	return &AlbumDetail{
		// album_detail.rs:89 `album_id.parse().ok()`：含 0 为 Some(0)。
		ID: parseOptU64(a.AlbumID), Title: a.AlbumName, Artists: artists,
		CoverURL: domain.CoverURL(a.SizableCover), PublishedAt: a.PublishDate,
		Publisher: a.PublishCompany, Description: a.Intro, Language: a.Language,
		Category: a.Type, Heat: parseOptU64(a.Heat), Quality: parseOptU32(a.Quality),
		Exclusive: flag(a.Exclusive), Published: flag(a.IsPublish),
	}, nil
}

// parseOptU64 对齐 album_detail.rs:107 `album.heat.parse().ok()`：解析成功即
// Some（含 0），仅解析失败/越界为 None。不 trim（Rust FromStr 不跳空白）。
func parseOptU64(s string) *uint64 {
	v, err := parseUintDecimal(s, 64)
	if err != nil {
		return nil
	}
	return &v
}

// parseOptU32 对齐 album_detail.rs:108 `album.quality.parse().ok()`：成功即
// Some（含 0），越界（>u32）或非数字为 None。
func parseOptU32(s string) *uint32 {
	v, err := parseUintDecimal(s, 32)
	if err != nil {
		return nil
	}
	u := uint32(v)
	return &u
}

// flag 对齐 album_detail.rs:63-65：
// value.parse().ok().and_then(numeric::boolean)。
// Rust 先 parse::<u32>()（负数/非数字失败 → None），再只把 0/1 映射为
// Some(false)/Some(true)；2 等其它值 → None。
func flag(s string) *bool {
	v, err := parseUintDecimal(s, 32)
	if err != nil {
		return nil
	}
	switch v {
	case 0:
		b := false
		return &b
	case 1:
		b := true
		return &b
	default:
		return nil
	}
}

// parseUintDecimal 对齐 Rust u64/u32 的 FromStr：十进制，允许一个前导 '+'，
// 不接受空白、负号或其它进制前缀。
func parseUintDecimal(s string, bitSize int) (uint64, error) {
	if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	return strconv.ParseUint(s, 10, bitSize)
}
