package top_ip

import (
	"probe/api/playlistcard"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → []PlaylistCard。对齐 top_ip.rs:37-63（仅 kind==1）。
func Convert(raw []byte) ([]playlistcard.PlaylistCard, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	out := make([]playlistcard.PlaylistCard, 0)
	for _, it := range d.List {
		if it.Kind == nil || *it.Kind != 1 {
			continue
		}
		id := ""
		if it.Extra.GlobalCollectionID != nil {
			id = *it.Extra.GlobalCollectionID
		}
		out = append(out, playlistcard.PlaylistCard{
			ID: id, Title: it.Title, CoverURL: domain.CoverURL(it.Image),
			Metadata: playlistcard.PlaylistMetadata{
				AlternateGlobalID: it.Extra.GlobalSpecialID, PublicID: it.Extra.SpecialID,
				CreatorID: it.Extra.SUID, PlayCount: it.Extra.PlayCount, KindCode: it.Kind,
			},
		})
	}
	return out, nil
}
