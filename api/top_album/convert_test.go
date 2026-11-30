package top_album

import "testing"

func TestConvertFixedVector(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{
      "chn":[{"albumid":"7","albumname":"华语","singerid":5,"singername":"歌手","intro":"简介","publishtime":"2020","imgurl":"c/{size}","isfirst":1,"songcount":12,"privilege":8,"trans_param":{"special_tag":"独家"},"quality":2,"ad_id":3}],
      "eur":[],
      "jpn":null,
      "kor":[],
      "timestamp":99
    }}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if got.Timestamp == nil || *got.Timestamp != 99 {
		t.Errorf("timestamp=%v", got.Timestamp)
	}
	for _, region := range []string{"chn", "eur", "jpn", "kor"} {
		if got.Regions[region] == nil {
			t.Errorf("区域 %s 应为空切片而不是 nil", region)
		}
	}
	card := got.Regions["chn"][0]
	if card.ID != "7" || card.Title != "华语" || card.Creator != "歌手" ||
		card.CoverURL != "c/240" || card.PublishedAt != "2020" ||
		card.SongCount == nil || *card.SongCount != 12 {
		t.Errorf("card=%+v", card)
	}
	m := card.Metadata
	if m.ArtistID == nil || *m.ArtistID != 5 || m.AdvertisementID == nil || *m.AdvertisementID != 3 ||
		m.Description != "简介" || m.FirstReleaseCode == nil || *m.FirstReleaseCode != 1 ||
		m.Privilege == nil || *m.Privilege != 8 || m.QualityCode == nil || *m.QualityCode != 2 ||
		m.SpecialTag != "独家" {
		t.Errorf("metadata=%+v", m)
	}
}

func TestConvertMissingDataAndErrors(t *testing.T) {
	got, err := Convert([]byte(`{"status":1,"error_code":0}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Regions) != 4 {
		t.Fatalf("缺 data 也应输出 4 个区域键: %+v", got.Regions)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":2}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"chn":[{}]}}`)); err == nil {
		t.Fatal("albumid 必填，缺失应报错")
	}
	if _, err := Convert([]byte(`x`)); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
}
