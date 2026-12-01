package user_grade_info

// ListeningGrade 对齐上游 ListeningGrade（user_grade_info.rs:38-48）。
type ListeningGrade struct {
	UserID           *uint64  `json:"user_id"`
	Grade            *uint32  `json:"grade"`
	ListeningSpeed   *float64 `json:"listening_speed"`
	ListeningSeconds *uint64  `json:"listening_seconds"`
	CurrentPoints    *uint64  `json:"current_points"`
	GradePoints      *uint64  `json:"grade_points"`
	NextGradePoints  *uint64  `json:"next_grade_points"`
	NextGrade        *uint32  `json:"next_grade"`
}
