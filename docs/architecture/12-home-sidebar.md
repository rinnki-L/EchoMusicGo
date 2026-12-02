# 首页（为你推荐）+ 左侧栏：Cloudy 结构复刻说明

本文件记录 2026-12-02 这次「首页（为你推荐）+ 左侧栏」按 Cloudy 1.4.2（AGPL-3.0）复刻的
设计与取舍。结构、视觉对齐，非像素级；一切数据来自本项目既有端点，禁止假数据。

## 一、左侧栏结构

对照 `Cloudy internal/app/side_custom.go:sideList`、`ui_account.go:myPlaylists / accountRow`：

- 上半固定入口（`ui/sidebar_nav.go:sidebarTopItems`）：
  - 为你推荐 → `pageHome`
  - 每日推荐 → `pageDaily`
  - 私人 FM → `pagePersonalFM`
  - 排行榜 → `pageCharts`
  - 「搜索结果」：搜索提交后（`searchKeyword != ""`）动态出现，点它回到上次搜索结果
    （`openLastSearch`，结果还在就直接显示，否则同关键词重搜，不新增排序算法）。
- 下半两组可折叠（`sidebarPlaylistGroups`）：我的歌单（`Kind=owned`）/ 收藏的歌单
  （`Kind=collected`）。自建组标题行带「刷新歌单 / 导入外部歌单 / 新建空歌单」工具栏。
- 最底部（`sidebarAccount`）：头像 + 昵称，点开菜单含 我的主页 / 设置 / 退出登录。
- 旧的侧栏入口（发现 / 歌手分类 / 歌单分类 / 导入歌单 / MV / 最近播放 / 云盘 / 设置）已
  移出侧栏，但**功能不删**：设置可从账户菜单进入，全部可从 Ctrl+K 命令面板
  （`ui/command_palette.go`）到达。

## 二、首页（为你推荐）内容

对照 `Cloudy internal/app/ui_pages.go:homePage`：

1. 问候语 + 日期（`discoveryGreeting`：时段问候 + 昵称，下面一行 `M月D日 星期X`）。
2. 每日推荐大卡（`homeDailySection` → `dailyFeatureCard`）。
3. 今日为你推荐（`homeTodaySection`：`home_discover` 歌曲卡墙 + 换一批）。
4. 官方榜单（`officialChartsSection`：官方 4 个榜单 + 全部榜单入口）。
5. 推荐歌单（`topPlaylistsSection`：`top_playlist` 660 分类）。
6. 本项目有端点的首页区块：新歌（`top_song`）、新碟（`top_album`）、风格推荐
   （`everyday_style_recommend`）、编辑精选（`top_ip`）。

### 省略的区块（无端点，不造假数据）

- **私人雷达**：Cloudy 的 radar 依赖网易云专属推荐接口，本项目 470c938 协议里没有对应
  端点，省略。
- **听歌周报**：同上，无端点，省略。
- Cloudy 首页中依赖网易云专属能力（播客、云村等）的区块一律不搬。

这些省略在 `docs/architecture/11-cloudy-only.md` 的「无后端能力模块」原则下一脉相承。

## 三、新增独立页面

- 每日推荐（`pageDaily`，`ui/home.go:dailyPage`）：大卡 + 完整歌曲列表 + 三态。
- 排行榜（`pageCharts`，`chartsPage`）：官方榜单 + 全部榜单 + 三态。
- 我的主页（`pageProfile`，`profilePage`）：账号资料 facts（头像/昵称/简介/会员徽标，
  来自 `AccountService.Overview` = `user_detail`+`user_info`+`user_vip_detail`）+ 创建/收藏
  歌单（`MyPlaylists` 按 Kind 拆分）。只用现有 Account/Playlist 端点。

## 四、视觉常量（对照 Cloudy 源码）

- 侧栏宽默认 232，可拖 [200,380]，折叠 64（`Cloudy sidebar_size.go`）。
- 页标题 30/700 -0.6，副标题 12/600 muted（`ui_pages.go:heading`）。
- 区块标题 19/700 -0.3（`ui_pages.go:section`）。
- 卡片网格列宽 168，Gap 20/28（`ui_pages.go:16-20`）。
- 每日推荐大卡 212 高 / 24 圆角（`ui_daily.go`，已在 `ui/daily_card.go` 实现）。
- 圆角：小件 8 / 卡片 14 / 面板 20 / 对话框 26（`docs/ui.md`）。

## 五、依赖方向

`ui` 只读 `Shell` 状态与既有 `ShellDeps`，不 import `services`；新页面全部复用既有
discovery/account/library 依赖，未新增任何 470c938 之外的协议。
