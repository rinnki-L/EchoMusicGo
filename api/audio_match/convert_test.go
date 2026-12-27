package audio_match

import (
	"os"
	"strings"
	"testing"
)

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("读取 fixture 失败: %v", err)
	}
	return raw
}

// TestConvertSample 用一条完整候选 + 一条最小候选，钉住字段映射、资源组装、
// 置信度打分与降序排序（对齐 audio_match.rs:125-270）。
func TestConvertSample(t *testing.T) {
	rows, err := Convert(loadFixture(t, "recognize-2.json"))
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("期望 2 条候选，得到 %d", len(rows))
	}
	// dist=0.12 → confidence=0.88；dist=0.5 → 0.5；应降序。
	first, second := rows[0], rows[1]
	if first.Song.ID != "339415062" || second.Song.ID != "339415063" {
		t.Fatalf("排序错误: first=%q second=%q", first.Song.ID, second.Song.ID)
	}
	if first.Confidence == nil || !almostEqual(*first.Confidence, 0.88) {
		t.Fatalf("confidence A 错误: %v", first.Confidence)
	}
	if second.Confidence == nil || !almostEqual(*second.Confidence, 0.5) {
		t.Fatalf("confidence B 错误: %v", second.Confidence)
	}
	// 完整候选字段映射。
	a := first.Song
	if a.Title != "测试歌曲A" || a.Hash != "HASHHIT1" || a.AlbumID != "12345" {
		t.Fatalf("SongSummary 基础字段错误: %+v", a.SongSummary)
	}
	if a.AlbumTitle == nil || *a.AlbumTitle != "专辑A" {
		t.Fatalf("专辑名错误: %v", a.AlbumTitle)
	}
	if a.CoverURL != "http://img.kugou.com/240/cover.jpg" {
		t.Fatalf("封面 {size} 未替换: %q", a.CoverURL)
	}
	if a.DurationMS == nil || *a.DurationMS != 265430 {
		t.Fatalf("时长错误: %v", a.DurationMS)
	}
	if a.Privilege == nil || *a.Privilege != 8 {
		t.Fatalf("privilege 错误: %v", a.Privilege)
	}
	if len(a.Artists) != 1 || a.Artists[0].Name != "歌手甲" || a.Artists[0].ID == nil || *a.Artists[0].ID != 6076 {
		t.Fatalf("艺人错误: %+v", a.Artists)
	}
	// metadata。
	m := a.Metadata
	if m.AudioID == nil || *m.AudioID != 999 {
		t.Fatalf("AudioID 错误: %v", m.AudioID)
	}
	if m.TitleSuffix == nil || *m.TitleSuffix != "(Live)" {
		t.Fatalf("TitleSuffix 错误: %v", m.TitleSuffix)
	}
	if m.AlbumAudioRemark != "备注" {
		t.Fatalf("AlbumAudioRemark 错误: %q", m.AlbumAudioRemark)
	}
	if m.PaymentType == nil || *m.PaymentType != 3 {
		t.Fatalf("PaymentType 错误: %v", m.PaymentType)
	}
	if len(m.ProviderExtension) == 0 {
		t.Fatal("ProviderExtension 应非空")
	}
	// 资源：ogg_128（trans）+ 128 + flac。
	var flac, standard, ogg bool
	for _, r := range m.Resources {
		switch r.Quality {
		case "flac":
			flac = true
			if r.SizeBytes == nil || *r.SizeBytes != 25325000 || r.Hash == nil || *r.Hash != "HFLAC" {
				t.Fatalf("flac 资源错误: %+v", r)
			}
		case "standard":
			standard = true
			if r.BitRateBPS == nil || *r.BitRateBPS != 320000 {
				t.Fatalf("standard bitrate 错误: %+v", r)
			}
		case "ogg_128":
			ogg = true
		}
	}
	if !flac || !standard || !ogg {
		t.Fatalf("资源缺失: flac=%v standard=%v ogg=%v (%+v)", flac, standard, ogg, m.Resources)
	}
	// 最小候选：authors 空 → 回退 singername；album 空 → nil。
	b := second.Song
	if len(b.Artists) != 1 || b.Artists[0].Name != "歌手乙" || b.Artists[0].ID != nil {
		t.Fatalf("B 艺人回退错误: %+v", b.Artists)
	}
	if b.AlbumTitle != nil {
		t.Fatalf("B 专辑应为 nil: %v", b.AlbumTitle)
	}
}

// TestConvertMissingDistanceNilConfidenceAndSort 去掉 dist 后置信度应为 nil，
// 且 nil 置信度排在有分候选之后（对齐 sort_by partial_cmp）。
func TestConvertMissingDistanceNilConfidenceAndSort(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[
		{"mixsongid":"1","songname":"无分","dist":null},
		{"mixsongid":"2","songname":"有分","dist":0.1}
	]}`)
	rows, err := Convert(raw)
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}
	if rows[0].Song.ID != "2" || rows[0].Confidence == nil {
		t.Fatalf("有分候选应排第一: %+v", rows[0])
	}
	if rows[1].Song.ID != "1" || rows[1].Confidence != nil {
		t.Fatalf("无分候选应排最后且 confidence 为 nil: %+v", rows[1])
	}
}

// TestConvertEmptyShapes 沉默/空结果都是成功空列表（对齐 silence fixture 语义）。
func TestConvertEmptyShapes(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":[]}`,
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":{}}`,
		`{"status":1,"error_code":0}`,
	} {
		rows, err := Convert([]byte(raw))
		if err != nil {
			t.Fatalf("空结果不应报错 (%s): %v", raw, err)
		}
		if len(rows) != 0 {
			t.Fatalf("空结果应为空 (%s): %+v", raw, rows)
		}
	}
}

// TestConvertSingleObjectData data 为单个对象（非数组）时归一为一条候选。
func TestConvertSingleObjectData(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"mixsongid":"7","songname":"单条","dist":0}}`)
	rows, err := Convert(raw)
	if err != nil || len(rows) != 1 || rows[0].Song.ID != "7" {
		t.Fatalf("单对象归一失败: %+v %v", rows, err)
	}
	if rows[0].Confidence == nil || *rows[0].Confidence != 1 {
		t.Fatalf("dist=0 应 confidence=1: %v", rows[0].Confidence)
	}
}

// TestConvertBusinessFailure status!=1 → business(error_code)。
func TestConvertBusinessFailure(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":33001,"data":[]}`))
	if err == nil {
		t.Fatal("business 失败应报错")
	}
	// 错误不得含凭证/URL。
	if containsSecret(err.Error()) {
		t.Fatalf("错误泄露凭证: %q", err.Error())
	}
}

// TestConvertBadStatusDecode status 缺失 → decode 错误。
func TestConvertBadStatusDecode(t *testing.T) {
	if _, err := Convert([]byte(`{"error_code":0,"data":[]}`)); err == nil {
		t.Fatal("缺 status 应解码失败")
	}
}

func almostEqual(a, b float64) bool {
	const eps = 1e-9
	d := a - b
	if d < 0 {
		d = -d
	}
	return d < eps
}

func containsSecret(s string) bool {
	for _, bad := range []string{"token", "signature", "http://", "https://"} {
		if strings.Contains(s, bad) {
			return true
		}
	}
	return false
}
