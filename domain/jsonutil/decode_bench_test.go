package jsonutil

import "testing"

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
