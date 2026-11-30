package user_cloud_url

import (
	"testing"

	"probe/apierr"
)

func TestConvertBackupStringAndSize(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{
		"url":"http://cdn/a.mp3","backup_url":"http://cdn/b.mp3",
		"fileSize":"1152044","extName":"mp3","hash":"HASH1",
		"fileName":"a.mp3"}}`)
	src, apiErr := convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(src.URLs) != 1 || src.URLs[0] != "http://cdn/a.mp3" {
		t.Fatalf("urls=%v", src.URLs)
	}
	if len(src.BackupURLs) != 1 || src.BackupURLs[0] != "http://cdn/b.mp3" {
		t.Fatalf("backup=%v", src.BackupURLs)
	}
	if src.FileSizeBytes == nil || *src.FileSizeBytes != 1152044 {
		t.Fatalf("size=%v", src.FileSizeBytes)
	}
	if src.Extension != "mp3" || src.Hash != "HASH1" {
		t.Fatalf("ext/hash=%q/%q", src.Extension, src.Hash)
	}
	if src.ProviderExtension["fileName"] != "a.mp3" {
		t.Fatalf("provider=%v", src.ProviderExtension)
	}
}

func TestConvertBackupArrayFiltersNonStrings(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{
		"url":"u","backup_url":["b1",1,"b2",null],"fileSize":10,"extName":"flac","hash":"H"}}`)
	src, apiErr := convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(src.BackupURLs) != 2 || src.BackupURLs[0] != "b1" || src.BackupURLs[1] != "b2" {
		t.Fatalf("backup=%v", src.BackupURLs)
	}
}

func TestConvertEmptyAndOtherBackup(t *testing.T) {
	// 空 url → urls 空；backup_url 非字符串非数组 → 空。
	raw := []byte(`{"status":1,"error_code":0,"data":{"url":"","backup_url":null}}`)
	src, apiErr := convert(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(src.URLs) != 0 {
		t.Fatalf("urls=%v", src.URLs)
	}
	if len(src.BackupURLs) != 0 {
		t.Fatalf("backup=%v", src.BackupURLs)
	}
	if src.FileSizeBytes != nil {
		t.Fatalf("size 应为 nil: %v", src.FileSizeBytes)
	}
	if src.ProviderExtension == nil {
		t.Fatal("provider_extension 应为 {} 而非 nil")
	}
}

func TestConvertErrors(t *testing.T) {
	_, apiErr := convert([]byte(`{"status":0,"error_code":20001,"msg":"x"}`))
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 20001 {
		t.Fatalf("应 business: %v", apiErr)
	}
	// 成功但 data 为 null → decode。
	_, apiErr = convert([]byte(`{"status":1,"error_code":0,"data":null}`))
	if apiErr == nil || apiErr.Kind != apierr.KindDecode {
		t.Fatalf("应 decode: %v", apiErr)
	}
}
