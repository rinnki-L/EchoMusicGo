package ktv_bg_video

import "testing"

func TestConvertGrantedURLs(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":[
		{"__status":1,"is_backup_video":1,
		 "mv_info":{"base":{"video_id":88,"duration":300000}},
		 "song_info":{"base":{"album_audio_id":123}},
		 "tracker_info":{"status":1,"h264":{"info":{"downurl":"https://cdn.example/h264.mp4","backupdownurl":["https://cdn.example/h264b.mp4","https://cdn.example/h264.mp4"]}}},
		 "step_info":{"audio_start_time":100,"audio_end_time":299000,"hmv_start_time":0,"hmv_end_time":300000}}
	]}`)
	tracks, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 1 {
		t.Fatalf("应有 1 条，得 %d", len(tracks))
	}
	v := tracks[0]
	if v.SongID != 123 || v.VideoID != 88 || v.DurationMS != 300000 {
		t.Fatalf("基础字段不对: %+v", v)
	}
	if v.AudioStartMS != 100 || v.AudioEndMS != 299000 || v.VideoEndMS != 300000 {
		t.Fatalf("step 字段不对: %+v", v)
	}
	if v.Backup == nil || !*v.Backup {
		t.Fatalf("backup 应为真")
	}
	if len(v.URLs) != 2 || v.URLs[0] != "https://cdn.example/h264.mp4" || v.URLs[1] != "https://cdn.example/h264b.mp4" {
		t.Fatalf("URL 去重不对: %v", v.URLs)
	}
}

func TestConvertDeniedNoURLs(t *testing.T) {
	// tracker 未授权 → 无 URL，但字段仍解析。
	raw := []byte(`{"status":1,"errcode":0,"data":[
		{"__status":1,"mv_info":{"base":{"video_id":9}},"song_info":{"base":{"album_audio_id":7}},
		 "tracker_info":{"status":0,"h264":{"info":{"downurl":"https://cdn.example/secret.mp4"}}}}
	]}`)
	tracks, err := Convert(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(tracks) != 1 || len(tracks[0].URLs) != 0 {
		t.Fatalf("未授权应无 URL，得 %+v", tracks)
	}
}

func TestConvertBusinessError(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"errcode":35002,"data":[]}`))
	if err == nil {
		t.Fatal("status!=1 应报错")
	}
}
