package catalog

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"probe/domain"
	"probe/domain/jsonutil"
)

func strPtr(s string) *string { return &s }
func u64Ptr(u uint64) *uint64 { return &u }
func u32Ptr(u uint32) *uint32 { return &u }

// TestApplyTransFixedVector 对齐上游 catalog_rights.rs:118-169 的固定样本：
// 全部字段映射 + ogg 双档资源 + consumed keys。
func TestApplyTransFixedVector(t *testing.T) {
	raw := map[string]any{
		"qualitymap":        map[string]any{"attr0": json.Number("2.8162962909184e+14"), "attr1": 2, "bits": "010"},
		"classmap":          map[string]any{"1": 10, "2": json.Number("20")},
		"ipmap":             map[string]any{"attr0": json.Number("18446744073709551615"), "bits": "abc"},
		"cpy_attr0":         json.Number("123456789"),
		"cpy_map":           "CN",
		"cpy_grade":         3,
		"cpy_level":         4,
		"display":           5,
		"display_rate":      6,
		"pay_block_tpl":     7,
		"appid_block":       "app1,app2",
		"musicpack_advance": 8,
		"is_original":       1,
		"hash_offset":       map[string]any{"start_byte": 100, "end_byte": 200, "start_ms": 1, "end_ms": 2, "offset_hash": "oh", "file_type": 3, "clip_hash": "ch"},
		"hash_multitrack":   "mt-hash",
		"union_cover":       "https://img/{size}/cover.jpg",
		"ogg_128_hash":      "ogg128hash",
		"ogg_128_filesize":  1000,
		"ogg_320_hash":      "ogg320hash",
		"ogg_320_filesize":  4000,
		"songname_suffix":   " (Live)",
		"audio_privilege":   9,
		"free_for_ad":       10,
		"free_limited":      11,
		"voice_ad":          map[string]any{"start_ms": 12, "filesize": 13, "hash": "vh"},
		"language":          "普通话",
		"cid":               999, // 未映射键，不在 consumed 列表
	}

	rights, resources, consumed := ApplyTrans(raw)

	// rights 全字段断言
	if rights.QualityMap == nil || rights.QualityMap.Attr0 == nil || *rights.QualityMap.Attr0 != 281629629091840 {
		t.Errorf("quality_map.attr0 精确解码失败: %+v", rights.QualityMap)
	}
	if rights.Classification == nil || (*rights.Classification)["1"] == nil || *(*rights.Classification)["1"] != 10 {
		t.Errorf("classmap 映射失败: %+v", rights.Classification)
	}
	if rights.IPMap == nil || rights.IPMap.Attr0 == nil || *rights.IPMap.Attr0 != math.MaxUint64 {
		t.Errorf("ip_map.attr0 精确解码失败: %+v", rights.IPMap)
	}
	if rights.CopyrightAttributes == nil || *rights.CopyrightAttributes != 123456789 ||
		rights.CopyrightScope == nil || *rights.CopyrightScope != "CN" ||
		rights.CopyrightGrade == nil || *rights.CopyrightGrade != 3 ||
		rights.CopyrightLevel == nil || *rights.CopyrightLevel != 4 ||
		rights.DisplayCode == nil || *rights.DisplayCode != 5 ||
		rights.DisplayRate == nil || *rights.DisplayRate != 6 ||
		rights.PaymentTemplate == nil || *rights.PaymentTemplate != 7 ||
		rights.BlockedApplications == nil || *rights.BlockedApplications != "app1,app2" ||
		rights.AdvanceCode == nil || *rights.AdvanceCode != 8 ||
		rights.OriginalityCode == nil || *rights.OriginalityCode != 1 ||
		rights.AudioPrivilege == nil || *rights.AudioPrivilege != 9 ||
		rights.FreeForAd == nil || *rights.FreeForAd != 10 ||
		rights.FreeLimited == nil || *rights.FreeLimited != 11 {
		t.Errorf("版权标量映射失败: %+v", rights)
	}
	if rights.Preview == nil || rights.Preview.StartByte == nil || *rights.Preview.StartByte != 100 ||
		rights.Preview.EndByte == nil || *rights.Preview.EndByte != 200 {
		t.Errorf("preview 映射失败: %+v", rights.Preview)
	}
	if rights.CoverURL == nil || *rights.CoverURL != "https://img/240/cover.jpg" {
		t.Errorf("cover_url 模板替换失败: %v", rights.CoverURL)
	}
	if rights.MultitrackHash == nil || *rights.MultitrackHash != "mt-hash" {
		t.Errorf("multitrack_hash=%v", rights.MultitrackHash)
	}
	if rights.VoiceAd == nil || rights.VoiceAd.StartMS == nil || *rights.VoiceAd.StartMS != 12 ||
		rights.VoiceAd.SizeBytes == nil || *rights.VoiceAd.SizeBytes != 13 ||
		rights.VoiceAd.Hash == nil || *rights.VoiceAd.Hash != "vh" {
		t.Errorf("voice_ad 映射失败: %+v", rights.VoiceAd)
	}

	// 双档 ogg 资源
	if len(resources) != 2 {
		t.Fatalf("resources 长度=%d，期望 2", len(resources))
	}
	for i, q := range []string{"ogg_128", "ogg_320"} {
		if resources[i].Quality != q || resources[i].Hash == nil ||
			resources[i].Extension == nil || *resources[i].Extension != "ogg" {
			t.Errorf("resource[%d]=%+v，期望 %s/ogg", i, resources[i], q)
		}
	}
	if *resources[0].SizeBytes != 1000 || *resources[1].SizeBytes != 4000 {
		t.Errorf("ogg size 映射失败: %+v", resources)
	}

	// consumed keys = 上游 CONSUMED_KEYS 全集，且不含未映射 cid
	if !reflect.DeepEqual(consumed, ConsumedKeys) {
		t.Errorf("consumed=%v，期望 %v", consumed, ConsumedKeys)
	}
	for _, k := range consumed {
		if k == "cid" {
			t.Fatal("consumed 不应包含未映射键 cid")
		}
	}

	// DropConsumedKeys 后剩余键原样保留
	jsonutil.DropConsumedKeys(raw, "", consumed...)
	if _, ok := raw["union_cover"]; ok {
		t.Error("union_cover 应被剔除")
	}
	if v, ok := raw["cid"]; !ok || v != 999 {
		t.Errorf("未映射键 cid 应原样保留，得到 %v", v)
	}
}

// TestApplyTransEdgeCases 覆盖 null / 缺字段 / 空 preview / 单边 ogg / 字符串数字。
func TestApplyTransEdgeCases(t *testing.T) {
	tests := []struct {
		name       string
		raw        any
		wantRes    int
		checkRight func(*testing.T, *domain.CatalogRights)
	}{
		{
			name:    "nil input",
			raw:     nil,
			wantRes: 0,
			checkRight: func(t *testing.T, r *domain.CatalogRights) {
				if !rightsAllZero(r) {
					t.Errorf("nil 输入应得全空 rights: %+v", r)
				}
			},
		},
		{
			name:    "empty object",
			raw:     map[string]any{},
			wantRes: 0,
			checkRight: func(t *testing.T, r *domain.CatalogRights) {
				if !rightsAllZero(r) {
					t.Errorf("空对象应得全空 rights: %+v", r)
				}
			},
		},
		{
			name:    "raw JSON bytes with numeric strings",
			raw:     []byte(`{"cpy_attr0":"18446744073709551615","ogg_320_hash":"h"}`),
			wantRes: 1,
			checkRight: func(t *testing.T, r *domain.CatalogRights) {
				if r.CopyrightAttributes == nil || *r.CopyrightAttributes != math.MaxUint64 {
					t.Errorf("数字字符串应精确解码: %+v", r.CopyrightAttributes)
				}
			},
		},
		{
			name: "empty preview dropped",
			raw: map[string]any{
				"hash_offset": map[string]any{"start_byte": nil},
			},
			wantRes: 0,
			checkRight: func(t *testing.T, r *domain.CatalogRights) {
				if r.Preview != nil {
					t.Errorf("空 preview 应丢弃: %+v", r.Preview)
				}
			},
		},
		{
			name:    "one-sided ogg hash only",
			raw:     map[string]any{"ogg_128_hash": "only-hash"},
			wantRes: 1,
			checkRight: func(t *testing.T, r *domain.CatalogRights) {
				if r.CopyrightAttributes != nil {
					t.Errorf("缺字段不应凭空产生版权值: %v", *r.CopyrightAttributes)
				}
			},
		},
		{
			name:    "invalid scalar tolerated",
			raw:     map[string]any{"cpy_grade": "not-a-number", "cpy_level": 2},
			wantRes: 0,
			checkRight: func(t *testing.T, r *domain.CatalogRights) {
				if r.CopyrightGrade != nil {
					t.Errorf("坏值应 nil: %v", *r.CopyrightGrade)
				}
				if r.CopyrightLevel == nil || *r.CopyrightLevel != 2 {
					t.Errorf("同组好值应保留: %+v", r.CopyrightLevel)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rights, resources, consumed := ApplyTrans(tc.raw)
			if rights == nil {
				t.Fatal("rights 不应为 nil")
			}
			if len(resources) != tc.wantRes {
				t.Errorf("resources=%d，期望 %d", len(resources), tc.wantRes)
			}
			if len(consumed) != len(ConsumedKeys) {
				t.Errorf("consumed 长度=%d，期望 %d", len(consumed), len(ConsumedKeys))
			}
			tc.checkRight(t, rights)
		})
	}
}

func rightsAllZero(r *domain.CatalogRights) bool {
	return r.QualityMap == nil && r.Classification == nil && r.IPMap == nil &&
		r.CopyrightAttributes == nil && r.CopyrightScope == nil && r.CopyrightGrade == nil &&
		r.CopyrightLevel == nil && r.DisplayCode == nil && r.DisplayRate == nil &&
		r.PaymentTemplate == nil && r.BlockedApplications == nil && r.OriginalityCode == nil &&
		r.AdvanceCode == nil && r.Preview == nil && r.MultitrackHash == nil &&
		r.CoverURL == nil && r.AudioPrivilege == nil && r.FreeForAd == nil &&
		r.FreeLimited == nil && r.VoiceAd == nil
}

// TestQualitySlots 表驱动：5/6/10 档、溢出边界、nil/空切片。
func TestQualitySlots(t *testing.T) {
	tests := []struct {
		name  string
		specs []Slot
		want  []domain.AudioResource
	}{
		{
			name:  "nil specs",
			specs: nil,
			want:  []domain.AudioResource{},
		},
		{
			name: "5 qualities with bit_rate",
			specs: []Slot{
				{Quality: "128", Hash: strPtr("h128"), SizeBytes: u64Ptr(100), BitRateBPS: u64Ptr(128), Extension: strPtr("mp3")},
				{Quality: "192", Hash: strPtr("h192"), BitRateBPS: u64Ptr(192)},
				{Quality: "320", Hash: strPtr("h320"), BitRateBPS: u64Ptr(320)},
				{Quality: "flac", Hash: strPtr("hf"), BitRateBPS: u64Ptr(900)},
				{Quality: "ape", Hash: strPtr("ha"), BitRateBPS: u64Ptr(1000)},
			},
			want: []domain.AudioResource{
				{Quality: "128", Hash: strPtr("h128"), SizeBytes: u64Ptr(100), BitRateBPS: u64Ptr(128000), Extension: strPtr("mp3")},
				{Quality: "192", Hash: strPtr("h192"), BitRateBPS: u64Ptr(192000)},
				{Quality: "320", Hash: strPtr("h320"), BitRateBPS: u64Ptr(320000)},
				{Quality: "flac", Hash: strPtr("hf"), BitRateBPS: u64Ptr(900000)},
				{Quality: "ape", Hash: strPtr("ha"), BitRateBPS: u64Ptr(1000000)},
			},
		},
		{
			name: "overflow skipped, slot kept",
			specs: []Slot{
				{Quality: "huge", BitRateBPS: u64Ptr(math.MaxUint64)},
				{Quality: "edge-ok", BitRateBPS: u64Ptr(math.MaxUint64 / 1000)},
				{Quality: "no-rate"},
			},
			want: []domain.AudioResource{
				{Quality: "huge"},
				{Quality: "edge-ok", BitRateBPS: u64Ptr((math.MaxUint64 / 1000) * 1000)},
				{Quality: "no-rate"},
			},
		},
		{
			name: "all optional fields propagated",
			specs: []Slot{{
				Quality: "vip", DurationMS: u64Ptr(250000), Privilege: u32Ptr(1),
				PaymentType: u32Ptr(2), FailureCode: u32Ptr(3), DownloadStatus: u32Ptr(4),
			}},
			want: []domain.AudioResource{{
				Quality: "vip", DurationMS: u64Ptr(250000), Privilege: u32Ptr(1),
				PaymentType: u32Ptr(2), FailureCode: u32Ptr(3), DownloadStatus: u32Ptr(4),
			}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := QualitySlots(tc.specs)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("QualitySlots=%+v，期望 %+v", got, tc.want)
			}
		})
	}
}
