package comment

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

// TestConvertExported 断言导出的 Convert 复用同一响应协议：合法响应得到 Page，
// 坏 JSON 得到 decode 错误。防「端点直接调 Convert 时与 Fetch 解码漂移」的回归。
func TestConvertExported(t *testing.T) {
	page, err := Convert([]byte(commentOK))
	if err != nil {
		t.Fatalf("Convert 合法响应意外错误: %v", err)
	}
	if page.ResourceID != "RES1" || page.Page == nil || *page.Page != 2 {
		t.Errorf("Convert 结果=%+v", page)
	}
	if _, err := Convert([]byte("not json")); err == nil {
		t.Fatal("Convert 坏 JSON 期望错误")
	}
}

// TestFetchRankHappyPath 对齐 comment_music_main.rs 的 rank 分支：GET 排行路径，
// 固定 ver/reply_version/图片开关，歌曲身份 mask + schash/extdata 双写。
func TestFetchRankHappyPath(t *testing.T) {
	c := &mockClient{raw: []byte(commentOK)}
	q := RankQuery{ID: "9", Hash: "HASH", Page: 1, PageSize: 20}
	page, err := FetchRank(context.Background(), c, apiutil.Identity{MID: "mid"}, q, "/r/v1/rank/topliked")
	if err != nil {
		t.Fatalf("FetchRank 意外错误: %v", err)
	}
	if page.ResourceID != "RES1" {
		t.Errorf("Page.ResourceID=%q", page.ResourceID)
	}
	ep := c.gotEP
	if ep.Origin != apiutil.OriginGateway || ep.Method != "GET" || ep.Path != "/r/v1/rank/topliked" {
		t.Errorf("Origin=%q Method=%q Path=%q", ep.Origin, ep.Method, ep.Path)
	}
	if ep.Router != "m.comment.service.kugou.com" {
		t.Errorf("Router=%q", ep.Router)
	}
	want := map[string]string{
		"mixsongid": "9", "code": ResourceCodeMusic, "p": "1", "pagesize": "20",
		"ver": "10", "reply_version": "3", "hidden_cmt": "1", "ret_images": "1",
		"ret_relativity_label": "1", "schash": "HASH", "extdata": "HASH",
	}
	if !reflect.DeepEqual(ep.Params, want) {
		t.Errorf("Params=%v，期望 %v", ep.Params, want)
	}
	// 未登录身份不应带 clienttoken/kugouid。
	if _, ok := ep.Params["clienttoken"]; ok {
		t.Errorf("空 token 不应写 clienttoken: %v", ep.Params)
	}
	if _, ok := ep.Params["kugouid"]; ok {
		t.Errorf("UserID=0 不应写 kugouid: %v", ep.Params)
	}
}

// TestFetchRankIdentityParams 断言登录身份写入 clienttoken/kugouid。
func TestFetchRankIdentityParams(t *testing.T) {
	c := &mockClient{raw: []byte(commentOK)}
	_, err := FetchRank(context.Background(), c, apiutil.Identity{Token: "TOK", UserID: 42},
		RankQuery{ID: "9", Hash: "H", Page: 2, PageSize: 20}, "/r/v1/rank/newest")
	if err != nil {
		t.Fatal(err)
	}
	if c.gotEP.Params["clienttoken"] != "TOK" || c.gotEP.Params["kugouid"] != "42" {
		t.Errorf("身份参数缺失: %v", c.gotEP.Params)
	}
	if c.gotEP.Params["p"] != "2" {
		t.Errorf("页码=%q", c.gotEP.Params["p"])
	}
}

// TestFetchRankValidation 断言非法入参不发请求，错误为 apierr.KindInput。
func TestFetchRankValidation(t *testing.T) {
	cases := []RankQuery{
		{ID: "", Hash: "H", Page: 1, PageSize: 20},
		{ID: "9", Hash: "H", Page: 0, PageSize: 20},
		{ID: "9", Hash: "H", Page: 1, PageSize: 0},
		{ID: "9", Hash: "   ", Page: 1, PageSize: 20},
	}
	for _, q := range cases {
		m := &mockClient{raw: []byte(commentOK)}
		_, err := FetchRank(context.Background(), m, apiutil.Identity{}, q, "/r/v1/rank/topliked")
		if err == nil {
			t.Fatalf("Query=%+v 期望错误", q)
		}
		if m.calls != 0 {
			t.Errorf("非法入参仍发请求 %d 次", m.calls)
		}
		apiErr, ok := err.(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindInput {
			t.Errorf("错误 kind=%v，期望 input", err)
		}
	}
}

// TestFetchRankTransportAndBusiness 断言传输错误原样透传、业务失败归 business。
func TestFetchRankTransportAndBusiness(t *testing.T) {
	q := RankQuery{ID: "9", Hash: "H", Page: 1, PageSize: 20}
	transportErr := errors.New("boom")
	if _, err := FetchRank(context.Background(), &mockClient{err: transportErr}, apiutil.Identity{}, q, "/x"); !errors.Is(err, transportErr) {
		t.Errorf("传输错误未原样透传: %v", err)
	}
	bad := &mockClient{raw: []byte(`{"status":0,"err_code":7}`)}
	_, err := FetchRank(context.Background(), bad, apiutil.Identity{}, q, "/x")
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 7 {
		t.Errorf("期望 business(7): %v", err)
	}
}

// TestConvertPageDecodeErrors 断言非对象根与坏 JSON 归一为 decode 错误。
func TestConvertPageDecodeErrors(t *testing.T) {
	for _, raw := range []string{`not json`, `[1,2,3]`, `"str"`} {
		if _, err := convertPage([]byte(raw)); err == nil {
			t.Errorf("raw=%q 期望 decode 错误", raw)
		} else if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindDecode {
			t.Errorf("raw=%q kind=%v，期望 decode", raw, err)
		}
	}
}

// TestConvertPageStatusSemantics 断言 status 缺失按成功、status!=1 且 err_code 缺失时
// business(0)（对齐 comment.rs:343-347 只认 status）。
func TestConvertPageStatusSemantics(t *testing.T) {
	// 缺失 status → 视为成功
	page, err := convertPage([]byte(`{"childrenid":"R","current_page":1,"list":[]}`))
	if err != nil {
		t.Fatalf("缺失 status 应视为成功: %v", err)
	}
	if page.ResourceID != "R" {
		t.Errorf("ResourceID=%q", page.ResourceID)
	}
	// status!=1 且无 err_code → business(0)
	_, err = convertPage([]byte(`{"status":0}`))
	apiErr, ok := err.(*apierr.ApiError)
	if !ok || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 0 {
		t.Errorf("期望 business(0): %v", err)
	}
}

// TestConvertPageSingerUnmapped 断言 star_cmts 除 list 外还有未映射字段时，
// 写进 unmapped_singer_comments 且移除 star_cmts（对齐 comment.rs:348-358）。
func TestConvertPageSingerUnmapped(t *testing.T) {
	raw := `{"status":1,"err_code":0,
		"star_cmts":{"list":[{"id":"s1","content":"c"}],"extra":"keep"},
		"other_key":"v"}`
	page, err := convertPage([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(page.SingerComments) != 1 || page.SingerComments[0].ID != "s1" {
		t.Errorf("singer_comments=%+v", page.SingerComments)
	}
	if _, ok := page.Extension["star_cmts"]; ok {
		t.Errorf("star_cmts 应被剔除: %v", page.Extension)
	}
	if _, ok := page.Extension["unmapped_singer_comments"]; !ok {
		t.Errorf("应有 unmapped_singer_comments: %v", page.Extension)
	}
	if _, ok := page.Extension["other_key"]; !ok {
		t.Errorf("页级未映射键应保留: %v", page.Extension)
	}
}

// TestConvertCommentUnmappedCollections 断言 images/replys 为非数组形态时
// 归入 unmapped_images / unmapped_previews（对齐 comment.rs:474-500）。
func TestConvertCommentUnmappedCollections(t *testing.T) {
	raw := `{"status":1,"err_code":0,"list":[{
		"id":"c1",
		"images":{"weird":1},
		"replys":{"also":"weird"}
	}]}`
	page, err := convertPage([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	c := page.Comments[0]
	if _, ok := c.Extension["unmapped_images"]; !ok {
		t.Errorf("应保留 unmapped_images: %v", c.Extension)
	}
	if _, ok := c.Extension["unmapped_previews"]; !ok {
		t.Errorf("应保留 unmapped_previews: %v", c.Extension)
	}
	if len(c.Images) != 0 || len(c.Previews) != 0 {
		t.Errorf("非数组形态应得空集合: images=%v previews=%v", c.Images, c.Previews)
	}
}

// TestCollectionTBranches 直接覆盖 collectionT 的全部分支：
// nil→空无 unmapped；空串→空无 unmapped；非数组→整值 unmapped；
// 数组含坏条目→好条目入列、坏条目进 unmapped。
func TestCollectionTBranches(t *testing.T) {
	mapImg := func(w wireImage) Image { return Image{URL: w.URL} }

	// nil
	if out, un := collectionT[wireImage, Image](nil, mapImg); len(out) != 0 || un != nil {
		t.Errorf("nil: out=%v un=%s", out, un)
	}
	// 空串
	if out, un := collectionT[wireImage, Image]("", mapImg); len(out) != 0 || un != nil {
		t.Errorf("空串: out=%v un=%s", out, un)
	}
	// 非数组对象 → 整值 unmapped
	out, un := collectionT[wireImage, Image](map[string]any{"x": 1}, mapImg)
	if len(out) != 0 || un == nil {
		t.Errorf("对象: out=%v un=%s", out, un)
	}
	// 数组：好 + 坏（uint32 溢出是硬错误，会被归入 unmapped）
	arr := []any{
		map[string]any{"url": "u1"},
		map[string]any{"url": "bad", "width": json.Number("5000000000")}, // > math.MaxUint32
	}
	out, un = collectionT[wireImage, Image](arr, mapImg)
	if len(out) != 1 || out[0].URL != "u1" {
		t.Errorf("数组好条目: out=%+v", out)
	}
	if un == nil {
		t.Errorf("数组坏条目应进 unmapped")
	}
}

// TestMustParseBranches 覆盖 mustParse 的 nil / 空 RawMessage / 合法 / 非法 /
// []byte / 默认类型全部分支。
func TestMustParseBranches(t *testing.T) {
	if v := mustParse(nil); v != nil {
		t.Errorf("nil→%v", v)
	}
	if v := mustParse(json.RawMessage("  ")); v != nil {
		t.Errorf("空 RawMessage→%v", v)
	}
	if v := mustParse(json.RawMessage(`{"a":1}`)); v == nil {
		t.Errorf("合法 RawMessage 应解析")
	} else if _, ok := v.(map[string]any); !ok {
		t.Errorf("合法 RawMessage→%T", v)
	}
	if v := mustParse(json.RawMessage(`{bad`)); v == nil {
		t.Errorf("非法 RawMessage 应保留原串")
	} else if s, ok := v.(string); !ok || s != `{bad` {
		t.Errorf("非法 RawMessage→%v", v)
	}
	if v := mustParse([]byte(" ")); v != nil {
		t.Errorf("空 []byte→%v", v)
	}
	if v := mustParse([]byte(`[1]`)); v == nil {
		t.Errorf("合法 []byte 应解析")
	}
	if v := mustParse([]byte(`{bad`)); v == nil {
		t.Errorf("非法 []byte 应保留原串")
	}
	if v := mustParse(123); v != 123 {
		t.Errorf("默认类型→%v", v)
	}
}

// TestFillExtensionEdges 覆盖 fillExtension 的非映射源、非指针目标、nil 分支。
func TestFillExtensionEdges(t *testing.T) {
	// 源非 map → 不动
	var w wireCategory
	fillExtension(123, &w)
	if w.Extension != nil {
		t.Errorf("非映射源不应写 Extension: %v", w.Extension)
	}
	// 目标非指针 / nil → 不 panic、不写
	fillExtension(map[string]any{"k": 1}, w)
	fillExtension(map[string]any{"k": 1}, (*wireCategory)(nil))
	// 正常：已知 json tag 键不进 Extension，未知键进
	c := wireCategory{Label: "L"}
	fillExtension(map[string]any{"label": "L", "extra": 1, "Extension": 2}, &c)
	if _, ok := c.Extension["extra"]; !ok {
		t.Errorf("未知键应进 Extension: %v", c.Extension)
	}
	if _, ok := c.Extension["label"]; ok {
		t.Errorf("已知键不应进 Extension: %v", c.Extension)
	}
	if _, ok := c.Extension["Extension"]; ok {
		t.Errorf("Extension 键应跳过: %v", c.Extension)
	}
}

// TestFetchMode2NilHotWord 覆盖 dispatchPath mode2 的 hot_word 空分支。
func TestFetchMode2NilHotWord(t *testing.T) {
	m := &mockClient{raw: []byte(commentOK)}
	_, err := Fetch(context.Background(), m, apiutil.Identity{}, Query{ID: "123", Page: 1, PageSize: 30}, ResourceMusic, 2)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := m.gotEP.Params["hot_word"]; !ok || v != "" {
		t.Errorf("mode2 无热词应写空 hot_word: %v", m.gotEP.Params)
	}
}

// TestFetchMode3NilThreadAndMix 覆盖 dispatchPath mode3 的 tid 空分支与 mixsongid 缺失分支。
func TestFetchMode3NilThreadAndMix(t *testing.T) {
	m := &mockClient{raw: []byte(commentOK)}
	_, err := Fetch(context.Background(), m, apiutil.Identity{}, Query{ID: "123", Page: 1, PageSize: 10}, ResourceMusic, 3)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := m.gotEP.Params["tid"]; !ok || v != "" {
		t.Errorf("mode3 无 thread 应写空 tid: %v", m.gotEP.Params)
	}
	if _, ok := m.gotEP.Params["mixsongid"]; ok {
		t.Errorf("无 MixSongID 不应写 mixsongid: %v", m.gotEP.Params)
	}
}
