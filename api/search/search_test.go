package search

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

// 假 Client：记录请求并返回固定响应字节。
type fakeClient struct {
	identity apiutil.Identity
	endpoint apiutil.Endpoint
	response []byte
	err      error
	calls    int
}

func (f *fakeClient) RequestEndpoint(_ context.Context, id apiutil.Identity, ep apiutil.Endpoint) ([]byte, error) {
	f.calls++
	f.identity, f.endpoint = id, ep
	return f.response, f.err
}

func fixtureIdentity() apiutil.Identity {
	return apiutil.Identity{MID: "mid", DFID: "dfid"}
}

func query(kind SearchKind) SearchQuery {
	return SearchQuery{Keyword: "周杰伦", Kind: kind, Page: 1, PageSize: 30}
}

// 入参三种非法（search.rs:633-635）。
func TestExecuteInputValidation(t *testing.T) {
	for _, tt := range []struct {
		name string
		q    SearchQuery
	}{
		{"blank keyword", SearchQuery{Keyword: "  ", Kind: KindSong, Page: 1, PageSize: 30}},
		{"zero page", SearchQuery{Keyword: "x", Kind: KindSong, Page: 0, PageSize: 30}},
		{"page_size too small", SearchQuery{Keyword: "x", Kind: KindSong, Page: 1, PageSize: 0}},
		{"page_size too large", SearchQuery{Keyword: "x", Kind: KindSong, Page: 1, PageSize: 101}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeClient{}
			_, err := Execute(context.Background(), fake, fixtureIdentity(), tt.q)
			apiErr, ok := err.(*apierr.ApiError)
			if !ok || apiErr.Kind != apierr.KindInput || apiErr.Message != "搜索关键词或分页参数无效" {
				t.Fatalf("got %T %v", err, err)
			}
			if fake.calls != 0 {
				t.Fatal("must not send request on invalid input")
			}
		})
	}
}

// 六种 kind 的 path / router / 参数名与值逐字段断言（search.rs:636-689）。
func TestExecuteEndpointAssembly(t *testing.T) {
	cases := []struct {
		kind    SearchKind
		path    string
		params  map[string]string
	}{
		{KindSong, "/v2/search/song", map[string]string{
			"keyword": "周杰伦", "page": "1", "pagesize": "30",
			"platform": "AndroidFilter", "iscorrection": "1",
			"userid": "0", "clientver": "201", "privilegefilter": "0",
			"area_code": "1", "dopicfull": "1",
		}},
		{KindAlbum, "/v1/search/album", map[string]string{
			"keyword": "周杰伦", "page": "1", "pagesize": "30",
			"platform": "AndroidFilter", "iscorrection": "1",
			"clientver": "201", "category": "1", "sorttype": "0", "searchsong": "0",
		}},
		{KindAuthor, "/v1/search/author", map[string]string{
			"keyword": "周杰伦", "page": "1", "pagesize": "30",
			"platform": "AndroidFilter", "iscorrection": "1",
			"albumhide": "0", "nocollect": "0",
		}},
		{KindSpecial, "/v1/search/special", map[string]string{
			"keyword": "周杰伦", "page": "1", "pagesize": "30",
			"platform": "AndroidFilter", "iscorrection": "1",
			"albumhide": "0", "nocollect": "0",
		}},
		{KindLyric, "/v1/search/lyric", map[string]string{
			"keyword": "周杰伦", "page": "1", "pagesize": "30",
			"platform": "AndroidFilter", "iscorrection": "1",
			"albumhide": "0", "nocollect": "0",
		}},
		{KindMv, "/v1/search/mv", map[string]string{
			"keyword": "周杰伦", "page": "1", "pagesize": "30",
			"platform": "AndroidFilter", "iscorrection": "1",
			"albumhide": "0", "nocollect": "0",
		}},
	}
	for _, tt := range cases {
		t.Run(tt.path, func(t *testing.T) {
			fake := &fakeClient{response: []byte(envelopeOK(`{"page":1,"pagesize":30,"total":0,"lists":[]}`))}
			_, err := Execute(context.Background(), fake, fixtureIdentity(), query(tt.kind))
			if err != nil {
				t.Fatal(err)
			}
			ep := fake.endpoint
			if ep.Origin != apiutil.OriginGateway || ep.Path != tt.path || ep.Router != "complexsearch.kugou.com" {
				t.Fatalf("endpoint = %+v", ep)
			}
			if ep.Method != "GET" {
				t.Fatalf("method = %q", ep.Method)
			}
			if len(ep.Params) != len(tt.params) {
				t.Fatalf("params count = %d, want %d: %v", len(ep.Params), len(tt.params), ep.Params)
			}
			for key, want := range tt.params {
				if got := ep.Params[key]; got != want {
					t.Errorf("param %s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

// userid=0 必须显式发送（song 分支），即使 identity 无账号。
func TestExplicitZeroUserID(t *testing.T) {
	fake := &fakeClient{response: []byte(envelopeOK(`{"page":1,"pagesize":30,"total":0,"lists":[]}`))}
	_, err := Execute(context.Background(), fake, fixtureIdentity(), query(KindSong))
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := fake.endpoint.Params["userid"]; !ok || v != "0" {
		t.Fatalf("explicit userid=0 missing: %v", fake.endpoint.Params)
	}
	// 带账号时传真实 userid。
	fake2 := &fakeClient{response: fixtureIdentityJSON()}
	identity := apiutil.Identity{UserID: 123, Token: "token", MID: "mid", DFID: "dfid"}
	_, err = Execute(context.Background(), fake2, identity, query(KindSong))
	if err != nil {
		t.Fatal(err)
	}
	if fake2.endpoint.Params["userid"] != "123" {
		t.Fatalf("userid = %q", fake2.endpoint.Params["userid"])
	}
}

// song.json（2 首，第一首 晴天/32100650/269000ms/artist 3520）。
const songJSON = `{
  "status":1,"error_code":0,
  "data":{"page":1,"pagesize":30,"total":2,"lists":[
    {"Audioid":9001,"MixSongID":"32100650","FileHash":"HASH1","SongName":"晴天",
     "Singers":[{"id":3520,"name":"周杰伦"}],"AlbumID":"ALB1","AlbumName":"叶惠美",
     "Duration":269,"Image":"http://img/{size}/x.jpg","Privilege":8,
     "PayType":3,"AlbumPrivilege":10,"OldCpy":0,"IsOriginal":1,
     "HQFileHash":"1B56126A8A03924F1DD066259C095CBC","HQFileSize":1234567,
     "HQBitrate":320,"HQDuration":269,"HQExtName":"mp3",
     "SQFileHash":"0A69169202DE95AAF24A9944CCF0730D","SQFileSize":2345678,
     "SQBitrate":900,"SQDuration":269,"SQExtName":"flac",
     "ResFileHash":"D667BC5EE93F201126697CB3BA745009","ResFileSize":3456789,
     "ResBitrate":2000,"ResDuration":269,
     "trans_param":{"qualitymap":{"attr0":2134884468},"classmap":{"k1":1,"k2":null,"bad":"x"},
       "cpy_attr0":10,"is_original":1,"ogg_128_hash":"OGG1","ogg_128_filesize":100}},
    {"Audioid":9002,"MixSongID":"32100651","FileHash":"HASH2","SongName":"稻香",
     "Singers":[{"id":3520,"name":"周杰伦"}],"AlbumID":"ALB2","AlbumName":"魔杰座",
     "Duration":207,"Image":"http://img/{size}/y.jpg"}
  ]}
}`

func TestConvertSong(t *testing.T) {
	results, err := Convert(KindSong, []byte(songJSON))
	if err != nil {
		t.Fatal(err)
	}
	if results.Kind != domain.ResultsSongs {
		t.Fatalf("kind = %q", results.Kind)
	}
	page, ok := results.Value.(*domain.Page[domain.SearchSong])
	if !ok {
		t.Fatalf("value type = %T", results.Value)
	}
	if page.Total == nil || *page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("page = %+v", page)
	}
	first := page.Items[0]
	if first.Title != "晴天" || first.ID != "32100650" {
		t.Fatalf("first = %+v", first)
	}
	if first.DurationMS == nil || *first.DurationMS != 269000 {
		t.Fatalf("duration_ms = %v", first.DurationMS)
	}
	if len(first.Artists) == 0 || first.Artists[0].ID == nil || *first.Artists[0].ID != 3520 {
		t.Fatalf("artists = %+v", first.Artists)
	}
	if first.CoverURL != "http://img/240/x.jpg" {
		t.Fatalf("cover = %q", first.CoverURL)
	}
	if first.Privilege == nil || *first.Privilege != 10 {
		t.Fatalf("privilege = %v", first.Privilege)
	}
	if first.Original == nil || !*first.Original || first.OriginalCode == nil || *first.OriginalCode != 1 {
		t.Fatalf("original = %v code=%v", first.Original, first.OriginalCode)
	}
	// facts 断言（contracts.rs:2137-2161）。
	if first.Metadata.PaymentType == nil || *first.Metadata.PaymentType != 3 {
		t.Fatalf("payment_type = %v", first.Metadata.PaymentType)
	}
	if first.Metadata.OldCopyrightCode == nil || *first.Metadata.OldCopyrightCode != 0 {
		t.Fatalf("old_copyright = %v", first.Metadata.OldCopyrightCode)
	}
	if first.Metadata.OriginalityCode == nil || *first.Metadata.OriginalityCode != 1 {
		t.Fatalf("originality = %v", first.Metadata.OriginalityCode)
	}
	if first.Metadata.Rights == nil || first.Metadata.Rights.QualityMap == nil ||
		first.Metadata.Rights.QualityMap.Attr0 == nil || *first.Metadata.Rights.QualityMap.Attr0 != 2134884468 {
		t.Fatalf("rights.quality_map.attr0 = %+v", first.Metadata.Rights)
	}
	hash := func(quality string) string {
		for _, r := range first.Metadata.Resources {
			if r.Quality == quality && r.Hash != nil {
				return *r.Hash
			}
		}
		return ""
	}
	for quality, want := range map[string]string{
		"320": "1B56126A8A03924F1DD066259C095CBC",
		"flac": "0A69169202DE95AAF24A9944CCF0730D",
		"high": "D667BC5EE93F201126697CB3BA745009",
	} {
		if got := hash(quality); got != want {
			t.Errorf("quality %s hash = %q, want %q", quality, got, want)
		}
	}
	// bitrate ×1000，duration 秒 → ms；ogg 资源来自 trans_param。
	for _, r := range first.Metadata.Resources {
		if r.Quality == "320" && (r.BitRateBPS == nil || *r.BitRateBPS != 320000) {
			t.Errorf("320 bitrate = %v", r.BitRateBPS)
		}
		if r.Quality == "ogg_128" && (r.Extension == nil || *r.Extension != "ogg") {
			t.Errorf("ogg resource = %+v", r)
		}
	}
}

// privilege 回退语义（search.rs:320-322）：AlbumPrivilege 优先，否则行级 Privilege。
func TestConvertPrivilegeFallback(t *testing.T) {
	for _, tt := range []struct {
		name string
		row  string
		want uint32
	}{
		{"album first", `{"SongName":"x","Privilege":1,"AlbumPrivilege":2}`, 2},
		{"row fallback", `{"SongName":"x","Privilege":1}`, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			results, err := Convert(KindSong, []byte(envelopeOK(`{"page":1,"lists":[`+tt.row+`]}`)))
			if err != nil {
				t.Fatal(err)
			}
			got := results.Value.(*domain.Page[domain.SearchSong]).Items[0].Privilege
			if got == nil || *got != tt.want {
				t.Fatalf("privilege = %v, want %d", got, tt.want)
			}
		})
	}
}

func TestConvertSongEmptyAndPage2(t *testing.T) {
	empty, err := Convert(KindSong, []byte(envelopeOK(`{"page":1,"pagesize":30,"total":0,"lists":[]}`)))
	if err != nil {
		t.Fatal(err)
	}
	p := empty.Value.(*domain.Page[domain.SearchSong])
	if len(p.Items) != 0 || p.Total == nil || *p.Total != 0 {
		t.Fatalf("empty page = %+v", p)
	}

	page2, err := Convert(KindSong, []byte(envelopeOK(`{"page":2,"pagesize":30,"total":40,"lists":[{"MixSongID":"1","SongName":"稻香"}]}`)))
	if err != nil {
		t.Fatal(err)
	}
	p2 := page2.Value.(*domain.Page[domain.SearchSong])
	if p2.Page == nil || *p2.Page != 2 || len(p2.Items) != 1 || p2.Items[0].Title != "稻香" {
		t.Fatalf("page2 = %+v", p2)
	}
}

// contracts.rs:1261-1279：MixSongID 缺失→空串，数字→字符串 id。
func TestConvertSongNumericAndMissingID(t *testing.T) {
	for _, tt := range []struct {
		row  string
		want string
	}{
		{`{"SongName":"x"}`, ""},
		{`{"MixSongID":32144422,"SongName":"x"}`, "32144422"},
	} {
		results, err := Convert(KindSong, []byte(envelopeOK(`{"page":1,"lists":[`+tt.row+`]}`)))
		if err != nil {
			t.Fatal(err)
		}
		p := results.Value.(*domain.Page[domain.SearchSong])
		if len(p.Items) != 1 || p.Items[0].ID != tt.want {
			t.Fatalf("id = %q, want %q (row %s)", p.Items[0].ID, tt.want, tt.row)
		}
	}
}

// contracts.rs:2100-2114：IsOriginal 0/1/其它 → false/true/nil。
func TestConvertOriginalFlag(t *testing.T) {
	for _, tt := range []struct {
		wire string
		want *bool
	}{
		{`0`, boolPtr(false)},
		{`1`, boolPtr(true)},
		{`2`, nil},
	} {
		results, err := Convert(KindSong, []byte(envelopeOK(`{"page":1,"lists":[{"SongName":"x","IsOriginal":`+tt.wire+`}]}`)))
		if err != nil {
			t.Fatal(err)
		}
		got := results.Value.(*domain.Page[domain.SearchSong]).Items[0].Original
		if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
			t.Fatalf("IsOriginal=%s → %v, want %v", tt.wire, got, tt.want)
		}
	}
}

// 其余五种 kind 的解码冒烟。
func TestConvertOtherKinds(t *testing.T) {
	cases := []struct {
		kind  SearchKind
		body  string
		kindV string
	}{
		{KindAlbum, envelopeOK(`{"page":1,"lists":[{"albumid":7,"albumname":"A","singers":[{"id":1,"name":"n"}],"img":"t{s}","songcount":10,"publish_time":"2020"}]}`), domain.ResultsAlbums},
		{KindAuthor, envelopeOK(`{"page":1,"lists":[{"AuthorId":3520,"AuthorName":"周杰伦","Avatar":"a","AlbumCount":15,"AudioCount":100,"FansNum":999}]}`), domain.ResultsArtists},
		{KindSpecial, envelopeOK(`{"page":1,"lists":[{"specialid":8,"specialname":"S","gid":"g","suid":"u","nickname":"n","img":"c","song_count":5,"play_count":"123"}]}`), domain.ResultsPlaylists},
		{KindLyric, envelopeOK(`{"page":1,"lists":[{"MixSongID":32144422,"FileHash":"h","SongName":"歌","Singers":[],"AlbumID":"a","TimeLength":200,"Image":"i","Privilege":10,"Lyric": "词","HQFileHash":"x","trans_param":{"qualitymap":{"attr0":1}}}]}`), domain.ResultsLyrics},
		{KindMv, envelopeOK(`{"page":1,"lists":[{"MvID":9,"MvHash":"mh","MvName":"mv","Duration":180,"Pic":"p"}]}`), domain.ResultsMvs},
	}
	for _, tt := range cases {
		results, err := Convert(tt.kind, []byte(tt.body))
		if err != nil {
			t.Fatalf("%s: %v", tt.kindV, err)
		}
		if results.Kind != tt.kindV {
			t.Fatalf("%s kind = %q", tt.kindV, results.Kind)
		}
	}
	// 具体字段抽查。
	author, _ := Convert(KindAuthor, []byte(cases[1].body))
	a := author.Value.(*domain.Page[domain.ArtistSummary]).Items[0]
	if a.ID == nil || *a.ID != 3520 {
		t.Fatalf("author id = %v", a.ID)
	}
	lyric, _ := Convert(KindLyric, []byte(cases[3].body))
	l := lyric.Value.(*domain.Page[domain.LyricHit]).Items[0]
	if l.Song.ID != "32144422" || l.Song.AlbumTitle != nil {
		t.Fatalf("lyric song = %+v", l.Song)
	}
}

// status/error_code 失败分支映射 business（contracts.rs:118-124）。
func TestConvertBusinessFailure(t *testing.T) {
	for _, body := range []string{
		`{"status":2,"error_code":152,"msg":"private","data":{}}`,
		`{"status":0,"error_code":36001,"data":{}}`,
	} {
		_, err := Convert(KindSong, []byte(body))
		apiErr, ok := err.(*apierr.ApiError)
		if !ok || apiErr.Kind != apierr.KindBusiness {
			t.Fatalf("%s: got %T %v", body, err, err)
		}
		if apiErr.Code == nil {
			t.Fatalf("%s: missing code", body)
		}
		if strings.Contains(apiErr.Error(), "private") {
			t.Fatalf("error leaked upstream message: %v", apiErr)
		}
	}
}

// Execute 输出 tagged 形状 {"kind":"songs","page":{...}}。
func TestExecuteJSONShape(t *testing.T) {
	fake := &fakeClient{response: []byte(songJSON)}
	out, err := Execute(context.Background(), fake, fixtureIdentity(), query(KindSong))
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(out, &obj); err != nil {
		t.Fatal(err)
	}
	var kind string
	if err := json.Unmarshal(obj["kind"], &kind); err != nil || kind != "songs" {
		t.Fatalf("kind = %q err=%v", kind, err)
	}
	var page map[string]json.RawMessage
	if err := json.Unmarshal(obj["page"], &page); err != nil {
		t.Fatalf("page decode err=%v", err)
	}
	if len(page["items"]) == 0 {
		t.Fatalf("page has no items: %s", obj["page"])
	}
	if !strings.Contains(string(out), `"kind":"songs"`) || !strings.Contains(string(out), `"page":{`) {
		t.Fatalf("bad shape: %s", out)
	}
}

// 辅助。
func envelopeOK(data string) string {
	return `{"status":1,"error_code":0,"data":` + data + `}`
}

func fixtureIdentityJSON() []byte {
	return []byte(envelopeOK(`{"page":1,"lists":[]}`))
}

func boolPtr(b bool) *bool { return &b }
