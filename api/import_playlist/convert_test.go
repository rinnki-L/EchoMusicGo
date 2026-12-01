package import_playlist

import (
	"testing"

	"probe/apierr"
)

func TestConvertCreated(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":{"userid":900001,"id":42,"listid":7,"source":3,"task_type":0,"status":1}}`)
	task, err := convertCreated(raw)
	if err != nil {
		t.Fatal(err)
	}
	if task.TaskID == nil || *task.TaskID != 42 || task.UserID == nil || *task.UserID != 900001 ||
		task.CloudListID == nil || *task.CloudListID != 7 || task.Source == nil || *task.Source != 3 ||
		task.TaskType == nil || *task.TaskType != 0 || task.Status == nil || *task.Status != 1 {
		t.Fatalf("task=%+v", task)
	}
}

func TestConvertStatus(t *testing.T) {
	raw := []byte(`{"status":1,"errcode":0,"data":[{"userid":1,"id":2,"listid":3,"source":3,"status":2,"name":"导入中","songs_num":10,"matched_num":8,"imported_num":7,"missed_num":1,"msg":"进行中","type":0}]}`)
	tasks, err := convertStatus(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 {
		t.Fatalf("tasks=%d", len(tasks))
	}
	task := tasks[0]
	if task.TaskID == nil || *task.TaskID != 2 || task.Title != "导入中" ||
		task.Total == nil || *task.Total != 10 || task.Matched == nil || *task.Matched != 8 ||
		task.Imported == nil || *task.Imported != 7 || task.Missed == nil || *task.Missed != 1 ||
		task.Message != "进行中" || task.TaskType == nil || *task.TaskType != 0 {
		t.Fatalf("task=%+v", task)
	}
	// null / 缺失 data → 空列表。
	for _, row := range []string{`{"status":1,"errcode":0,"data":null}`, `{"status":1,"errcode":0}`} {
		got, err := convertStatus([]byte(row))
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("%s 应空列表: %v %+v", row, err, got)
		}
	}
}

func TestConvertResult(t *testing.T) {
	raw := []byte(`{"status":1,"error_code":0,"data":{"userid":1,"listid":3,"id":2,"source":3,"status":2,"name":"我的导入","songs_num":5,"imported_num":4,"missed_num":1,"missed":[{"audio_name":"歌","author_name":"歌手","album_name":"专辑","reason":"未找到"}]}}`)
	res, err := convertResult(raw, 2, 20)
	if err != nil {
		t.Fatal(err)
	}
	if res.Page != 2 || res.PageSize != 20 {
		t.Fatalf("分页不符: %+v", res)
	}
	if res.Task.Title != "我的导入" || res.Task.TaskType != nil ||
		res.Task.Matched != nil || res.Task.Imported == nil || *res.Task.Imported != 4 {
		t.Fatalf("task=%+v", res.Task)
	}
	if len(res.MissedTracks) != 1 || res.MissedTracks[0].Title != "歌" ||
		res.MissedTracks[0].Artist != "歌手" || res.MissedTracks[0].Reason != "未找到" {
		t.Fatalf("missed=%+v", res.MissedTracks)
	}
}

func TestConvertUploadAndCount(t *testing.T) {
	up, err := convertUpload([]byte(`{"status":1,"errcode":0,"data":"ok"}`))
	if err != nil || up == nil || !up.Uploaded {
		t.Fatalf("upload=%+v err=%v", up, err)
	}
	count, err := convertCount([]byte(`{"status":1,"errcode":0,"data":{"userid":1,"count":3,"fail_count":1}}`))
	if err != nil || count == nil || count.Count == nil || *count.Count != 3 ||
		count.FailedCount == nil || *count.FailedCount != 1 {
		t.Fatalf("count=%+v err=%v", count, err)
	}
}

func TestConvertEnvelopeErrors(t *testing.T) {
	// Asset 信封 errcode 失败 → business。
	if _, err := convertCreated([]byte(`{"status":0,"errcode":30001}`)); err == nil || err.Kind != apierr.KindBusiness {
		t.Fatalf("errcode 应 business: %v", err)
	}
	// Result 信封 error_code 失败 → business。
	if _, err := convertResult([]byte(`{"status":0,"error_code":152,"data":{}}`), 1, 1); err == nil || err.Kind != apierr.KindBusiness {
		t.Fatalf("error_code 应 business: %v", err)
	}
	// data null / 非对象 → decode。
	for _, raw := range []string{
		`{"status":1,"errcode":0,"data":null}`,
		`{"status":1,"errcode":0,"data":"x"}`,
	} {
		if _, err := convertCreated([]byte(raw)); err == nil || err.Kind != apierr.KindDecode {
			t.Fatalf("%s 应 decode: %v", raw, err)
		}
	}
	if _, err := convertStatus([]byte(`not json`)); err == nil || err.Kind != apierr.KindDecode {
		t.Fatalf("非法 JSON 应 decode: %v", err)
	}
	if _, err := convertStatus([]byte(`{"status":1,"errcode":0,"data":{"a":1}}`)); err == nil || err.Kind != apierr.KindDecode {
		t.Fatalf("data 非数组应 decode: %v", err)
	}
}
