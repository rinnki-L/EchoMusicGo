package user_follow

import (
	"testing"

	"probe/apierr"
)

const samplePage = `{"status":1,"error_code":0,"data":{"total":"3","lists":[
{"userid":9007199254741001,"nickname":"张三","pic":"http://a/1.png","source_desc":"同学","grade":5,"is_friend":1,"iden_type":1,"vip_type":6,"user_type":17,"kq_talent":2,"is_star":1},
{"userid":"0","nickname":"某歌手","pic":"http://a/2.png","source_desc":"","singerid":88},
{"userid":9007199254741003,"nickname":"李四","is_friend":2}
]}}`

func TestConvertMixedRows(t *testing.T) {
	page, apiErr := Convert([]byte(samplePage))
	if apiErr != nil {
		t.Fatalf("Convert: %v", apiErr)
	}
	if page.Total == nil || *page.Total != 3 {
		t.Fatalf("total=%v（数字字符串应精确解码）", page.Total)
	}
	if len(page.Users) != 3 {
		t.Fatalf("users=%d", len(page.Users))
	}
	u0 := page.Users[0]
	if u0.Key != "user:9007199254741001" || u0.UserID != 9007199254741001 {
		t.Fatalf("u0=%+v", u0)
	}
	if u0.Following == nil || !*u0.Following {
		t.Fatalf("userid>0 应 following=true: %v", u0.Following)
	}
	if u0.Mutual == nil || !*u0.Mutual {
		t.Fatalf("is_friend=1 应 mutual=true: %v", u0.Mutual)
	}
	if !u0.Membership.SuperActive || !u0.Membership.DeluxeActive {
		t.Fatalf("membership=%+v", u0.Membership)
	}
	if !u0.Identity.Singer || u0.Identity.TalentBits == nil || *u0.Identity.TalentBits != 2 {
		t.Fatalf("identity=%+v", u0.Identity)
	}
	// 纯歌手行：userid=0，保留 artist_id 且 key=artist:88，不制造账号 ID。
	u1 := page.Users[1]
	if u1.UserID != 0 || u1.ArtistID == nil || *u1.ArtistID != 88 {
		t.Fatalf("u1=%+v", u1)
	}
	if u1.Key != "artist:88" || !u1.Identity.Singer || u1.Following != nil {
		t.Fatalf("u1 key/identity/following=%q/%+v/%v", u1.Key, u1.Identity, u1.Following)
	}
	// 未知 is_friend=2 → mutual=nil（未知码不臆造 true/false）。
	u2 := page.Users[2]
	if u2.Mutual != nil {
		t.Fatalf("is_friend=2 应 nil: %v", u2.Mutual)
	}
}

func TestConvertUnidentifiedArtistKeyFallback(t *testing.T) {
	page, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":{"lists":[{"userid":0,"singerid":0}]}}`))
	if apiErr != nil {
		t.Fatalf("Convert: %v", apiErr)
	}
	if page.Users[0].Key != "unidentified:0" {
		t.Fatalf("key=%q", page.Users[0].Key)
	}
	if page.Total != nil {
		t.Fatalf("total 缺失应 nil: %v", page.Total)
	}
}

func TestConvertBusinessFailure(t *testing.T) {
	_, err := Convert([]byte(`{"status":0,"error_code":30001}`))
	if err == nil || err.Kind != apierr.KindBusiness || err.Code == nil || *err.Code != 30001 {
		t.Fatalf("应 business(30001): %v", err)
	}
}

func TestConvertBadDataShapes(t *testing.T) {
	for _, payload := range []string{
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":[]}`,
		`{"status":1,"error_code":0,"data":{"lists":"x"}}`,
		`{"status":1,"error_code":0}`,
		`{"status":1}`,
	} {
		if _, err := Convert([]byte(payload)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", payload, err)
		}
	}
}

func TestConvertEmptyAndNullLists(t *testing.T) {
	for _, payload := range []string{
		`{"status":1,"error_code":0,"data":{"lists":[]}}`,
		`{"status":1,"error_code":0,"data":{"lists":null}}`,
		`{"status":1,"error_code":0,"data":{"lists":{}}}`,
		`{"status":1,"error_code":0,"data":{}}`,
	} {
		page, err := Convert([]byte(payload))
		if err != nil {
			t.Fatalf("%s: %v", payload, err)
		}
		if len(page.Users) != 0 {
			t.Fatalf("%s: users=%d", payload, len(page.Users))
		}
	}
}
