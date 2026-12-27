// Package embeddedcover 从本地音频文件抽取内嵌封面（ID3v2 APIC / FLAC PICTURE）
// 并提供有界磁盘缓存。纯标准库、无 cgo，可独立单测。
//
// 对照上游 b46fd2f services/library/EmbeddedCoverCache（磁盘缓存部分）与原生
// 读取器导出内嵌图的职责（本仓库无 Qt 原生读取器，故在 Go 内直接解容器内嵌图）。
// 用途：本地文件没有远端封面时，用内嵌封面兜底。
package embeddedcover

import (
	"encoding/binary"
	"errors"
	"os"
)

// ErrNoCover 表示文件里没有找到可用的内嵌封面。
var ErrNoCover = errors.New("embeddedcover: 未找到内嵌封面")

// ErrUnsupported 表示无法识别的容器格式。
var ErrUnsupported = errors.New("embeddedcover: 不支持的音频容器")

// Picture 是一张内嵌封面。
type Picture struct {
	Data        []byte
	MIME        string
	Description string
	// PictureType 是 ID3 APIC / FLAC PICTURE 的图片类型（3=正面封面）。
	PictureType int
}

// ExtFromBytes 按图片头识别扩展名（png/jpg/gif/webp），无法识别返回空串。
// 对齐 EmbeddedCoverCache.cpp:33-46 的 extension()。
func ExtFromBytes(header []byte) string {
	if len(header) < 12 {
		return ""
	}
	switch {
	case header[0] == 0x89 && header[1] == 'P' && header[2] == 'N' && header[3] == 'G':
		return "png"
	case header[0] == 0xFF && header[1] == 0xD8 && header[2] == 0xFF:
		return "jpg"
	case string(header[:6]) == "GIF87a" || string(header[:6]) == "GIF89a":
		return "gif"
	case string(header[:4]) == "RIFF" && string(header[8:12]) == "WEBP":
		return "webp"
	}
	return ""
}

// ExtractBytes 从完整音频文件字节中抽取内嵌封面。优先正面封面（type 3），
// 否则取最大的一张。
func ExtractBytes(data []byte) (*Picture, error) {
	var pictures []*Picture
	switch {
	case len(data) >= 4 && string(data[:4]) == "fLaC":
		pictures = parseFLAC(data)
	case len(data) >= 3 && string(data[:3]) == "ID3":
		pictures = parseID3v2(data)
	default:
		// 裸 MP3（无 ID3 头）没有内嵌封面。
		if len(data) >= 2 && data[0] == 0xFF && (data[1]&0xE0) == 0xE0 {
			return nil, ErrNoCover
		}
		return nil, ErrUnsupported
	}
	return choose(pictures)
}

// ExtractFile 读取本地音频文件并抽取内嵌封面。为避免整盘读入巨型文件，超过
// maxScanBytes 的文件只扫描前 maxScanBytes 字节（内嵌封面通常在文件头部）。
func ExtractFile(path string) (*Picture, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := info.Size()
	if size <= 0 {
		return nil, ErrNoCover
	}
	read := size
	if read > maxScanBytes {
		read = maxScanBytes
	}
	buf := make([]byte, read)
	if _, err := ioReadFull(f, buf); err != nil {
		return nil, err
	}
	return ExtractBytes(buf)
}

// maxScanBytes 限制单次扫描量（内嵌封面几乎都在文件头）。
const maxScanBytes = 32 << 20

func ioReadFull(f *os.File, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := f.Read(buf[total:])
		total += n
		if err != nil {
			if total == len(buf) {
				return total, nil
			}
			return total, err
		}
	}
	return total, nil
}

// choose 优先正面封面，其次最大的一张。
func choose(pictures []*Picture) (*Picture, error) {
	var best *Picture
	for _, p := range pictures {
		if p == nil || len(p.Data) == 0 {
			continue
		}
		if p.PictureType == 3 {
			return p, nil
		}
		if best == nil || len(p.Data) > len(best.Data) {
			best = p
		}
	}
	if best == nil {
		return nil, ErrNoCover
	}
	return best, nil
}

// ---- FLAC ----

func parseFLAC(data []byte) []*Picture {
	const pictureBlock = 6
	var out []*Picture
	pos := 4
	for pos+4 <= len(data) {
		header := data[pos]
		last := header&0x80 != 0
		blockType := header & 0x7F
		length := int(data[pos+1])<<16 | int(data[pos+2])<<8 | int(data[pos+3])
		pos += 4
		if length < 0 || pos+length > len(data) {
			break
		}
		block := data[pos : pos+length]
		pos += length
		if blockType == pictureBlock {
			if p := parseFLACPicture(block); p != nil {
				out = append(out, p)
			}
		}
		if last {
			break
		}
	}
	return out
}

func parseFLACPicture(block []byte) *Picture {
	if len(block) < 8 {
		return nil
	}
	ptype := int(binary.BigEndian.Uint32(block[0:4]))
	mimeLen := int(binary.BigEndian.Uint32(block[4:8]))
	off := 8
	if mimeLen < 0 || off+mimeLen > len(block) {
		return nil
	}
	mime := string(block[off : off+mimeLen])
	off += mimeLen
	if off+4 > len(block) {
		return nil
	}
	descLen := int(binary.BigEndian.Uint32(block[off : off+4]))
	off += 4
	if descLen < 0 || off+descLen+16+4 > len(block) {
		return nil
	}
	desc := string(block[off : off+descLen])
	off += descLen
	off += 16 // width/height/depth/colors
	dataLen := int(binary.BigEndian.Uint32(block[off : off+4]))
	off += 4
	if dataLen < 0 || off+dataLen > len(block) {
		return nil
	}
	return &Picture{Data: block[off : off+dataLen], MIME: mime, Description: desc, PictureType: ptype}
}

// ---- ID3v2 ----

func parseID3v2(data []byte) []*Picture {
	if len(data) < 10 {
		return nil
	}
	version := data[3]
	flags := data[5]
	tagSize := syncsafe(data[6:10])
	if tagSize <= 0 || 10+tagSize > len(data) {
		// 标签被截断（可能只读了前 32MiB，但 ID3 很小通常不会）；尽力而为。
		if 10+tagSize > len(data) {
			tagSize = len(data) - 10
		}
	}
	body := data[10 : 10+tagSize]
	if flags&0x80 != 0 {
		body = deunsync(body)
	}
	pos := 0
	// 扩展头（v2.3 flag 0x40）。
	if flags&0x40 != 0 && version >= 3 {
		if len(body) < 4 {
			return nil
		}
		var extSize int
		if version == 4 {
			extSize = syncsafe(body[0:4])
		} else {
			extSize = 4 + int(binary.BigEndian.Uint32(body[0:4]))
		}
		if extSize < 0 || extSize > len(body) {
			return nil
		}
		pos = extSize
	}
	var out []*Picture
	for pos < len(body) {
		if version == 2 {
			// v2.2：3 字节 ID + 3 字节大小 + 无 flags。
			if pos+6 > len(body) {
				break
			}
			id := string(body[pos : pos+3])
			if id == "\x00\x00\x00" {
				break
			}
			size := int(body[pos+3])<<16 | int(body[pos+4])<<8 | int(body[pos+5])
			pos += 6
			if size < 0 || pos+size > len(body) {
				break
			}
			if id == "PIC" {
				if p := parseAPIC(body[pos:pos+size], 2); p != nil {
					out = append(out, p)
				}
			}
			pos += size
			continue
		}
		if pos+10 > len(body) {
			break
		}
		id := string(body[pos : pos+4])
		if id[0] == 0 {
			break // padding
		}
		var size int
		if version == 4 {
			size = syncsafe(body[pos+4 : pos+8])
		} else {
			size = int(binary.BigEndian.Uint32(body[pos+4 : pos+8]))
		}
		pos += 10
		if size < 0 || pos+size > len(body) {
			break
		}
		if id == "APIC" {
			if p := parseAPIC(body[pos:pos+size], version); p != nil {
				out = append(out, p)
			}
		}
		pos += size
	}
	return out
}

// parseAPIC 解析 APIC/PIC 帧体：encoding(1) + MIME + pictureType(1) + description + data。
func parseAPIC(frame []byte, version byte) *Picture {
	if len(frame) < 2 {
		return nil
	}
	enc := frame[0]
	rest := frame[1:]
	var mime string
	if version == 2 {
		// v2.2 PIC：3 字节图片格式（如 "JPG"）。
		if len(rest) < 3 {
			return nil
		}
		mime = imageMIME(string(rest[:3]))
		rest = rest[3:]
	} else {
		n := indexByte(rest, 0)
		if n < 0 {
			return nil
		}
		mime = string(rest[:n])
		rest = rest[n+1:]
	}
	if len(rest) < 1 {
		return nil
	}
	ptype := int(rest[0])
	rest = rest[1:]
	// 描述字段（按编码以 null 结尾）。
	rest = skipTerminated(rest, enc)
	if len(rest) == 0 {
		return nil
	}
	return &Picture{Data: rest, MIME: mime, PictureType: ptype}
}

// skipTerminated 跳过按编码结尾的描述字符串。
func skipTerminated(b []byte, enc byte) []byte {
	switch enc {
	case 1, 2: // UTF-16，双零结尾
		for i := 0; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				return b[i+2:]
			}
		}
		return b[len(b):]
	default: // latin1/utf8，单零结尾
		if n := indexByte(b, 0); n >= 0 {
			return b[n+1:]
		}
		return b[len(b):]
	}
}

func imageMIME(code string) string {
	switch code {
	case "PNG":
		return "image/png"
	case "JPG":
		return "image/jpeg"
	}
	return "image/" + code
}

func indexByte(b []byte, c byte) int {
	for i := range b {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// deunsync 撤销 ID3v2 的整体 unsynchronisation（0xFF 0x00 → 0xFF）。
func deunsync(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		out = append(out, b[i])
		if b[i] == 0xFF && i+1 < len(b) && b[i+1] == 0x00 {
			i++
		}
	}
	return out
}

func syncsafe(b []byte) int {
	return int(b[0]&0x7F)<<21 | int(b[1]&0x7F)<<14 | int(b[2]&0x7F)<<7 | int(b[3]&0x7F)
}
