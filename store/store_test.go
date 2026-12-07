package store

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestWriteReadRoundTrip(t *testing.T) {
	st := openTemp(t)
	want := Credentials{UserID: 42, Token: "tok", Nickname: "n", SavedAtUnix: 123}
	if err := st.Write(CredentialsFile, want, true); err != nil {
		t.Fatal(err)
	}
	var got Credentials
	found, err := st.Read(CredentialsFile, &got)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestReadMissingIsNotAnError(t *testing.T) {
	st := openTemp(t)
	found, err := st.Read(DeviceFile, &Device{})
	if err != nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

func TestReadCorruptJSONFails(t *testing.T) {
	st := openTemp(t)
	if err := os.WriteFile(filepath.Join(st.Dir(), DeviceFile+".json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Read(DeviceFile, &Device{}); err == nil {
		t.Fatal("损坏文件应报错，不能静默当成空数据")
	}
}

func TestReadEmptyFileFails(t *testing.T) {
	st := openTemp(t)
	if err := os.WriteFile(filepath.Join(st.Dir(), DeviceFile+".json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Read(DeviceFile, &Device{}); err == nil {
		t.Fatal("空文件应报错")
	}
}

func TestNameValidation(t *testing.T) {
	st := openTemp(t)
	bad := []string{"", "../evil", "a/b", "A", "a.json", "with space", "-rm"}
	for _, name := range bad {
		if err := st.Write(name, Device{}, false); err == nil {
			t.Errorf("name %q 应被拒绝", name)
		}
		if _, err := st.Read(name, &Device{}); err == nil {
			t.Errorf("read name %q 应被拒绝", name)
		}
	}
	if err := st.Write("device-2_ok", Device{}, false); err != nil {
		t.Errorf("合法名字被拒绝: %v", err)
	}
}

func TestCredentialsArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不看 POSIX 权限位")
	}
	st := openTemp(t)
	if err := st.Write(CredentialsFile, Credentials{Token: "secret"}, true); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(st.Dir(), CredentialsFile+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("凭证权限 %o，期望 600", info.Mode().Perm())
	}
	if err := st.Write(DeviceFile, Device{}, false); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(filepath.Join(st.Dir(), DeviceFile+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("非凭证权限 %o，期望 644", info.Mode().Perm())
	}
}

func TestFailedWriteKeepsOldFile(t *testing.T) {
	st := openTemp(t)
	want := Device{GUID: "abc"}
	if err := st.Write(DeviceFile, want, false); err != nil {
		t.Fatal(err)
	}
	if err := st.Write(DeviceFile, make(chan int), false); err == nil {
		t.Fatal("不可序列化的值应报错")
	}
	var got Device
	if _, err := st.Read(DeviceFile, &got); err != nil {
		t.Fatal(err)
	}
	if got.GUID != want.GUID {
		t.Fatalf("旧文件被破坏: %+v", got)
	}
}

func TestRemove(t *testing.T) {
	st := openTemp(t)
	if err := st.Write(HistoryFile, SearchHistory{Terms: []string{"a"}}, false); err != nil {
		t.Fatal(err)
	}
	if err := st.Remove(HistoryFile); err != nil {
		t.Fatal(err)
	}
	if found, err := st.Read(HistoryFile, &SearchHistory{}); err != nil || found {
		t.Fatalf("删除后 still found=%v err=%v", found, err)
	}
	if err := st.Remove(HistoryFile); err != nil {
		t.Fatalf("重复删除应成功: %v", err)
	}
}

func TestOpenCreatesDirWith0700(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不看 POSIX 权限位")
	}
	dir := filepath.Join(t.TempDir(), "nested", "store")
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("目录权限 %o，期望 700", info.Mode().Perm())
	}
}

// 内容未变时不重写文件（定时保存同一份播放现场最省）；内容变化时必须写。
func TestWriteSkipsUnchangedContent(t *testing.T) {
	st := openTemp(t)
	v := map[string]any{"a": 1, "b": "x"}
	if err := st.Write(DeviceFile, v, false); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(st.Dir(), DeviceFile+".json")
	i1, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(15 * time.Millisecond)
	if err := st.Write(DeviceFile, v, false); err != nil {
		t.Fatal(err)
	}
	i2, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if !i1.ModTime().Equal(i2.ModTime()) {
		t.Fatalf("内容未变却重写了文件: %v -> %v", i1.ModTime(), i2.ModTime())
	}
	v["a"] = 2
	time.Sleep(15 * time.Millisecond)
	if err := st.Write(DeviceFile, v, false); err != nil {
		t.Fatal(err)
	}
	i3, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if i3.ModTime().Equal(i2.ModTime()) {
		t.Fatal("内容变化却没有写文件")
	}
}
