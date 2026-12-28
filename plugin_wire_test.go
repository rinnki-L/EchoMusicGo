package main

import (
	"sync"
	"testing"

	"probe/plugin"
)

// 备份恢复可能在启动后重新 OpenManager；pluginDeps 必须每次取当前管理器，
// 而不是在 ShellDeps 装配时固化 nil/旧指针。
func TestPluginDepsResolveManagerDynamically(t *testing.T) {
	var current *plugin.Manager
	deps := pluginDepsFor(func() *plugin.Manager { return current })
	if _, err := deps.List(); err == nil {
		t.Fatal("管理器为空时应返回未接入错误")
	}
	mgr, err := plugin.OpenManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	current = mgr
	rows, err := deps.List()
	if err != nil {
		t.Fatalf("管理器就绪后 List 应可用: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("空插件目录 rows=%d", len(rows))
	}
}

// 备份恢复会后台替换管理器指针；界面 getter 与导入写入必须并发安全
// （-race 下运行本测试）。
func TestPluginDepsConcurrentManagerSwap(t *testing.T) {
	svc := &appServices{}
	mgr, err := plugin.OpenManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	deps := pluginDepsFor(func() *plugin.Manager { return svc.plugin.Load() })
	svc.plugin.Store(mgr)

	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				_, _ = deps.List()
			}
		}
	}()
	for i := 0; i < 200; i++ {
		svc.plugin.Store(mgr)
	}
	close(stop)
	wg.Wait()
}
