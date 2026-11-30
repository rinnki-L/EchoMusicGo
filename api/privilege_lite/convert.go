package privilege_lite

import (
	"probe/api/songfacts"
	"probe/apierr"
	"probe/domain"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → []ResourcePrivileges。对齐 privilege_lite.rs:225-258。
func Convert(raw []byte) ([]ResourcePrivileges, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(w.Status, w.ErrorCode); failure != nil {
		return nil, failure
	}
	var resources []wireResource
	if len(w.Data) > 0 {
		if err := jsonutil.Decode(w.Data, &resources); err != nil {
			return nil, apierr.Decode()
		}
	}
	out := make([]ResourcePrivileges, 0, len(resources))
	for _, r := range resources {
		trans, extension := parseTrans(r.TransParam)
		variants := make([]QualityVariant, 0, len(r.RelateGoods))
		for _, good := range r.RelateGoods {
			variants = append(variants, variant(good))
		}
		out = append(out, ResourcePrivileges{
			ID:          r.ID,
			AlbumID:     r.AlbumID,
			SongID:      r.AlbumAudioID,
			Hash:        r.Hash,
			DisplayName: r.Name,
			ArtistText:  r.SingerName,
			AlbumTitle:  r.AlbumName,
			Primary: variant(wireVariant{
				Message: r.Message, ErrorCode: r.ErrorCode, Hash: r.Hash, Quality: r.Quality,
				Level: r.Level, Privilege: r.Privilege, Status: r.Status, FailProcess: r.FailProcess,
				PayType: r.PayType, Price: r.Price, Info: r.Info,
			}),
			Variants:              variants,
			OggStandard:           file(trans.Ogg128Hash, trans.Ogg128Size),
			OggHigh:               file(trans.Ogg320Hash, trans.Ogg320Size),
			Preview:               trans.Preview,
			QualityMap:            trans.QualityMap,
			ResourceError:         r.ErrorCode,
			ResourceMessage:       r.Message,
			Language:              trans.Language,
			PresentationExtension: extension,
		})
	}
	return out, nil
}

func variant(v wireVariant) QualityVariant {
	return QualityVariant{
		Message:       v.Message,
		ErrorCode:     v.ErrorCode,
		Hash:          v.Hash,
		Quality:       v.Quality,
		Level:         v.Level,
		Privilege:     v.Privilege,
		ServiceStatus: v.Status,
		FailureCode:   v.FailProcess,
		PaymentType:   v.PayType,
		PriceUnits:    v.Price,
		DurationMS:    v.Info.Duration,
		SizeBytes:     v.Info.Filesize,
		BitRateBPS:    songfacts.Mul1000(v.Info.Bitrate),
		Extension:     v.Info.Extname,
		CoverURL:      domain.CoverURL(v.Info.Image),
	}
}

// file 对齐 privilege_lite.rs:219-224：hash 与 size 都缺 → nil。
func file(hash *string, size *uint64) *EncodedFile {
	if hash == nil && size == nil {
		return nil
	}
	return &EncodedFile{Hash: hash, SizeBytes: size}
}

// parseTrans 解析已映射字段，并把剩余键保留为 presentation_extension。
func parseTrans(raw any) (wireTrans, map[string]any) {
	var trans wireTrans
	obj, ok := raw.(map[string]any)
	if !ok {
		return trans, map[string]any{}
	}
	_ = jsonutil.FromValue(obj, &trans)
	extension := make(map[string]any)
	for key, value := range obj {
		extension[key] = value
	}
	for _, key := range transKnownKeys {
		delete(extension, key)
	}
	return trans, extension
}
