package user_verify

// UserAuthorization 对齐 user_verify.rs:16-20。
// authorization 是内存中的播放授权字符串，不写 cookie、不进日志。
type UserAuthorization struct {
	Valid          bool   `json:"valid"`
	Authorization  string `json:"authorization"`
}
