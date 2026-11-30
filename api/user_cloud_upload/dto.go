// Package user_cloud_upload 对应上游 crates/echo-api/src/module/user_cloud_upload.rs：
// 云盘上传各阶段。Qt 负责队列/限速，本包只做单阶段请求组装与响应解码；
// 失败不在此重试。Add 阶段走 mcloud /v1/add_files 的 AES/RSA 信封；
// auth/initiate/part/complete 走 BSS 上传，需要向外部 kugou.com 上传地址发请求
// （request_cloud_upload），该传输能力未在 apiutil 提供，故这四个阶段需要调用方
// 注入一个 UploadClient，否则运行时返回 unsupported（见报告）。
package user_cloud_upload

import (
	"encoding/json"

	"probe/api/user_cloud"
)

// Transfer 对齐 user_cloud_upload.rs:43-49。
type Transfer struct {
	Host          string
	Authorization string
	UploadID      string
}

// CloudFile 对齐 user_cloud_upload.rs:50-62：Add 阶段加入云盘的文件元数据。
type CloudFile struct {
	Name         string
	Ext          string
	AuthorName   string
	Hash         string
	HashStd      string
	AudioID      uint64
	AlbumAudioID uint64
	Size         uint64
	TimeLen      uint64
}

// BssData 对齐 user_cloud_upload.rs:63-87：BSS 各阶段响应。
type BssData struct {
	Authorization string  `json:"authorization"`
	UploadID      string  `json:"upload_id"`
	ExternalHost  string  `json:"external_host"`
	Hash          string  `json:"x-bss-hash"`
	Filename      string  `json:"x-bss-filename"`
	Partnumber    *uint32 `json:"partnumber"`
	TotalLength   *uint64 `json:"total_length"`
}

// AddData 对齐 user_cloud_upload.rs:97-103：list + flatten 的配额计数。
type AddData struct {
	user_cloud.CloudCounters
	List []AddedFile `json:"list"`
}

// AddedFile 对齐 user_cloud_upload.rs:104-114：metadata 是 flatten 剩余键。
type AddedFile struct {
	KVid         *uint64        `json:"kv_id"`
	AlbumAudioID *uint64        `json:"album_audio_id"`
	Hash         string         `json:"hash"`
	Metadata     map[string]any `json:"-"`
}

// MarshalJSON 把 metadata 的剩余键平铺进 AddedFile（对应 #[serde(flatten)]）。
func (a AddedFile) MarshalJSON() ([]byte, error) {
	known := struct {
		KVid         *uint64 `json:"kv_id"`
		AlbumAudioID *uint64 `json:"album_audio_id"`
		Hash         string  `json:"hash"`
	}{a.KVid, a.AlbumAudioID, a.Hash}
	base, err := json.Marshal(known)
	if err != nil {
		return nil, err
	}
	if len(a.Metadata) == 0 {
		return base, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(base, &obj); err != nil {
		return nil, err
	}
	for key, value := range a.Metadata {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		obj[key] = encoded
	}
	return json.Marshal(obj)
}
