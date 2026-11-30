package domain

import (
	"encoding/json"
	"testing"
)

// 样本形状对齐 domain.rs:142-344（Profile / AccountSession / LoginAuthorization /
// QrLoginStatus / LoginDevice / SocialPage 等）的 Serialize 输出；取值参照
// api/user_detail/convert_test.go 的真机 profile 样本与 api/login_qr_check/convert_test.go。

// TestProfileDecode：数字字符串、null 可选字段、身份布尔与授权列表。
func TestProfileDecode(t *testing.T) {
	raw := `{"id":"900000","nickname":"测试用户","avatar_url":"https://example.com/a.png",
	         "gender":"2","vip_type":0,"follows":null,"fans":"20","biography":"你好",
	         "friends":3,"grade":5,"listening_minutes":"999","visitors":9,
	         "registered_at_seconds":1742865589,"province":"广东","city":"广州",
	         "ip_location":"","birthday":"2000-01-01",
	         "identity":{"actor_code":0,"business_code":null,"star_code":1,
	                     "singer_code":0,"legacy_star_code":-1,"talent_bits":2,
	                     "actor":false,"business":false,"star":true,"singer":false,
	                     "authorizations":null,"talent_authorizations":["达人"],
	                     "singer_authorizations":[]}}`
	var p Profile
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if p.ID != 900000 {
		t.Fatalf("id=%d，数字字符串应精确解出", p.ID)
	}
	if p.Nickname != "测试用户" || p.AvatarURL != "https://example.com/a.png" {
		t.Fatalf("nickname/avatar=%q/%q", p.Nickname, p.AvatarURL)
	}
	if p.Gender == nil || *p.Gender != 2 || p.VIPType == nil || *p.VIPType != 0 {
		t.Fatalf("gender/vip=%v/%v", p.Gender, p.VIPType)
	}
	if p.Follows != nil {
		t.Fatalf("follows=null 应为 nil: %v", p.Follows)
	}
	if p.Fans == nil || *p.Fans != 20 {
		t.Fatalf("fans=%v", p.Fans)
	}
	if p.ListeningMinutes == nil || *p.ListeningMinutes != 999 {
		t.Fatalf("listening_minutes=%v", p.ListeningMinutes)
	}
	if p.RegisteredAtSeconds == nil || *p.RegisteredAtSeconds != 1742865589 {
		t.Fatalf("registered_at_seconds=%v", p.RegisteredAtSeconds)
	}
	if p.Province != "广东" || p.City != "广州" || p.IPLocation != "" || p.Birthday != "2000-01-01" {
		t.Fatalf("地区字段=%+v", p)
	}

	id := p.Identity
	if id.ActorCode == nil || *id.ActorCode != 0 || id.StarCode == nil || *id.StarCode != 1 {
		t.Fatalf("identity codes=%+v", id)
	}
	if id.BusinessCode != nil {
		t.Fatalf("business_code=null 应为 nil: %v", id.BusinessCode)
	}
	// legacy_star_code 是有符号：-1 原样保留。
	if id.LegacyStarCode == nil || *id.LegacyStarCode != -1 {
		t.Fatalf("legacy_star_code=%v", id.LegacyStarCode)
	}
	if !id.Star || id.Actor || id.Business || id.Singer {
		t.Fatalf("身份布尔=%+v", id)
	}
	// 列表字段：null → 空 slice，[] → 空 slice，都非 nil。
	if id.Authorizations == nil || len(id.Authorizations) != 0 {
		t.Fatalf("authorizations=null 应为空 slice: %#v", id.Authorizations)
	}
	if len(id.TalentAuthorizations) != 1 || id.TalentAuthorizations[0] != "达人" {
		t.Fatalf("talent_authorizations=%v", id.TalentAuthorizations)
	}
	if id.SingerAuthorizations == nil || len(id.SingerAuthorizations) != 0 {
		t.Fatalf("singer_authorizations 空数组应为非 nil: %#v", id.SingerAuthorizations)
	}
}

// TestProfileMissingIdentity：identity 缺失时为零值（serde default），
// 不 panic 也不伪造。
func TestProfileMissingIdentity(t *testing.T) {
	var p Profile
	if err := json.Unmarshal([]byte(`{"id":1,"nickname":"n"}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.ID != 1 || p.Nickname != "n" || p.Gender != nil {
		t.Fatalf("profile=%+v", p)
	}
	if p.Identity.Actor || p.Identity.Star || p.Identity.Authorizations != nil {
		t.Fatalf("缺失 identity 应为零值: %+v", p.Identity)
	}
}

// TestLoginDTOs：AccountSession 的 refresh_credential 必填；LoginAuthorization
// 的 refresh/expiry 可空（首次登录可能没有）。
func TestLoginDTOs(t *testing.T) {
	var s AccountSession
	raw := `{"user_id":"900001","token":"TOK","refresh_credential":"RC",
	         "expires_at_seconds":"99","nickname":"nick","avatar_url":"a"}`
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	if s.UserID != 900001 || s.Token != "TOK" || s.RefreshCredential != "RC" ||
		s.ExpiresAtSeconds == nil || *s.ExpiresAtSeconds != 99 {
		t.Fatalf("session=%+v", s)
	}

	var a LoginAuthorization
	raw = `{"user_id":1,"token":"t","refresh_credential":null,
	         "expires_at_seconds":null,"nickname":"n","avatar_url":"a"}`
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatal(err)
	}
	if a.UserID != 1 || a.Token != "t" || a.Nickname != "n" {
		t.Fatalf("authorization=%+v", a)
	}
	// 未知的刷新凭证/过期时间保持 nil，绝不补零。
	if a.RefreshCredential != nil || a.ExpiresAtSeconds != nil {
		t.Fatalf("未知凭证应保持 nil: %+v", a)
	}

	// 有值时序列化保留（LoginAuthorization 无 omitempty）。
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var shape map[string]any
	if err := json.Unmarshal(b, &shape); err != nil {
		t.Fatal(err)
	}
	if v, ok := shape["refresh_credential"]; !ok || v != nil {
		t.Fatalf("refresh_credential 应序列化为 null: %s", b)
	}
}

// TestQrLoginStatus：state 是 snake_case 枚举；authorization 缺省时
// 不出现在序列化里（domain.rs:230-243）。
func TestQrLoginStatus(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		state QrLoginState
	}{
		{`{"state":"waiting"}`, QrStateWaiting},
		{`{"state":"scanned"}`, QrStateScanned},
		{`{"state":"expired"}`, QrStateExpired},
		{`{"state":"authorized","authorization":{"user_id":"42","token":"t",
		  "nickname":"n","avatar_url":"a"}}`, QrStateAuthorized},
	} {
		var q QrLoginStatus
		if err := json.Unmarshal([]byte(tc.raw), &q); err != nil {
			t.Fatalf("%s: %v", tc.raw, err)
		}
		if q.State != tc.state {
			t.Fatalf("%s: state=%q", tc.raw, q.State)
		}
	}

	var waiting QrLoginStatus
	if err := json.Unmarshal([]byte(`{"state":"waiting"}`), &waiting); err != nil {
		t.Fatal(err)
	}
	if waiting.Authorization != nil {
		t.Fatalf("waiting 不应带 authorization: %+v", waiting.Authorization)
	}
	encoded, err := json.Marshal(waiting)
	if err != nil {
		t.Fatal(err)
	}
	var shape map[string]any
	if err := json.Unmarshal(encoded, &shape); err != nil {
		t.Fatal(err)
	}
	if _, ok := shape["authorization"]; ok {
		t.Fatalf("缺省 authorization 不应序列化: %s", encoded)
	}

	var authorized QrLoginStatus
	raw := `{"state":"authorized","authorization":{"user_id":"42","token":"t",
	         "nickname":"n","avatar_url":"a"}}`
	if err := json.Unmarshal([]byte(raw), &authorized); err != nil {
		t.Fatal(err)
	}
	if authorized.Authorization == nil || authorized.Authorization.UserID != 42 ||
		authorized.Authorization.Token != "t" {
		t.Fatalf("authorization=%+v", authorized.Authorization)
	}
}

// TestRegisteredDeviceAndLoginDevice：DFID 与设备列表的可空数值字段。
func TestRegisteredDeviceAndLoginDevice(t *testing.T) {
	var d RegisteredDevice
	if err := json.Unmarshal([]byte(`{"dfid":"DFID-123"}`), &d); err != nil {
		t.Fatal(err)
	}
	if d.DFID != "DFID-123" {
		t.Fatalf("dfid=%q", d.DFID)
	}

	var ld LoginDevice
	raw := `{"id":"i","transport_fingerprint":"fp","model":"m","platform":"p",
	         "location":"l","login_type":"-1","active_at_seconds":1,
	         "new_at_seconds":null,"app_id":2,"client_version":"3","current":true}`
	if err := json.Unmarshal([]byte(raw), &ld); err != nil {
		t.Fatal(err)
	}
	if ld.ID != "i" || ld.TransportFingerprint != "fp" || ld.Model != "m" ||
		ld.Platform != "p" || ld.Location != "l" {
		t.Fatalf("device=%+v", ld)
	}
	// login_type 有符号：-1 保留；client_version 数字字符串。
	if ld.LoginType == nil || *ld.LoginType != -1 {
		t.Fatalf("login_type=%v", ld.LoginType)
	}
	if ld.ClientVersion == nil || *ld.ClientVersion != 3 {
		t.Fatalf("client_version=%v", ld.ClientVersion)
	}
	if ld.NewAtSeconds != nil {
		t.Fatalf("new_at_seconds=null 应为 nil: %v", ld.NewAtSeconds)
	}
	if !ld.Current {
		t.Fatalf("current 应为 true")
	}
}

// TestSocialPageDecode：users 列表、可空计数、未映射条目保留原始 JSON。
func TestSocialPageDecode(t *testing.T) {
	raw := `{"users":[{"key":"k","user_id":"7","artist_id":null,
	                    "nickname":"n","avatar_url":"a","description":"d",
	                    "grade":"3","following":1,"mutual":"true",
	                    "visited_at_seconds":null,
	                    "identity":{"star":true},
	                    "membership":{"super_active":true,"deluxe_active":false},
	                    "identity_facts":{"identity_type":1,"star_code":"-2"}}],
	         "total":"2","next_page":3,"visitor_count":null,
	         "list_revision":"4","unmapped_entries":{"a":1}}`
	var p SocialPage
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if len(p.Users) != 1 {
		t.Fatalf("users=%+v", p.Users)
	}
	u := p.Users[0]
	if u.Key != "k" || u.UserID != 7 || u.Nickname != "n" {
		t.Fatalf("user=%+v", u)
	}
	if u.ArtistID != nil {
		t.Fatalf("artist_id=null 应为 nil: %v", u.ArtistID)
	}
	// following/mutual 是 Option<bool>：数字 1 与字符串 "true" 都成立。
	if u.Following == nil || !*u.Following || u.Mutual == nil || !*u.Mutual {
		t.Fatalf("following/mutual=%v/%v", u.Following, u.Mutual)
	}
	if u.VisitedAtSeconds != nil {
		t.Fatalf("visited_at_seconds=null 应为 nil: %v", u.VisitedAtSeconds)
	}
	if !u.Membership.SuperActive || u.Membership.DeluxeActive {
		t.Fatalf("membership=%+v", u.Membership)
	}
	// star_code 是有符号：-2 保留。
	if u.IdentityFacts.IdentityType == nil || *u.IdentityFacts.IdentityType != 1 ||
		u.IdentityFacts.StarCode == nil || *u.IdentityFacts.StarCode != -2 {
		t.Fatalf("identity_facts=%+v", u.IdentityFacts)
	}
	if p.Total == nil || *p.Total != 2 || p.NextPage == nil || *p.NextPage != 3 ||
		p.ListRevision == nil || *p.ListRevision != 4 || p.VisitorCount != nil {
		t.Fatalf("page=%+v", p)
	}
	// unmapped_entries 是 Option<Value>：原样保留 JSON。
	if string(p.UnmappedEntries) != `{"a":1}` {
		t.Fatalf("unmapped_entries=%s", p.UnmappedEntries)
	}

	// users=null → 空 slice；unmapped_entries 缺失 → nil。
	var empty SocialPage
	if err := json.Unmarshal([]byte(`{"users":null}`), &empty); err != nil {
		t.Fatal(err)
	}
	if empty.Users == nil || len(empty.Users) != 0 {
		t.Fatalf("users=null 应为空 slice: %#v", empty.Users)
	}
	if empty.UnmappedEntries != nil {
		t.Fatalf("缺失 unmapped_entries 应为 nil: %s", empty.UnmappedEntries)
	}
}
