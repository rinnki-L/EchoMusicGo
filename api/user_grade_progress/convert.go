package user_grade_progress

import (
	"probe/api/user_grade_info"
)

// Convert 是纯函数：上报响应与查询响应共用同一个 ListeningGrade 解码
// （上游 execute_mode 最后同样调用 convert）。薄封装让本端点也有独立的
// convert_test.go，避免以后上游拆开语义时漏改。
func Convert(raw []byte) (*user_grade_info.ListeningGrade, error) {
	return user_grade_info.Convert(raw)
}
