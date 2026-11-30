package user_cloud_upload

import (
	"encoding/base64"
	"testing"

	"probe/apierr"
	"probe/domain/jsonutil"
)

func TestConvertBSS(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{
		"authorization":"AUTH","upload_id":"UP","external_host":"h",
		"x-bss-hash":"HH","x-bss-filename":"fn","partnumber":1,"total_length":"1048576"}}`)
	data, apiErr := convertBSS(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if data.Authorization != "AUTH" || data.UploadID != "UP" {
		t.Fatalf("bss=%+v", data)
	}
	if data.Hash != "HH" || data.Filename != "fn" {
		t.Fatalf("hash/filename=%q/%q", data.Hash, data.Filename)
	}
	if data.Partnumber == nil || *data.Partnumber != 1 || data.TotalLength == nil || *data.TotalLength != 1048576 {
		t.Fatalf("part/total=%v/%v", data.Partnumber, data.TotalLength)
	}
}

func TestConvertBSSErrors(t *testing.T) {
	_, apiErr := convertBSS([]byte(`{"status":0,"error_code":20017}`))
	if apiErr == nil || apiErr.Kind != apierr.KindAuthentication {
		t.Fatalf("应 authentication: %v", apiErr)
	}
	_, apiErr = convertBSS([]byte(`{"status":0,"error_code":20001,"msg":"x"}`))
	if apiErr == nil || apiErr.Kind != apierr.KindBusiness || apiErr.Code == nil || *apiErr.Code != 20001 {
		t.Fatalf("应 business: %v", apiErr)
	}
}

func TestConvertAddAckWithoutList(t *testing.T) {
	for _, body := range []string{
		`{"status":1,"error_code":0}`,
		`{"status":1,"error_code":0,"data":null}`,
		`{"status":1,"error_code":0,"data":{"list":null}}`,
	} {
		add, apiErr := convertAdd([]byte(body))
		if apiErr != nil {
			t.Fatalf("确认不应报错: %v (%s)", apiErr, body)
		}
		if len(add.List) != 0 || add.ListCount != nil {
			t.Fatalf("应为空确认: %+v (%s)", add, body)
		}
	}
}

func TestConvertAddListAndMetadata(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{
		"list_count":"1",
		"list":[{"kv_id":123,"album_audio_id":456,"hash":"H","size":1152044,"timelen":6000,"ext":"mp3"}]}}`)
	add, apiErr := convertAdd(raw)
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(add.List) != 1 {
		t.Fatalf("list=%v", add.List)
	}
	item := add.List[0]
	if item.KVid == nil || *item.KVid != 123 || item.AlbumAudioID == nil || *item.AlbumAudioID != 456 {
		t.Fatalf("item=%+v", item)
	}
	size, ok := jsonutil.Unsigned(item.Metadata["size"])
	if !ok || size != 1152044 {
		t.Fatalf("metadata size=%v", item.Metadata["size"])
	}
	timelen, _ := jsonutil.Unsigned(item.Metadata["timelen"])
	if timelen != 6000 {
		t.Fatalf("metadata timelen=%v", item.Metadata["timelen"])
	}
	if _, ok := item.Metadata["kv_id"]; ok {
		t.Fatalf("metadata 不应包含已命名字段: %v", item.Metadata)
	}
	if add.ListCount == nil || *add.ListCount != 1 {
		t.Fatalf("counters=%+v", add)
	}
}

func TestValidateHash(t *testing.T) {
	if apiErr := ValidateHash("fc4be23b4e972707f36b8a828a93ba8a"); apiErr != nil {
		t.Fatalf("合法 hash 报错: %v", apiErr)
	}
	for _, bad := range []string{"", "short", "fc4be23b4e972707f36b8a828a93ba8z", "fc4be23b-4e972707f36b8a828a93ba8"} {
		if apiErr := ValidateHash(bad); apiErr == nil || apiErr.Kind != apierr.KindInput {
			t.Fatalf("无效 hash(%q) 应 input: %v", bad, apiErr)
		}
	}
}

func TestDecodePart(t *testing.T) {
	chunk := []byte{7, 8, 9}
	decoded, apiErr := decodePart(base64.StdEncoding.EncodeToString(chunk), 2)
	if apiErr != nil || string(decoded) != string(chunk) {
		t.Fatalf("decodePart=%v/%v", decoded, apiErr)
	}
	cases := []struct {
		data string
		part uint32
	}{
		{"", 1},  // 空 → 大小无效
		{"!", 1}, // 非法 base64
		{base64.StdEncoding.EncodeToString([]byte{1}), 0},                  // 分片号越界
		{base64.StdEncoding.EncodeToString([]byte{1}), 101},                // 分片号越界
		{base64.StdEncoding.EncodeToString(make([]byte, PART_BYTES+1)), 1}, // 超过 1MiB
	}
	for _, tc := range cases {
		if _, apiErr := decodePart(tc.data, tc.part); apiErr == nil || apiErr.Kind != apierr.KindInput {
			t.Fatalf("应 input: data=%q part=%d err=%v", tc.data, tc.part, apiErr)
		}
	}
}

func TestHostValidation(t *testing.T) {
	for _, ok := range []string{"bss.kugou.com", "https://bss.kugou.com", "http://upload.kugou.com/"} {
		if _, apiErr := host(ok); apiErr != nil {
			t.Fatalf("合法 host(%q) 被拒: %v", ok, apiErr)
		}
	}
	for _, bad := range []string{
		"https://kugou.com.attacker.invalid",
		"https://user:pass@x.kugou.com",
		"https://bss.kugou.com/?token=x",
		"https://bss.kugou.com/path",
		"ftp://bss.kugou.com",
		"kugou.com",
	} {
		if _, apiErr := host(bad); apiErr == nil || apiErr.Kind != apierr.KindDecode {
			t.Fatalf("非法 host(%q) 应 decode: %v", bad, apiErr)
		}
	}
	got, _ := host("http://bss.kugou.com/")
	if got != "http://bss.kugou.com" {
		t.Fatalf("应去掉尾斜杠: %q", got)
	}
}
