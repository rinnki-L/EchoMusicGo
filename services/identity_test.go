package services

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"probe/apiutil"
	"probe/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestMIDForGUIDMatchesUpstreamDecimal(t *testing.T) {
	// 上游 DeviceIdentity.cpp:38-52 的算法：MD5(guid) 按无符号 128 位十进制。
	got := MIDForGUID("0123456789abcdef0123456789abcdef")
	want := "176905054734845483393488264506404844848"
	if got != want {
		t.Fatalf("MID=%s，期望 %s", got, want)
	}
}

func TestLoadOrRegisterRegistersOnceAndPersists(t *testing.T) {
	st := openStore(t)
	calls := 0
	var gotTemp apiutil.Identity
	register := func(_ context.Context, temp apiutil.Identity) (string, error) {
		calls++
		gotTemp = temp
		return "dfid-1", nil
	}

	id, err := LoadOrRegister(context.Background(), st, register)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("注册调用 %d 次，期望 1", calls)
	}
	if id.DFID != "dfid-1" || id.GUID == "" || id.MID != MIDForGUID(id.GUID) {
		t.Fatalf("identity=%+v", struct{}{})
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id.GUID) {
		t.Fatalf("GUID 不是 32 位 hex: %q", id.GUID)
	}
	// 注册前必须是临时身份（DFID="-"），不能拿占位 MID 冒充。
	if gotTemp.DFID != "-" || gotTemp.MID != MIDForGUID(gotTemp.GUID) {
		t.Fatalf("注册时身份不完整: %+v", struct{}{})
	}

	// 已注册：不重复注册，且字段完全一致。
	id2, err := LoadOrRegister(context.Background(), st, register)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("已注册仍调用注册器: %d", calls)
	}
	if id2.DFID != id.DFID || id2.GUID != id.GUID || id2.MID != id.MID {
		t.Fatal("第二次加载的身份发生变化")
	}

	var saved store.Device
	found, err := st.Read(store.DeviceFile, &saved)
	if err != nil || !found {
		t.Fatalf("设备未落盘: found=%v err=%v", found, err)
	}
	if saved.DFID != "dfid-1" || saved.GUID != id.GUID {
		t.Fatalf("落盘设备=%+v", saved)
	}
}

func TestRegistrationFailureKeepsGUID(t *testing.T) {
	st := openStore(t)
	failing := func(_ context.Context, _ apiutil.Identity) (string, error) {
		return "", errors.New("boom")
	}
	_, err := LoadOrRegister(context.Background(), st, failing)
	if err == nil {
		t.Fatal("注册失败应向上返回错误")
	}

	var temp store.Device
	if found, readErr := st.Read(store.DeviceFile, &temp); readErr != nil || !found {
		t.Fatalf("临时身份应已落盘: found=%v err=%v", found, readErr)
	}
	if temp.DFID != "-" || temp.GUID == "" {
		t.Fatalf("临时身份不完整: %+v", temp)
	}

	// 重试沿用同一 GUID，不换设备。
	var seen string
	ok := func(_ context.Context, t2 apiutil.Identity) (string, error) {
		seen = t2.GUID
		return "dfid-2", nil
	}
	if _, err := LoadOrRegister(context.Background(), st, ok); err != nil {
		t.Fatal(err)
	}
	if seen != temp.GUID {
		t.Fatalf("重试换了 GUID: %q → %q", temp.GUID, seen)
	}
}

func TestNormalizeRepairsStaleMIDAndID(t *testing.T) {
	st := openStore(t)
	bad := store.Device{GUID: "0123456789abcdef0123456789abcdef", MID: "999", DFID: "old"}
	if err := st.Write(store.DeviceFile, bad, false); err != nil {
		t.Fatal(err)
	}
	id, err := LoadOrRegister(context.Background(), st, func(context.Context, apiutil.Identity) (string, error) {
		return "new-dfid", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if id.MID != MIDForGUID(bad.GUID) {
		t.Fatalf("MID 未按 GUID 重算: %q", id.MID)
	}
	if id.DFID != "new-dfid" {
		t.Fatalf("MID 损坏后应按未注册处理并重新注册，DFID=%q", id.DFID)
	}
}

func TestInvalidGUIDIsRegenerated(t *testing.T) {
	st := openStore(t)
	if err := st.Write(store.DeviceFile, store.Device{GUID: "not-a-guid", MID: "x", DFID: "d"}, false); err != nil {
		t.Fatal(err)
	}
	id, err := LoadOrRegister(context.Background(), st, func(context.Context, apiutil.Identity) (string, error) {
		return "dfid", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if id.GUID == "not-a-guid" || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(id.GUID) {
		t.Fatalf("GUID 未重生成: %q", id.GUID)
	}
}

func TestIdentityOfRequiresCompleteCredentials(t *testing.T) {
	device := newTemporaryDevice()
	device.DFID = "dfid"
	anonymous := IdentityOf(device, nil)
	if anonymous.UserID != 0 || anonymous.Token != "" {
		t.Fatalf("匿名身份带上了账号字段: %+v", struct{}{})
	}
	// 半个凭证（有 user 无 token）不能当登录态。
	half := IdentityOf(device, &store.Credentials{UserID: 7})
	if half.UserID != 0 || half.Token != "" {
		t.Fatal("不完整凭证被当成登录态")
	}
	full := IdentityOf(device, &store.Credentials{UserID: 7, Token: "tok"})
	if full.UserID != 7 || full.Token != "tok" {
		t.Fatal("完整凭证未注入")
	}
	if full.MID != device.MID || full.DFID != "dfid" || full.GUID != device.GUID {
		t.Fatal("设备字段丢失")
	}
}

// TestEnsureDeviceOnlyWritesWhenChanged：首次建身份必须落盘一次；之后同一
// 存储再读到的值完全一致，不再发起写（API 每次请求都调 EnsureDevice）。
func TestEnsureDeviceOnlyWritesWhenChanged(t *testing.T) {
	st := openStore(t)
	deviceWrites := 0
	st.ObserveWrites(func(name string) {
		if name == store.DeviceFile {
			deviceWrites++
		}
	})

	first, err := EnsureDevice(st)
	if err != nil {
		t.Fatal(err)
	}
	if deviceWrites != 1 {
		t.Fatalf("首次创建应写 1 次，实际 %d", deviceWrites)
	}
	second, err := EnsureDevice(st)
	if err != nil {
		t.Fatal(err)
	}
	if deviceWrites != 1 {
		t.Fatalf("读到相同身份却再次发起了写，累计 %d 次", deviceWrites)
	}
	if first != second {
		t.Fatalf("两次读到的身份不一致: %+v vs %+v", first, second)
	}

	// 快照损坏（MID 与 GUID 不符）时需要修正并落盘一次，语义不变。
	var raw store.Device
	found, err := st.Read(store.DeviceFile, &raw)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	raw.MID = "0"
	if err := st.Write(store.DeviceFile, raw, false); err != nil {
		t.Fatal(err)
	}
	deviceWrites = 0
	fixed, err := EnsureDevice(st)
	if err != nil {
		t.Fatal(err)
	}
	if deviceWrites != 1 {
		t.Fatalf("损坏字段修正应写 1 次，实际 %d", deviceWrites)
	}
	if fixed.MID != MIDForGUID(fixed.GUID) {
		t.Fatalf("MID 未按 GUID 修正: %+v", fixed)
	}
	if fixed.GUID != first.GUID {
		t.Fatalf("修正不该换 GUID: %q -> %q", first.GUID, fixed.GUID)
	}
}
