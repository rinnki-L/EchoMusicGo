// Package import_playlist 对应上游 crates/echo-api/src/module/import_playlist.rs：
// 外部歌单导入的「分享链接 / 截图」阶段与任务结果。Asset 服务的 ID 在状态行里是
// 字符串、在确认与结果里是数字，逐字对齐上游 wire。
package import_playlist

// wireCreated 对齐 import_playlist.rs:45-59 的 CreatedWire。
type wireCreated struct {
	UserID   *uint64 `json:"userid"`
	ID       *uint64 `json:"id"`
	ListID   *uint64 `json:"listid"`
	Source   *uint32 `json:"source"`
	TaskType *uint32 `json:"task_type"`
	Status   *int32  `json:"status"`
}

// wireStatus 对齐 import_playlist.rs:60-87 的 StatusWire。
type wireStatus struct {
	UserID      *uint64 `json:"userid"`
	ID          *uint64 `json:"id"`
	ListID      *uint64 `json:"listid"`
	Source      *uint32 `json:"source"`
	Status      *int32  `json:"status"`
	Name        string  `json:"name"`
	SongsNum    *uint64 `json:"songs_num"`
	MatchedNum  *uint64 `json:"matched_num"`
	ImportedNum *uint64 `json:"imported_num"`
	MissedNum   *uint64 `json:"missed_num"`
	Msg         string  `json:"msg"`
	TaskType    *uint32 `json:"type"`
}

// wireResult 对齐 import_playlist.rs:97-119 的 ResultData。
type wireResult struct {
	UserID      *uint64      `json:"userid"`
	ListID      *uint64      `json:"listid"`
	ID          *uint64      `json:"id"`
	Source      *uint32      `json:"source"`
	Status      *int32       `json:"status"`
	Name        string       `json:"name"`
	SongsNum    *uint64      `json:"songs_num"`
	ImportedNum *uint64      `json:"imported_num"`
	MissedNum   *uint64      `json:"missed_num"`
	Missed      []wireMissed `json:"missed"`
}

// wireMissed 对齐 import_playlist.rs:120-130 的 MissedWire。
type wireMissed struct {
	AudioName  string `json:"audio_name"`
	AuthorName string `json:"author_name"`
	AlbumName  string `json:"album_name"`
	Reason     string `json:"reason"`
}

// wireCount 对齐 import_playlist.rs:131-139 的 CountWire。
type wireCount struct {
	UserID    *uint64 `json:"userid"`
	Count     *uint64 `json:"count"`
	FailCount *uint64 `json:"fail_count"`
}

// AssetWire / ResultWire 是两层信封（Asset 用 errcode，Result 用 error_code），
// 在 convert.go 用 jsonutil.ErrcodeEnvelope / Envelope 直接解码，无需本地声明。
