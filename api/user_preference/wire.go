// wire 字段照抄 user_preference.rs:10-25：六个值都保留原始 JSON。
package user_preference

type wireData struct {
	Mode     any `json:"mode"`
	Gender   any `json:"gender"`
	Age      any `json:"age"`
	Lang     any `json:"lang"`
	Style    any `json:"style"`
	SongLang any `json:"song_lang"`
}
