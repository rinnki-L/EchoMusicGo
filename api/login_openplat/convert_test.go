package login_openplat

import (
	"testing"

	"probe/apierr"
)

func TestConvertOAuth(t *testing.T) {
	auth, err := ConvertOAuth([]byte(`{"openid":"oid","access_token":"atok","expires_in":7200}`))
	if err != nil {
		t.Fatal(err)
	}
	if auth.OpenID != "oid" || auth.AccessToken != "atok" {
		t.Fatalf("auth=%+v", auth)
	}
	if _, err := ConvertOAuth([]byte(`{"errcode":40029,"errmsg":"invalid code"}`)); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindProvider {
		t.Fatalf("errcode 应 provider: %v", err)
	}
	if _, err := ConvertOAuth([]byte(`{"openid":""}`)); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindDecode {
		t.Fatalf("缺 access_token 应 decode: %v", err)
	}
	if _, err := ConvertOAuth([]byte(`{"openid":"","access_token":""}`)); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindAuthentication {
		t.Fatalf("空凭证应 authentication: %v", err)
	}
}
