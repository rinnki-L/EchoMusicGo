package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

// 本文件的样本字段与取值取自真机抓包/契约测试，键名换成上游 serde 输出
// （即 domain DTO 契约名，domain.rs:20-140）：
//   - 歌曲行：api/top_song/convert_test.go（真机 new-songs 样本）、
//     api/search/search.go 的 wireSong→SongSummary 映射；
//   - 专辑/歌手/歌单行：api/search/search.go:491-572；
//   - 热词：api/search_hot/op_test.go。
// DTO 是 api 的**输出**契约，故这里直接按上游 Serialize 形态喂 JSON。

// TestSongSummaryDecode 覆盖：数字字符串、null 可选字段、缺字段、
// 空数组 vs null、时长字段、非文本形态的 title。
func TestSongSummaryDecode(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want func(t *testing.T, s SongSummary)
	}{
		{
			name: "full_numeric_strings",
			// 取值对齐 top_song/convert_test.go 真机样本（265000ms、privilege 8）。
			raw: `{"id":"100","hash":"MAINHASH","title":"歌","artists":[{"id":"5","name":"歌手"}],
			      "album_id":"ALB","album_title":"专辑","duration_ms":"265000",
			      "cover_url":"https://img/240/c.jpg","privilege":"8"}`,
			want: func(t *testing.T, s SongSummary) {
				if s.ID != "100" || s.Hash != "MAINHASH" || s.Title != "歌" {
					t.Fatalf("summary=%+v", s)
				}
				if s.AlbumID != "ALB" || s.AlbumTitle == nil || *s.AlbumTitle != "专辑" {
					t.Fatalf("album=%+v", s)
				}
				if s.DurationMS == nil || *s.DurationMS != 265000 {
					t.Fatalf("duration_ms=%v，数字字符串应精确解出", s.DurationMS)
				}
				if s.Privilege == nil || *s.Privilege != 8 {
					t.Fatalf("privilege=%v", s.Privilege)
				}
				if len(s.Artists) != 1 || s.Artists[0].ID == nil || *s.Artists[0].ID != 5 ||
					s.Artists[0].Name != "歌手" {
					t.Fatalf("artists=%+v", s.Artists)
				}
			},
		},
		{
			name: "null_optionals",
			raw: `{"id":"1","title":"t","artists":null,"album_title":null,
			      "duration_ms":null,"privilege":null}`,
			want: func(t *testing.T, s SongSummary) {
				if s.AlbumTitle != nil || s.DurationMS != nil || s.Privilege != nil {
					t.Fatalf("null 可选字段应为 nil: %+v", s)
				}
				// 列表字段 null → 空 slice（response.rs list 语义），不是 nil。
				if s.Artists == nil || len(s.Artists) != 0 {
					t.Fatalf("artists 应为空 slice: %#v", s.Artists)
				}
			},
		},
		{
			name: "missing_fields",
			raw:  `{"id":"1"}`,
			want: func(t *testing.T, s SongSummary) {
				// serde default：缺失键保持零值；slice 保持 nil。
				if s.Title != "" || s.Artists != nil || s.DurationMS != nil {
					t.Fatalf("缺失字段应零值: %+v", s)
				}
			},
		},
		{
			name: "empty_array_vs_null",
			raw:  `{"artists":[]}`,
			want: func(t *testing.T, s SongSummary) {
				if s.Artists == nil || len(s.Artists) != 0 {
					t.Fatalf("空数组应为非 nil 空 slice: %#v", s.Artists)
				}
			},
		},
		{
			name: "scientific_duration",
			// 真实 ipmap/时长字段出现过科学计数法 token。
			raw: `{"duration_ms":"2.8162962909184e+14"}`,
			want: func(t *testing.T, s SongSummary) {
				if s.DurationMS == nil || *s.DurationMS != 281629629091840 {
					t.Fatalf("duration_ms=%v，科学计数法应精确解码", s.DurationMS)
				}
			},
		},
		{
			name: "bad_optional_values_stay_nil",
			// 可选字段坏值（空串/对象/负数）→ nil，不连坐整行。
			raw: `{"duration_ms":"","privilege":{},"id":-1,"title":{"x":1}}`,
			want: func(t *testing.T, s SongSummary) {
				if s.DurationMS != nil || s.Privilege != nil {
					t.Fatalf("坏可选值应 nil: %+v", s)
				}
				// 文本字段是 response::text：对象 → 空串；数字 → 精确文本。
				if s.Title != "" || s.ID != "-1" {
					t.Fatalf("文本语义不符: id=%q title=%q", s.ID, s.Title)
				}
			},
		},
		{
			name: "cover_template_kept_raw",
			// 解码阶段不归一化 URL；归一化由 domain.CoverURL 在 convert 里做。
			raw: `{"cover_url":"http://img/{size}/c.jpg"}`,
			want: func(t *testing.T, s SongSummary) {
				if s.CoverURL != "http://img/{size}/c.jpg" {
					t.Fatalf("cover_url=%q", s.CoverURL)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var s SongSummary
			if err := json.Unmarshal([]byte(tc.raw), &s); err != nil {
				t.Fatalf("解码失败: %v", err)
			}
			tc.want(t, s)
		})
	}
}

// 数值越界是硬错误，即使字段是可选指针（response_properties overflow）。
// 只有 JSON 数字 token 才算「值越界」；数字字符串解析失败按普通类型不符
// 处理（可选字段 → nil），与 jsonutil.integerLiteralOutOfRange 的判定一致。
func TestSongSummaryOverflowIsError(t *testing.T) {
	for _, raw := range []string{
		`{"duration_ms":18446744073709551616}`,
		`{"privilege":4294967296}`, // u32 越界
	} {
		var s SongSummary
		if err := json.Unmarshal([]byte(raw), &s); err == nil {
			t.Fatalf("%s 应报数值越界", raw)
		}
	}

	var s SongSummary
	if err := json.Unmarshal([]byte(`{"duration_ms":"18446744073709551616"}`), &s); err != nil {
		t.Fatalf("数字字符串越界不应让整行失败: %v", err)
	}
	if s.DurationMS != nil {
		t.Fatalf("越界字符串应落 nil: %v", *s.DurationMS)
	}
}

// TestPageDecode 覆盖 wire 键 pagesize 与 DTO 键 page_size 的兼容、
// 分页字段的数字字符串、items 的 null/{} /缺失三种形态。
func TestPageDecode(t *testing.T) {
	t.Run("wire_pagesize", func(t *testing.T) {
		var p Page[SongSummary]
		raw := `{"page":"1","pagesize":"30","total":"2","items":[{"id":"a"},{"id":"b"}]}`
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		if p.Page == nil || *p.Page != 1 || p.PageSize == nil || *p.PageSize != 30 ||
			p.Total == nil || *p.Total != 2 || len(p.Items) != 2 {
			t.Fatalf("page=%+v", p)
		}
	})

	t.Run("page_size_wins_over_pagesize", func(t *testing.T) {
		// 两个键同时存在时保留 DTO 拼写（search.rs WirePage.pagesize 归一）。
		var p Page[SongSummary]
		if err := json.Unmarshal([]byte(`{"pagesize":30,"page_size":10}`), &p); err != nil {
			t.Fatal(err)
		}
		if p.PageSize == nil || *p.PageSize != 10 {
			t.Fatalf("page_size=%v，应优先 page_size", p.PageSize)
		}
	})

	t.Run("items_null_empty_object_missing", func(t *testing.T) {
		for _, tc := range []struct {
			raw     string
			wantNil bool
			wantLen int
		}{
			{`{"items":null}`, false, 0},
			{`{"items":{}}`, false, 0},
			{`{"items":[]}`, false, 0},
			{`{}`, true, 0},
		} {
			var p Page[SongSummary]
			if err := json.Unmarshal([]byte(tc.raw), &p); err != nil {
				t.Fatalf("%s: %v", tc.raw, err)
			}
			if (p.Items == nil) != tc.wantNil || len(p.Items) != tc.wantLen {
				t.Fatalf("%s: items=%#v", tc.raw, p.Items)
			}
		}
	})
}

// TestSearchSongFlatten：SongSummary 用匿名嵌入表达 #[serde(flatten)]，
// 歌曲自身键与 audio_id/metadata/original 平铺在同一层。
func TestSearchSongFlatten(t *testing.T) {
	raw := `{"audio_id":"9","id":"100","hash":"MAIN","title":"歌",
	         "artists":[{"id":5,"name":"歌手"},{"id":null,"name":"B"}],
	         "album_id":"ALB","album_title":null,"duration_ms":265000,
	         "cover_url":"https://img/240/c.jpg","privilege":8,
	         "metadata":{"payment_type":"2","failure_code":3,"old_copyright_code":null,
	                     "originality_code":1,"rights":null,
	                     "resources":[{"quality":"320","hash":"HQ","size_bytes":"100",
	                                   "duration_ms":265000,"bit_rate_bps":320000,
	                                   "extension":"mp3","privilege":7,
	                                   "payment_type":2,"failure_code":3,"download_status":0}]},
	         "original":1,"original_code":"1"}`
	var s SearchSong
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	if s.AudioID == nil || *s.AudioID != 9 {
		t.Fatalf("audio_id=%v", s.AudioID)
	}
	if s.ID != "100" || s.Title != "歌" || s.DurationMS == nil || *s.DurationMS != 265000 {
		t.Fatalf("平铺的 SongSummary 未解出: %+v", s.SongSummary)
	}
	if len(s.Artists) != 2 || s.Artists[1].ID != nil {
		t.Fatalf("artists=%+v", s.Artists)
	}
	if s.Metadata.PaymentType == nil || *s.Metadata.PaymentType != 2 ||
		s.Metadata.FailureCode == nil || *s.Metadata.FailureCode != 3 ||
		s.Metadata.OldCopyrightCode != nil {
		t.Fatalf("metadata=%+v", s.Metadata)
	}
	if len(s.Metadata.Resources) != 1 {
		t.Fatalf("resources=%+v", s.Metadata.Resources)
	}
	if r := s.Metadata.Resources[0]; r.Quality != "320" || r.SizeBytes == nil ||
		*r.SizeBytes != 100 || r.BitRateBPS == nil || *r.BitRateBPS != 320000 {
		t.Fatalf("resource=%+v", r)
	}
	// original 走 util/numeric 的 0/1 语义，数字 1 与字符串 "1" 都成立。
	if s.Original == nil || !*s.Original || s.OriginalCode == nil || *s.OriginalCode != 1 {
		t.Fatalf("original=%v code=%v", s.Original, s.OriginalCode)
	}

	// 序列化形状：flatten 字段仍平铺（api/search 的 marshalResults 依赖它）。
	encoded, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var shape map[string]any
	if err := json.Unmarshal(encoded, &shape); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"audio_id", "id", "title", "duration_ms", "metadata", "original"} {
		if _, ok := shape[key]; !ok {
			t.Fatalf("序列化缺少平铺键 %q: %s", key, encoded)
		}
	}
	if _, nested := shape["song"]; nested {
		t.Fatalf("SongSummary 不应嵌成 song 对象: %s", encoded)
	}
}

// TestSearchResultsKind：tagged enum 的 kind 由 domain 承载；page 载荷由
// api/search 按上游形状编解码（domain 不解析 Value）。
func TestSearchResultsKind(t *testing.T) {
	var r SearchResults
	if err := json.Unmarshal([]byte(`{"kind":"playlists","page":{"page":1}}`), &r); err != nil {
		t.Fatal(err)
	}
	if r.Kind != ResultsPlaylists {
		t.Fatalf("kind=%q", r.Kind)
	}
	for _, kind := range []string{
		ResultsSongs, ResultsAlbums, ResultsArtists,
		ResultsPlaylists, ResultsLyrics, ResultsMvs,
	} {
		if kind != strings.ToLower(kind) {
			t.Fatalf("kind 常量必须是 snake_case: %q", kind)
		}
	}
}

// TestSummaryRows：专辑/歌手/歌单/MV/歌词命中/热词都按同一套宽容纪律解码。
func TestSummaryRows(t *testing.T) {
	t.Run("album", func(t *testing.T) {
		var a AlbumSummary
		raw := `{"id":"6409645","title":"叶惠美","artists":null,
		         "cover_url":"http://img/240/c.jpg","song_count":"5","published_at":"2003-07-31"}`
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			t.Fatal(err)
		}
		if a.ID == nil || *a.ID != 6409645 || a.SongCount == nil || *a.SongCount != 5 ||
			a.PublishedAt != "2003-07-31" || a.Artists == nil {
			t.Fatalf("album=%+v", a)
		}
	})

	t.Run("artist", func(t *testing.T) {
		var a ArtistSummary
		raw := `{"id":3520,"name":"周杰伦","avatar_url":"http://img/240/a.jpg",
		         "album_count":"2","song_count":3,"fans":null}`
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			t.Fatal(err)
		}
		if a.ID == nil || *a.ID != 3520 || a.AlbumCount == nil || *a.AlbumCount != 2 ||
			a.SongCount == nil || *a.SongCount != 3 || a.Fans != nil {
			t.Fatalf("artist=%+v", a)
		}
	})

	t.Run("playlist", func(t *testing.T) {
		var p PlaylistSummary
		raw := `{"id":"1","global_id":"gid","title":"列表","creator_id":"c",
		         "creator_name":"n","cover_url":"u","song_count":2,"play_count":"3"}`
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		if p.ID == nil || *p.ID != 1 || p.PlayCount == nil || *p.PlayCount != 3 ||
			p.GlobalID != "gid" || p.CreatorName != "n" {
			t.Fatalf("playlist=%+v", p)
		}
	})

	t.Run("lyric_hit", func(t *testing.T) {
		var l LyricHit
		raw := `{"song":{"id":"32100648","hash":"h","title":"以父之名"},
		         "metadata":{"payment_type":2},"lyric_id":"77","excerpt":"歌词片段"}`
		if err := json.Unmarshal([]byte(raw), &l); err != nil {
			t.Fatal(err)
		}
		if l.Song.ID != "32100648" || l.LyricID == nil || *l.LyricID != 77 ||
			l.Excerpt != "歌词片段" || l.Metadata.PaymentType == nil {
			t.Fatalf("lyric hit=%+v", l)
		}
	})

	t.Run("mv", func(t *testing.T) {
		var m MvSummary
		raw := `{"id":"5","hash":"vh","title":"mv","artists":[],"duration_ms":"1000",
		         "thumbnail_file":"f.jpg"}`
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		if m.ID == nil || *m.ID != 5 || m.DurationMS == nil || *m.DurationMS != 1000 ||
			m.Artists == nil || m.ThumbnailFile != "f.jpg" {
			t.Fatalf("mv=%+v", m)
		}
	})

	t.Run("hot_keyword_and_group", func(t *testing.T) {
		// 取值对齐 api/search_hot/op_test.go 的真机热词样本。
		var g HotSearchGroup
		raw := `{"title":"热搜榜","keywords":[
		          {"keyword":"周杰伦","reason":"热","kind":"3","icon":1,
		           "jump_url":"j","json_url":"u"},
		          {"keyword":"晴天","reason":"","kind":null,"icon":null,
		           "jump_url":"","json_url":""}]}`
		if err := json.Unmarshal([]byte(raw), &g); err != nil {
			t.Fatal(err)
		}
		if g.Title != "热搜榜" || len(g.Keywords) != 2 {
			t.Fatalf("group=%+v", g)
		}
		if g.Keywords[0].Kind == nil || *g.Keywords[0].Kind != 3 ||
			g.Keywords[0].Icon == nil || *g.Keywords[0].Icon != 1 {
			t.Fatalf("keyword[0]=%+v", g.Keywords[0])
		}
		if g.Keywords[1].Kind != nil || g.Keywords[1].Icon != nil {
			t.Fatalf("keyword[1] 应为 nil: %+v", g.Keywords[1])
		}

		var empty HotSearchGroup
		if err := json.Unmarshal([]byte(`{"title":"t","keywords":null}`), &empty); err != nil {
			t.Fatal(err)
		}
		if empty.Keywords == nil {
			t.Fatal("keywords=null 应为空 slice")
		}
	})
}

// TestCoverURL 对齐 domain.rs:182-184：只把 {size} 模板替换成 240。
func TestCoverURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://img/{size}/c.jpg", "https://img/240/c.jpg"},
		{"https://img/{size}/{size}.jpg", "https://img/240/240.jpg"},
		{"https://img/400/c.jpg", "https://img/400/c.jpg"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := CoverURL(tc.in); got != tc.want {
			t.Errorf("CoverURL(%q)=%q，期望 %q", tc.in, got, tc.want)
		}
	}
}
