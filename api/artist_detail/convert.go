package artist_detail

import (
	"strconv"
	"strings"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Option<ArtistDetail>。对齐 artist_detail.rs:53-83。
func Convert(raw []byte) (*ArtistDetail, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	if len(w.Data) == 0 || strings.TrimSpace(string(w.Data)) == "null" || strings.TrimSpace(string(w.Data)) == "{}" {
		return nil, nil
	}
	var a wireArtist
	if err := jsonutil.Decode(w.Data, &a); err != nil {
		return nil, apierr.Decode()
	}
	id, _ := strconv.ParseUint(a.AuthorID, 10, 64)
	parts := make([]string, 0, len(a.LongIntro))
	for _, in := range a.LongIntro {
		if in.Content != "" {
			parts = append(parts, in.Content)
		}
	}
	var published *bool
	if a.IsPublish != nil {
		b := *a.IsPublish == 1
		published = &b
	}
	out := &ArtistDetail{
		Name: a.AuthorName, AvatarURL: domain.CoverURL(a.SizableAvatar),
		Description: strings.Join(parts, "\n\n"), Birthday: a.Birthday,
		Fans: a.Fansnums, AlbumCount: a.AlbumCount, MVCount: a.MVCount, Published: published,
	}
	if id != 0 {
		out.ID = &id
	}
	return out, nil
}
