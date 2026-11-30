package services

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"probe/apierr"
)

const hotSearchJSON = `{"status":1,"errcode":0,"data":{"list":[
	{"name":"热搜榜","keywords":[
		{"keyword":"周杰伦","reason":"热","type":3,"icon":1,"jumpurl":"j","json_url":"u"},
		{"keyword":"晴天","reason":"","type":1,"icon":0,"jumpurl":"","json_url":""}
	]}
]}}`

const suggestJSON = `{"status":1,"error_code":0,"data":[
	{"LableName":"歌曲","RecordCount":3,"RecordDatas":[
		{"HintInfo":"晴天","MatchCount":2,"Hot":9,"Use":"hot","subtitle":"歌曲"},
		{"HintInfo":"晴天 live","MatchCount":1,"Hot":3,"Use":"hot"},
		{"HintInfo":"晴天","MatchCount":2,"Hot":9,"Use":"hot"}
	]},
	{"LableName":"歌手","RecordDatas":[{"HintInfo":"周杰伦"}]}
]}`

func TestSearchHotSearches(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(hotSearchJSON)}}
	s := NewSearch(st, c)

	groups, err := s.HotSearches(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Title != "热搜榜" || len(groups[0].Keywords) != 2 {
		t.Fatalf("热搜分组不符: %+v", groups)
	}
	if groups[0].Keywords[0].Keyword != "周杰伦" {
		t.Fatalf("首个热词 = %q", groups[0].Keywords[0].Keyword)
	}
	if len(c.endpoints) != 1 || c.endpoints[0].Path != "/api/v3/search/hot_tab" {
		t.Fatalf("端点不符: %+v", c.endpoints)
	}
}

func TestSearchSuggestFlattensAndDedupes(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(suggestJSON)}}
	s := NewSearch(st, c)

	words, err := s.Suggest(context.Background(), "  晴天  ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"晴天", "晴天 live", "周杰伦"}
	if !reflect.DeepEqual(words, want) {
		t.Fatalf("联想词 = %v, want %v", words, want)
	}
	if len(c.endpoints) != 1 || c.endpoints[0].Path != "/v2/getSearchTip" {
		t.Fatalf("端点不符: %+v", c.endpoints)
	}
	// 关键词 trim 后发送；四个 limit 用上游默认 10。
	ep := c.endpoints[0]
	if ep.Params["keyword"] != "晴天" || ep.Params["MusicTipCount"] != "10" ||
		ep.Params["AlbumTipCount"] != "10" || ep.Params["CorrectTipCount"] != "10" ||
		ep.Params["MVTipCount"] != "10" || ep.Params["radiotip"] != "1" {
		t.Fatalf("联想参数不符: %+v", ep.Params)
	}
}

func TestSearchSuggestEmptyKeywordSkipsRequest(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{}
	s := NewSearch(st, c)

	words, err := s.Suggest(context.Background(), "   ")
	if err != nil {
		t.Fatal(err)
	}
	if len(words) != 0 {
		t.Fatalf("空关键词应返回空联想: %v", words)
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("空关键词不应发请求，实际 %d 次", len(c.endpoints))
	}
}

func TestSearchSuggestPropagatesError(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{err: errors.New("boom")}
	s := NewSearch(st, c)

	if _, err := s.Suggest(context.Background(), "晴天"); err == nil {
		t.Fatal("传输错误应向上返回，由界面隐藏联想区")
	}
}

func TestSearchSuggestRejectsInputError(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":[]}`)}}
	s := NewSearch(st, c)

	// 空关键词在服务层就被拦下，不发请求。
	if _, err := s.Suggest(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 0 {
		t.Fatalf("不应发请求: %d", len(c.endpoints))
	}
}

func TestSearchHistoryRoundTrip(t *testing.T) {
	st := openStore(t)
	s := NewSearch(st, &fakeClient{})

	terms, err := s.History()
	if err != nil {
		t.Fatal(err)
	}
	if len(terms) != 0 {
		t.Fatalf("初始历史应为空: %v", terms)
	}

	if _, err := s.RecordSearch("晴天"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordSearch("夜曲"); err != nil {
		t.Fatal(err)
	}
	terms, err = s.History()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(terms, []string{"夜曲", "晴天"}) {
		t.Fatalf("历史 = %v", terms)
	}

	if err := s.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	terms, err = s.History()
	if err != nil {
		t.Fatal(err)
	}
	if len(terms) != 0 {
		t.Fatalf("清空后仍有历史: %v", terms)
	}
}

func TestSearchRequiresClient(t *testing.T) {
	st := openStore(t)
	s := NewSearch(st, nil)
	if _, err := s.HotSearches(context.Background()); err == nil {
		t.Fatal("缺少传输客户端时应报错")
	}
	if _, err := s.Suggest(context.Background(), "晴天"); err == nil {
		t.Fatal("缺少传输客户端时应报错")
	}
}

func TestSearchHotSearchesBusinessError(t *testing.T) {
	st := openStore(t)
	c := &fakeClient{responses: [][]byte{[]byte(`{"status":0,"errcode":152,"data":{}}`)}}
	s := NewSearch(st, c)
	_, err := s.HotSearches(context.Background())
	if err == nil {
		t.Fatal("业务错误应向上返回")
	}
	var apiErr *apierr.ApiError
	if !errors.As(err, &apiErr) {
		t.Fatalf("应返回 ApiError，实际 %T: %v", err, err)
	}
}

// 搜索历史在 st 为 nil 时给出明确错误，而不是 panic。
func TestSearchHistoryWithoutStore(t *testing.T) {
	s := NewSearch(nil, &fakeClient{})
	if _, err := s.History(); err == nil {
		t.Fatal("缺少存储应报错")
	}
	if _, err := s.RecordSearch("晴天"); err == nil {
		t.Fatal("缺少存储应报错")
	}
	if err := s.ClearHistory(); err == nil {
		t.Fatal("缺少存储应报错")
	}
}
