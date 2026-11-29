package catalog

import (
	"math"

	"probe/domain"
)

// Slot 是音质档组装的单个规格，字段与 domain.AudioResource 一一对应，
// 其中 BitRateBPS 是原始 kbps 数值（如 128），由 QualitySlots 乘 1000 得到 bps。
type Slot struct {
	Quality        string
	Hash           *string
	SizeBytes      *uint64
	DurationMS     *uint64
	BitRateBPS     *uint64 // kbps；乘 1000 后写入 AudioResource.BitRateBPS
	Extension      *string
	Privilege      *uint32
	PaymentType    *uint32
	FailureCode    *uint32
	DownloadStatus *uint32
}

// QualitySlots 表驱动组装音质档（5/6/10 档统一规则），
// 对齐上游各模块 `bit_rate_bps: rate.and_then(|v| v.checked_mul(1000))`
// （如 top_song.rs:320、rank_audio.rs:287、album_songs.rs:283）。
//
// 每档的 BitRateBPS 乘 1000：溢出时该字段留 nil（跳过乘法，不丢弃整档），
// 与上游 checked_mul().and_then() 语义一致。返回切片始终非 nil。
func QualitySlots(specs []Slot) []domain.AudioResource {
	out := make([]domain.AudioResource, 0, len(specs))
	for _, s := range specs {
		resource := domain.AudioResource{
			Quality:        s.Quality,
			Hash:           s.Hash,
			SizeBytes:      s.SizeBytes,
			DurationMS:     s.DurationMS,
			Extension:      s.Extension,
			Privilege:      s.Privilege,
			PaymentType:    s.PaymentType,
			FailureCode:    s.FailureCode,
			DownloadStatus: s.DownloadStatus,
		}
		if s.BitRateBPS != nil {
			bps := *s.BitRateBPS
			if bps <= math.MaxUint64/1000 { // checked_mul(1000)
				mul := bps * 1000
				resource.BitRateBPS = &mul
			}
		}
		out = append(out, resource)
	}
	return out
}
