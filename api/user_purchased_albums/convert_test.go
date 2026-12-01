package user_purchased_albums

import "testing"

const albumsRaw = `{"status":1,"error_code":0,"data":{"total":3,"goods":[
  {"album_id":88,"album_name":"叶惠美","singer_name":"周杰伦","cover":"https://img/{size}/b.jpg","is_publish":1,"future":5},
  {"album_id":0,"album_name":"","singer_name":"","cover":""}
]}}`

func TestConvertPurchasedAlbums(t *testing.T) {
	p, err := Convert([]byte(albumsRaw), 1, 20)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if p.Total == nil || *p.Total != 3 || len(p.Items) != 2 {
		t.Fatalf("分页不符: %+v", p)
	}
	a := p.Items[0]
	if a.ID == nil || *a.ID != 88 || a.Title != "叶惠美" || len(a.Artists) != 1 || a.Artists[0].Name != "周杰伦" {
		t.Fatalf("专辑不符: %+v", a)
	}
	if a.CoverURL != "https://img/400/b.jpg" || a.PublicationCode == nil || *a.PublicationCode != 1 {
		t.Fatalf("封面/出版码不符: %+v", a)
	}
	if _, ok := a.ProviderExtension["future"]; !ok {
		t.Fatal("未知字段应进 extension")
	}
	empty := p.Items[1]
	if empty.ID != nil || len(empty.Artists) != 0 || empty.Title != "" {
		t.Fatalf("稀疏行不符: %+v", empty)
	}
}

func TestConvertErrors(t *testing.T) {
	cases := []string{
		`{"status":0,"error_code":20017,"data":{}}`,
		`{"status":0,"error_code":35005,"data":{}}`,
		`{"error_code":0,"data":{}}`,
		`{"status":1,"error_code":0,"data":[]}`,
	}
	for _, raw := range cases {
		if _, err := Convert([]byte(raw), 1, 20); err == nil {
			t.Fatalf("应报错: %s", raw)
		}
	}
}
