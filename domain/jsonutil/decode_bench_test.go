package jsonutil

import (
	"fmt"
	"strings"
	"testing"
)

type benchSong struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Duration *uint64 `json:"duration"`
	Hash     string  `json:"hash"`
	AlbumID  *uint64 `json:"album_id"`
	Author   string  `json:"author"`
}

type benchPage struct {
	Total *uint64     `json:"total"`
	Items []benchSong `json:"lists"`
}

const benchPageJSON = `{"total":3,"lists":[
 {"id":"1","name":"晴天","duration":269000,"hash":"abc","album_id":9,"author":"周杰伦"},
 {"id":"2","name":"七里香","duration":"299000","hash":"def","album_id":10,"author":"周杰伦"},
 {"id":"3","name":"夜曲","duration":226000,"hash":"ghi","author":"周杰伦"}]}`

// JSON 解码是每个端点的共同出口；基准覆盖结构体+切片+可选数值。
func BenchmarkDecodePage(b *testing.B) {
	raw := []byte(benchPageJSON)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var page benchPage
		if err := Decode(raw, &page); err != nil {
			b.Fatal(err)
		}
	}
}

// benchPageJSON30 是 30 首的一页，验证 structFields 缓存对大页（每首一次反射
// 建表）的收益（3 首时只有 4 次建表，30 首时 31 次）。
var benchPageJSON30 = func() []byte {
	var sb strings.Builder
	sb.WriteString(`{"total":30,"lists":[`)
	for i := 0; i < 30; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, `{"id":"%d","name":"歌%d","duration":%d,"hash":"h%d","album_id":%d,"author":"歌手"}`,
			i, i, 180000+i*1000, i, i+1)
	}
	sb.WriteString(`]}`)
	return []byte(sb.String())
}()

func BenchmarkDecodePage30(b *testing.B) {
	raw := benchPageJSON30
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var page benchPage
		if err := Decode(raw, &page); err != nil {
			b.Fatal(err)
		}
	}
}
