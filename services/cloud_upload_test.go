package services

import (
	"context"
	"testing"

	"probe/api/user_cloud_upload"
	"probe/apierr"
)

func TestCloudUploadStagesUnsupported(t *testing.T) {
	st := loginStore(t)
	c := &modeFake{}
	svc := NewCloudUpload(st, c)
	if _, err := svc.Auth(context.Background(), "0123456789abcdef0123456789abcdef"); err == nil || err.(*apierr.ApiError).Kind != apierr.KindUnsupported {
		t.Fatalf("auth should be unsupported, got %v", err)
	}
	if svc.CloudUploadSupported() {
		t.Fatal("BSS transport absent: supported must be false")
	}
}

func TestCloudUploadAddViaMcloud(t *testing.T) {
	st := loginStore(t)
	c := &modeFake{responses: [][]byte{[]byte(`{"status":1,"error_code":0,"data":{"list":[{"kv_id":5,"hash":"h","size":123}],"list_count":1}}`)}}
	svc := NewCloudUpload(st, c)
	add, err := svc.Add(context.Background(), user_cloud_upload.CloudFile{
		Name: "x", Ext: "mp3", Hash: "0123456789abcdef0123456789abcdef", Size: 123,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(add.List) != 1 || add.List[0].KVid == nil || *add.List[0].KVid != 5 {
		t.Fatalf("add=%+v", add)
	}
}
