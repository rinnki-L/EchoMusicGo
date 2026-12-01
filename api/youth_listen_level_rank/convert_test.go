package youth_listen_level_rank

import "testing"

const rankRaw = `{"status":1,"error_code":0,"data":{
  "userid":42,"rank_type":2,"rank":12,"rank_percent":0.5,"rank_distance":3,"point":1000,
  "p_grade":15,"p_speed":2.0,"p_current_point":100,"p_grade_point":80,"p_next_grade_point":120,"p_next_grade":16,
  "p_current_grade_min":30,"p_next_grade_min":60,"p_remain_grade_min":30,"duration":7200,
  "province_id":1,"city_id":2,"total":1000,"next_updatetime":0,
  "nickname":"听歌的人","pic":"https://x/p.jpg","province_name":"广东","city_name":"深圳",
  "reg_time":"2020-01-01","servertime":"2026-12-01",
  "p_speed_info":{"p1":1.5,"p2":null},
  "vipinfo":{"userid":42,"vip_type":1,"user_type":21,"busi_vip":[{"is_vip":1,"product_type":"svip","is_paid_vip":1,"y_type":0,"busi_type":"concept"}]},
  "rank_list":[{"userid":7,"rank":1,"p_speed":2.5,"point":2000,"nickname":"第一名","pic":"https://x/1.jpg","vipinfo":{"user_type":13,"busi_vip":[]},"future_entry":9}],
  "provider_future":{"value":7}
}}`

func TestConvertRankPage(t *testing.T) {
	got, err := Convert([]byte(rankRaw))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if got.UserID == nil || *got.UserID != 42 || got.RankType == nil || *got.RankType != 2 ||
		got.Rank == nil || *got.Rank != 12 || got.Total == nil || *got.Total != 1000 {
		t.Fatalf("榜单身份不符: %+v", got)
	}
	if got.Grade == nil || *got.Grade != 15 || got.ListeningSpeed == nil || *got.ListeningSpeed != 2 ||
		got.RemainingMinutes == nil || *got.RemainingMinutes != 30 || got.ListeningMinutes == nil || *got.ListeningMinutes != 7200 {
		t.Fatalf("等级字段不符: %+v", got)
	}
	if got.Membership == nil || got.Membership.UserTypeCode == nil || *got.Membership.UserTypeCode != 21 {
		t.Fatalf("vipinfo 未解析: %+v", got.Membership)
	}
	if len(got.SpeedTiers) != 2 || got.SpeedTiers["p1"] == nil || *got.SpeedTiers["p1"] != 1.5 || got.SpeedTiers["p2"] != nil {
		t.Fatalf("速度分档不符: %+v", got.SpeedTiers)
	}
	if len(got.Entries) != 1 || got.Entries[0].Rank == nil || *got.Entries[0].Rank != 1 ||
		got.Entries[0].Membership == nil || got.Entries[0].Membership.UserTypeCode == nil || *got.Entries[0].Membership.UserTypeCode != 13 {
		t.Fatalf("榜单项不符: %+v", got.Entries)
	}
	if _, ok := got.Entries[0].Extension["future_entry"]; !ok {
		t.Fatal("榜单项未知字段应保留")
	}
	if _, ok := got.Extension["provider_future"]; !ok {
		t.Fatal("顶层未知字段应保留")
	}
}

func TestConvertSparseAndErrors(t *testing.T) {
	sparse := `{"status":1,"error_code":0,"data":{
    "p_grade":null,"p_speed":null,"p_current_point":null,"p_remain_grade_min":null,
    "vipinfo":null,"rank_list":[{"userid":null,"vipinfo":null}],"provider_future":{"value":7}
  }}`
	got, err := Convert([]byte(sparse))
	if err != nil {
		t.Fatalf("稀疏响应不应失败: %v", err)
	}
	if got.Grade != nil || got.ListeningSpeed != nil || got.CurrentPoints != nil || got.RemainingMinutes != nil {
		t.Fatalf("null 字段应为 nil: %+v", got)
	}
	if got.Membership != nil || len(got.Entries) != 1 || got.Entries[0].UserID != nil || got.Entries[0].Membership != nil {
		t.Fatalf("非对象 vipinfo 应 nil: %+v", got)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":20018,"data":{}}`)); err == nil {
		t.Fatal("20018 应报错")
	}
}
