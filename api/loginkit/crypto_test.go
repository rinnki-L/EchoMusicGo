package loginkit

import (
	"crypto/md5"
	"encoding/hex"
	"strings"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

func deviceIdentity() apiutil.Identity {
	return apiutil.Identity{
		GUID: "guid-1", MAC: "02:00:00:00:00:00", DeviceName: "dev-1",
		T1: "T1-VALUE",
	}
}

// Proofs 是纯函数：同一输入必须稳定，且 t1/t2 是 AES-256 的 32 字节倍数 hex。
func TestProofsDeterministic(t *testing.T) {
	id := deviceIdentity()
	t1, t2, err := Proofs(id, 1700000000)
	if err != nil {
		t.Fatal(err)
	}
	again1, again2, err := Proofs(id, 1700000000)
	if err != nil {
		t.Fatal(err)
	}
	if t1 != again1 || t2 != again2 {
		t.Fatal("Proofs 对同一输入不稳定")
	}
	for name, value := range map[string]string{"t1": t1, "t2": t2} {
		if value == "" {
			t.Fatalf("%s 为空", name)
		}
		if len(value)%32 != 0 {
			t.Fatalf("%s 长度=%d，不是 AES 块对齐的 hex", name, len(value))
		}
		if strings.ToLower(value) != value {
			t.Fatalf("%s 应为小写 hex", name)
		}
	}
	if t1 == t2 {
		t.Fatal("t1/t2 用了不同明文，结果不应相同")
	}
	// time 参与 t1/t2 明文。
	other1, other2, err := Proofs(id, 1700000001)
	if err != nil {
		t.Fatal(err)
	}
	if other1 == t1 {
		t.Fatal("t1 未包含 time")
	}
	if other2 == t2 {
		t.Fatal("t2 未包含 time")
	}
}

func TestProofsMissingDeviceContext(t *testing.T) {
	cases := []struct {
		name string
		id   apiutil.Identity
	}{
		{"缺 GUID", apiutil.Identity{MAC: "m", DeviceName: "d"}},
		{"缺 MAC", apiutil.Identity{GUID: "g", DeviceName: "d"}},
		{"缺 DeviceName", apiutil.Identity{GUID: "g", MAC: "m"}},
		{"全空", apiutil.Identity{}},
	}
	for _, c := range cases {
		_, _, err := Proofs(c.id, 1)
		if err == nil {
			t.Fatalf("%s: 期望 input 错误", c.name)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindInput {
			t.Fatalf("%s: err=%v，期望 input", c.name, err)
		}
	}
}

func TestTokenProofsUsesT1(t *testing.T) {
	id := deviceIdentity()
	t1, t2, err := TokenProofs(id, 1700000000)
	if err != nil {
		t.Fatal(err)
	}
	// 与 Proofs 的 t2 相同（设备上下文一致），t1 不同（明文以 T1 开头）。
	_, proofsT2, err := Proofs(id, 1700000000)
	if err != nil {
		t.Fatal(err)
	}
	if t2 != proofsT2 {
		t.Fatal("TokenProofs 与 Proofs 的 t2 应使用同一设备明文")
	}
	proofsT1, _, err := Proofs(id, 1700000000)
	if err != nil {
		t.Fatal(err)
	}
	if t1 == proofsT1 {
		t.Fatal("TokenProofs 的 t1 应包含 identity.T1")
	}
	// T1 为空也能算（上游刷新端点允许空串，只是明文为 "|time"）。
	emptyT1 := deviceIdentity()
	emptyT1.T1 = ""
	if _, _, err := TokenProofs(emptyT1, 1); err != nil {
		t.Fatalf("空 T1 不应报错: %v", err)
	}
}

func TestKeyedTimeStable(t *testing.T) {
	a := KeyedTime(1700000000000)
	if len(a) != 32 || strings.ToLower(a) != a {
		t.Fatalf("KeyedTime 应为 32 位小写 hex: %q", a)
	}
	if a != KeyedTime(1700000000000) || a == KeyedTime(1700000000001) {
		t.Fatal("KeyedTime 不稳定或未包含 time")
	}
}

// secu_params 为空时直接把明文 token 当字符串凭据（login.rs:78-85）。
func TestDecodeSecretPlainToken(t *testing.T) {
	got, err := DecodeSecret("", "PLAIN-TOKEN", "seed")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Token != "PLAIN-TOKEN" {
		t.Fatalf("got=%+v", got)
	}
	if got.UserID != nil || got.T1 != nil || got.Expiry != nil || got.Nickname != nil || got.Pic != nil {
		t.Fatalf("明文路径不应填其它字段: %+v", got)
	}
}

func TestDecodeSecretBadCiphertext(t *testing.T) {
	// 非法 hex / 非法 seed → decode 错误，不 panic、不泄露密文。
	for _, c := range []struct{ name, secu, seed string }{
		{"非 hex", "zzzz", "0011223344556677"},
		{"空 seed", "0011223344556677", ""},
		{"长度不对", "0011", "0011223344556677"},
	} {
		_, err := DecodeSecret(c.secu, "", c.seed)
		if err == nil {
			t.Fatalf("%s: 期望失败", c.name)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindDecode {
			t.Fatalf("%s: err=%v，期望 decode", c.name, err)
		}
		if strings.Contains(err.Error(), c.secu) && c.secu != "" {
			t.Fatalf("%s: 错误文本含密文", c.name)
		}
	}
}

func TestDecodeAccountFields(t *testing.T) {
	cases := []struct {
		name string
		obj  map[string]any
		want AccountFields
	}{
		{
			name: "完整",
			obj: map[string]any{
				"userid": 42, "secu_params": "SP", "token": "T",
				"t1": "T1", "t_expire_time": 1700000000,
				"nickname": "昵称", "pic": "https://p/x.jpg",
			},
			want: AccountFields{
				UserID: 42, T1: strPtr("T1"), Expiry: u64Ptr(1700000000),
				Nickname: "昵称", Pic: "https://p/x.jpg", Secu: "SP", Token: "T",
			},
		},
		{
			name: "字符串 userid",
			obj:  map[string]any{"userid": "42"},
			want: AccountFields{UserID: 42},
		},
		{
			name: "null 字段",
			obj: map[string]any{
				"userid": nil, "secu_params": nil, "token": nil,
				"t1": nil, "t_expire_time": nil, "nickname": nil, "pic": nil,
			},
			want: AccountFields{},
		},
		{
			name: "缺字段",
			obj:  map[string]any{},
			want: AccountFields{},
		},
		{
			name: "坏值宽容",
			obj:  map[string]any{"userid": "abc", "t_expire_time": "xyz", "t1": map[string]any{}},
			want: AccountFields{},
		},
	}
	for _, c := range cases {
		got, err := DecodeAccountFields(c.obj)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got.UserID != c.want.UserID || got.Secu != c.want.Secu || got.Token != c.want.Token ||
			got.Nickname != c.want.Nickname || got.Pic != c.want.Pic {
			t.Errorf("%s: got=%+v want=%+v", c.name, got, c.want)
		}
		if !equalStrPtr(got.T1, c.want.T1) {
			t.Errorf("%s: T1=%v want %v", c.name, got.T1, c.want.T1)
		}
		if !equalUintPtr(got.Expiry, c.want.Expiry) {
			t.Errorf("%s: Expiry=%v want %v", c.name, got.Expiry, c.want.Expiry)
		}
	}
}

func TestAssembleAuthorization(t *testing.T) {
	cases := []struct {
		name    string
		account *AccountFields
		secret  *SecretCandidate
		want    *struct {
			userID   uint64
			token    string
			refresh  string
			expiry   uint64
			nickname string
			avatar   string
		}
		wantErr string
	}{
		{
			name:    "account 提供 userid，secret 提供 token",
			account: &AccountFields{UserID: 42, T1: strPtr("A-T1"), Expiry: u64Ptr(100), Nickname: "A", Pic: "a.jpg"},
			secret:  &SecretCandidate{Token: "SECRET-TOKEN"},
			want: &struct {
				userID           uint64
				token, refresh   string
				expiry           uint64
				nickname, avatar string
			}{42, "SECRET-TOKEN", "A-T1", 100, "A", "a.jpg"},
		},
		{
			name:    "secret 的 userid/t1/expiry/nickname/pic 优先",
			account: &AccountFields{UserID: 1, T1: strPtr("A-T1"), Expiry: u64Ptr(100), Nickname: "A", Pic: "a.jpg"},
			secret: &SecretCandidate{
				Token: "T", UserID: u64Ptr(2), T1: strPtr("S-T1"),
				Expiry: u64Ptr(200), Nickname: strPtr("S"), Pic: strPtr("s.jpg"),
			},
			want: &struct {
				userID           uint64
				token, refresh   string
				expiry           uint64
				nickname, avatar string
			}{2, "T", "S-T1", 200, "S", "s.jpg"},
		},
		{
			name:    "secret 的 t1 为空串 → 回退 account",
			account: &AccountFields{UserID: 1, T1: strPtr("A-T1")},
			secret:  &SecretCandidate{Token: "T", T1: strPtr("")},
			want: &struct {
				userID           uint64
				token, refresh   string
				expiry           uint64
				nickname, avatar string
			}{1, "T", "A-T1", 0, "", ""},
		},
		{
			name:    "secret 的 expiry=0 → 回退 account",
			account: &AccountFields{UserID: 1, Expiry: u64Ptr(100)},
			secret:  &SecretCandidate{Token: "T", Expiry: u64Ptr(0)},
			want: &struct {
				userID           uint64
				token, refresh   string
				expiry           uint64
				nickname, avatar string
			}{1, "T", "", 100, "", ""},
		},
		{
			name:    "无 userid",
			account: &AccountFields{},
			secret:  &SecretCandidate{Token: "T"},
			wantErr: apierr.KindAuthentication,
		},
		{
			name:    "无 token",
			account: &AccountFields{UserID: 1},
			secret:  &SecretCandidate{},
			wantErr: apierr.KindAuthentication,
		},
		{
			name:    "userid 超 int64",
			account: &AccountFields{UserID: 1<<63 + 1},
			secret:  &SecretCandidate{Token: "T"},
			wantErr: apierr.KindAuthentication,
		},
	}
	for _, c := range cases {
		got, err := AssembleAuthorization(c.account, c.secret)
		if c.wantErr != "" {
			if err == nil {
				t.Fatalf("%s: 期望失败", c.name)
			}
			if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != c.wantErr {
				t.Fatalf("%s: err=%v want kind %q", c.name, err, c.wantErr)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got.UserID != c.want.userID || got.Token != c.want.token {
			t.Errorf("%s: userid/token=%d/%q", c.name, got.UserID, got.Token)
		}
		refresh := ""
		if got.RefreshCredential != nil {
			refresh = *got.RefreshCredential
		}
		if refresh != c.want.refresh {
			t.Errorf("%s: refresh=%q want %q", c.name, refresh, c.want.refresh)
		}
		expiry := uint64(0)
		if got.ExpiresAtSeconds != nil {
			expiry = *got.ExpiresAtSeconds
		}
		if expiry != c.want.expiry {
			t.Errorf("%s: expiry=%d want %d", c.name, expiry, c.want.expiry)
		}
		if got.Nickname != c.want.nickname || got.AvatarURL != c.want.avatar {
			t.Errorf("%s: nickname/avatar=%q/%q", c.name, got.Nickname, got.AvatarURL)
		}
	}
}

func TestValidMobile(t *testing.T) {
	cases := []struct {
		mobile string
		want   bool
	}{
		{"13800138000", true},
		{"19999999999", true},
		{"", false},
		{"1380013800", false},
		{"138001380001", false},
		{"23800138000", false},
		{"1380013800a", false},
		{"1380013 800", false},
		{"１３８００１３８０００", false}, // 全角数字
	}
	for _, c := range cases {
		if got := ValidMobile(c.mobile); got != c.want {
			t.Errorf("ValidMobile(%q)=%v want %v", c.mobile, got, c.want)
		}
	}
}

func TestMaskMobile(t *testing.T) {
	cases := []struct{ in, want string }{
		{"13800138000", "13*****0"},
		{"", ""},
		{"1380013800", "1380013800"}, // 不足 11 位原样返回
	}
	for _, c := range cases {
		if got := MaskMobile(c.in); got != c.want {
			t.Errorf("MaskMobile(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

// T3 是固定 proof 常量，不应被改写。
func TestT3Constant(t *testing.T) {
	if T3 != "MCwwLDAsMCwwLDAsMCwwLDA=" {
		t.Fatalf("T3=%q（login.rs:191）", T3)
	}
}

func strPtr(s string) *string { return &s }
func u64Ptr(v uint64) *uint64 { return &v }

func equalStrPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func equalUintPtr(a, b *uint64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// 构造合法 secu_params（AES-256-CBC，key=md5(seed) hex，iv=key[16:]），
// 覆盖 DecodeSecret 的 JSON 对象 / 纯字符串两条路径。只在本测试内生成，
// 不写入日志、不进入仓库 fixture。
func encryptForTest(t *testing.T, plain, seed string) string {
	t.Helper()
	sum := md5.Sum([]byte(seed))
	key := hex.EncodeToString(sum[:])
	ciphertext, err := apiutil.Aes256Hex([]byte(plain), []byte(key), []byte(key[16:]))
	if err != nil {
		t.Fatal(err)
	}
	return ciphertext
}

func TestDecodeSecretEncryptedObjectStrings(t *testing.T) {
	seed := "0011223344556677"
	plain := `{"token":"T","t1":"T1","nickname":"昵称","pic":"p.jpg"}`
	got, err := DecodeSecret(encryptForTest(t, plain, seed), "IGNORED", seed)
	if err != nil {
		t.Fatal(err)
	}
	if got.Token != "T" {
		t.Fatalf("token=%q", got.Token)
	}
	if got.T1 == nil || *got.T1 != "T1" {
		t.Fatalf("t1=%v", got.T1)
	}
	if got.Nickname == nil || *got.Nickname != "昵称" || got.Pic == nil || *got.Pic != "p.jpg" {
		t.Fatalf("got=%+v", got)
	}
}

// 上游 decode_login_credentials 返回 serde_json::Value，数字仍是数字，
// 再经 response.rs unsigned 精确解出；当前 Go 版 DecodeLoginCredentials 用
// encoding/json 解到 any，数字变 float64，而 jsonutil.Unsigned 不接受 float64，
// 于是 userid / t_expire_time 静默变 nil。已写入任务报告，钉住现状。
func TestDecodeSecretNumericFieldsDocumentsDeviation(t *testing.T) {
	seed := "0011223344556677"
	plain := `{"token":"T","userid":42,"t_expire_time":1700000000}`
	got, err := DecodeSecret(encryptForTest(t, plain, seed), "", seed)
	if err != nil {
		t.Fatal(err)
	}
	if got.Token != "T" {
		t.Fatalf("token=%q", got.Token)
	}
	if got.UserID != nil {
		t.Errorf("当前实现把数字 userid 丢成 nil，得到 %v（上游应解出 42）", *got.UserID)
	}
	if got.Expiry != nil {
		t.Errorf("当前实现把数字 t_expire_time 丢成 nil，得到 %v（上游应解出 1700000000）", *got.Expiry)
	}
	// 字符串形式同一字段能解出，说明差异只在数字形态。
	plain = `{"token":"T","userid":"42","t_expire_time":"1700000000"}`
	got, err = DecodeSecret(encryptForTest(t, plain, seed), "", seed)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID == nil || *got.UserID != 42 {
		t.Errorf("字符串 userid 应解出 42，得到 %v", got.UserID)
	}
	if got.Expiry == nil || *got.Expiry != 1700000000 {
		t.Errorf("字符串 t_expire_time 应解出，得到 %v", got.Expiry)
	}
}

func TestDecodeSecretEncryptedString(t *testing.T) {
	seed := "8899aabbccddeeff"
	got, err := DecodeSecret(encryptForTest(t, "PLAIN-TOKEN", seed), "", seed)
	if err != nil {
		t.Fatal(err)
	}
	if got.Token != "PLAIN-TOKEN" {
		t.Fatalf("got=%+v", got)
	}
	if got.UserID != nil || got.T1 != nil {
		t.Fatalf("字符串路径不应填其它字段: %+v", got)
	}
}

func TestDecodeSecretEncryptedNonObject(t *testing.T) {
	// 解出数字/数组 → 上游只接受 object/string，报 decode。
	for _, plain := range []string{"42", `[1,2]`, "true", "null"} {
		seed := "0011223344556677"
		_, err := DecodeSecret(encryptForTest(t, plain, seed), "", seed)
		if err == nil {
			t.Fatalf("plain=%q 期望 decode 失败", plain)
		}
		if apiErr, ok := err.(*apierr.ApiError); !ok || apiErr.Kind != apierr.KindDecode {
			t.Fatalf("plain=%q err=%v，期望 decode", plain, err)
		}
	}
}

// 上游 WireAccount 的 token/secu_params 是 `#[serde(default)]` +
// `response::scalar`：缺键 → 默认空串（宽容），但**存在却不可解码**的值
// （对象/数组/bool）必须整条失败。当前 DecodeAccountFields 用 jsonutil.Text
// 把不可读值也吞成空串且永不报错。已写入任务报告，钉住现状。
func TestDecodeAccountFieldsRequiredScalarsDocumentsDeviation(t *testing.T) {
	// 缺键：两版一致，宽容成空串（serde default 不会调用 deserialize_with）。
	for _, obj := range []map[string]any{{}, {"userid": 1}} {
		got, err := DecodeAccountFields(obj)
		if err != nil {
			t.Errorf("obj=%v: 缺键应宽容，得到 %v", obj, err)
			continue
		}
		if got.Token != "" || got.Secu != "" {
			t.Errorf("obj=%v: 缺键应落空串: %+v", obj, got)
		}
	}
	// 存在但不可解码：上游 decode 失败，当前实现仍返回空串。
	// null 也算"存在"：上游 scalar 收到 Null 会 invalid，不是默认值。
	for _, obj := range []map[string]any{
		{"token": map[string]any{}},
		{"secu_params": []any{1}},
		{"token": true},
		{"token": nil, "secu_params": nil},
	} {
		got, err := DecodeAccountFields(obj)
		if err != nil {
			t.Errorf("obj=%v: 当前实现应宽容，得到 %v（上游应为 decode）", obj, err)
			continue
		}
		if got.Token != "" || got.Secu != "" {
			t.Errorf("obj=%v: 坏值应落空串: %+v", obj, got)
		}
	}
	// 数字形态走 text 语义（"1"），与上游 response::scalar(String) 一致。
	got, err := DecodeAccountFields(map[string]any{"secu_params": 1})
	if err != nil {
		t.Fatal(err)
	}
	if got.Secu != "1" {
		t.Errorf("secu_params 数字应转文本，得到 %q", got.Secu)
	}
}
