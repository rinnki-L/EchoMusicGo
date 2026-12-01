// 依赖方向硬约束的机器检查：ui → player → api（不可反转）。
//
// 本测试用 go/parser 解析 api/ 目录树（含所有子包）里每个 .go 文件的
// import，断言 api 层绝不 import probe/ui 或 probe/player。这样把一条
// 只能靠人工评审守的架构约束固化成 `go test ./...` 会自动跑的机检门禁，
// CI verify job 已有 `go test ./...` 覆盖它，无需单独一步。
//
// 放在外部测试包 api_test：go test 在 api/ 包目录下运行，"." 即 api/，
// 递归覆盖所有子包（comment、search、playback……），与 registry_test.go 同包。
package api_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAPINoUpperLayerImports 钉住「api 不得依赖 ui/player」这条硬约束。
func TestAPINoUpperLayerImports(t *testing.T) {
	// 上层包的模块内 import 前缀；命中其一即依赖反转。
	forbidden := []string{"probe/ui", "probe/player"}

	fset := token.NewFileSet()
	var checked int
	walkErr := filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			switch info.Name() {
			case "testdata", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}

		f, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if perr != nil {
			t.Fatalf("解析 %s 失败: %v", path, perr)
		}
		checked++
		for _, imp := range f.Imports {
			ip := strings.Trim(imp.Path.Value, `"`)
			for _, bad := range forbidden {
				if ip == bad || strings.HasPrefix(ip, bad+"/") {
					t.Errorf("%s 非法 import %q：api 不得依赖上层（依赖方向 ui→player→api，不可反转）", path, ip)
				}
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("遍历 api/ 失败: %v", walkErr)
	}
	if checked == 0 {
		t.Fatal("未检查到任何 .go 文件：工作目录可能不是 api/，架构检查失效")
	}
}
