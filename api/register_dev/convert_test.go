package register_dev

import (
	"errors"
	"strings"
	"testing"

	"probe/apierr"
)

func TestConvert(t *testing.T) {
	longDFID := strings.Repeat("x", 513)
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr string
	}{
		{"成功", `{"status":1,"error_code":0,"data":{"dfid":"abc"}}`, "abc", ""},
		{"忽略多余字段", `{"status":1,"error_code":0,"data":{"dfid":"abc","mid":"m"}}`, "abc", ""},
		{"status 为字符串", `{"status":"1","error_code":"0","data":{"dfid":"abc"}}`, "abc", ""},
		{"空数组", `{"status":1,"error_code":0,"data":[]}`, "", apierr.KindDeviceRegistrationUnassigned},
		{"空对象", `{"status":1,"error_code":0,"data":{}}`, "", apierr.KindDeviceRegistrationUnassigned},
		{"业务失败", `{"status":0,"error_code":123,"data":{}}`, "", apierr.KindBusiness},
		{"dfid 为 -", `{"status":1,"error_code":0,"data":{"dfid":"-"}}`, "", apierr.KindAuthentication},
		{"dfid 为空", `{"status":1,"error_code":0,"data":{"dfid":""}}`, "", apierr.KindAuthentication},
		{"dfid 超长", `{"status":1,"error_code":0,"data":{"dfid":"` + longDFID + `"}}`, "", apierr.KindAuthentication},
		{"dfid 是数字（scalar 语义转文本）", `{"status":1,"error_code":0,"data":{"dfid":123}}`, "123", ""},
		{"data 是字符串", `{"status":1,"error_code":0,"data":"abc"}`, "", apierr.KindDecode},
		{"data 缺失", `{"status":1,"error_code":0}`, "", apierr.KindDecode},
		{"缺 error_code", `{"status":1,"data":{"dfid":"abc"}}`, "", apierr.KindDecode},
		{"非 JSON", `<html>`, "", apierr.KindDecode},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			device, err := Convert([]byte(tc.raw))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if device == nil || device.DFID != tc.want {
					t.Fatalf("device=%+v，期望 dfid=%q", device, tc.want)
				}
				return
			}
			if err == nil {
				t.Fatalf("期望 %s 错误，得到 device=%+v", tc.wantErr, device)
			}
			var apiErr *apierr.ApiError
			if !errors.As(err, &apiErr) {
				t.Fatalf("不是 ApiError: %v", err)
			}
			if apiErr.Kind != tc.wantErr {
				t.Fatalf("kind=%q，期望 %q（err=%v）", apiErr.Kind, tc.wantErr, err)
			}
		})
	}
}
