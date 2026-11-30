package apiutil

import (
	"testing"

	"probe/apierr"
)

// Success 显式判空，避免 (*ApiError)(nil) 装进 error 接口变成非 nil（LESSON §二）。
func TestSuccessReturnsNilErrorInterface(t *testing.T) {
	if err := Success(1, 0); err != nil {
		t.Fatalf("Success(1,0)=%v，期望 nil 接口", err)
	}
	err := Success(0, 35002)
	if err == nil {
		t.Fatal("Success(0,35002) 应返回错误")
	}
	apiErr, ok := err.(*apierr.ApiError)
	if !ok {
		t.Fatalf("错误类型=%T", err)
	}
	if apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 35002 {
		t.Fatalf("err=%+v", apiErr)
	}
}
