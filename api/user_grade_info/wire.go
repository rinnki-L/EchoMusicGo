package user_grade_info

// wireData 对齐 user_grade_info.rs:19-37 的 Data，全部 optional。
type wireData struct {
	Userid          *uint64  `json:"userid"`
	PGrade          *uint32  `json:"p_grade"`
	PSpeed          *float64 `json:"p_speed"`
	DSec            *uint64  `json:"d_sec"`
	PCurrentPoint   *uint64  `json:"p_current_point"`
	PGradePoint     *uint64  `json:"p_grade_point"`
	PNextGradePoint *uint64  `json:"p_next_grade_point"`
	PNextGrade      *uint32  `json:"p_next_grade"`
}
