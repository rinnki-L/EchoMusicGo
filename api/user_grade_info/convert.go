package user_grade_info

import (
	"encoding/json"

	"probe/apierr"
	"probe/domain/jsonutil"
)

// Convert 是纯函数：原始响应 → ListeningGrade。对齐 user_grade_info.rs:49-63。
func Convert(raw []byte) (*ListeningGrade, error) {
	var env jsonutil.Envelope[json.RawMessage]
	if err := jsonutil.Decode(raw, &env); err != nil {
		return nil, apierr.Decode()
	}
	if failure := apierr.Success(env.Status, env.ErrorCode); failure != nil {
		return nil, failure
	}
	root, err := jsonutil.Parse(env.Data)
	if err != nil {
		return nil, apierr.Decode()
	}
	var d wireData
	if err := jsonutil.FromValue(root, &d); err != nil {
		return nil, apierr.Decode()
	}
	return &ListeningGrade{
		UserID:           d.Userid,
		Grade:            d.PGrade,
		ListeningSpeed:   d.PSpeed,
		ListeningSeconds: d.DSec,
		CurrentPoints:    d.PCurrentPoint,
		GradePoints:      d.PGradePoint,
		NextGradePoints:  d.PNextGradePoint,
		NextGrade:        d.PNextGrade,
	}, nil
}
