package listen_together_room

// Handler 的 typed-nil 陷阱回归：Execute 成功返回 nil 的 *apierr.ApiError，
// Handler 必须显式判空后再包成 error 接口，否则成功被当成失败。

import (
	"context"
	"testing"

	"probe/api"
)

func TestHandlerSuccessReturnsNilError(t *testing.T) {
	entry, ok := api.Lookup(api.OpListenTogetherRoom)
	if !ok {
		t.Fatal("listen_together_room 未注册")
	}
	q, ok := entry.NewQuery().(*Query)
	if !ok {
		t.Fatal("NewQuery 类型不符")
	}
	*q = Query{Action: ActionStatus, RoomID: "r"}
	c := &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{"groupid":"r"}}`)}
	dto, err := entry.Handler(context.Background(), c, validID(), q)
	if err != nil {
		t.Fatalf("成功应映射为 nil error（typed-nil 陷阱），实际 %v", err)
	}
	if dto == nil {
		t.Fatal("dto 不应为 nil")
	}
}
