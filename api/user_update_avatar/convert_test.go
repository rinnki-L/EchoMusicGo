package user_update_avatar

import (
	"testing"

	"probe/apierr"
)

func TestConvertSuccess(t *testing.T) {
	update, apiErr := Convert([]byte(`{"status":1,"error_code":0,"data":""}`), "avatar_1.jpg")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if update.AvatarURL != "http://c1.kgimg.com/v2/kugouicon/avatar_1.jpg" {
		t.Fatalf("avatar_url=%q", update.AvatarURL)
	}
	if update.ReviewPending {
		t.Fatal("0 不应标记待审核")
	}
}

func TestConvertReviewPending(t *testing.T) {
	// 34236 是「已提交待审核」的确认，status 不参与该分支判定。
	for _, payload := range []string{
		`{"status":1,"error_code":34236,"data":""}`,
		`{"status":0,"error_code":34236}`,
	} {
		update, apiErr := Convert([]byte(payload), "review.png")
		if apiErr != nil {
			t.Fatalf("%s: %v", payload, apiErr)
		}
		if !update.ReviewPending {
			t.Fatalf("%s 应标记待审核", payload)
		}
		if update.AvatarURL != "http://c1.kgimg.com/v2/kugouicon/review.png" {
			t.Fatalf("avatar_url=%q", update.AvatarURL)
		}
	}
}

func TestConvertAuthFailure(t *testing.T) {
	_, apiErr := Convert([]byte(`{"status":0,"error_code":20018}`), "a.png")
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication ||
		apiErr.Code == nil || *apiErr.Code != 20018 {
		t.Fatalf("20018 应 authentication: %v", apiErr)
	}
}

func TestConvertBusinessFailure(t *testing.T) {
	_, apiErr := Convert([]byte(`{"status":0,"error_code":30001}`), "a.png")
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness ||
		apiErr.Code == nil || *apiErr.Code != 30001 {
		t.Fatalf("30001 应 business: %v", apiErr)
	}
}

func TestConvertMalformed(t *testing.T) {
	for _, payload := range []string{
		`not-json`,
		`{}`,
		`{"status":1}`,
		`{"error_code":0}`,
		`{"status":"unknown","error_code":0}`,
		`{"status":1,"error_code":"unknown"}`,
	} {
		if _, apiErr := Convert([]byte(payload), "a.png"); apiErr == nil ||
			apiErr.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", payload, apiErr)
		}
	}
}
