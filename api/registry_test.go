// 注册表机检放在外部测试包 api_test：由它空导入所有端点包以触发 init() 注册，
// 避免 api 包反过来 import 端点子包造成循环依赖。
// 后续每搬一个端点，在此加一条空导入即可纳入机检。
package api_test

import (
	"strings"
	"testing"

	"probe/api"

	// 空导入触发各端点的 init() 注册。
	_ "probe/api/playback"
	_ "probe/api/search"
)

// TestRegistryInvariants 守住注册表的核心不变量：
// 1. 已注册端点的 Op/SnakeName/Upstream 字段完整且一致；
// 2. 每个端点的 Upstream 都指向 module/<op>.rs 形式的上游文件；
// 3. 无重复注册（Register 已保证，这里再断言 All 不含重复 Op）。
func TestRegistryInvariants(t *testing.T) {
	entries := api.All()
	seen := map[api.Operation]bool{}
	for _, e := range entries {
		if seen[e.Op] {
			t.Errorf("重复注册: %s", e.Op)
		}
		seen[e.Op] = true

		if string(e.Op) != e.SnakeName {
			t.Errorf("%s: Op 与 SnakeName 不一致 (%s)", e.Op, e.SnakeName)
		}
		if !strings.HasPrefix(e.Upstream, "module/") || !strings.HasSuffix(e.Upstream, ".rs") {
			t.Errorf("%s: Upstream 应形如 module/<op>.rs，实际 %q", e.Op, e.Upstream)
		}
		wantFile := "module/" + e.SnakeName + ".rs"
		if e.Upstream != wantFile {
			t.Errorf("%s: Upstream=%q，期望 %q（若属历史遗留请更新本测试白名单）", e.Op, e.Upstream, wantFile)
		}
		if e.NewQuery == nil || e.Handler == nil {
			t.Errorf("%s: NewQuery/Handler 不能为 nil", e.Op)
		}
	}

	if len(entries) == 0 {
		t.Fatal("注册表为空——端点 init() 未触发")
	}
}

// TestLookupKnownOperations 验证已实现的两个端点能被查到。
// 后续每搬一个端点，在此加一条断言即可获得"注册生效"的机检。
func TestLookupKnownOperations(t *testing.T) {
	for _, op := range []api.Operation{api.OpSearch, api.OpSongUrlAuthMerge} {
		if _, ok := api.Lookup(op); !ok {
			t.Errorf("已实现端点 %s 未在注册表登记", op)
		}
	}
}
