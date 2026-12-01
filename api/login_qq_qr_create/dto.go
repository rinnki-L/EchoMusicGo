package login_qq_qr_create

// Session 对齐 login_qq_qr_create.rs:17-25：交给登录服务的会话材料，不进 QML/日志。
type Session struct {
	XLoginURL     string `json:"xlogin_url"`
	PtLoginSig    string `json:"pt_login_sig"`
	Qrsig         string `json:"qrsig"`
	Cookie        string `json:"cookie"`
	PtqrToken     uint32 `json:"ptqrtoken"`
	OpenloginData string `json:"openlogin_data"`
}

// Created 对齐 login_qq_qr_create.rs:26-29。
type Created struct {
	Session      Session `json:"session"`
	ImageDataURL string  `json:"image_data_url"`
}
