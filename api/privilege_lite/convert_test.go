package privilege_lite

import "testing"

func TestConvertFixedVector(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":[{
      "id":1,"album_id":"A","album_audio_id":2,"name":"歌","singername":"歌手","albumname":"专辑",
      "hash":"H","quality":"128","level":2,"privilege":8,"status":0,"fail_process":1,"pay_type":2,"price":3,
      "_errno":0,"_msg":"ok",
      "info":{"duration":1000,"filesize":2000,"bitrate":128,"extname":"mp3","image":"https://img/{size}/i.jpg"},
      "trans_param":{"language":"国语","ogg_128_hash":"O1","ogg_128_filesize":10,
        "hash_offset":{"start_byte":1},"qualitymap":{"attr0":2,"attr1":3,"bits":"010"},
        "cid":99,"foo":"bar"},
      "relate_goods":[{"quality":"320","hash":"G","privilege":7,"info":{"bitrate":320}}]
    }]}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("resources=%d", len(got))
	}
	r := got[0]
	if r.ID == nil || *r.ID != 1 || r.AlbumID != "A" || r.SongID == nil || *r.SongID != 2 ||
		r.Hash != "H" || r.DisplayName != "歌" || r.ArtistText != "歌手" ||
		r.AlbumTitle == nil || *r.AlbumTitle != "专辑" {
		t.Errorf("resource=%+v", r)
	}
	p := r.Primary
	if p.Hash != "H" || p.Quality != "128" || p.Level == nil || *p.Level != 2 ||
		p.Privilege == nil || *p.Privilege != 8 || p.ServiceStatus == nil || *p.ServiceStatus != 0 ||
		p.FailureCode == nil || *p.FailureCode != 1 || p.PaymentType == nil || *p.PaymentType != 2 ||
		p.PriceUnits == nil || *p.PriceUnits != 3 ||
		p.DurationMS == nil || *p.DurationMS != 1000 || p.SizeBytes == nil || *p.SizeBytes != 2000 ||
		p.BitRateBPS == nil || *p.BitRateBPS != 128000 ||
		p.Extension != "mp3" || p.CoverURL != "https://img/240/i.jpg" ||
		p.Message != "ok" || p.ErrorCode == nil || *p.ErrorCode != 0 {
		t.Errorf("primary=%+v", p)
	}
	if len(r.Variants) != 1 || r.Variants[0].Quality != "320" ||
		r.Variants[0].BitRateBPS == nil || *r.Variants[0].BitRateBPS != 320000 {
		t.Errorf("variants=%+v", r.Variants)
	}
	if r.OggStandard == nil || r.OggStandard.Hash == nil || *r.OggStandard.Hash != "O1" ||
		r.OggStandard.SizeBytes == nil || *r.OggStandard.SizeBytes != 10 {
		t.Errorf("ogg_standard=%+v", r.OggStandard)
	}
	if r.OggHigh != nil {
		t.Errorf("ogg_320 缺字段应为 nil: %+v", r.OggHigh)
	}
	if r.Preview == nil || r.Preview.StartByte == nil || *r.Preview.StartByte != 1 {
		t.Errorf("preview=%+v", r.Preview)
	}
	if r.QualityMap == nil || r.QualityMap.Attr0 == nil || *r.QualityMap.Attr0 != 2 {
		t.Errorf("quality_map=%+v", r.QualityMap)
	}
	if r.Language != "国语" || r.ResourceMessage != "ok" ||
		r.ResourceError == nil || *r.ResourceError != 0 {
		t.Errorf("language/error=%+v", r)
	}
	if _, ok := r.PresentationExtension["cid"]; !ok {
		t.Errorf("extension 缺 cid: %+v", r.PresentationExtension)
	}
	if _, ok := r.PresentationExtension["language"]; ok {
		t.Errorf("已映射键不应留在 extension: %+v", r.PresentationExtension)
	}
}

func TestConvertEmptyAndErrors(t *testing.T) {
	for _, raw := range []string{`{"status":1,"error_code":0}`, `{"status":1,"error_code":0,"data":null}`} {
		got, err := Convert([]byte(raw))
		if err != nil || len(got) != 0 {
			t.Errorf("输入 %q: %+v %v", raw, got, err)
		}
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":152}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`x`)); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
}
