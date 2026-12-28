package services

import (
	"encoding/json"
	"strings"
	"testing"

	"probe/store"
)

func seedStore(t *testing.T) *store.Store {
	t.Helper()
	st := openStore(t)
	if err := st.Write(store.CredentialsFile, store.Credentials{UserID: 7, Token: "SECRET_TOKEN"}, true); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdatePreferences(func(p *store.Preferences) error {
		p.Volume = 0.42
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AddSearchHistory(st, "晴天"); err != nil {
		t.Fatal(err)
	}
	if err := store.SavePlaybackState(st, store.PlaybackState{Index: 2, PositionMs: 1234, PlayMode: store.PlayModeLoop}); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestBackupExportImportRoundTrip(t *testing.T) {
	src := seedStore(t)
	data, err := NewBackup(src).Export("")
	if err != nil {
		t.Fatal(err)
	}
	// 默认不含凭证。
	if strings.Contains(string(data), "SECRET_TOKEN") || strings.Contains(string(data), "credentials") {
		t.Fatalf("备份不应包含凭证: %s", data)
	}

	dst := openStore(t)
	if err := NewBackup(dst).Import(data, ""); err != nil {
		t.Fatal(err)
	}
	prefs, err := store.LoadPreferences(dst)
	if err != nil || prefs.Volume != 0.42 {
		t.Fatalf("prefs=%+v err=%v", prefs, err)
	}
	history, err := store.LoadSearchHistory(dst)
	if err != nil || len(history) != 1 || history[0] != "晴天" {
		t.Fatalf("history=%v err=%v", history, err)
	}
	state, found, err := store.LoadPlaybackState(dst)
	if err != nil || !found || state.Index != 2 || state.PositionMs != 1234 {
		t.Fatalf("state=%+v found=%v err=%v", state, found, err)
	}
	// 凭证没有被导入。
	if _, found, _ := loadCreds(dst); found {
		t.Fatal("导入不应产生凭证")
	}
}

func TestBackupEncryptedRoundTrip(t *testing.T) {
	src := seedStore(t)
	data, err := NewBackup(src).Export("pass123")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "晴天") {
		t.Fatal("加密备份不应出现明文")
	}
	dst := openStore(t)
	if err := NewBackup(dst).Import(data, "pass123"); err != nil {
		t.Fatal(err)
	}
	history, _ := store.LoadSearchHistory(dst)
	if len(history) != 1 {
		t.Fatalf("history=%v", history)
	}
	// 错误口令失败。
	dst2 := openStore(t)
	if err := NewBackup(dst2).Import(data, "wrong"); err == nil {
		t.Fatal("错误口令应失败")
	}
}

func TestBackupRejectsUnknownVersion(t *testing.T) {
	src := seedStore(t)
	data, _ := NewBackup(src).Export("")
	var env map[string]any
	_ = json.Unmarshal(data, &env)
	env["version"] = 99
	bad, _ := json.Marshal(env)
	if err := NewBackup(openStore(t)).Import(bad, ""); err == nil {
		t.Fatal("未知版本应拒绝")
	}
}

func TestBackupImportRejectsOversizeInput(t *testing.T) {
	old := backupImportByteLimit
	backupImportByteLimit = 64
	t.Cleanup(func() { backupImportByteLimit = old })
	err := NewBackup(openStore(t)).Import(make([]byte, 128), "")
	if err == nil {
		t.Fatal("超过大小上限的备份应被拒绝")
	}
}

func TestBackupImportPreservesDataOnBadPayload(t *testing.T) {
	dst := seedStore(t)
	// 构造一个 version=1、data 为非法 payload 的信封。
	env := backupEnvelope{Format: backupFormat, Version: backupVersion, Data: []byte("not json")}
	raw, _ := json.Marshal(env)
	if err := NewBackup(dst).Import(raw, ""); err == nil {
		t.Fatal("坏 payload 应报错")
	}
	// 旧数据仍在。
	prefs, _ := store.LoadPreferences(dst)
	if prefs.Volume != 0.42 {
		t.Fatalf("坏导入不应破坏旧偏好: %+v", prefs)
	}
}

// loadCreds 读取凭证文件（测试辅助）。
func loadCreds(st *store.Store) (store.Credentials, bool, error) {
	var c store.Credentials
	found, err := st.Read(store.CredentialsFile, &c)
	return c, found, err
}
