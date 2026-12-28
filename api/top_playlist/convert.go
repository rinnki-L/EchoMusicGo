package top_playlist

import (
	"strconv"
	"strings"

	"probe/api/playlistcard"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → []PlaylistCard。对齐 top_playlist.rs:95-124。
func Convert(raw []byte) ([]playlistcard.PlaylistCard, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(w.Data) > 0 && strings.TrimSpace(string(w.Data)) != "null" {
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	out := make([]playlistcard.PlaylistCard, 0, len(d.SpecialList))
	for _, pl := range d.SpecialList {
		tags := make([]playlistcard.PlaylistTag, 0, len(pl.Tags))
		for _, t := range pl.Tags {
			id := ""
			if t.TagID != nil {
				id = strconv.FormatUint(*t.TagID, 10)
			}
			tags = append(tags, playlistcard.PlaylistTag{ID: id, Name: t.TagName})
		}
		md := playlistcard.PlaylistMetadata{
			PublicID: pl.SpecialID, CreatorID: pl.SUID,
			CreatorAvatarURL: someStrPtr(domain.CoverURL(pl.Pic)),
			Description:      someStrPtr(pl.Intro), Tags: tags, PlayCount: pl.PlayCount,
			CollectionCount: pl.CollectCount, PublishedAt: someStrPtr(pl.Publishtime),
			SourceCode: pl.Source, KindCode: pl.Kind,
		}
		if pl.FlexibleCover != nil {
			// top_playlist.rs:126 `p.flexible_cover.map(cover_url)`：字段存在
			// 即 Some（空串也保留 Some("")），不能折叠成 None。
			md.AlternateCoverURL = someStrPtr(domain.CoverURL(*pl.FlexibleCover))
		}
		out = append(out, playlistcard.PlaylistCard{
			ID: pl.GlobalCollectionID, Title: pl.SpecialName, Creator: pl.Nickname,
			CoverURL: domain.CoverURL(pl.ImgURL), Metadata: md,
		})
	}
	return out, nil
}

// someStrPtr 对齐上游 Some(p.intro) / Some(cover_url(pic)) / Some(p.publishtime)
// 以及 Some(cover_url(flexible_cover))：空串也保留为 Some("")，不折叠成 None。
func someStrPtr(s string) *string { return &s }
