# 真窗自动化验收（e2e）

MyGo v0.10.0 自带 `plugins/automation`：应用进程内监听一个 Unix socket，
外部客户端读取原生 UI 的元素树、注入指针/键盘/文本、截图、等待界面静止。
它解决的是本机 Wayland 下没有 `ydotool`/`wtype`（以及 `xdotool` 只能对
XWayland 生效）时，「窗口拖动、双击最大化、键盘输入」这类只能靠真人点击
验证的项。

插件就在 MyGo 模块内，**没有新增 go.mod 依赖**。

## 打开方式

仓库根的 `main_e2e.go` 带 `//go:build e2e`，只有下面这种构建才会链入：

```sh
# 1. 构建带 automation 的二进制（默认 build 不含，见 main_e2e.go）
go build -tags e2e -o /tmp/opencode/echo-e2e .

# 2. 启动，MYGO_AUTOMATION 指向 socket（只在设置时才监听）
MYGO_AUTOMATION=/tmp/opencode/echo-e2e.sock /tmp/opencode/echo-e2e

# 3. 安装客户端（版本随 go.mod 里的 MyGo，本仓库是 v0.10.0）
go install github.com/egoist/mygo/plugins/automation/cmd/mygo-automation
```

客户端自带的完整指南：`mygo-automation skills`（它是发现入口，先读它，
别靠 `--help` 猜）。

## 常用调用

```sh
mygo-automation open --socket /tmp/opencode/echo-e2e.sock
mygo-automation windows              # 窗口 id / 标题 / bounds
mygo-automation snapshot -i          # 元素树（带 @e1 短 ref、key、states）
mygo-automation screenshot /tmp/opencode/ui-e2e-1.png
mygo-automation click <x> <y>        # 坐标按窗口内容 DIP
mygo-automation type "晴天"          # 文本（等价 input 的 text 事件）
mygo-automation key Return
mygo-automation wait --settle 2000   # 用 idle 等界面静止，别 sleep
mygo-automation close                # 只关会话，应用继续跑
```

坐标是**窗口内容区**的 DIP，不含系统装饰；`windows` 给的 `bounds` 是窗口
外框、`contentBounds` 是内容区，算坐标时用后者。

## 已知边界

- `input` 的事件直接送进 MyGo 内容：`ui.Element.DragWindow`、双击最大化
  （`WindowDoubleClicked`）都由内容处理，所以能测。
- **CSD 缩放边缘测不到**：Frameless 窗口的缩放边缘由 GTK 画在内容之外，
  自动化注入的指针到不了那里。这一项仍属真机手验。
- 页面（webview）没有元素树，用 `eval`；本应用全是原生 UI，用不到。
- 窗口不可见（最小化、被盖住、屏幕锁定）时行为见
  `docs/plugins/automation.md` 的「Windows out of sight」。