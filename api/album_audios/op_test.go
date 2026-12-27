package album_audios

import (
	"context"
	"testing"

	"probe/apiutil"
)

type fakeClient struct {
	raw       []byte
	endpoints []apiutil.Endpoint
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, nil
}

const sample = `{"status":1,"error_code":0,"data":{
  "album_info":{"album_id":"9","album_name":"专辑","sizable_cover":"http://c/{size}.jpg",
    "publish_date":"2026-01-01","album_audios_timelength":3600000,
    "album_tags":[{"desc":"流行","type":3},{"desc":"","type":9}],
    "style_tag":[{"id":1}],"short_intro_v2":"简介","grade_count":88,"grade":"9.1",
    "dycover":{"h264_url":"https://v/1.mp4","h264_backup_url":["https://v/2.mp4","javascript:x","https://v/1.mp4"]}},
  "song_data":{"total":1,"extra":{"disc_cnt":2},"song_list":[
    {"base":{"album_id":"9","album_audio_id":"77","audio_name":"歌"},
     "audio_info":{"hash":"H","hash_128":"H128","duration":200000},
     "album_info":{"album_name":"专辑","cover":"http://c/{size}.jpg"},
     "authors":[{"author_id":5,"author_name":"歌手"}]}]}
}}`

func TestConvertUnion(t *testing.T) {
	got, err := Convert([]byte(sample), 1, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got.Detail == nil || got.Detail.Title != "专辑" || got.Detail.DurationMS == nil || *got.Detail.DurationMS != 3600000 {
		t.Fatalf("detail: %+v", got.Detail)
	}
	if got.Detail.TagType == nil || *got.Detail.TagType != 3 {
		t.Fatalf("tag type: %+v", got.Detail.TagType)
	}
	if len(got.Detail.Tags) != 1 || got.Detail.Tags[0] != "流行" {
		t.Fatalf("tags: %+v", got.Detail.Tags)
	}
	if len(got.Detail.VideoURLs) != 2 { // 去重并剔除 javascript:
		t.Fatalf("video urls: %+v", got.Detail.VideoURLs)
	}
	if len(got.Page.Items) != 1 || got.Page.Items[0].Song.Title != "歌" {
		t.Fatalf("tracks: %+v", got.Page.Items)
	}
	if got.DiscCount == nil || *got.DiscCount != 2 {
		t.Fatalf("disc count: %+v", got.DiscCount)
	}
}

func TestExecute(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{"album_info":{},"song_data":{}}}`)}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 9, Page: 1, PageSize: 30}); err != nil {
		t.Fatal(err)
	}
	ep := c.endpoints[0]
	if ep.Path != "/openapi/v1/union/album/audios" || ep.Method != "GET" || ep.Params["is_buy"] != "0" || ep.Params["show_dycover"] != "1" {
		t.Fatalf("endpoint: %+v", ep)
	}
	if _, err := Execute(context.Background(), c, apiutil.Identity{}, Query{ID: 0, Page: 1, PageSize: 30}); err == nil {
		t.Fatal("id=0 should fail")
	}
}
