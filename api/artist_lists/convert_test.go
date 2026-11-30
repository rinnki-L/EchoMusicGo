package artist_lists

import "testing"

func TestConvertFixedVector(t *testing.T) {
	raw := `{"status":1,"errcode":0,"data":{"timestamp":9,
      "info":[{"title":"热门","singer":[{"singerid":"7","singername":"歌手","imgurl":"c/{size}","albumcount":1,"songcount":2,"fanscount":3,"mvcount":4,"intro":"简介","descibe":"描述","is_settled":1,"heat":5,"heatoffset":-1,"sortoffset":2,"dycover":{"first_frame_image":"d/{size}"}}]}],
      "enu_list":{"types":[{"key":1,"value":"男","musician":"3"},{"key":2,"value":"女","musician":"bad"}],"sextypes":[{"key":0,"value":"全部"}]}
    }}`
	got, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert 意外错误: %v", err)
	}
	if got.Timestamp == nil || *got.Timestamp != 9 || len(got.Groups) != 1 {
		t.Fatalf("directory=%+v", got)
	}
	g := got.Groups[0]
	if g.Label != "热门" || len(g.Artists) != 1 {
		t.Fatalf("group=%+v", g)
	}
	a := g.Artists[0]
	if a.ID != "7" || a.Title != "歌手" || a.Creator != "" || a.CoverURL != "c/240" {
		t.Errorf("artist=%+v", a)
	}
	m := a.Metadata
	if m.AlbumCount == nil || *m.AlbumCount != 1 || m.SongCount == nil || *m.SongCount != 2 ||
		m.FansCount == nil || *m.FansCount != 3 || m.MvCount == nil || *m.MvCount != 4 ||
		m.Description == nil || *m.Description != "描述" || m.Introduction != "简介" ||
		m.SettledCode == nil || *m.SettledCode != 1 || m.Heat == nil || *m.Heat != 5 ||
		m.HeatChange == nil || *m.HeatChange != -1 || m.SortChange == nil || *m.SortChange != 2 ||
		m.DynamicFrameURL != "d/240" {
		t.Errorf("metadata=%+v", m)
	}
	if len(got.TypeFilters) != 2 {
		t.Fatalf("type filters=%+v", got.TypeFilters)
	}
	if got.TypeFilters[0].ID != "1:3" || got.TypeFilters[0].Category != 1 ||
		got.TypeFilters[0].Musician == nil || *got.TypeFilters[0].Musician != 3 {
		t.Errorf("filter[0]=%+v", got.TypeFilters[0])
	}
	if got.TypeFilters[1].ID != "2:bad" || got.TypeFilters[1].Musician != nil {
		t.Errorf("坏 musician 应 nil: %+v", got.TypeFilters[1])
	}
	if len(got.SexFilters) != 1 || got.SexFilters[0].ID != "0" ||
		got.SexFilters[0].Musician == nil || *got.SexFilters[0].Musician != 0 {
		t.Errorf("sex filters=%+v", got.SexFilters)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"errcode":5,"data":{}}`)); err == nil {
		t.Fatal("业务失败应报错")
	}
	if _, err := Convert([]byte(`{"status":1,"errcode":0,"data":{"info":[{"singer":[{}]}]}}`)); err == nil {
		t.Fatal("singerid 缺失应报错")
	}
	if _, err := Convert([]byte(`x`)); err == nil {
		t.Fatal("坏 JSON 应报错")
	}
	if got, err := Convert([]byte(`{"status":1,"errcode":0}`)); err != nil || len(got.Groups) != 0 {
		t.Fatalf("缺 data=%+v %v", got, err)
	}
}
