# 提示词 · M5 界面层（MyGo ui 自绘）

## 你的任务

在 `C:\echo-music-go` 实现极简界面，串通"搜索 → 播放"闭环。你负责的唯一目录：

- `ui/`

**绝对不要碰** `domain/`、`apierr/`、`apiutil/`、`api/`、`player/`、`main.go`、`go.mod`、`docs/`、`EchoMusicNext/`。
（M0 会给 `main.go` 留一个占位 view；M5 完成后由用户统一把 window Content 指向你的 `ui.AppView`。）

## MyGo ui 事实（已查实，直接用）

官方 native 模板写法（`main.go` 脚手架）：

```go
func (a *app) view(c *ui.Context) {
    t := c.Theme()
    ui.Column(c).Fill().Center().Gap(16).Padding(24).Children(func() {
        ui.Text(c, "Title").FontSize(26).Bold()
        ui.TextInput(c, &a.query).Placeholder("歌名").Label("搜索").Width(240)
        if ui.PrimaryButton(c, "搜索").Clicked() { /* ... */ }
    })
}
mygo.NewWindow(mygo.WindowOptions{ /* ... */ Content: ui.View(a.view) })
```

- `ui.TextInput(c, *string).Placeholder(...).Label(...).Changed() bool` / `.Submitted() bool`（`ui/api_gen.go:2810,8245`）——单行输入用 `Submitted()` 响应回车。
- 列表：`ui.List(c, &app.list, len(items), func(i int){ ... })`（`docs-zh/ui/list.md`），`ui.ListState` 保存滚动位置/选择；行点击用 `ui.Text(...).FillWidth().RowClicked()`；换数据集时重置 `app.list = ui.ListState{}`。
- 按钮：`ui.Button(c, label).Clicked()` / `ui.PrimaryButton(...)`。
- 滚动：`ui.Scroll(c)...`（`docs-zh/ui/scroll.md`）。
- 窗口更新：从后台 goroutine 改状态后必须 `window.Update(func(){...})`（`content.go:190`）——网络请求回调里改 UI 状态**必须**走这个，否则不刷新。
- 测试：`ui.NewTester(view, w, h)`，`.Click(label)` / `.Type(text)` / `.HasText(s)` / `.Texts()`（`main_test.go` 脚手架）——**UI 逻辑必须能在无窗口的 Tester 下测**。

## 具体工作

第一版只要能搜能播，明确不做：歌词动效、频谱、EQ、登录、歌单、MV、云盘、评论、插件。

```go
package ui

type App struct {
    Query   string
    Results []SearchRow   // 你在 ui 内定义展示用 struct；从 api/search 的 domain.SearchSong 映射
    Status  string        // 加载/空/错误态文案
    list    ui.ListState
    player  *player.Player // 通过构造函数注入，不自己 new
    search  func(ctx context.Context, kw string) ([]domain.SearchSong, error) // 注入
    resolve func(ctx context.Context, s domain.SearchSong) (player.Source, error) // 注入
}

func New(/* 注入 search/resolve/player */) *App
func (a *App) View(c *ui.Context)
```

要求：
1. **搜索**：输入框回车/点按钮 → 调注入的 `search` → 填 `Results` → `window.Update`。加载中显示"搜索中…"，空结果显示"没找到《xxx》，换个关键词或检查网络"（**不写"暂无数据"**），错误显示可操作提示 + 简要原因（堆栈不进 UI，进日志）。
2. **结果列表**：`ui.List` 显示歌名 / 歌手 / 专辑 / 时长；点行调 `resolve` → `player.Open` → `Play`。
3. **播放控制**：底部一行：播放/暂停、停止、音量滑杆（若 MyGo 有 slider 组件用之，否则 +/- 按钮）、进度文本（`Position()/Duration()` 格式化）。
4. **状态语义**：区分"还没搜/搜索中/已加载为空/出错"四种，不要用空 slice 初值推断加载完成。
5. **注入而非硬依赖**：`search`/`resolve`/`player` 都是构造参数，Tester 测试里注入假实现，**不碰网络、不碰真实播放器**。

## 验收

- `go test ./...` 全绿：`ui.NewTester` 覆盖：
  - 输入歌名 + 回车 → 假 search 被调用 → 结果列表出现；
  - 空结果 → 空态文案（含"为什么空 + 下一步"）；
  - search 返回错误 → 错误态文案，且不含堆栈；
  - 点结果行 → 假 resolve + 假 player.Open/Play 被调用；
  - 播放/暂停/停止按钮行为。
- 一个 commit：`feat(ui): 搜索播放极简界面`。

## 纪律

- 加载/空/错三态必须都有可见文案，空态不写"暂无数据"。
- 桌面端可点区域有 hover/focus 反馈（用 MyGo 组件默认行为，不自造第二套样式）。
- 不自建 UI 主题，跟随 `c.Theme()`。
