package youth_listen_level_rank

import "encoding/json"

// wireData 对齐 youth_listen_level_rank.rs:21-83 的 Data，全部 optional/text/list。
type wireData struct {
	Userid           *uint64         `json:"userid"`
	RankType         *uint32         `json:"rank_type"`
	Rank             *uint64         `json:"rank"`
	RankPercent      *float64        `json:"rank_percent"`
	RankDistance     *uint64         `json:"rank_distance"`
	Point            *uint64         `json:"point"`
	PSpeed           *float64        `json:"p_speed"`
	PGrade           *uint32         `json:"p_grade"`
	PGradePoint      *uint64         `json:"p_grade_point"`
	PCurrentPoint    *uint64         `json:"p_current_point"`
	PNextGrade       *uint32         `json:"p_next_grade"`
	PNextGradePoint  *uint64         `json:"p_next_grade_point"`
	PCurrentGradeMin *uint64         `json:"p_current_grade_min"`
	PNextGradeMin    *uint64         `json:"p_next_grade_min"`
	PRemainGradeMin  *uint64         `json:"p_remain_grade_min"`
	Duration         *uint64         `json:"duration"`
	ProvinceID       *uint64         `json:"province_id"`
	CityID           *uint64         `json:"city_id"`
	Total            *uint64         `json:"total"`
	NextUpdatetime   *uint64         `json:"next_updatetime"`
	Nickname         string          `json:"nickname"`
	Pic              string          `json:"pic"`
	ProvinceName     string          `json:"province_name"`
	CityName         string          `json:"city_name"`
	RegTime          string          `json:"reg_time"`
	Servertime       string          `json:"servertime"`
	RankList         []wireEntry     `json:"rank_list"`
	Vipinfo          json.RawMessage `json:"vipinfo"`
}

// wireEntry 对齐同一文件 84-102 的 Entry。
type wireEntry struct {
	Userid   *uint64         `json:"userid"`
	Rank     *uint64         `json:"rank"`
	PSpeed   *float64        `json:"p_speed"`
	Point    *uint64         `json:"point"`
	Nickname string          `json:"nickname"`
	Pic      string          `json:"pic"`
	Vipinfo  json.RawMessage `json:"vipinfo"`
}

var dataKnownKeys = []string{
	"userid", "rank_type", "rank", "rank_percent", "rank_distance", "point", "p_speed",
	"p_grade", "p_grade_point", "p_current_point", "p_next_grade", "p_next_grade_point",
	"p_current_grade_min", "p_next_grade_min", "p_remain_grade_min", "duration",
	"province_id", "city_id", "total", "next_updatetime", "nickname", "pic",
	"province_name", "city_name", "reg_time", "servertime", "rank_list",
	"p_speed_info", "vipinfo",
}

var entryKnownKeys = []string{"userid", "rank", "p_speed", "point", "nickname", "pic", "vipinfo"}
