package playlist_pic_upload

import (
	"probe/apierr"
	"probe/domain/jsonutil"
)

// wire 对齐 playlist_pic_upload.rs:46-54：IsSuccess/FileName（大写键名）。
type wire struct {
	IsSuccess bool   `json:"IsSuccess"`
	FileName  string `json:"FileName"`
}

// Convert 对齐 playlist_pic_upload.rs:69-78。
func Convert(raw []byte) (*UploadedCover, error) {
	var w wire
	if err := jsonutil.Decode(raw, &w); err != nil {
		return nil, apierr.Decode()
	}
	if !w.IsSuccess {
		return nil, apierr.New(apierr.KindBusiness, "图片服务拒绝了封面上传")
	}
	return &UploadedCover{FileName: w.FileName, Reference: "custom/" + w.FileName}, nil
}
