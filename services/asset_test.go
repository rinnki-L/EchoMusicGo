package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"probe/apiutil"
	"probe/store"
)

// 资产编排测试：全部走 fakeClient，不碰网络；断言五端点装配、字段映射、
// 部分失败语义与写端点上报。

type assetFakeClient struct {
	responses [][]byte
	byPath    map[string][]byte
	errByPath map[string]error
	endpoints []apiutil.Endpoint
	modes     []apiutil.RequestMode
}

func (f *assetFakeClient) reply(ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	if err := f.errByPath[ep.Path]; err != nil {
		return nil, err
	}
	if raw, ok := f.byPath[ep.Path]; ok {
		return raw, nil
	}
	if len(f.responses) > 0 {
		raw := f.responses[0]
		f.responses = f.responses[1:]
		return raw, nil
	}
	return nil, errors.New("unexpected extra call")
}

func (f *assetFakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	return f.reply(ep)
}

func (f *assetFakeClient) RequestEndpointMode(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint, mode apiutil.RequestMode) ([]byte, error) {
	f.modes = append(f.modes, mode)
	return f.reply(ep)
}

const (
	assetVIPRaw   = `{"status":1,"error_code":0,"data":{"busi_vip":{"900001":[{"busi_type":"concept","product_type":"svip","is_vip":1,"is_paid_vip":1,"y_type":0}]}}}`
	assetSongRaw  = `{"status":1,"error_code":0,"data":{"total":1,"goods":[{"album_audio_id":1,"songname":"晴天","author_name":"周杰伦","album_cover":"https://x/{size}.jpg","audio_info":{"hash_128":"h"}}]}}`
	assetAlbumRaw = `{"status":1,"error_code":0,"data":{"total":1,"goods":[{"album_id":2,"album_name":"叶惠美","singer_name":"周杰伦","cover":"https://x/{size}.jpg","is_publish":1}]}}`
	assetGradeRaw = `{"status":1,"error_code":0,"data":{"userid":900001,"p_grade":15,"p_speed":2.0,"d_sec":3600,"p_current_point":100,"p_grade_point":80,"p_next_grade_point":120,"p_next_grade":16}}`
	assetRankRaw  = `{"status":1,"error_code":0,"data":{"rank_type":2,"rank":12,"rank_percent":0.5,"total":100,"rank_list":[{"userid":7,"rank":1,"nickname":"第一名","point":2000}]}}`
)

func assetClient() *assetFakeClient {
	return &assetFakeClient{byPath: map[string][]byte{
		"/v2/batch_union_vipinfo":               []byte(assetVIPRaw),
		"/openapi/copyright/v1/audio/get_goods": []byte(assetSongRaw),
		"/openapi/v1/copyright/get_album_goods": []byte(assetAlbumRaw),
		"/v2/get_grade_info":                    []byte(assetGradeRaw),
		"/v1/youth/get_rank_list":               []byte(assetRankRaw),
	}}
}

func TestAssetOverviewMergesFiveEndpoints(t *testing.T) {
	c := assetClient()
	svc := NewAsset(loginStore(t), c)
	got, err := svc.Overview(context.Background())
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if len(got.Failures) != 0 {
		t.Fatalf("全成功不应有失败项: %v", got.Failures)
	}
	if len(got.Memberships) != 1 || got.Memberships[0].Business != "concept" || got.Memberships[0].Product != "svip" ||
		got.Memberships[0].Paid == nil || !*got.Memberships[0].Paid {
		t.Fatalf("会员映射不符: %+v", got.Memberships)
	}
	if len(got.PurchasedSongs) != 1 || got.PurchasedSongs[0].Title != "晴天" || got.PurchasedSongs[0].Artists != "周杰伦" {
		t.Fatalf("已购单曲不符: %+v", got.PurchasedSongs)
	}
	if len(got.PurchasedAlbums) != 1 || got.PurchasedAlbums[0].Title != "叶惠美" {
		t.Fatalf("已购专辑不符: %+v", got.PurchasedAlbums)
	}
	if got.Grade == nil || got.Grade.Grade == nil || *got.Grade.Grade != 15 {
		t.Fatalf("等级不符: %+v", got.Grade)
	}
	if got.Rank == nil || got.Rank.Rank == nil || *got.Rank.Rank != 12 || len(got.Rank.Entries) != 1 {
		t.Fatalf("榜单不符: %+v", got.Rank)
	}
	if len(c.endpoints) != 5 {
		t.Fatalf("应调用五个端点，实际 %d", len(c.endpoints))
	}
	for i, want := range []string{
		"/v2/batch_union_vipinfo", "/openapi/copyright/v1/audio/get_goods",
		"/openapi/v1/copyright/get_album_goods", "/v2/get_grade_info", "/v1/youth/get_rank_list",
	} {
		if c.endpoints[i].Path != want {
			t.Errorf("端点 %d = %q，期望 %q", i, c.endpoints[i].Path, want)
		}
	}
	if len(c.modes) != 2 || !c.modes[0].Cloud || !c.modes[1].Cloud {
		t.Fatalf("等级与榜单应走模式化传输: %+v", c.modes)
	}
}

func TestAssetOverviewPartialFailure(t *testing.T) {
	cases := []struct {
		section string
		path    string
		label   string
	}{
		{"会员失败", "/v2/batch_union_vipinfo", "会员信息"},
		{"已购单曲失败", "/openapi/copyright/v1/audio/get_goods", "已购单曲"},
		{"已购专辑失败", "/openapi/v1/copyright/get_album_goods", "已购专辑"},
		{"等级失败", "/v2/get_grade_info", "等级信息"},
		{"榜单失败", "/v1/youth/get_rank_list", "听歌等级榜"},
	}
	for _, tc := range cases {
		t.Run(tc.section, func(t *testing.T) {
			c := assetClient()
			c.errByPath = map[string]error{tc.path: errors.New("网络请求失败\n第二行")}
			got, err := NewAsset(loginStore(t), c).Overview(context.Background())
			if err != nil {
				t.Fatalf("部分失败不应整体报错: %v", err)
			}
			if len(got.Failures) != 1 || !strings.HasPrefix(got.Failures[0], tc.label+"：") ||
				strings.Contains(got.Failures[0], "第二行") {
				t.Fatalf("失败摘要不符: %v", got.Failures)
			}
			if strings.Contains(strings.Join(got.Failures, ""), "http") {
				t.Fatal("失败摘要不应含 URL")
			}
		})
	}
}

func TestAssetOverviewRequiresLogin(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := assetClient()
	if _, err := NewAsset(st, c).Overview(context.Background()); err == nil {
		t.Fatal("未登录应报错")
	}
	if len(c.endpoints) != 0 {
		t.Fatal("未登录不应发请求")
	}
}

func TestPurchasedSongsReturnsPlayableRows(t *testing.T) {
	c := assetClient()
	svc := NewAsset(loginStore(t), c)
	page, err := svc.PurchasedSongs(context.Background(), 1, 0)
	if err != nil {
		t.Fatalf("PurchasedSongs: %v", err)
	}
	if page == nil || len(page.Items) != 1 {
		t.Fatalf("已购单曲页不符: %+v", page)
	}
	item := page.Items[0]
	if item.Title != "晴天" || item.ID != "1" || item.Hash == "" {
		t.Fatalf("已购单曲缺少播放字段: %+v", item)
	}
}

func TestPurchasedAlbumsReturnsSummaries(t *testing.T) {
	c := assetClient()
	svc := NewAsset(loginStore(t), c)
	page, err := svc.PurchasedAlbums(context.Background(), 1, 0)
	if err != nil {
		t.Fatalf("PurchasedAlbums: %v", err)
	}
	if page == nil || len(page.Items) != 1 {
		t.Fatalf("已购专辑页不符: %+v", page)
	}
	if page.Items[0].Title != "叶惠美" || page.Items[0].ID == nil || *page.Items[0].ID != 2 {
		t.Fatalf("已购专辑不符: %+v", page.Items[0])
	}
}
