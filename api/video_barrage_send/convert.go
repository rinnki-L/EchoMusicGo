package video_barrage_send

import "probe/api/barrage"

// Convert 对齐 util/comment_write.rs:52-65：只确认受理，不推断审核结果。
func Convert(raw []byte) (*Acknowledgement, error) { return barrage.ConvertAck(raw) }
