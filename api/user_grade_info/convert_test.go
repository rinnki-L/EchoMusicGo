package user_grade_info

import "testing"

func TestConvertListeningGrade(t *testing.T) {
	got, err := Convert([]byte(gradeRaw))
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if got.UserID == nil || *got.UserID != 42 || got.Grade == nil || *got.Grade != 15 ||
		got.ListeningSpeed == nil || *got.ListeningSpeed != 2 ||
		got.ListeningSeconds == nil || *got.ListeningSeconds != 3600 ||
		got.CurrentPoints == nil || *got.CurrentPoints != 100 ||
		got.GradePoints == nil || *got.GradePoints != 80 ||
		got.NextGradePoints == nil || *got.NextGradePoints != 120 || got.NextGrade == nil || *got.NextGrade != 16 {
		t.Fatalf("字段映射不符: %+v", got)
	}
}

func TestConvertSparseAndErrors(t *testing.T) {
	sparse, err := Convert([]byte(`{"status":1,"error_code":0,"data":{"p_grade":null,"p_speed":"bad","d_sec":0}}`))
	if err != nil {
		t.Fatalf("稀疏字段不应失败: %v", err)
	}
	if sparse.Grade != nil || sparse.ListeningSpeed != nil || sparse.UserID != nil {
		t.Fatalf("null/坏值应为 nil: %+v", sparse)
	}
	if sparse.ListeningSeconds == nil || *sparse.ListeningSeconds != 0 {
		t.Fatalf("0 是有效值: %+v", sparse.ListeningSeconds)
	}
	for _, raw := range []string{
		`{"status":0,"error_code":35005,"data":{}}`,
		`{"error_code":0,"data":{}}`,
	} {
		if _, err := Convert([]byte(raw)); err == nil {
			t.Fatalf("应报错: %s", raw)
		}
	}
}
