package services

// 「我的」页账号资料（user_detail + user_info + user_vip_detail）的编排测试。
// 全部走 fakeClient，不碰网络；断言三端点装配、字段映射与部分失败语义。

import (
	"context"
	"strings"
	"testing"
	"time"

	"probe/apierr"
	"probe/store"
)

const accountProfileJSON = `{"status":1,"error_code":0,"data":{
	"nickname":"听歌的人","pic":"https://img.example/p.jpg","gender":1,"vip_type":1,
	"follows":12,"fans":34,"descri":"简介","duration":135,"p_grade":7,
	"rtime":1600000000,"province":"广东","city":"深圳"
}}`

const accountIdentityJSON = `{"status":1,"error_code":0,"data":{
	"student_status":1,"student_school":"某大学","tags":"歌手,音乐人"
}}`

const accountVIPJSON = `{"status":1,"error_code":0,"data":{
	"userid":900001,"vip_type":1,"user_type":2,"svip_level":3,
	"vip_begin_time":"2026-01-02 00:00:00","vip_end_time":"2027-01-02 00:00:00",
	"su_vip_begin_time":"2026-03-04 00:00:00","su_vip_end_time":"2028-03-04 00:00:00"
}}`

// loginStore 写入账号凭证，让 Identity 合成登录快照（与 library_test 同一手法）。
func loginStore(t *testing.T) *store.Store {
	t.Helper()
	st := openStore(t)
	if err := st.Write(store.CredentialsFile, store.Credentials{UserID: 900001, Token: "TOK"}, true); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAccountOverviewMergesThreeEndpoints(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(accountProfileJSON), []byte(accountIdentityJSON), []byte(accountVIPJSON),
	}}
	svc := NewAccount(st, c)

	got, err := svc.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Nickname != "听歌的人" || got.AvatarURL != "https://img.example/p.jpg" || got.Biography != "简介" {
		t.Fatalf("资料映射不符: %+v", got)
	}
	if got.Badge != "超级会员 · 至 2028-03-04" {
		t.Fatalf("徽标应优先取超级会员到期，实际 %q", got.Badge)
	}
	facts := map[string]string{}
	for _, fact := range got.Facts {
		facts[fact.Label] = fact.Value
	}
	want := map[string]string{
		"地区":   "广东 深圳",
		"关注":   "12",
		"粉丝":   "34",
		"听歌时长": "2 小时 15 分",
		"等级":   "Lv.7",
		"注册时间": time.Unix(1600000000, 0).Format("2006-01-02"),
		"身份标签": "歌手、音乐人",
		"学生认证": "某大学",
		"会员等级": "3",
	}
	for label, value := range want {
		if facts[label] != value {
			t.Errorf("%s = %q，期望 %q", label, facts[label], value)
		}
	}
	if len(got.Failures) != 0 {
		t.Fatalf("全成功不应有失败项: %v", got.Failures)
	}

	if len(c.endpoints) != 3 {
		t.Fatalf("应调用三个端点，实际 %d", len(c.endpoints))
	}
	paths := []string{c.endpoints[0].Path, c.endpoints[1].Path, c.endpoints[2].Path}
	for i, wantPath := range []string{"/v3/get_my_info", "/v1/get_my_userinfo", "/v1/get_union_vip"} {
		if paths[i] != wantPath {
			t.Fatalf("端点 %d = %q，期望 %q", i, paths[i], wantPath)
		}
	}
	// 凭证纪律：portrait 由 apiutil 加密，请求体里不应出现明文 token。
	if len(c.endpoints[0].Body) == 0 || strings.Contains(string(c.endpoints[0].Body), "TOK") {
		t.Fatal("请求体应带 portrait 且不含明文 token")
	}
}

func TestAccountOverviewPartialFailureKeepsProfile(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(accountProfileJSON),
		[]byte(`{"status":0,"error_code":20018,"error_msg":"token invalid","data":null}`),
		[]byte(`{"status":0,"error_code":500,"error_msg":"boom","data":null}`),
	}}
	got, err := NewAccount(st, c).Overview(context.Background())
	if err != nil {
		t.Fatalf("部分失败不应整体报错: %v", err)
	}
	if got.Nickname != "听歌的人" {
		t.Fatalf("资料区应照常返回: %+v", got)
	}
	if len(got.Failures) != 2 {
		t.Fatalf("应记录两条失败，实际 %v", got.Failures)
	}
	if !strings.Contains(strings.Join(got.Failures, "|"), "身份标签") ||
		!strings.Contains(strings.Join(got.Failures, "|"), "会员信息") {
		t.Fatalf("失败项应带区块名: %v", got.Failures)
	}
	if got.Badge != "VIP 会员" {
		t.Fatalf("会员接口失败时应退回 vip_type 徽标，实际 %q", got.Badge)
	}
}

func TestAccountOverviewAllFailureReturnsError(t *testing.T) {
	st := loginStore(t)
	c := &fakeClient{responses: [][]byte{
		[]byte(`{"status":0,"error_code":20018,"error_msg":"token invalid","data":null}`),
		[]byte(`{"status":0,"error_code":20018,"error_msg":"token invalid","data":null}`),
		[]byte(`{"status":0,"error_code":20018,"error_msg":"token invalid","data":null}`),
	}}
	got, err := NewAccount(st, c).Overview(context.Background())
	if err == nil {
		t.Fatal("三区全失败应整体报错")
	}
	if got != nil {
		t.Fatalf("报错时不应返回半成品: %+v", got)
	}
}

func TestAccountOverviewRequiresLogin(t *testing.T) {
	st := openStore(t) // 无凭证
	c := &fakeClient{}
	_, err := NewAccount(st, c).Overview(context.Background())
	if err == nil {
		t.Fatal("未登录应报错")
	}
	if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("应为 authentication 错误，实际 %T %v", err, err)
	}
	if len(c.endpoints) != 0 {
		t.Fatal("未登录不应发请求")
	}
}

func TestAccountOverviewNilStore(t *testing.T) {
	if _, err := NewAccount(nil, &fakeClient{}).Overview(context.Background()); err == nil {
		t.Fatal("缺少存储应报错")
	}
}

func TestFormatListeningMinutes(t *testing.T) {
	cases := []struct {
		in   uint64
		want string
	}{
		{0, "0 分钟"},
		{59, "59 分钟"},
		{60, "1 小时 0 分"},
		{135, "2 小时 15 分"},
	}
	for _, c := range cases {
		if got := formatListeningMinutes(c.in); got != c.want {
			t.Errorf("formatListeningMinutes(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestExpiryDay(t *testing.T) {
	cases := []struct{ in, want string }{
		{"2027-01-02", "2027-01-02"},
		{"2027-01-02 00:00:00", "2027-01-02"},
		{" 2027-01-02T00:00:00 ", "2027-01-02"},
		{"不是日期", "不是日期"},
	}
	for _, c := range cases {
		if got := expiryDay(c.in); got != c.want {
			t.Errorf("expiryDay(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
