package top_album

import (
	"strconv"

	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → Albums。对齐 top_album.rs:81-122：
// 固定输出 chn/eur/jpn/kor 四个区域键。
func Convert(raw []byte) (*Albums, error) {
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
	regions := make(map[string][]AlbumCard, 4)
	for _, region := range []struct {
		key  string
		rows []wireAlbum
	}{
		{"chn", d.Chn}, {"eur", d.Eur}, {"jpn", d.Jpn}, {"kor", d.Kor},
	} {
		cards, err := convertRegion(region.rows)
		if err != nil {
			return nil, err
		}
		regions[region.key] = cards
	}
	return &Albums{Regions: regions, Timestamp: d.Timestamp}, nil
}

func convertRegion(rows []wireAlbum) ([]AlbumCard, error) {
	out := make([]AlbumCard, 0, len(rows))
	for _, a := range rows {
		if a.AlbumID == nil {
			return nil, apierr.Decode()
		}
		out = append(out, AlbumCard{
			ID:          strconv.FormatUint(*a.AlbumID, 10),
			Title:       a.AlbumName,
			Creator:     a.SingerName,
			CoverURL:    domain.CoverURL(a.ImgURL),
			SongCount:   a.SongCount,
			PublishedAt: a.PublishTime,
			Metadata: Metadata{
				ArtistID:         a.SingerID,
				AdvertisementID:  a.AdID,
				Description:      a.Intro,
				FirstReleaseCode: a.IsFirst,
				Privilege:        a.Privilege,
				QualityCode:      a.Quality,
				SpecialTag:       a.TransParam.SpecialTag,
			},
		})
	}
	return out, nil
}
