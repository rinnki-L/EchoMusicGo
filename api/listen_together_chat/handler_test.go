package listen_together_chat

// Handler 的 typed-nil 陷阱回归：Execute 成功时第二个返回是 nil 的
// *apierr.ApiError，若 Handler 直接 `return Execute(...)`，Go 会把它包成
// 非 nil 的 error 接口，调用方把成功当失败。这里经注册表取回真正 Handler，
// 断言成功路径返回 err==nil。

import (
	"context"
	"testing"

	"probe/api"
)

func TestHandlerSuccessReturnsNilError(t *testing.T) {
	entry, ok := api.Lookup(api.OpListenTogetherChat)
	if !ok {
		t.Fatal("listen_together_chat 未注册")
	}
	q, ok := entry.NewQuery().(*Query)
	if !ok {
		t.Fatal("NewQuery 类型不符")
	}
	*q = Query{Action: ActionSend, RoomID: "r", Text: "hi", Nickname: "n"}
	c := &fakeClient{resp: []byte(`{"status":1,"error_code":0,"data":{"msgid":"1"}}`)}
	dto, err := entry.Handler(context.Background(), c, validID(), q)
	if err != nil {
		t.Fatalf("成功应映射为 nil error（typed-nil 陷阱），实际 %v", err)
	}
	if dto == nil {
		t.Fatal("dto 不应为 nil")
	}
}
