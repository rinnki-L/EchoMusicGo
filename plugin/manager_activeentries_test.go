package plugin

import (
	"path/filepath"
	"testing"
)

// TestActiveEntriesSkipsDependencyErrors 钉住：Active() 只看启停/平台/权限，
// 依赖图报错的插件不能通过 ActiveEntries 的兜底分支进入扩展点聚合。
func TestActiveEntriesSkipsDependencyErrors(t *testing.T) {
	mgr, err := OpenManager(t.TempDir())
	if err != nil {
		t.Fatalf("OpenManager: %v", err)
	}
	m := validManifest()
	m.ID = "com.example.dep"
	m.Name = "依赖缺失插件"
	m.Permissions = nil
	m.Dependencies = map[string]string{"com.example.missing": ">=1.0.0"}
	mgr.entries[m.ID] = &Entry{
		Manifest: m,
		Dir:      filepath.Join(mgr.root, m.ID),
		Enabled:  true,
		Granted:  map[string]bool{},
		Settings: map[string]bool{},
	}
	if got := mgr.Resolve().ErrorFor(m.ID); got == "" {
		t.Fatal("测试前提不成立：应为依赖解析错误")
	}
	if got := mgr.ActiveEntries(); len(got) != 0 {
		t.Fatalf("依赖错误的插件不应活动: %+v", got)
	}
}
