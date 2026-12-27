package user_fans

import (
	"testing"

	"probe/apierr"
)

func TestConvertRows(t *testing.T) {
	raw := `{"status":1,"error_code":0,"data":{"total":2,"lists":[
{"userid":"1001","nickname":"粉丝A","pic":"p1","source_desc":"关注了你","grade":3,"is_friend":1,"user_type":17,"vip_type":6,"kq_talent":4,"is_star":1},
{"userid":1002,"is_friend":9}
]}}`
	page, err := Convert([]byte(raw))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if page.Total == nil || *page.Total != 2 || len(page.Users) != 2 {
		t.Fatalf("page=%+v", page)
	}
	a := page.Users[0]
	if a.Key != "user:1001" || a.UserID != 1001 || a.Following == nil || !*a.Following || a.Mutual == nil || !*a.Mutual {
		t.Fatalf("row0=%+v", a)
	}
	if !a.Membership.SuperActive || !a.Membership.DeluxeActive || !a.Identity.Singer {
		t.Fatalf("row0 membership/identity=%+v/%+v", a.Membership, a.Identity)
	}
	// 未知 is_friend=9 → following/mutual 都 nil。
	b := page.Users[1]
	if b.Following != nil || b.Mutual != nil {
		t.Fatalf("row1 following/mutual=%v/%v", b.Following, b.Mutual)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":31700}`)); err == nil ||
		err.Kind != apierr.KindBusiness || *err.Code != 31700 {
		t.Fatalf("business: %v", err)
	}
	for _, p := range []string{
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":{"lists":"x"}}`,
		`{"status":1,"error_code":0}`,
	} {
		if _, err := Convert([]byte(p)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s: %v", p, err)
		}
	}
}
