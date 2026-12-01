package login_wx_create

// Session 对齐 login_wx_create.rs:31-34：uuid 作为轮询 key + 二维码 JPEG data URL。
type Session struct {
	Key          string `json:"key"`
	ImageDataURL string `json:"image_data_url"`
}
