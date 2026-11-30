package domain

import (
	"encoding/json"
	"testing"
)

// 样本形状对齐 domain.rs:3-18（VerificationConfiguration）、domain.rs:249-282
// （LibraryPlaylistChange / TrackWriteOutcome / CloudTrackChange）的 Serialize
// 输出；取值参照 api/get_verify_info/convert_test.go、api/playlist_update/convert_test.go、
// api/playlist_tracks_add/convert_test.go 的真机样本。

// TestVerificationConfigurationDecode 对齐 get_verify_info 的 provider/vendor
// 映射结果：available_types 数字数组、partner_status 有符号 map、
// business_id/session_id/protocol_flag 可空。
func TestVerificationConfigurationDecode(t *testing.T) {
	raw := `{"provider":"tencent","vendor":"TX","app_id":"197787253",
	         "display_message":"密码验证","verification_type":23,
	         "available_types":[23,32],"business_id":"1000",
	         "session_id":"unit-session","partner_status":{"phone":-1,"mail":"2"},
	         "protocol_flag":1}`
	var v VerificationConfiguration
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	if v.Provider != "tencent" || v.Vendor != "TX" || v.AppID != "197787253" ||
		v.DisplayMessage != "密码验证" || v.VerificationType != 23 {
		t.Fatalf("配置=%+v", v)
	}
	if len(v.AvailableTypes) != 2 || v.AvailableTypes[0] != 23 || v.AvailableTypes[1] != 32 {
		t.Fatalf("available_types=%v", v.AvailableTypes)
	}
	if v.BusinessID == nil || *v.BusinessID != 1000 {
		t.Fatalf("business_id=%v，数字字符串应精确解出", v.BusinessID)
	}
	if v.SessionID == nil || *v.SessionID != "unit-session" {
		t.Fatalf("session_id=%v", v.SessionID)
	}
	// partner_status 是有符号 map：负值（-1 表示不适用）必须保留。
	if v.PartnerStatus["phone"] != -1 || v.PartnerStatus["mail"] != 2 {
		t.Fatalf("partner_status=%v", v.PartnerStatus)
	}
	if v.ProtocolFlag == nil || *v.ProtocolFlag != 1 {
		t.Fatalf("protocol_flag=%v", v.ProtocolFlag)
	}
}

// TestVerificationConfigurationNulls：null 列表/map 的语义（列表 → 空
// slice，map → nil），可选标量保持 nil。
func TestVerificationConfigurationNulls(t *testing.T) {
	raw := `{"verification_type":"32","available_types":null,
	         "partner_status":null,"business_id":null,"session_id":null,
	         "protocol_flag":null}`
	var v VerificationConfiguration
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	if v.VerificationType != 32 {
		t.Fatalf("verification_type=%d，数字字符串应解出", v.VerificationType)
	}
	if v.AvailableTypes == nil || len(v.AvailableTypes) != 0 {
		t.Fatalf("available_types=null 应为空 slice: %#v", v.AvailableTypes)
	}
	if v.PartnerStatus != nil {
		t.Fatalf("partner_status=null 应为 nil map: %v", v.PartnerStatus)
	}
	if v.BusinessID != nil || v.SessionID != nil || v.ProtocolFlag != nil {
		t.Fatalf("null 可选字段应为 nil: %+v", v)
	}

	// 空对象 map → 空 map（不是 nil），供 UI 直接 range。
	var empty VerificationConfiguration
	if err := json.Unmarshal([]byte(`{"partner_status":{}}`), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.PartnerStatus == nil || len(empty.PartnerStatus) != 0 {
		t.Fatalf("partner_status={} 应为空 map: %#v", empty.PartnerStatus)
	}
}

// TestLibraryPlaylistChangeDecode 对齐 playlist_update 的 cover_url 回填。
func TestLibraryPlaylistChangeDecode(t *testing.T) {
	raw := `{"user_id":"900001","cloud_list_id":"6409645",
	         "previous_total_revision":41,"total_revision":"42",
	         "playlist_count":7,"provider_status":1,"resource_code":-1,
	         "cover_url":"http://img/240/c.jpg"}`
	var c LibraryPlaylistChange
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	if c.UserID == nil || *c.UserID != 900001 || c.CloudListID == nil || *c.CloudListID != 6409645 {
		t.Fatalf("身份字段=%+v", c)
	}
	if c.PreviousTotalRevision == nil || *c.PreviousTotalRevision != 41 ||
		c.TotalRevision == nil || *c.TotalRevision != 42 ||
		c.PlaylistCount == nil || *c.PlaylistCount != 7 {
		t.Fatalf("版本字段=%+v", c)
	}
	if c.ProviderStatus == nil || *c.ProviderStatus != 1 {
		t.Fatalf("provider_status=%v", c.ProviderStatus)
	}
	// resource_code 是有符号：-1 原样保留，不当错误码。
	if c.ResourceCode == nil || *c.ResourceCode != -1 {
		t.Fatalf("resource_code=%v", c.ResourceCode)
	}
	if c.CoverURL == nil || *c.CoverURL != "http://img/240/c.jpg" {
		t.Fatalf("cover_url=%v", c.CoverURL)
	}
}

// TestLibraryPlaylistChangeMissingMetadata：成功变更可能缺同步元数据，
// 缺失/ null 一律保持未知（nil），不伪造 0。
func TestLibraryPlaylistChangeMissingMetadata(t *testing.T) {
	var c LibraryPlaylistChange
	if err := json.Unmarshal([]byte(`{}`), &c); err != nil {
		t.Fatal(err)
	}
	if c.UserID != nil || c.CloudListID != nil || c.TotalRevision != nil ||
		c.PlaylistCount != nil || c.ResourceCode != nil || c.CoverURL != nil {
		t.Fatalf("缺失字段应保持 nil: %+v", c)
	}

	// cover_url 为空时序列化省略（domain.rs:249-263 的 skip_serializing_if）。
	encoded, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var shape map[string]any
	if err := json.Unmarshal(encoded, &shape); err != nil {
		t.Fatal(err)
	}
	if _, ok := shape["cover_url"]; ok {
		t.Fatalf("空 cover_url 不应序列化: %s", encoded)
	}
}

// TestTrackWriteOutcomeDecode：逐条 code 原样保留，position/file_id 可空。
func TestTrackWriteOutcomeDecode(t *testing.T) {
	raw := `{"position":null,"file_id":0,"song_id":"39691125","resource_code":206}`
	var o TrackWriteOutcome
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		t.Fatal(err)
	}
	if o.Position != nil {
		t.Fatalf("position=%v", o.Position)
	}
	if o.FileID == nil || *o.FileID != 0 {
		t.Fatalf("file_id=%v，0 是有效值", o.FileID)
	}
	if o.SongID == nil || *o.SongID != 39691125 {
		t.Fatalf("song_id=%v", o.SongID)
	}
	if o.ResourceCode == nil || *o.ResourceCode != 206 {
		t.Fatalf("resource_code=%v", o.ResourceCode)
	}
}

// TestCloudTrackChangeDecode：outcomes 是 Option<Vec<T>>，replaced_file_ids 是
// Option<Vec<Option<u64>>>——逐条 null 保留为 nil 条目。
func TestCloudTrackChangeDecode(t *testing.T) {
	raw := `{"user_id":900001,"cloud_list_id":"6409645","provider_status":1,
	         "previous_revision":10,"revision":11,"song_count":213,
	         "outcomes":[{"fileid":0,"mixsongid":39691125,"code":0}],
	         "replaced_file_ids":[111,null,"222"]}`
	var c CloudTrackChange
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	if c.UserID == nil || *c.UserID != 900001 || c.CloudListID == nil || *c.CloudListID != 6409645 {
		t.Fatalf("身份字段=%+v", c)
	}
	if c.SongCount == nil || *c.SongCount != 213 || c.Revision == nil || *c.Revision != 11 {
		t.Fatalf("版本字段=%+v", c)
	}
	if c.Outcomes == nil || len(*c.Outcomes) != 1 {
		t.Fatalf("outcomes=%v", c.Outcomes)
	}
	if c.ReplacedFileIDs == nil || len(*c.ReplacedFileIDs) != 3 {
		t.Fatalf("replaced_file_ids=%v", c.ReplacedFileIDs)
	}
	ids := *c.ReplacedFileIDs
	if ids[0] == nil || *ids[0] != 111 || ids[1] != nil || ids[2] == nil || *ids[2] != 222 {
		t.Fatalf("replaced_file_ids=%v，逐条 null 应保留为 nil", ids)
	}
}

// TestCloudTrackChangeOutcomesDistinguishNullFromEmpty：null（未知）与 []
// （明确没有逐条结果）必须区分，ui 据此决定是否展示逐条状态。
func TestCloudTrackChangeOutcomesDistinguishNullFromEmpty(t *testing.T) {
	var missing CloudTrackChange
	if err := json.Unmarshal([]byte(`{"outcomes":null,"replaced_file_ids":null}`), &missing); err != nil {
		t.Fatal(err)
	}
	if missing.Outcomes != nil || missing.ReplacedFileIDs != nil {
		t.Fatalf("null 应为 nil: %+v", missing)
	}

	var empty CloudTrackChange
	if err := json.Unmarshal([]byte(`{"outcomes":[],"replaced_file_ids":[]}`), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.Outcomes == nil || len(*empty.Outcomes) != 0 {
		t.Fatalf("空数组应为非 nil 空 slice: %v", empty.Outcomes)
	}
	if empty.ReplacedFileIDs == nil || len(*empty.ReplacedFileIDs) != 0 {
		t.Fatalf("空数组应为非 nil 空 slice: %v", empty.ReplacedFileIDs)
	}

	// 非数组形态（上游把空集合也写成 {}）同样归一为空 slice。
	var object CloudTrackChange
	if err := json.Unmarshal([]byte(`{"outcomes":{},"replaced_file_ids":{}}`), &object); err != nil {
		t.Fatal(err)
	}
	if object.Outcomes == nil || len(*object.Outcomes) != 0 {
		t.Fatalf("outcomes={} 应为空 slice: %v", object.Outcomes)
	}
}
