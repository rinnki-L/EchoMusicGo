package main

// 关窗询问的接线与防回归机检。
//
// 背景（本次修的 bug）：shellHandlers.closeChoice 在 window.go 被赋成
// d.finishClosePrompt，但 buildShellDeps 从未把它映射到 ShellDeps.CloseChoice。
// 生产环境因此 CloseChoice == nil：询问框点「最小化到托盘/直接关闭」什么都不
// 发生，desktop.closePrompting 停在 true，之后每次关窗都被 promptCloseChoice
// 的 CAS 拦下，主窗再也关不掉。
//
// buildShellDeps 是 1000+ 行、130+ 字段的手写装配，没有编译期兜底，漏一行
// 只表现为「功能静默失效」。这里用三条测试钉住：
//   - TestShellHandlersAllConsumed：反射枚举 shellHandlers 每个字段，用 AST
//     断言 buildShellDeps 读到了它、并落到同名（或登记过的改名）ShellDeps
//     字段，且值确实来自该 handler（不是同签名的另一个）。
//   - TestCloseChoiceWiring：走真实 buildShellDeps 装配出的 Shell，点询问框
//     两个按钮，断言回调收到对应布尔值、弹框关闭。
//   - TestClosePromptingReleased：钉住 desktop.closePrompting 的生命周期，
//     保证一次选择之后不会永久卡住后续关闭。

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"probe/player"
	"probe/services"
	"probe/store"
	appui "probe/ui"
)

// shellHandlerTargets 登记 shellHandlers 字段与 ShellDeps 字段名不一致的例外。
// 键是 shellHandlers 字段名，值是它必须落到的 ShellDeps 字段名。
// 未登记的一律按「首字母大写后同名」校验。
var shellHandlerTargets = map[string]string{
	// 锁定热点：ShellDeps 侧带 Lock 前缀。
	"setDesktopLyricHotspot":   "SetDesktopLyricLockHotspot",
	"clearDesktopLyricHotspot": "ClearDesktopLyricLockHotspot",
}

// intentionallyUnconsumedShellHandlers 登记「确实不需要消费」的 handler，
// 值写理由。留空表示每一个都必须被 buildShellDeps 消费；新增条目要写明原因，
// 否则下一条测试会把它当成漏接线。
var intentionallyUnconsumedShellHandlers = map[string]string{}

// TestShellHandlersAllConsumed 机检 buildShellDeps 覆盖了 shellHandlers 的每个字段。
func TestShellHandlersAllConsumed(t *testing.T) {
	consumed, assigned := scanBuildShellDeps(t)
	locals := handlerLocals(t)

	typ := reflect.TypeOf(shellHandlers{})
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i).Name

		if reason, skip := intentionallyUnconsumedShellHandlers[field]; skip {
			if consumed[field] {
				t.Errorf("shellHandlers.%s 已登记为「故意不消费（%s）」，但 buildShellDeps 仍在读它；"+
					"请删掉这条登记", field, reason)
			}
			continue
		}

		if !consumed[field] {
			t.Errorf("shellHandlers.%s 没有被 buildShellDeps 读取：新加的 handler 必须接到 ShellDeps，"+
				"否则功能会静默失效（本次 CloseChoice 漏接线就是这么来的）", field)
			continue
		}

		target, ok := shellHandlerTargets[field]
		if !ok {
			target = strings.ToUpper(field[:1]) + field[1:]
		}
		expr, ok := assigned[target]
		if !ok {
			t.Errorf("shellHandlers.%s 被读取，但没有落到 ShellDeps.%s："+
				"检查是不是接到了别的字段，或在 shellHandlerTargets 里登记改名", field, target)
			continue
		}
		// 值必须真的来自这个 handler：只看键名会漏掉
		// `SaveDesktopLyricSize: h.saveDesktopLyricSize`（键存在但接的是别人的 handler）。
		if src := handlerSource(expr, locals); src != field {
			t.Errorf("ShellDeps.%s 的值来自 %q，不是 shellHandlers.%s："+
				"字段名对上了但接线接错，功能会跑到别的动作上", target, src, field)
		}
	}

	// 反向：登记的例外不能过期，否则会掩盖真实的字段改名。
	for field := range shellHandlerTargets {
		if _, ok := typ.FieldByName(field); !ok {
			t.Errorf("shellHandlerTargets 登记的 %s 已不存在于 shellHandlers，请删除该条", field)
		}
	}
	for field := range intentionallyUnconsumedShellHandlers {
		if _, ok := typ.FieldByName(field); !ok {
			t.Errorf("intentionallyUnconsumedShellHandlers 登记的 %s 已不存在于 shellHandlers，请删除该条", field)
		}
	}
}

// scanBuildShellDeps 解析 wiredeps.go，返回 buildShellDeps 里读到的 handler
// 字段集合，以及它返回的 appui.ShellDeps 复合字面量里「字段名 → 值表达式」。
//
// 值表达式要保留：`SaveDesktopLyricWindowSize: h.saveDesktopLyricSize` 与
// `SaveDesktopLyricSize: h.saveDesktopLyricSize` 的键都在，只看键名会漏掉
// 「接错字段」这种错误。调用方用 handlerSource 判断值到底来自哪个 handler。
func scanBuildShellDeps(t *testing.T) (consumed map[string]bool, assigned map[string]ast.Expr) {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "wiredeps.go", nil, 0)
	if err != nil {
		t.Fatalf("解析 wiredeps.go 失败: %v", err)
	}

	// buildShellDeps 已按域拆分成多个 wire<Group>Deps（同文件），handler 的读取
	// 与落到 ShellDeps 的赋值都分散在这些函数里。这里扫描整个 wiredeps.go：
	//   - consumed：任意 `h.<handler>` 取值；
	//   - assigned：`d.<Field> = <expr>` 形式的装配（d 是 *appui.ShellDeps 形参）。
	// 兼容旧的 appui.ShellDeps{...} 复合字面量写法（若以后又出现）。
	consumed = make(map[string]bool)
	assigned = make(map[string]ast.Expr)

	ast.Inspect(file, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.SelectorExpr:
			if id, ok := node.X.(*ast.Ident); ok && id.Name == "h" {
				consumed[node.Sel.Name] = true
			}
		case *ast.AssignStmt:
			for i, lhs := range node.Lhs {
				sel, ok := lhs.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				recv, ok := sel.X.(*ast.Ident)
				if !ok || (recv.Name != "d" && recv.Name != "deps") {
					continue
				}
				if i < len(node.Rhs) && len(sel.Sel.Name) > 0 && sel.Sel.Name[0] >= 'A' {
					assigned[sel.Sel.Name] = node.Rhs[i]
				}
			}
		case *ast.CompositeLit:
			// 兼容：只认 appui.ShellDeps{...}，不认里面嵌套的 DeviceSession 等字面量。
			if sel, ok := node.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "ShellDeps" {
				for _, elt := range node.Elts {
					if kv, ok := elt.(*ast.KeyValueExpr); ok {
						if key, ok := kv.Key.(*ast.Ident); ok {
							assigned[key.Name] = kv.Value
						}
					}
				}
			}
		}
		return true
	})

	if len(consumed) == 0 || len(assigned) == 0 {
		t.Fatalf("扫描结果为空（consumed=%d assigned=%d）：机检失效，请检查解析逻辑",
			len(consumed), len(assigned))
	}
	return consumed, assigned
}

// handlerSource 报告一个 ShellDeps 字段的值表达式最终取自哪个 handler 字段。
//
// buildShellDeps 有两种接线写法，都要认：
//   - 直接写 `Foo: h.foo`；
//   - 先 `foo := h.foo` 落到局部变量，再 `Foo: foo`（大部分字段是这种）。
//
// 返回空串表示值不是来自 handler（常量、闭包、其他服务的适配函数）。
func handlerSource(expr ast.Expr, handlerLocals map[string]string) string {
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		if id, ok := e.X.(*ast.Ident); ok && id.Name == "h" {
			return e.Sel.Name
		}
	case *ast.Ident:
		return handlerLocals[e.Name]
	}
	return ""
}

// handlerLocals 收集 buildShellDeps 开头 `foo := h.foo` 形式的局部变量映射。
// 大多数 handler 不是直接写进 ShellDeps，而是先落到同名局部变量再使用。
func handlerLocals(t *testing.T) map[string]string {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "wiredeps.go", nil, 0)
	if err != nil {
		t.Fatalf("解析 wiredeps.go 失败: %v", err)
	}

	// handler 别名 `foo := h.foo` 现在分散在各 wire<Group>Deps 里，扫描整个文件。
	locals := make(map[string]string)
	ast.Inspect(file, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, lhs := range as.Lhs {
			id, ok := lhs.(*ast.Ident)
			if !ok {
				continue
			}
			sel, ok := as.Rhs[i].(*ast.SelectorExpr)
			if !ok {
				continue
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "h" {
				locals[id.Name] = sel.Sel.Name
			}
		}
		return true
	})
	if len(locals) == 0 {
		t.Fatal("没解析到任何 `foo := h.foo` 局部变量：机检失效，请检查解析逻辑")
	}
	return locals
}

// TestCloseChoiceWiring 走真实装配：buildShellDeps → NewShell → 点询问框。
// 它同时是「desktop 不会卡住后续关闭」的回归：选择必须真的回到 finishClosePrompt。
func TestCloseChoiceWiring(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开临时 store 失败: %v", err)
	}
	// 全新 store 的用户协议标记默认为未同意，NewShell 会弹出「首次启动用户协议」
	// 对话框；其全屏遮罩会盖住询问框按钮，导致按坐标点「最小化到托盘」落空。
	// 本测试只验证关窗询问接线，先把协议标为已同意（模拟老用户），排除协议遮罩。
	prefs, perr := store.LoadPreferences(st)
	if perr != nil {
		t.Fatalf("读取临时偏好失败: %v", perr)
	}
	prefs.UserAgreementAccepted = true
	if serr := store.SavePreferences(st, prefs); serr != nil {
		t.Fatalf("写入临时偏好失败: %v", serr)
	}

	var got []bool
	// buildShellDeps 只在函数体里读 s.* 的字段（不调用方法），但 NewShell 会
	// 立刻用 Player/Queue，所以这两项要给真实实例（nil 会变成「非 nil 接口里
	// 装 nil 指针」，调用即 panic）。
	svc := &appServices{st: st, p: player.New(), queue: services.NewQueue()}
	deps := buildShellDeps(svc, shellHandlers{
		closeChoice: func(minimize bool) { got = append(got, minimize) },
	})
	if deps.CloseChoice == nil {
		t.Fatal("ShellDeps.CloseChoice 为 nil：询问框的选择回不到窗口层，主窗会卡死（本次 bug 的根因）")
	}

	shell := appui.NewShell(deps)
	tt := ui.NewTester(appui.ShellView(shell), 960, 640)

	// 第一次：最小化到托盘。
	shell.ShowClosePrompt()
	tt.Frame()
	if !tt.HasText("关闭窗口") {
		t.Fatalf("询问框没渲染出来：%v", tt.Texts())
	}
	if err := tt.Click("最小化到托盘"); err != nil {
		t.Fatalf("点「最小化到托盘」失败: %v", err)
	}
	tt.Frame()
	if len(got) != 1 || !got[0] {
		t.Fatalf("最小化回调 = %v，want [true]", got)
	}

	// 第二次：直接关闭。能再次弹框说明询问状态没被卡住。
	shell.ShowClosePrompt()
	tt.Frame()
	if err := tt.Click("直接关闭"); err != nil {
		t.Fatalf("点「直接关闭」失败: %v", err)
	}
	tt.Frame()
	if len(got) != 2 || got[1] {
		t.Fatalf("直接关闭回调 = %v，want [true false]", got)
	}
}

// TestClosePromptingReleased 钉住 desktop.closePrompting 的生命周期：
// 弹框期间重复关窗被 CAS 拦下，finishClosePrompt 跑完后必须释放，
// 否则主窗之后再也关不掉（本次 bug 的可感知症状）。
func TestClosePromptingReleased(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("打开临时 store 失败: %v", err)
	}

	deps := buildShellDeps(&appServices{st: st, p: player.New(), queue: services.NewQueue()}, shellHandlers{
		closeChoice: func(bool) {},
	})
	shell := appui.NewShell(deps)
	d := &desktop{svc: &appServices{st: st}, app: shell}

	if !d.promptCloseChoice() {
		t.Fatal("promptCloseChoice 应拦下本次关闭并弹框")
	}
	if !d.closePrompting.Load() {
		t.Fatal("弹框后 closePrompting 应为 true")
	}
	// 弹框期间再次关窗：仍被拦下，不重复弹框。
	if !d.promptCloseChoice() {
		t.Fatal("弹框期间再次关窗应继续拦下")
	}

	// 用户选择「最小化到托盘」：走真实回调 finishClosePrompt。
	d.finishClosePrompt(true)
	if d.closePrompting.Load() {
		t.Fatal("finishClosePrompt 之后 closePrompting 必须释放，否则主窗再也关不掉")
	}

	// 已记住选择：下一次关窗不再询问，直接按偏好隐藏。
	if prefs, err := store.LoadPreferences(st); err != nil || !prefs.CloseChoiceMade || !prefs.CloseToTray {
		t.Fatalf("选择未落盘: prefs=%+v err=%v", prefs, err)
	}
	// 托盘可用时才走「隐藏」；没有托盘一律退出，所以这里显式置位。
	prevTray := trayAvailable.Swap(true)
	defer trayAvailable.Store(prevTray)
	if !d.handleMainClose() {
		t.Fatal("已记住「关闭到托盘」后，handleMainClose 应隐藏窗口并返回 true")
	}
	if d.closePrompting.Load() {
		t.Fatal("已记住选择后不应再弹询问框")
	}
}
