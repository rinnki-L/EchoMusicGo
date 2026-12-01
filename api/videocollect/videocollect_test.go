package videocollect

import (
	"context"
	"testing"

	"probe/apierr"
	"probe/apiutil"
)

type fakeCloud struct{ calls int }

func (f *fakeCloud) RequestCloud(context.Context, apiutil.Identity, apiutil.Endpoint) ([]byte, error) {
	f.calls++
	return nil, nil
}

func TestConvert(t *testing.T) {
	ack, err := Convert([]byte(`{"status":1,"error_code":0}`))
	if err != nil || !ack.Accepted {
		t.Fatalf("ack=%+v err=%v", ack, err)
	}
	if _, err := Convert([]byte(`{"status":0,"error_code":30500}`)); err == nil ||
		err.(*apierr.ApiError).Code == nil || *err.(*apierr.ApiError).Code != 30500 {
		t.Fatalf("业务失败应报错: %v", err)
	}
}

func TestExecuteValidationNoRequest(t *testing.T) {
	f := &fakeCloud{}
	if _, err := Execute(context.Background(), f, apiutil.Identity{}, 5, false); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("未登录应 input: %v", err)
	}
	if _, err := Execute(context.Background(), f, apiutil.Identity{UserID: 9, Token: "t"}, 0, true); err == nil ||
		err.(*apierr.ApiError).Kind != apierr.KindInput {
		t.Fatalf("id=0 应 input: %v", err)
	}
	if f.calls != 0 {
		t.Fatal("校验失败不应发请求")
	}
}
