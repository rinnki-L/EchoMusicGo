package listentogetherkit

import (
	"testing"

	"probe/apierr"
	"probe/apiutil"
	"probe/domain"
)

func TestDataSuccessAndErrors(t *testing.T) {
	// 正常信封返回 data。
	data, err := Data([]byte(`{"status":1,"error_code":0,"data":{"groupid":"r1"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := data.(map[string]any); !ok || m["groupid"] != "r1" {
		t.Fatalf("data=%v", data)
	}

	// status==0 → business（code 保留）。
	if _, e := Data([]byte(`{"status":0,"errcode":20002,"error":"群组不存在","data":""}`)); e == nil ||
		e.Kind != apierr.KindBusiness || e.Code == nil || *e.Code != 20002 || e.Message != "群组不存在" {
		t.Fatalf("20002 应 business: %+v", e)
	}
	// 51002 → authentication。
	if _, e := Data([]byte(`{"status":0,"error_code":51002,"data":""}`)); e == nil ||
		e.Kind != apierr.KindAuthentication {
		t.Fatalf("51002 应 authentication: %+v", e)
	}
	// 非对象根节点 → decode。
	if _, e := Data([]byte(`[1,2]`)); e == nil || e.Kind != apierr.KindDecode {
		t.Fatalf("数组根应 decode: %+v", e)
	}
}

func TestAuthRequiresAccount(t *testing.T) {
	if _, e := Auth(apiutil.Identity{}); e == nil || e.Kind != apierr.KindAuthentication || e.Code == nil || *e.Code != 51002 {
		t.Fatalf("匿名应 authentication(51002): %+v", e)
	}
}

func TestAudioProgressParams(t *testing.T) {
	ref := domain.ListenTogetherAudioRef{Hash: "H", SongID: "S"}
	audio := Audio(ref)
	if audio["hash"] != "H" || audio["mixsongid"] != "S" || audio["fid"] != 0 {
		t.Fatalf("audio=%v", audio)
	}
	prog := Progress(domain.ListenTogetherInitialPlayback{
		Audio: ref, PositionMS: 9000, Playing: true, PlayMode: 3,
	})
	if prog["progress"] != uint64(9) || prog["pause"] != 1 || prog["play_mode"] != "3" {
		t.Fatalf("progress=%v", prog)
	}
	prog2 := Progress(domain.ListenTogetherInitialPlayback{Audio: ref, PositionMS: 1999, Playing: false, PlayMode: 0})
	if prog2["progress"] != uint64(1) || prog2["pause"] != 2 || prog2["play_mode"] != "0" {
		t.Fatalf("progress2=%v", prog2)
	}
	if Params("r1")["roomid"] != "r1" {
		t.Fatal("params")
	}
}

func TestRemaining(t *testing.T) {
	got := Remaining(map[string]any{"a": 1, "b": 2, "c": 3}, "a", "b")
	if len(got) != 1 || got["c"] != 3 {
		t.Fatalf("remaining=%v", got)
	}
	if Remaining(map[string]any{"a": 1}, "a") != nil {
		t.Fatal("全部剔除应返回 nil")
	}
	if Remaining(nil, "a") != nil {
		t.Fatal("nil 应返回 nil")
	}
}
