package diag

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportBundle(t *testing.T) {
	base := withTempBase(t)
	// 造一条日志与一条崩溃记录，确认导出内容经过脱敏。
	logDir, err := LogDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logDir, "app.log"),
		[]byte("ok line\ntoken=secret-from-log https://x.test/?signature=abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordCrash("panic", "token=crash-secret", "stack"); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(base, "diag.zip")
	res, err := Export(out, ExportOptions{
		Notes:          "备注 token=note-secret",
		IncludeLogs:    true,
		IncludeCrashes: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Files < 5 || res.Bytes == 0 {
		t.Fatalf("导出结果异常: %+v", res)
	}
	names, err := ReadZipNames(out)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(names, "\n")
	for _, want := range []string{"context.json", "report.txt", "manifest.json", "crashes/summary.json", "logs/app.log"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("诊断包缺少 %q: %s", want, joined)
		}
	}

	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	all := ""
	for _, f := range zr.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 0, f.UncompressedSize64+1)
		tmp := make([]byte, 4096)
		for {
			n, err := r.Read(tmp)
			buf = append(buf, tmp[:n]...)
			if err != nil {
				break
			}
		}
		r.Close()
		all += string(buf)
		if f.Name == "manifest.json" {
			var m manifest
			if err := json.Unmarshal(buf, &m); err != nil {
				t.Fatalf("manifest 非法 JSON: %v", err)
			}
			// manifest 列出的是除自身以外的文件；zip 里还多一个 manifest.json。
			if len(m.Files)+1 != res.Files || m.FormatVersion != 1 || m.IncludesDump {
				t.Fatalf("manifest 字段异常: %+v", m)
			}
		}
	}
	for _, bad := range []string{"secret-from-log", "crash-secret", "note-secret", "signature=abc", "https://"} {
		if strings.Contains(all, bad) {
			t.Fatalf("诊断包泄露 %q", bad)
		}
	}
}

func TestExportRejectsEmptyPath(t *testing.T) {
	if _, err := Export("", ExportOptions{}); err == nil {
		t.Fatal("空路径应报错")
	}
}

func TestSuggestedFileName(t *testing.T) {
	name := SuggestedFileName()
	if !strings.HasPrefix(name, "echo-music-go-diagnostic-") || !strings.HasSuffix(name, ".zip") {
		t.Fatalf("默认文件名异常: %q", name)
	}
}
