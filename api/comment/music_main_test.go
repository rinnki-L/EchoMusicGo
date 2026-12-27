package comment

import (
	"context"
	"reflect"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

// TestFetchMusicMainPath 对齐 comment_music_main.rs:22-96：歌曲评论 All 主路径
// GET /commentmain/v1/cmtlist；首页 show_classify/is_show_hot_word=1，后续页为 0；
// hash 非空时写 extdata，登录身份写 clienttoken/kugouid。
func TestFetchMusicMainPath(t *testing.T) {
	identity := apiutil.Identity{MID: "mid", DFID: "dfid", Token: "TOK", UserID: 42}
	tests := []struct {
		name     string
		q        Query
		wantPage string
		wantSize string
		wantHash string
	}{
		{
			name:     "first page with hash",
			q:        Query{ID: "9", Hash: "HASH", Page: 1, PageSize: 20},
			wantPage: "1", wantSize: "20", wantHash: "HASH",
		},
		{
			name:     "later page without hash",
			q:        Query{ID: "9", Page: 3, PageSize: 30},
			wantPage: "3", wantSize: "30", wantHash: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := &mockClient{raw: []byte(commentOK)}
			page, err := Fetch(context.Background(), m, identity, tc.q, ResourceMusic, ModeAll)
			if err != nil {
				t.Fatalf("Fetch(ModeAll) 意外错误: %v", err)
			}
			if page.ResourceID != "RES1" {
				t.Errorf("Page.ResourceID=%q", page.ResourceID)
			}
			ep := m.gotEP
			if ep.Origin != apiutil.OriginGateway || ep.Method != "GET" || ep.Path != "/commentmain/v1/cmtlist" {
				t.Errorf("Origin=%q Method=%q Path=%q", ep.Origin, ep.Method, ep.Path)
			}
			if ep.Router != "" {
				t.Errorf("主路径不应带 Router: %q", ep.Router)
			}
			want := map[string]string{
				"mixsongid": "9", "code": ResourceCodeMusic,
				"p": tc.wantPage, "pagesize": tc.wantSize,
				"ver": "10", "reply_version": "3",
				"hidden_cmt": "1", "ret_images": "1", "ret_relativity_label": "1",
				"ret_cmt_card_media_info": "1", "show_star_cmts": "1", "show_diversion": "1",
				"empty_local_cache": "1", "page_source": "1", "area_code": "1",
				"config_version": "1", "show_subject": "1",
				"tag": "5", "gitversion": "d7fd3be", "fakem": "47f1cb11c3d74985969f48b7100013916b04",
				"clienttoken": "TOK", "kugouid": "42",
			}
			if tc.wantPage == "1" {
				want["show_classify"] = "1"
				want["is_show_hot_word"] = "1"
				want["extdata"] = tc.wantHash
			} else {
				want["show_classify"] = "0"
				want["is_show_hot_word"] = "0"
			}
			if !reflect.DeepEqual(ep.Params, want) {
				t.Errorf("Params=%v，期望 %v", ep.Params, want)
			}
		})
	}
}

// TestFetchMusicMainValidation 断言 ModeAll 仅接受 Music，非法入参不发请求。
func TestFetchMusicMainValidation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		resource Resource
		q        Query
	}{
		{name: "album not supported", resource: ResourceAlbum, q: Query{ID: "1", Page: 1, PageSize: 20}},
		{name: "playlist not supported", resource: ResourcePlaylist, q: Query{ID: "1", Page: 1, PageSize: 20}},
		{name: "missing id", resource: ResourceMusic, q: Query{Page: 1, PageSize: 20}},
		{name: "zero page", resource: ResourceMusic, q: Query{ID: "1", PageSize: 20}},
		{name: "zero page size", resource: ResourceMusic, q: Query{ID: "1", Page: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &mockClient{raw: []byte(commentOK)}
			if _, err := Fetch(context.Background(), m, apiutil.Identity{}, tc.q, tc.resource, ModeAll); err == nil {
				t.Fatal("期望 input 错误")
			} else if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
				t.Errorf("错误 kind=%v，期望 input", err)
			}
			if m.calls != 0 {
				t.Errorf("非法入参仍发请求 %d 次", m.calls)
			}
		})
	}
}
