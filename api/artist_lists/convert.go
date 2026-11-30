package artist_lists

import (
	"fmt"
	"strconv"

	"probe/api/recommend"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Directory。对齐 artist_lists.rs:136-226。
func Convert(raw []byte) (*Directory, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.Errcode); failure != nil {
		return nil, failure
	}
	var d wireData
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &d); err != nil {
			return nil, apierr.Decode()
		}
	}
	groups := make([]ArtistGroup, 0, len(d.Info))
	for _, g := range d.Info {
		artists := make([]ArtistCard, 0, len(g.Singer))
		for _, a := range g.Singer {
			if a.SingerID == nil {
				return nil, apierr.Decode()
			}
			artists = append(artists, ArtistCard{
				ID:       strconv.FormatUint(*a.SingerID, 10),
				Title:    a.SingerName,
				Creator:  "",
				CoverURL: domain.CoverURL(a.ImgURL),
				Metadata: Metadata{
					AlbumCount:      a.AlbumCount,
					SongCount:       a.SongCount,
					FansCount:       a.FansCount,
					MvCount:         a.MvCount,
					Description:     a.Describe,
					Introduction:    a.Intro,
					SettledCode:     a.IsSettled,
					Heat:            a.Heat,
					HeatChange:      a.HeatOffset,
					SortChange:      a.SortOffset,
					DynamicFrameURL: domain.CoverURL(a.DyCover.FirstFrameImage),
				},
			})
		}
		groups = append(groups, ArtistGroup{Label: g.Title, Artists: artists})
	}

	types := make([]Filter, 0, len(d.EnuList.Types))
	for _, t := range d.EnuList.Types {
		if t.Key == nil {
			return nil, apierr.Decode()
		}
		var musician *uint32
		if recommend.Decimal(t.Musician) {
			if v, err := strconv.ParseUint(t.Musician, 10, 32); err == nil {
				m := uint32(v)
				musician = &m
			}
		}
		types = append(types, Filter{
			ID:       fmt.Sprintf("%d:%s", *t.Key, t.Musician),
			Label:    t.Value,
			Category: *t.Key,
			Musician: musician,
		})
	}
	sexFilters := make([]Filter, 0, len(d.EnuList.SexTypes))
	for _, s := range d.EnuList.SexTypes {
		if s.Key == nil {
			return nil, apierr.Decode()
		}
		zero := uint32(0)
		sexFilters = append(sexFilters, Filter{
			ID: strconv.FormatUint(uint64(*s.Key), 10), Label: s.Value,
			Category: *s.Key, Musician: &zero,
		})
	}
	return &Directory{
		Groups: groups, SexFilters: sexFilters, TypeFilters: types, Timestamp: d.Timestamp,
	}, nil
}
