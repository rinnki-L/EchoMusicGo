package personal_fm

import (
	"encoding/json"

	"probe/api/catalog"
	"probe/api/recommend"
	"probe/api/songfacts"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → PersonalFmSongs。对齐 personal_fm.rs:170-321。
func Convert(raw []byte) (*PersonalFmSongs, error) {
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
	songs := make([]FmSong, 0, len(d.SongList))
	for _, rawSong := range d.SongList {
		parsed, err := jsonutil.Parse(rawSong)
		if err != nil {
			return nil, apierr.Decode()
		}
		obj, _ := parsed.(map[string]any)
		song, err := recommend.Song(parsed)
		if err != nil {
			return nil, err
		}
		var entry wireFmSong
		if err := jsonutil.Decode(rawSong, &entry); err != nil {
			return nil, apierr.Decode()
		}

		if relateGoods, ok := obj["relate_goods"]; ok {
			if encoded, err := json.Marshal(relateGoods); err == nil {
				song.Metadata.RelatedGoodsExtension = encoded
			}
		}
		if entry.MixSongID != "" {
			song.ID = entry.MixSongID
		}
		if song.ID == "" {
			song.ID = song.Hash
		}
		if len(song.Artists) == 0 && entry.AuthorName != "" {
			song.Artists = append(song.Artists, domain.ArtistRef{Name: entry.AuthorName})
			song.Metadata.Artists = append(song.Metadata.Artists, domain.ArtistDetail{Name: entry.AuthorName})
		}
		if song.CoverURL == "" {
			if song.Metadata.Rights.CoverURL != nil {
				song.CoverURL = *song.Metadata.Rights.CoverURL
			}
		}
		if song.AlbumTitle == nil || *song.AlbumTitle == "" {
			if len(entry.RelateGoods) > 0 {
				albumTitle := entry.RelateGoods[0].AlbumName
				song.AlbumTitle = &albumTitle
			}
		}
		for _, good := range entry.RelateGoods {
			song.Metadata.Resources = append(song.Metadata.Resources, domain.AudioResource{
				Quality:        good.Quality,
				Hash:           good.Hash,
				SizeBytes:      good.Info.Filesize,
				DurationMS:     good.Info.Duration,
				BitRateBPS:     songfacts.Mul1000(good.Info.Bitrate),
				Extension:      good.Info.Extname,
				Privilege:      good.Privilege,
				PaymentType:    good.PayType,
				FailureCode:    good.FailProcess,
				DownloadStatus: good.Status,
			})
		}

		song.Metadata.ProviderExtension = providerExtension(obj)
		rec := entry.RecSongInfo
		song.Metadata.Recommendation.Headline = rec.RecDesc
		song.Metadata.Recommendation.Detail = rec.RecDesc2

		mark := rec.CurMark
		if mark == "" {
			mark = entry.CurMark
		}
		songs = append(songs, FmSong{
			DiscoverySong: *song,
			PersonalFm: FmMetadata{
				Mark:             mark,
				Similarity:       rec.SimilarDesc,
				Algorithm:        rec.AlgPath,
				ClimaxStartMS:    entry.ClimaxStartTime,
				ClimaxEndMS:      entry.ClimaxEndTime,
				ClimaxDurationMS: entry.ClimaxTimelength,
			},
		})
	}

	extension := make(map[string]json.RawMessage)
	if parsed, err := jsonutil.Parse(w.Data); err == nil {
		if dataObj, ok := parsed.(map[string]any); ok {
			for key, value := range dataObj {
				if key == "song_list" || key == "cur_mark" {
					continue
				}
				if encoded, err := json.Marshal(value); err == nil {
					extension[key] = encoded
				}
			}
		}
	}
	return &PersonalFmSongs{Songs: songs, BatchMark: d.CurMark, ProviderExtension: extension}, nil
}

// providerExtension 对齐 personal_fm.rs:220-296：剔除已映射字段与临时媒体授权，
// 剩余 provider 键原样保留；空对象 → nil。
func providerExtension(raw map[string]any) json.RawMessage {
	jsonutil.DropConsumedKeys(raw, "tracker_info", "auth")
	jsonutil.DropConsumedKeys(raw, "trans_param", catalog.ConsumedKeys...)
	jsonutil.DropConsumedKeys(raw, "rec_song_info", recSongInfoKeys...)
	jsonutil.DropConsumedKeys(raw, "", fmSongKeys...)
	if len(raw) == 0 {
		return nil
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	return encoded
}
