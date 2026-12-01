package youth_listen_level_rank

import (
	"encoding/json"

	"probe/api/user_vip_detail"
)

// RankEntry 对齐上游 RankEntry（youth_listen_level_rank.rs:103-114）。
type RankEntry struct {
	UserID         *uint64                      `json:"user_id"`
	Rank           *uint64                      `json:"rank"`
	Nickname       string                       `json:"nickname"`
	AvatarURL      string                       `json:"avatar_url"`
	ListeningSpeed *float64                     `json:"listening_speed"`
	Points         *uint64                      `json:"points"`
	Membership     *user_vip_detail.Memberships `json:"membership"`
	MembershipRaw  json.RawMessage              `json:"membership_raw"`
	Extension      map[string]json.RawMessage   `json:"extension"`
}

// RankPage 对齐上游 RankPage（youth_listen_level_rank.rs:115-148）。
type RankPage struct {
	UserID              *uint64                      `json:"user_id"`
	RankType            *uint32                      `json:"rank_type"`
	Rank                *uint64                      `json:"rank"`
	RankPercent         *float64                     `json:"rank_percent"`
	RankDistance        *uint64                      `json:"rank_distance"`
	PeriodPoints        *uint64                      `json:"period_points"`
	ListeningSpeed      *float64                     `json:"listening_speed"`
	Grade               *uint32                      `json:"grade"`
	GradePoints         *uint64                      `json:"grade_points"`
	CurrentPoints       *uint64                      `json:"current_points"`
	NextGrade           *uint32                      `json:"next_grade"`
	NextGradePoints     *uint64                      `json:"next_grade_points"`
	CurrentGradeMinutes *uint64                      `json:"current_grade_minutes"`
	NextGradeMinutes    *uint64                      `json:"next_grade_minutes"`
	RemainingMinutes    *uint64                      `json:"remaining_minutes"`
	ListeningMinutes    *uint64                      `json:"listening_minutes"`
	ProvinceID          *uint64                      `json:"province_id"`
	CityID              *uint64                      `json:"city_id"`
	Total               *uint64                      `json:"total"`
	NextUpdate          *uint64                      `json:"next_update"`
	Nickname            string                       `json:"nickname"`
	AvatarURL           string                       `json:"avatar_url"`
	ProvinceName        string                       `json:"province_name"`
	CityName            string                       `json:"city_name"`
	RegisteredAt        string                       `json:"registered_at"`
	ServerTime          string                       `json:"server_time"`
	SpeedTiers          map[string]*float64          `json:"speed_tiers"`
	Membership          *user_vip_detail.Memberships `json:"membership"`
	MembershipRaw       json.RawMessage              `json:"membership_raw"`
	Entries             []RankEntry                  `json:"entries"`
	Extension           map[string]json.RawMessage   `json:"extension"`
}
