package comment_image_upload

// 图片尺寸读取：评论配图提交需要 width/height（上游 Qt 从 QImage 读取）。
// JPEG/PNG 走标准库 DecodeConfig；WebP 只解析 VP8/VP8L/VP8X 头（不引入
// x/image/webp，保持纯标准库）。仅用于已通过 extension 校验的图片。

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg"
	_ "image/png"
)

// Dimensions 返回图片像素宽高；无法识别时 ok=false。
func Dimensions(data []byte) (width, height uint32, ok bool) {
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return webpDimensions(data)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, false
	}
	return uint32(cfg.Width), uint32(cfg.Height), true
}

func webpDimensions(data []byte) (uint32, uint32, bool) {
	offset := 12
	for offset+8 <= len(data) {
		kind := string(data[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		payload := offset + 8
		if size < 0 || payload+size > len(data) {
			return 0, 0, false
		}
		switch kind {
		case "VP8 ":
			if size < 10 {
				return 0, 0, false
			}
			if data[payload+3] != 0x9d || data[payload+4] != 0x01 || data[payload+5] != 0x2a {
				return 0, 0, false
			}
			width := binary.LittleEndian.Uint16(data[payload+6:payload+8]) & 0x3fff
			height := binary.LittleEndian.Uint16(data[payload+8:payload+10]) & 0x3fff
			if width == 0 || height == 0 {
				return 0, 0, false
			}
			return uint32(width), uint32(height), true
		case "VP8L":
			if size < 5 || data[payload] != 0x2f {
				return 0, 0, false
			}
			bits := binary.LittleEndian.Uint32(data[payload+1 : payload+5])
			width := (bits & 0x3fff) + 1
			height := ((bits >> 14) & 0x3fff) + 1
			return width, height, true
		case "VP8X":
			if size < 10 {
				return 0, 0, false
			}
			width := uint32(data[payload+4]) | uint32(data[payload+5])<<8 | uint32(data[payload+6])<<16
			height := uint32(data[payload+7]) | uint32(data[payload+8])<<8 | uint32(data[payload+9])<<16
			return width + 1, height + 1, true
		}
		offset = payload + size
		if size%2 == 1 {
			offset++
		}
	}
	return 0, 0, false
}
