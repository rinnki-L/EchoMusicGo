package login_qq

import (
	"crypto/md5"
	"fmt"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

// encCred 用 seed 派生 AES-256-CBC 密钥加密明文，产出 secu_params 密文 hex。
func encCred(t *testing.T, seed string, plain []byte) string {
	t.Helper()
	key := fmt.Sprintf("%x", md5.Sum([]byte(seed)))
	hexs, err := apiutil.Aes256Hex(plain, []byte(key), []byte(key[16:]))
	if err != nil {
		t.Fatal(err)
	}
	return hexs
}

func TestConvertDecryptsCredentials(t *testing.T) {
	seed := "abc123"
	secret := []byte(`{"token":"tok-1","userid":456,"t1":"refresh-1","t_expire_time":999}`)
	cipher := encCred(t, seed, secret)
	raw := []byte(fmt.Sprintf(`{"status":1,"error_code":0,"data":{"userid":123,"secu_params":%q,"nickname":"账户昵称","pic":"http://a.png"}}`, cipher))
	auth, err := Convert(raw, seed)
	if err != nil {
		t.Fatal(err)
	}
	if auth.UserID != 456 || auth.Token != "tok-1" {
		t.Fatalf("凭证不符: %+v", auth)
	}
	if auth.RefreshCredential == nil || *auth.RefreshCredential != "refresh-1" {
		t.Fatalf("t1 不符: %+v", auth.RefreshCredential)
	}
	if auth.ExpiresAtSeconds == nil || *auth.ExpiresAtSeconds != 999 {
		t.Fatalf("expiry 不符: %+v", auth.ExpiresAtSeconds)
	}
}

func TestConvertErrors(t *testing.T) {
	if _, err := Convert([]byte(`{"status":0,"error_code":20017}`), "x"); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindBusiness {
		t.Fatalf("20017 应 business: %v", err)
	}
	// secu_params 解密失败 → decode。
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":1,"secu_params":"zzzz"}}`)
	if _, err := Convert(raw, "seed"); err == nil || err.(*apierr.ApiError).Kind != apierr.KindDecode {
		t.Fatalf("非法密文应 decode: %v", err)
	}
	if _, err := Convert([]byte(`{"status":1,"error_code":0,"data":null}`), "s"); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindDecode {
		t.Fatalf("null data 应 decode: %v", err)
	}
}
