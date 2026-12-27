package privilege_lite

import (
	"encoding/json"
	"testing"

	"probe/apierr"
)

func TestConvertSuccess(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{
		"id":1001,"album_id":"88","album_audio_id":2002,"name":"歌","singername":"手","albumname":"专辑",
		"hash":"0123456789ABCDEF0123456789ABCDEF","quality":"flac","level":3,"privilege":10,
		"status":0,"fail_process":0,"pay_type":3,"price":0,
		"info":{"duration":180000,"filesize":12345,"bitrate":320,"extname":"flac","image":"http://img.example/{size}.jpg"},
		"trans_param":{"language":"国语","ogg_128_hash":"o128","ogg_128_filesize":111,
			"ogg_320_hash":"o320","ogg_320_filesize":222,
			"hash_offset":{"start_ms":1000,"end_ms":2000},
			"qualitymap":{"attr0":281629629091840,"attr1":null,"bits":"0110"},
			"extra_key":{"x":1}},
		"relate_goods":[{"quality":"128","hash":"h128","_errno":0,"_msg":"ok",
			"info":{"duration":180000,"filesize":999,"bitrate":128}}],
		"_errno":0,"_msg":"fine"
	}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("资源数=%d", len(got))
	}
	r := got[0]
	if r.ID == nil || *r.ID != 1001 || r.AlbumID != "88" || r.SongID == nil || *r.SongID != 2002 {
		t.Fatalf("标识不符: %+v", r)
	}
	if r.Hash != "0123456789ABCDEF0123456789ABCDEF" || r.DisplayName != "歌" || r.ArtistText != "手" {
		t.Fatalf("文本不符: %+v", r)
	}
	if r.AlbumTitle == nil || *r.AlbumTitle != "专辑" {
		t.Fatalf("专辑名=%v", r.AlbumTitle)
	}
	p := r.Primary
	if p.Quality != "flac" || p.Privilege == nil || *p.Privilege != 10 ||
		p.ServiceStatus == nil || *p.ServiceStatus != 0 || p.PaymentType == nil || *p.PaymentType != 3 {
		t.Fatalf("primary 权益码不符: %+v", p)
	}
	if p.DurationMS == nil || *p.DurationMS != 180000 || p.BitRateBPS == nil || *p.BitRateBPS != 320000 {
		t.Fatalf("primary 编码事实不符: %+v", p)
	}
	if p.Extension != "flac" || p.CoverURL != "http://img.example/240.jpg" {
		t.Fatalf("primary 扩展/封面不符: %q %q", p.Extension, p.CoverURL)
	}
	// 资源级 _msg/_errno 被资源字段消费，扁平 primary 读不到。
	if p.Message != "" || p.ErrorCode != nil {
		t.Fatalf("扁平 primary 的 message/error_code 应为空/nil: %+v", p)
	}
	if len(r.Variants) != 1 {
		t.Fatalf("variants=%d", len(r.Variants))
	}
	v := r.Variants[0]
	if v.Quality != "128" || v.ErrorCode == nil || *v.ErrorCode != 0 || v.Message != "ok" ||
		v.BitRateBPS == nil || *v.BitRateBPS != 128000 {
		t.Fatalf("variant 不符: %+v", v)
	}
	if r.OGGStandard == nil || r.OGGStandard.Hash == nil || *r.OGGStandard.Hash != "o128" ||
		r.OGGStandard.SizeBytes == nil || *r.OGGStandard.SizeBytes != 111 {
		t.Fatalf("ogg_standard=%+v", r.OGGStandard)
	}
	if r.OGGHigh == nil || r.OGGHigh.SizeBytes == nil || *r.OGGHigh.SizeBytes != 222 {
		t.Fatalf("ogg_high=%+v", r.OGGHigh)
	}
	if r.Preview == nil || r.Preview.StartMS == nil || *r.Preview.StartMS != 1000 ||
		r.Preview.EndMS == nil || *r.Preview.EndMS != 2000 {
		t.Fatalf("preview=%+v", r.Preview)
	}
	if r.QualityMap == nil || r.QualityMap.Attr0 == nil || *r.QualityMap.Attr0 != 281629629091840 ||
		r.QualityMap.Attr1 != nil || r.QualityMap.Bits == nil || *r.QualityMap.Bits != "0110" {
		t.Fatalf("quality_map=%+v", r.QualityMap)
	}
	if r.ResourceError == nil || *r.ResourceError != 0 || r.ResourceMessage != "fine" || r.Language != "国语" {
		t.Fatalf("资源级错误/语言不符: %+v", r)
	}
	if _, ok := r.PresentationExtension["extra_key"]; !ok {
		t.Fatalf("presentation_extension 缺 extra_key: %v", keys(r.PresentationExtension))
	}
	if _, ok := r.PresentationExtension["language"]; ok {
		t.Fatal("language 不应进 presentation_extension")
	}
	if _, ok := r.PresentationExtension["hash_offset"]; ok {
		t.Fatal("hash_offset 不应进 presentation_extension")
	}
}

func keys(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestConvertEmpty(t *testing.T) {
	for _, raw := range []string{
		`{"status":1,"error_code":0,"data":[]}`,
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0}`,
	} {
		got, err := Convert([]byte(raw))
		if err != nil {
			t.Fatalf("%s -> %v", raw, err)
		}
		if len(got) != 0 {
			t.Fatalf("%s -> len=%d", raw, len(got))
		}
	}
}

func TestConvertBitrateOverflow(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"hash":"h","info":{"bitrate":18446744073709551615}}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Primary.BitRateBPS != nil {
		t.Fatalf("溢出应 nil: %v", *got[0].Primary.BitRateBPS)
	}
}

func TestConvertBusinessError(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":35005,"data":[]}`))
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 35005 {
		t.Fatalf("应 business(35005)，得 %v", err)
	}
}

func TestConvertDecodeError(t *testing.T) {
	_, err := Convert([]byte("not json"))
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("应 decode 错误，得 %v", err)
	}
}

// 解码失败但信封可还原业务码：status==0 → business(error_code)。
func TestConvertEnvelopeRecoversBusiness(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":123,"data":"not-array"}`))
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 123 {
		t.Fatalf("应 business(123)，得 %v", err)
	}
}
