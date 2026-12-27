package search

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

type fakeClient struct {
	endpoints []apiutil.Endpoint
	raw       []byte
	err       error
}

func (f *fakeClient) RequestEndpoint(_ context.Context, _ apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.endpoints = append(f.endpoints, ep)
	return f.raw, f.err
}

func okBody() []byte { return songPage("[" + songRow + "]") }

func TestExecuteSongAssembly(t *testing.T) {
	c := &fakeClient{raw: okBody()}
	id := apiutil.Identity{UserID: 0, MID: "m", DFID: "d"}
	raw, err := Execute(context.Background(), c, id, SearchQuery{
		Keyword: "晴天", Kind: KindSong, Page: 1, PageSize: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.endpoints) != 1 {
		t.Fatalf("请求次数=%d，上游只发一次（search.rs:628-691）", len(c.endpoints))
	}
	ep := c.endpoints[0]
	if ep.Origin != apiutil.OriginGateway || ep.Path != "/v2/search/song" {
		t.Fatalf("endpoint=%+v", ep)
	}
	if ep.Router != "complexsearch.kugou.com" {
		t.Fatalf("router=%q", ep.Router)
	}
	if ep.Method != http.MethodGet {
		t.Fatalf("method=%q", ep.Method)
	}
	// 公共参数 + song 分支参数（search.rs:633-689）。
	want := map[string]string{
		"keyword":         "晴天",
		"page":            "1",
		"pagesize":        "30",
		"platform":        "AndroidFilter",
		"iscorrection":    "1",
		"userid":          "0", // 匿名也显式带 userid，省略会得到 error 152
		"clientver":       "201",
		"privilegefilter": "0",
		"area_code":       "1",
		"dopicfull":       "1",
		"tag":             "em", // search.rs:718：歌曲搜索带 tag=em 才会返回 <em> 命中标记
	}
	if len(ep.Params) != len(want) {
		t.Fatalf("参数集合=%v", ep.Params)
	}
	for key, value := range want {
		if ep.Params[key] != value {
			t.Errorf("参数 %s=%q want %q", key, ep.Params[key], value)
		}
	}
	// Execute 返回 tagged JSON，与上游 encode 形状一致。
	if !strings.Contains(string(raw), `"kind":"songs"`) {
		t.Fatalf("返回体=%s", raw)
	}
}

func TestExecuteAllKindsAssembly(t *testing.T) {
	cases := []struct {
		kind       SearchKind
		path       string
		extraKeys  map[string]string
		absentKeys []string
	}{
		{KindSong, "/v2/search/song", map[string]string{"userid": "7", "dopicfull": "1", "tag": "em"}, nil},
		{KindAlbum, "/v1/search/album", map[string]string{"category": "1", "sorttype": "0", "searchsong": "0"}, []string{"userid", "dopicfull"}},
		{KindAuthor, "/v1/search/author", map[string]string{"albumhide": "0", "nocollect": "0"}, []string{"userid", "category"}},
		{KindSpecial, "/v1/search/special", map[string]string{"albumhide": "0", "nocollect": "0"}, []string{"userid", "category"}},
		{KindLyric, "/v1/search/lyric", map[string]string{"albumhide": "0", "nocollect": "0"}, []string{"userid", "category"}},
		{KindMv, "/v1/search/mv", map[string]string{"albumhide": "0", "nocollect": "0"}, []string{"userid", "category"}},
	}
	id := apiutil.Identity{UserID: 7, MID: "m", DFID: "d"}
	for _, c := range cases {
		client := &fakeClient{raw: []byte(`{"status":1,"error_code":0,"data":{}}`)}
		if _, err := Execute(context.Background(), client, id, SearchQuery{
			Keyword: "k", Kind: c.kind, Page: 2, PageSize: 20,
		}); err != nil {
			t.Fatalf("kind=%v: %v", c.kind, err)
		}
		ep := client.endpoints[0]
		if ep.Path != c.path {
			t.Errorf("kind=%v path=%q want %q", c.kind, ep.Path, c.path)
		}
		if ep.Params["page"] != "2" || ep.Params["pagesize"] != "20" || ep.Params["keyword"] != "k" {
			t.Errorf("kind=%v 分页参数=%v", c.kind, ep.Params)
		}
		for key, value := range c.extraKeys {
			if ep.Params[key] != value {
				t.Errorf("kind=%v 参数 %s=%q want %q", c.kind, key, ep.Params[key], value)
			}
		}
		for _, key := range c.absentKeys {
			if _, ok := ep.Params[key]; ok {
				t.Errorf("kind=%v 不应带参数 %s", c.kind, key)
			}
		}
	}
}

func TestExecuteKeywordKeptVerbatim(t *testing.T) {
	// 上游把 keyword 原样放进 BTreeMap，不做 URL 转义；转义由传输层负责。
	keywords := []string{
		"周杰伦 晴天",
		"a&b=c",
		"100%",
		"中文+空格",
		`"quoted"`,
		"emoji🎵",
	}
	for _, keyword := range keywords {
		c := &fakeClient{raw: okBody()}
		if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1}, SearchQuery{
			Keyword: keyword, Kind: KindSong, Page: 1, PageSize: 30,
		}); err != nil {
			t.Fatalf("keyword=%q: %v", keyword, err)
		}
		if got := c.endpoints[0].Params["keyword"]; got != keyword {
			t.Errorf("keyword=%q 被改写为 %q", keyword, got)
		}
	}
}

func TestExecuteInputValidation(t *testing.T) {
	cases := []struct {
		name string
		q    SearchQuery
	}{
		{"空关键词", SearchQuery{Keyword: "", Kind: KindSong, Page: 1, PageSize: 30}},
		{"纯空白关键词", SearchQuery{Keyword: "  \t\n", Kind: KindSong, Page: 1, PageSize: 30}},
		{"page=0", SearchQuery{Keyword: "k", Kind: KindSong, Page: 0, PageSize: 30}},
		{"pagesize=0", SearchQuery{Keyword: "k", Kind: KindSong, Page: 1, PageSize: 0}},
		{"pagesize=101", SearchQuery{Keyword: "k", Kind: KindSong, Page: 1, PageSize: 101}},
		{"未知 kind", SearchQuery{Keyword: "k", Kind: SearchKind(42), Page: 1, PageSize: 30}},
	}
	for _, c := range cases {
		client := &fakeClient{raw: okBody()}
		_, err := Execute(context.Background(), client, apiutil.Identity{UserID: 1}, c.q)
		if err == nil {
			t.Fatalf("%s: 期望 input 错误", c.name)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
			t.Fatalf("%s: err=%v，期望 input", c.name, err)
		}
		if len(client.endpoints) != 0 {
			t.Fatalf("%s: 校验失败不应发请求", c.name)
		}
	}
}

func TestExecutePageSizeBounds(t *testing.T) {
	// 1 与 100 是闭区间边界（上游 1..=100）。
	for _, size := range []uint32{1, 100} {
		c := &fakeClient{raw: okBody()}
		if _, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1}, SearchQuery{
			Keyword: "k", Kind: KindSong, Page: 1, PageSize: size,
		}); err != nil {
			t.Fatalf("pagesize=%d: %v", size, err)
		}
	}
}

func TestExecutePropagatesTransportError(t *testing.T) {
	boom := apierr.Transport(apierr.ClassConnect, "连接失败")
	c := &fakeClient{err: boom}
	_, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1}, SearchQuery{
		Keyword: "k", Kind: KindSong, Page: 1, PageSize: 30,
	})
	if err != boom {
		t.Fatalf("传输错误应原样返回，得到 %v", err)
	}
}

func TestExecutePropagatesCancelledContext(t *testing.T) {
	// 假 client 不看 ctx，这里只锁住"错误链不吞 ctx.Err()"：真实 client 会返回取消。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Execute(ctx, &fakeClient{err: context.Canceled}, apiutil.Identity{UserID: 1}, SearchQuery{
		Keyword: "k", Kind: KindSong, Page: 1, PageSize: 30,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ctx 取消应透传，得到 %v", err)
	}
}

func TestExecuteDTOAvoidsRoundTrip(t *testing.T) {
	c := &fakeClient{raw: okBody()}
	results, err := ExecuteDTO(context.Background(), c, apiutil.Identity{UserID: 1}, SearchQuery{
		Keyword: "k", Kind: KindSong, Page: 1, PageSize: 30,
	})
	if err != nil {
		t.Fatal(err)
	}
	if results.Kind != domain.ResultsSongs {
		t.Fatalf("kind=%q", results.Kind)
	}
	page := results.Value.(*domain.Page[domain.SearchSong])
	if len(page.Items) != 1 || page.Items[0].Title != "晴天" {
		t.Fatalf("items=%+v", page.Items)
	}
}

func TestExecuteReturnsBusinessFailureFromBody(t *testing.T) {
	c := &fakeClient{raw: []byte(`{"status":0,"error_code":152,"data":null}`)}
	_, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1}, SearchQuery{
		Keyword: "k", Kind: KindSong, Page: 1, PageSize: 30,
	})
	if err == nil {
		t.Fatal("应返回 business 失败")
	}
	apiErr := err.(*apierr.ApiError)
	if apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 152 {
		t.Fatalf("err=%+v", apiErr)
	}
}

// 错误文本不得含签名/URL/token（error.rs:39）。
func TestSearchErrorsCarryNoSecrets(t *testing.T) {
	c := &fakeClient{err: apierr.Transport(apierr.ClassConnect, "连接失败")}
	_, err := Execute(context.Background(), c, apiutil.Identity{UserID: 1, Token: "TOKEN-SECRET", MID: "m"}, SearchQuery{
		Keyword: "k", Kind: KindSong, Page: 1, PageSize: 30,
	})
	if err == nil {
		t.Fatal("期望错误")
	}
	text := err.Error()
	for _, bad := range []string{"TOKEN-SECRET", "http://", "https://", "signature", "gateway.kugou.com"} {
		if strings.Contains(text, bad) {
			t.Fatalf("错误文本泄露 %q: %s", bad, text)
		}
	}
}
