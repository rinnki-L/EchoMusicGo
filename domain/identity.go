package domain

import (
	"encoding/json"

	"probe/domain/jsonutil"
)

// Profile 对齐 domain.rs:142-162。
type Profile struct {
	ID                  uint64          `json:"id"`
	Nickname            string          `json:"nickname"`
	AvatarURL           string          `json:"avatar_url"`
	Gender              *uint32         `json:"gender"`
	VIPType             *uint32         `json:"vip_type"`
	Follows             *uint64         `json:"follows"`
	Fans                *uint64         `json:"fans"`
	Biography           string          `json:"biography"`
	Friends             *uint64         `json:"friends"`
	Grade               *uint32         `json:"grade"`
	ListeningMinutes    *uint64         `json:"listening_minutes"`
	Visitors            *uint64         `json:"visitors"`
	RegisteredAtSeconds *uint64         `json:"registered_at_seconds"`
	Province            string          `json:"province"`
	City                string          `json:"city"`
	IPLocation          string          `json:"ip_location"`
	Birthday            string          `json:"birthday"`
	Identity            ProfileIdentity `json:"identity"`
}

// ProfileIdentity 对齐 domain.rs:164-180：与控件展示无关的账号身份事实。
type ProfileIdentity struct {
	ActorCode            *uint32  `json:"actor_code"`
	BusinessCode         *uint32  `json:"business_code"`
	StarCode             *uint32  `json:"star_code"`
	SingerCode           *uint32  `json:"singer_code"`
	LegacyStarCode       *int32   `json:"legacy_star_code"`
	TalentBits           *uint32  `json:"talent_bits"`
	Actor                bool     `json:"actor"`
	Business             bool     `json:"business"`
	Star                 bool     `json:"star"`
	Singer               bool     `json:"singer"`
	Authorizations       []string `json:"authorizations"`
	TalentAuthorizations []string `json:"talent_authorizations"`
	SingerAuthorizations []string `json:"singer_authorizations"`
}

// AccountSession 对齐 domain.rs:186-195：显式刷新后的会话；
// 加密 wire 凭证不并入 Profile。
type AccountSession struct {
	UserID            uint64  `json:"user_id"`
	Token             string  `json:"token"`
	RefreshCredential string  `json:"refresh_credential"`
	ExpiresAtSeconds  *uint64 `json:"expires_at_seconds"`
	Nickname          string  `json:"nickname"`
	AvatarURL         string  `json:"avatar_url"`
}

// LoginAuthorization 对齐 domain.rs:197-206：首次登录可能没有刷新凭证/过期
// 时间；未知值保持未知，绝不为了凑齐 DTO 而制造刷新 token 或过期时间。
type LoginAuthorization struct {
	UserID            uint64  `json:"user_id"`
	Token             string  `json:"token"`
	RefreshCredential *string `json:"refresh_credential"`
	ExpiresAtSeconds  *uint64 `json:"expires_at_seconds"`
	Nickname          string  `json:"nickname"`
	AvatarURL         string  `json:"avatar_url"`
}

// QrLoginSession 对齐 domain.rs:207-211。
type QrLoginSession struct {
	Key          string `json:"key"`
	ImageDataURL string `json:"image_data_url"`
}

// QrLoginState 对齐 domain.rs:212-219 的 snake_case 枚举。
type QrLoginState string

const (
	QrStateWaiting    QrLoginState = "waiting"
	QrStateScanned    QrLoginState = "scanned"
	QrStateExpired    QrLoginState = "expired"
	QrStateAuthorized QrLoginState = "authorized"
)

// QrAuthorization 对齐 domain.rs:221-229：扫码授权不提供 t1 与过期时间；
// 刷新是独立请求，绝不从密码/token 登录契约里伪造这些凭证。
type QrAuthorization struct {
	UserID    uint64 `json:"user_id"`
	Token     string `json:"token"`
	Nickname  string `json:"nickname"`
	AvatarURL string `json:"avatar_url"`
}

// QrLoginStatus 对齐 domain.rs:230-243（authorization 缺省时不出现在序列化里）。
type QrLoginStatus struct {
	State         QrLoginState     `json:"state"`
	Authorization *QrAuthorization `json:"authorization,omitempty"`
}

// RegisteredDevice 对齐 domain.rs:245-248。
type RegisteredDevice struct {
	DFID string `json:"dfid"`
}

// LoginDevice 对齐 domain.rs:330-344。TransportFingerprint 是显式设备登出
// 的目标指纹，QML/界面从不展示它。
type LoginDevice struct {
	ID                   string  `json:"id"`
	TransportFingerprint string  `json:"transport_fingerprint"`
	Model                string  `json:"model"`
	Platform             string  `json:"platform"`
	Location             string  `json:"location"`
	LoginType            *int64  `json:"login_type"`
	ActiveAtSeconds      *uint64 `json:"active_at_seconds"`
	NewAtSeconds         *uint64 `json:"new_at_seconds"`
	AppID                *uint32 `json:"app_id"`
	ClientVersion        *uint32 `json:"client_version"`
	Current              bool    `json:"current"`
}

// SocialUser 对齐 domain.rs:285-300：明确的社交身份；纯歌手记录绝不捏造用户 ID。
type SocialUser struct {
	Key              string              `json:"key"`
	UserID           uint64              `json:"user_id"`
	ArtistID         *uint64             `json:"artist_id"`
	Nickname         string              `json:"nickname"`
	AvatarURL        string              `json:"avatar_url"`
	Description      string              `json:"description"`
	Grade            *uint32             `json:"grade"`
	Following        *bool               `json:"following"`
	Mutual           *bool               `json:"mutual"`
	VisitedAtSeconds *uint64             `json:"visited_at_seconds"`
	Identity         ProfileIdentity     `json:"identity"`
	Membership       SocialMembership    `json:"membership"`
	IdentityFacts    SocialIdentityFacts `json:"identity_facts"`
	// ProviderExtension 对齐 domain.rs:299 的 provider_extension（friends 行
	// #[serde(flatten)] 的原始扩展字段）；其余端点为空对象。
	ProviderExtension json.RawMessage `json:"provider_extension,omitempty"`
}

// SocialIdentityFacts 对齐 domain.rs:301-313：provider 事实保持可空；
// 上面的徽标布尔只是展示层。
type SocialIdentityFacts struct {
	TalentBits   *uint32 `json:"talent_bits"`
	StarCode     *int32  `json:"star_code"`
	SingerStatus *uint32 `json:"singer_status"`
	VIPType      *uint32 `json:"vip_type"`
	UserType     *uint32 `json:"user_type"`
	FriendCode   *uint32 `json:"friend_code"`
	// IdentityType 是 follow 列表的原始 iden_type；收藏页用
	// singerid + iden_type==1 标记歌手。
	IdentityType *uint32 `json:"identity_type"`
}

// SocialMembership 对齐 domain.rs:314-318。
type SocialMembership struct {
	SuperActive  bool `json:"super_active"`
	DeluxeActive bool `json:"deluxe_active"`
}

// SocialPage 对齐 domain.rs:319-329。friends 目前没有非空样本，
// 未映射条目单独保留，绝不伪造行数据。
type SocialPage struct {
	Users           []SocialUser    `json:"users"`
	Total           *uint64         `json:"total"`
	NextPage        *uint32         `json:"next_page"`
	VisitorCount    *uint64         `json:"visitor_count"`
	ListRevision    *uint64         `json:"list_revision"`
	UnmappedEntries json.RawMessage `json:"unmapped_entries"`
}

func (x *Profile) UnmarshalJSON(data []byte) error             { return jsonutil.Decode(data, x) }
func (x *ProfileIdentity) UnmarshalJSON(data []byte) error     { return jsonutil.Decode(data, x) }
func (x *AccountSession) UnmarshalJSON(data []byte) error      { return jsonutil.Decode(data, x) }
func (x *LoginAuthorization) UnmarshalJSON(data []byte) error  { return jsonutil.Decode(data, x) }
func (x *QrLoginSession) UnmarshalJSON(data []byte) error      { return jsonutil.Decode(data, x) }
func (x *QrAuthorization) UnmarshalJSON(data []byte) error     { return jsonutil.Decode(data, x) }
func (x *QrLoginStatus) UnmarshalJSON(data []byte) error       { return jsonutil.Decode(data, x) }
func (x *RegisteredDevice) UnmarshalJSON(data []byte) error    { return jsonutil.Decode(data, x) }
func (x *LoginDevice) UnmarshalJSON(data []byte) error         { return jsonutil.Decode(data, x) }
func (x *SocialUser) UnmarshalJSON(data []byte) error          { return jsonutil.Decode(data, x) }
func (x *SocialIdentityFacts) UnmarshalJSON(data []byte) error { return jsonutil.Decode(data, x) }
func (x *SocialMembership) UnmarshalJSON(data []byte) error    { return jsonutil.Decode(data, x) }
func (x *SocialPage) UnmarshalJSON(data []byte) error          { return jsonutil.Decode(data, x) }
