package services

// 评论配图上传编排：读本地图片 → comment_image_upload（BSS 两步）→ 返回 URL
// 与像素尺寸（评论写的 Attachment 需要）。凭证/路径不进错误文案。

import (
	"context"
	"os"

	"probe/api/comment_image_upload"
	"probe/apierr"
)

// CommentImageUpload 是评论配图上传结果。
type CommentImageUpload struct {
	URL    string
	Width  uint32
	Height uint32
}

// UploadImage 上传一张本地评论图片。BSS 传输不可用时返回 unsupported。
func (s *CommentWriteService) UploadImage(ctx context.Context, path string) (*CommentImageUpload, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	identity, err := Identity(s.st)
	if err != nil {
		return nil, err
	}
	info, statErr := os.Stat(path)
	if statErr != nil || !info.Mode().IsRegular() {
		return nil, apierr.New(apierr.KindInput, "读取评论图片失败")
	}
	if info.Size() <= 0 || info.Size() > comment_image_upload.MaxImageBytes {
		return nil, apierr.New(apierr.KindInput, "评论图片为空或超过 10MB")
	}
	image, readErr := os.ReadFile(path)
	if readErr != nil {
		return nil, apierr.New(apierr.KindInput, "读取评论图片失败")
	}
	client, ok := s.client.(comment_image_upload.Client)
	if !ok || client == nil {
		return nil, apierr.New(apierr.KindUnsupported, "评论图片上传暂不支持：BSS 传输未接入")
	}
	result, apiErr := comment_image_upload.Execute(ctx, client, identity, comment_image_upload.Query{Image: image})
	if apiErr != nil {
		return nil, apiErr
	}
	if result == nil || result.URL == "" {
		return nil, apierr.New(apierr.KindDecode, "评论图片上传未返回地址")
	}
	width, height, ok := comment_image_upload.Dimensions(image)
	if !ok {
		return nil, apierr.New(apierr.KindDecode, "无法识别评论图片尺寸")
	}
	return &CommentImageUpload{URL: result.URL, Width: width, Height: height}, nil
}
