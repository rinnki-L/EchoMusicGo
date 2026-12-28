package privilege_lite

import "testing"

// TestConvertInfoTolerantObject 对齐 privilege_lite.rs:79-80：
// info 的 response::object 语义是任何解码失败都退化为 Info::default()，
// 不能把 info:"" / info:123 / info:null 升级成整条响应 decode 失败。
func TestConvertInfoTolerantObject(t *testing.T) {
	cases := []struct {
		name string
		info string
	}{
		{"missing", ""},
		{"empty_string", `"info":""`},
		{"number", `"info":123`},
		{"null", `"info":null`},
		{"array", `"info":[]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte(`{"status":1,"error_code":0,"data":[{"hash":"h"` + comma(tc.info) + tc.info + `}]}`)
			got, err := Convert(raw)
			if err != nil {
				t.Fatalf("info=%s 应退化为默认值，得 %v", tc.info, err)
			}
			if len(got) != 1 {
				t.Fatalf("资源数=%d", len(got))
			}
			p := got[0].Primary
			if p.DurationMS != nil || p.SizeBytes != nil || p.BitRateBPS != nil || p.Extension != "" || p.CoverURL != "" {
				t.Fatalf("info=%s 应全为零值: %+v", tc.info, p)
			}
		})
	}
}

func TestConvertInfoObject(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{
		"hash":"h","info":{"duration":180000,"filesize":12345,"bitrate":320,"extname":"flac","image":"http://img.example/{size}.jpg"}}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	p := got[0].Primary
	if p.DurationMS == nil || *p.DurationMS != 180000 ||
		p.SizeBytes == nil || *p.SizeBytes != 12345 ||
		p.BitRateBPS == nil || *p.BitRateBPS != 320000 ||
		p.Extension != "flac" || p.CoverURL != "http://img.example/240.jpg" {
		t.Fatalf("info 对象未正确解码: %+v", p)
	}
}

func TestConvertInfoFieldOverflowKeepsOtherFields(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{
		"hash":"h","info":{
			"duration":18446744073709551616,
			"filesize":12345,
			"bitrate":18446744073709551616,
			"extname":"flac",
			"image":"http://img.example/{size}.jpg"
		}}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatalf("单字段溢出不应让整条响应 decode 失败: %v", err)
	}
	p := got[0].Primary
	if p.DurationMS != nil || p.BitRateBPS != nil {
		t.Fatalf("溢出字段应仅为 None: duration=%v bitrate=%v", p.DurationMS, p.BitRateBPS)
	}
	if p.SizeBytes == nil || *p.SizeBytes != 12345 || p.Extension != "flac" ||
		p.CoverURL != "http://img.example/240.jpg" {
		t.Fatalf("同 Info 其它字段应保留: %+v", p)
	}
}

// TestConvertRelateGoodsInfoTolerant 覆盖 relate_goods 内嵌 Variant 的 info
// 容错；但 relate_goods 元素本身坏（非对象）仍应返回 decode 错误。
func TestConvertRelateGoodsInfoTolerant(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{
		"hash":"h","relate_goods":[
			{"quality":"128","info":""},
			{"quality":"320","info":123},
			{"quality":"flac","info":{"duration":9000}}
		]}]}`)
	got, err := Convert(raw)
	if err != nil {
		t.Fatalf("relate_goods 的 info 坏值应容错: %v", err)
	}
	if len(got[0].Variants) != 3 {
		t.Fatalf("variants=%d", len(got[0].Variants))
	}
	for i, v := range got[0].Variants {
		if v.Quality == "" {
			t.Fatalf("variant[%d] quality 丢失: %+v", i, v)
		}
	}
	if got[0].Variants[0].DurationMS != nil || got[0].Variants[1].DurationMS != nil {
		t.Fatalf("坏 info 的 duration 应为 nil: %+v", got[0].Variants)
	}
	if got[0].Variants[2].DurationMS == nil || *got[0].Variants[2].DurationMS != 9000 {
		t.Fatalf("正常 info 的 duration 应解码: %+v", got[0].Variants[2])
	}
}

// TestConvertBadRelateGoodsElementStillDecodeError 保证 info 容错没有放宽
// relate_goods 坏元素这一上游 list 会报错的路径。
func TestConvertBadRelateGoodsElementStillDecodeError(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":[{"hash":"h","relate_goods":[123]}]}`)
	if _, err := Convert(raw); err == nil {
		t.Fatal("relate_goods 坏元素应返回 decode 错误")
	}
}

func comma(v string) string {
	if v == "" {
		return ""
	}
	return ","
}

// TestConvertInfoOptionalUintNone 覆盖 duration/filesize/bitrate 的
// response::optional<u64> 边界：null、空串、bool、对象、字符串溢出一律 None，
// 且同一 Info 的其它字段保留。
func TestConvertInfoOptionalUintNone(t *testing.T) {
	badValues := []string{`null`, `""`, `true`, `{"x":1}`, `"18446744073709551616"`}
	for _, field := range []string{"duration", "filesize", "bitrate"} {
		for _, bad := range badValues {
			t.Run(field+"/"+bad, func(t *testing.T) {
				var info string
				switch field {
				case "duration":
					info = `{"duration":` + bad + `,"filesize":123,"bitrate":320,"extname":"flac","image":"http://img.example/{size}.jpg"}`
				case "filesize":
					info = `{"duration":100,"filesize":` + bad + `,"bitrate":320,"extname":"flac","image":"http://img.example/{size}.jpg"}`
				case "bitrate":
					info = `{"duration":100,"filesize":123,"bitrate":` + bad + `,"extname":"flac","image":"http://img.example/{size}.jpg"}`
				}
				raw := []byte(`{"status":1,"error_code":0,"data":[{"hash":"h","info":` + info + `}]}`)
				got, err := Convert(raw)
				if err != nil {
					t.Fatalf("info 字段 %s=%s 不应让响应失败: %v", field, bad, err)
				}
				p := got[0].Primary
				switch field {
				case "duration":
					if p.DurationMS != nil {
						t.Fatalf("duration=%s 应为 None，得 %v", bad, *p.DurationMS)
					}
					if p.SizeBytes == nil || *p.SizeBytes != 123 || p.BitRateBPS == nil || *p.BitRateBPS != 320000 {
						t.Fatalf("duration 坏值不应丢其它字段: %+v", p)
					}
				case "filesize":
					if p.SizeBytes != nil {
						t.Fatalf("filesize=%s 应为 None，得 %v", bad, *p.SizeBytes)
					}
					if p.DurationMS == nil || *p.DurationMS != 100 || p.BitRateBPS == nil || *p.BitRateBPS != 320000 {
						t.Fatalf("filesize 坏值不应丢其它字段: %+v", p)
					}
				case "bitrate":
					if p.BitRateBPS != nil {
						t.Fatalf("bitrate=%s 应为 None，得 %v", bad, *p.BitRateBPS)
					}
					if p.DurationMS == nil || *p.DurationMS != 100 || p.SizeBytes == nil || *p.SizeBytes != 123 {
						t.Fatalf("bitrate 坏值不应丢其它字段: %+v", p)
					}
				}
				if p.Extension != "flac" || p.CoverURL != "http://img.example/240.jpg" {
					t.Fatalf("extname/image 应保留: %+v", p)
				}
			})
		}
	}
}
