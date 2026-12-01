package comment_playlist_send

import "probe/api/commentwrite"

// Convert 对齐上游 re-export 的 comment_write::convert。
func Convert(raw []byte) (*commentwrite.Acknowledgement, error) {
	return commentwrite.Convert(raw)
}
