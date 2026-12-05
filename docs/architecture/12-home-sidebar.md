# 首页（为你推荐）+ 左侧栏：Cloudy 结构复刻说明

本文件记录 2026-12-02 这次「首页（为你推荐）+ 左侧栏」按 Cloudy 1.4.2（AGPL-3.0）复刻的
设计与取舍。结构、视觉对齐，非像素级；一切数据来自本项目既有端点，禁止假数据。

## 一、左侧栏结构

对照 `Cloudy internal/app/side_custom.go:sideList`、`ui_account.go:myPlaylists / accountRow`：

- 顶部（`sidebar()`）：全局搜索框 + 折叠按钮同一行，不绘制品牌区；
  搜索框与内容区标题栏顶端对齐。
- 上半固定入口（`ui/sidebar_nav.go:sidebarTopItems`）：
  - 为你推荐 → `pageHome`
  - 每日推荐 → `pageDaily`
  - 私人 FM → `pagePersonalFM`
  - 排行榜 → `pageCharts`
  - 「搜索结果」：搜索提交后（`searchKeyword != ""`）动态出现，点它回到上次搜索结果
    （`openLastSearch`，结果还在就直接显示，否则同关键词重搜，不新增排序算法）。
- 下半两组可折叠（`sidebarPlaylistGroups`）：我的歌单（`Kind=owned`）/ 收藏的歌单
  （`Kind=collected`）。自建组标题行带「刷新歌单 / 导入外部歌单 / 新建空歌单」工具栏；
  折叠成 64 图标条时不再留组图标，而是直接铺出全部歌单封面，点一下直达详情页。
- 最底部（`sidebarAccount`）：头像 + 昵称，点开菜单含 我的主页 / 设置 / 退出登录。
  头像取账号资料（`AccountService`）或登录快照，与「我的主页」共用封面缓存。
- 旧的侧栏入口（~~发现~~ / 歌手分类 / 歌单分类 / 导入歌单 / 最近播放 / 云盘 / 设置）已
  移出侧栏，但**功能不删**：设置可从账户菜单进入，全部可从 Ctrl+K 命令面板
  （`ui/command_palette.go`）到达；MV 于 2026-12-05 整体移除，不在命令面板保留入口。

## 二、首页（为你推荐）内容

对照 `Cloudy internal/app/ui_pages.go:homePage`（S26 起）：

1. 问候语 + 日期（`discoveryGreeting`：时段问候 + 昵称，下面一行 `M月D日 星期X`）。
2. **台历式 deck**（`ui/home_deck.go:homeDeck`，逐项移植 Cloudy
   `ui_deck.go:257-522`）：多页叠放、右侧书签、脚下翻页条、孔洞与拉上拉手势。
   当前页序（`deckAll`）：每日推荐（`DailyRecommend`）、为你推荐
   （`HomeRecommendations`/`home_discover`）、官方榜单（`Ranks`/`rank_list`）、
   私人 FM（`PersonalFMNext`，需登录）；某页没有真实内容就不出现。
3. 今日为你推荐（`homeTodayPlaylists` → `homePlaylistCard`，Cloudy
   `ui_style_daily.go:97-109` `recommendedGrid` / `ui_pages.go:126-182`
   `playlistCard`）：`top_playlist`（660 分类）的两排歌单网格，右上角播放数，
   悬停出现播放按钮。
4. 官方榜单（`officialChartsSection` → `chartCard`，Cloudy
   `ui_pages.go:236-273`）：84×84 封面 + 榜单名 / 更新频率 + 前 3 首真实试听；
   试听来自既有 `rank_audio`（470c938 `rank_audio.rs:407-427`，取前 3 首），
   不新增协议。
5. 本项目有端点的其它首页区块：编辑精选（`top_ip`）、新歌（`top_song`）、
   新碟（`top_album`）、风格推荐（`everyday_style_recommend`）。
   **「推荐歌单」不再单独占一个区块**：本项目的 `top_playlists` 已用于
   「今日为你推荐」，再列一次会重复；Cloudy 的「推荐歌单」是另一份 featured
   数据，酷狗 470c938 没有同义端点。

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
  折叠态只保留居中图标与账号头像：内边距 14→8，不绘制文字，避免歌名被挤成
  竖排；但入口不消失——搜索、展开侧栏各留一个图标按钮，点搜索图标会展开并把
  焦点交给搜索框（`focusSidebarSearch`）。所有图标（含歌单封面、头像）都在
  x=32 同一条竖轴上（32px 按钮在 48 宽内居中）。
- 折叠态歌单不藏也不多一步：`sidebarCollapsedPlaylists` 按自建→收藏逐条铺
  36 高行 + 居中 26 封面（`coverElem` 缓存，无封面显示 ♪），tooltip 与无障碍
  标签是歌单名；点行直接 `openPlaylist`，侧栏保持折叠，当前歌单行高亮并给
  封面描 accent 边，两组之间一条分隔线。加载中/失败/未登录时不铺，避免跳动。
- 展开态（≥200）歌单区与上方导航行同一套尺寸与节奏：行高 36、行距 4（节距
  40）、内距 10、圆角 8、13.5/500 文字 + 17 图标、选中 hover 底色 + accent
  文字；组标题 28 高、内距 10（文字左沿与行图标对齐）、11.5/600 单行，右侧
  工具按钮 24×24 命中区 / 14 图标，200 宽下标题不折行。
- 页标题 30/700 -0.6，副标题 12/600 muted（`ui_pages.go:heading`）。
- 区块标题 19/700 -0.3（`ui_pages.go:section`）。
- 卡片网格列宽 168，Gap 20/28（`ui_pages.go:16-20`）。
- 每日推荐大卡 212 高 / 24 圆角（`ui_daily.go`，`ui/daily_card.go` 与台历页
  `ui/home_deck.go:deckDailyCard`）。
- 台历尺寸逐字对齐 `ui_deck.go:82-98`：露边 16、板 8、孔 y12/r3/gap18、
  悬停抬 0.16、自动提示抬 0.26、透视 3200、书签 26/14/34/3；
  页面常量对齐 `ui_daily.go:153-159`：212/24/32，封套 156 / 黑胶 146 / 堆 300。
- 榜单卡 84×84 封面、84+12×2=108 高、圆角 8（`ui_pages.go:249`），
  歌单卡封面圆角 14、名字 13/500 两行（`ui_pages.go:150/172`）。
- 区块间距按 Cloudy `section` 的 `Margin(34,0,14,0)`；页标题下到 deck 用
  heading 自带的 18。

## 五、依赖方向

`ui` 只读 `Shell` 状态与既有 `ShellDeps`，不 import `services`；新页面全部复用既有
discovery/account/library 依赖，未新增任何 470c938 之外的协议。

## 六、S26 保真二轮：台历 deck / 推荐歌单网格 / 榜单试听

- **台历 deck**（`ui/home_deck.go`）：
  - 页面：每日推荐、为你推荐、官方榜单、私人 FM。Cloudy 的 风格推荐 /
    私人雷达 / 听歌周报 没有酷狗 470c938 同义端点，不列入（见
    `11-cloudy-only.md`）。
  - 交互：右侧书签逐页翻（targeting + `deckRiffle` 300ms）、脚下条点击翻页、
    Down/Up 键、拖拽脚下把手过 2/5 或甩得够快翻页；翻走页 RotateX 到边缘淡出，
    回到堆叠底部淡入，下页升起；悬停脚下条抬 0.16，本次运行前 3 次自动抬
    0.26 并显示提示。
  - 与 Cloudy 的实现差异（都已尽量保留语义）：
    1. MyGo v0.11.1 的 `ButtonBase` 在页面 `Scroll` 里拿不到 `Dragged()`
       （按下被按钮/滚动命中吃掉），所以拉拽由卡片脚下一条透明的
       `Draggable` 把手读位移再驱动同一套 `lift`/RotateX；视觉与阈值与
       Cloudy 一致，抓取区域限于卡片脚下 52px。
    2. `backdrop()` 的位图模糊在 MyGo 没有等价 API，用同一封面位图 + 白
       Tint 近似（不是模糊后的低分辨图）。
    3. 自动提示次数只记在 Shell 内存（Cloudy 写 `settings.DeckHints` 落盘）；
       不新增偏好字段。
    4. Cloudy 的书签在右侧（`ui_deck.go:376-418`、`docs/media/demo-calendar.webp`），
       不在顶部；这里按源码复刻右侧书签。
- **今日为你推荐**（`ui/home_charts.go:homeTodayPlaylists`）：复用 `top_playlists`，
  最多两排（`cols*2`），列宽 168、Gap 20/28；卡片形态按 Cloudy `playlistCard`：
  封面主导、右上角耳机 + 播放数、悬停上浮 5px/1.015 + 播放按钮。
  说明：Cloudy 的卡副文本是「榜单更新频率」，普通歌单为空，所以不画副行。
- **官方榜单**（`ui/home_charts.go:chartCard`）：四张 84×84 卡，名字 14/700、
  更新频率 11/300 muted，前 3 首「序号 + 歌名 + 歌手」；试听行可点，队列即这三首。
  三态：loading 用页面骨架条，empty「暂无试听」，error「试听加载失败：…」，
  unavailable「未接入榜单曲目服务」。拉取按榜单代（rankGen）只做一次。
- **数据**：全部来自既有端点，没有新增 470c938 之外的协议：
  `everyday_recommend`（每日）、`home_discover`（为你推荐）、`rank_list` +
  `rank_audio`（榜单与前 3 首）、`personal_fm`（私人 FM）、`top_playlist`（今日歌单）。
- **验证**：`ui/home_deck_test.go` 覆盖四页内容、书签逐页翻、底部条、页码、
  上拉手势、歌单网格两排上限/播放数/点击导航、榜单四态/点试听播放、
  单页/空台历、试听并发拉取与错误态。
- **真窗截图**：`ui/zz_home_gpuscreen_test.go`（`-tags gpuscreen_home`）在 KDE
  Wayland 1100×720 DIP（2x → 2200×1440）产出
  `/tmp/opencode/home-gpu-v8/home-{01-home,07-deck-pick,08-deck-charts,
  09-deck-fm,10-home-full}.png`。`10-home-full` 为 1100×1400 DIP（2200×2800）
  以便一次看到榜单/编辑精选全貌。
- **仍与 Cloudy 有差（数据/平台/字体）**：封面为截图用本地位图；真实封面由
  酷狗返回；字体为系统字体，非 Cloudy 自带字体；deck 的模糊、玻璃等平台特性
  以 Tint/柔光近似；未做台历编辑（拖动排序/增删页面）。

### 真窗逐项对照（Cloudy 1.4.2 源码常量 → 本实现）

截图：`/tmp/opencode/home-gpu-v8/home-{01-home,07-deck-pick,08-deck-charts,09-deck-fm}.png`
（2200×1440，1100×720 DIP @2x）与 `home-10-home-full.png`（2200×2800，1100×1400 DIP）。
对照 `docs/media/demo-calendar.webp` 与源码：

| 项 | Cloudy 常量 / 形态 | 本实现 | 结论 |
| --- | --- | --- | --- |
| deck 页面高 / 圆角 / 行内边距 | `ui_daily.go:153-155` 212 / 24 / 32 | 同 | 一致 |
| deck 露边 / 板 | `ui_deck.go:85-86` 16 / 8 | 同 | 一致 |
| 孔洞 | `ui_deck.go:87-89` y12 r3 gap18 | 同 | 一致 |
| 书签 | `ui_deck.go:94-97` 宽26 顶14 高34 距3 | 同（右侧，与源码一致） | 一致 |
| 悬停/自动抬 | `ui_deck.go:90-91` 0.16 / 0.26，前 3 次提示 | 同（提示次数不落盘） | 常量一致，持久化偏差 |
| 翻页 | `ui_deck.go:455-483` RotateX 绕孔、1.25 过冲、0.97 收、回底淡入 | 同 | 一致 |
| 拉上翻页 | 前页随指针 / 过 2/5 或甩速 1.5 | 同阈值；由脚下 Draggable 把手取位移（MyGo 限制） | 阈值与视觉一致，抓取区域限于脚下 52px |
| 每日推荐卡 | `ui_daily.go:48-149`，封套 156 / 黑胶 146 / 堆 300 | 同；唱片随播放转、悬停 0.12、拉出 0.6/1 | 一致 |
| 日期水印/歌曲/小封面阈值 | `ui_daily.go:97` 900 / 1040；`ui_deck.go:83` 400、110 | 同（按内容宽） | 一致 |
| 今日为你推荐网格 | `ui_style_daily.go:99-109` 列 168、Gap 20/28、最多两排 | 同 | 一致 |
| 歌单卡 | `ui_pages.go:145-175` 封面 14、名字 13/500 两行、播放数、hover -5/1.015 | 同；无副文本（Cloudy 普通歌单也为空） | 一致 |
| 榜单卡 | `ui_pages.go:236-273` 封面 84 圆角 8、padding12 gap14、名字 14/700、更新频率 11、前三首 12 | 同；前三首可试听 | 一致（Cloudy 前三首不可点） |
| 区块标题 / 间距 | `ui_pages.go:31-40` 19/700 -0.3，Margin 34/14；heading 30/700 | 同 | 一致 |
| deck 背景模糊 | `ui_style_daily.go:258-286` 模糊封面 + 光晕 + 扫光 | 封面 + 白 Tint 近似；光晕/扫光/唱片纹路同源码 | 偏差：无位图模糊 |
| 字体 | Cloudy 自带字体 | 系统字体（沿用本项目） | 偏差：平台字体 |

### 数据端点核对（470c938）

| 区块 | 端点 | 上游 | 本项目 |
| --- | --- | --- | --- |
| 每日推荐 | `everyday_recommend` | 已有 | 复用 `DailyRecommend` |
| 为你推荐 | `home_discover` | 已有 | 复用 `HomeRecommendations` |
| 官方榜单 | `rank_list` | 已有 | 复用 `Ranks` |
| 榜单前 3 首 | `rank_audio`（pagesize100/page1） | 已有（`rank_audio.rs:407-427`） | 复用 `RankSongs`，截前 3 |
| 私人 FM | `personal_fm` | 已有 | 复用 `PersonalFMNext` |
| 今日歌单 | `top_playlist`（660） | 已有 | 复用 `TopPlaylists` |
| Cloudy「推荐歌单」featured | 无同义端点 | 无 | 省略，不重复 top_playlist |
| 风格推荐/私人雷达/听歌周报（deck 页） | 无同义端点 | 无 | 不进 deck；风格推荐作为独立区块保留 |

## 七、S27 每日推荐页 / 首页风格推荐 / 台历书签点击修复

本轮只动「为你推荐」首页与「每日推荐」页相关 UI；搜索页/其它页视觉与行为不变。

> 2026-12-04 补记：废弃的「发现」页（`pageDiscover` / `discoveryPage` 及其独占的
> `dailySection`、`homeSection`、`styleSection`、`topPlaylistsSection`、
> `ranksSection`、`dailyFeatureCard`）已删除；详情页返回改走返回栈，回到打开它的
> 来源页。见下方 §八。

### 1. 每日推荐页（`ui/home.go:dailyPage` 复刻 Cloudy `ui_daily.go:540-603`）

- 头部：`dailyArt`（`ui/daily_card.go`，对齐 `ui_daily.go:17-40`）画 212×212
  当日封面（首曲封面铺满 + 底部压暗 + 左下大号日期「日 + 月 · 星期」），
  右侧一列：accent 小标「每日推荐」（12/600，`ui_daily.go:552`）、
  「每日歌曲推荐」30/800 -0.6（`ui_daily.go:553`）、
  `%d 首 · 根据你的音乐口味生成，每天更新`（13 muted）、
  「播放全部 / 随机播放」两个胶囊（`ui_daily.go:572-580` 的 pillButton）。
- 列表：已加载用 `songRow`（54 高 / 40 封面 / 圆角 14，带封面完整行）；
  加载态头部与列表都用扫光骨架（`cloudySkeletonRows` 等价
  `ui_skeleton.go:trackSkeleton`）。
- 三态保留：错误 / 空 / 未接入 / 未开始仍走 `stateView`，文案与改造前一致
  （「加载失败」「今天没有每日推荐…」「未接入每日推荐服务…」）；加载态改为骨架，
  不再显示「加载中」文字（旧测试已相应更新）。
- **偏差（数据所限）**：Cloudy 头部的「历史日推」按钮省略——470c938 没有
  「按日期取历史每日推荐」的同义端点（见 `11-cloudy-only.md`）；口味说明不照抄
  Cloudy 的「每天 6:00 更新」，只写真实可知的「每天更新」。
- 刷新：`nav.go:refreshPage` 补 `pageHome/pageDaily/pageCharts` 三个分支，
  标题栏「刷新当前页」在这些页才真正重新拉取（此前未处理，刷新无效）。

### 2. 首页底部「风格推荐」（`ui/home_style.go:homeStyleSection`）

- 与「今日为你推荐」（`homeTodayPlaylists`，`ui_style_daily.go:97-109`）同一套
  区块/卡片系统：34 上边距、按内容宽（扣侧栏）排 168 列、GapX 20 / GapY 28、
  最多两排、卡片用 `songCard`（contentCard：封面 + 标题 + 歌手，hover 上浮
  5px/1.015）。
- 标签筛选保留 `everyday_style_recommend` 的分组与多选语义，控件由旧 `ui.Toggle`
  换成胶囊 chip（`cloudyChip`，选中 accent 底/onAccent 字，未选中透明/muted、
  hover 抬起）。
- 三态保留（加载 / 错误 / 空 / 未接入），筛选行在空/错时仍保留。
- ~~发现页的旧风格区不受影响~~（2026-12-04 发现页已删除，旧 `styleSection` 一并移除）。

### 3. 台历右侧书签点击 bug（只翻前页，不滚/不跳）

- **现象**：点右侧四书签（日推/推荐/榜单/FM）切换前页时，偶尔页面跳走或滚动
  位置变化。
- **根因**：`deckTabs` 的书签外层/`ButtonBase` 宽 `deckTabW + deckDailyRadius`
  （26+24=50），而前页卡片（`deckDailyCard`/`deckSheet` 的整卡 `ButtonBase`）
  只让出 `deckTabW`（26）。书签左侧多出的 `dailyRadius`（24px）落在卡片矩形内，
  被卡片盖住看不见，却仍在书签的**命中区**里；命中链里后画的卡片优先，于是点
  这一截会命中前页卡片，触发它的 `Clicked()`（每日推荐卡 → `navigate(pageDaily)`，
  其它页卡片 → 打开对应页），表现为「跳页 / 滚动跳变」。Cloudy 同样把书签画在
  前页下面、且同宽，但 Cloudy 的前页卡片不是整卡按钮，所以不会误触；本移植把
  整卡做成 `ButtonBase` 才暴露此 bug。
- **复现（Tester，确定性）**：旧几何下 `Find("翻到官方榜单")` 命中区
  `X=1010 W=50`，点击最左侧 `x=1012`（落在被卡片覆盖的 1010..1034 区）→
  `page` 从 `pageHome` 变成 `pageDaily`、`deck.front` 从目标页被重置。修复后
  同一坐标属于卡片（可见即卡片），可见书签范围（1034..1056）点击只翻页。
- **修复**：`deckTabs` 外层列与 `ButtonBase` 宽度都收窄到 `deckTabW`（26），
  命中区与可见的右侧页边距一致，不再与前页卡片重叠；彩色书签块仍用更宽的
  `Right(4-out)` 子元素向左溢出，被前页卡片盖住，**可见观感不变**。
- **回归测试**：`ui/home_daily_style_test.go:TestDeckBookmarkClicksDoNotJump`
  对三书签的最左/最右点（`frac 0.15/0.85`）断言「只翻到目标页、`page` 仍是
  `pageHome`、`deck` 位置不变」；再在可滚动矮窗里先滚动再点书签，断言
  「滚动锚点 Y 与 deck Y 不变」。

### 4. 真窗截图与对照

`ui/zz_home_gpuscreen_test.go`（`-tags gpuscreen_home`，KDE Wayland，
1100×720 DIP @2x → 2200×1440）新增/更新：`04-daily`（新每日推荐页）、
`07/08/09-deck-*`（台历四页）、`11-style`（风格推荐网格；为在单屏内展示底部
区块，该屏加高到 1100×1300 DIP → 2200×2600）。产出目录
`/tmp/opencode/home-gpu-v9/`。

对照 Cloudy 源码常量：

| 项 | Cloudy | 本实现 | 结论 |
| --- | --- | --- | --- |
| 每日页头部封面 | `ui_daily.go:17-40` 212 见方、日期 0.44×size/300、月·星期 0.075 | 同 | 一致 |
| 每日页小标/标题 | `ui_daily.go:552-553` 12/600 accent + 30/800 -0.6 | 同 | 一致 |
| 每日页曲目数/口味 | `ui_daily.go:560` `%d 首 · <blurb>` | 同结构；blurb 用「每天更新」不写 6:00 | 文案偏差（不照抄未核实的时间） |
| 每日页按钮 | `ui_daily.go:572-580` 播放全部/随机/历史 | 播放全部/随机；历史省略（无端点） | 偏差：历史日推缺（数据所限） |
| 每日页骨架 | `ui_skeleton.go:trackSkeleton` | `cloudySkeletonRows`（54 行/封面/两行） | 一致 |
| 风格网格 | `ui_style_daily.go:97-109` 168 列 Gap20/28 两排 | 同（按内容宽扣侧栏） | 一致 |
| 风格标签 | Cloudy 用「选择风格」对话框 | 内联胶囊多选（任务要求分段/胶囊） | 偏差：交互形态按本项目数据 |
| 书签几何 | `ui_deck.go:94-97` 宽26 顶14 高34 距3 | 同（命中区也 26，见 §3） | 一致 |

字体为系统字体（非 Cloudy 自带），封面为截图文本地位图；这两项是平台/数据偏差。

## 八、2026-12-04 清理废弃「发现」页

- 删页：`pageDiscover`、`discoveryPage`、`discoverySubtitle`，以及只服务该页的
  `dailySection`、`dailyFeatureCard`、`homeSection`、`styleSection`、
  `topPlaylistsSection`、`ranksSection`；连带删除失去引用的 `cloudyCardGrid`、
  `dailyPlayPill`、`dailySongList`、`dailyRecord`、`paintDailyBackdrop` 与
  旧卡片尺寸常量。
- 返回栈：`beginTracks`/`openPlaylist` 进入详情前 `pushBack()`，不再写死
  「发现页」或「我的歌单」；标题栏后退和详情页返回都走 `goBack()`。
  侧栏高亮按 `tracksFrom` 决定（首页/排行榜/搜索进入的曲目详情各自归属）。
- 命令面板删「发现」入口；空态/未登录文案里「发现页」改为「首页/排行榜」。

## 九、2026-12-04 曲目详情 / 歌单详情按 Cloudy 重做

页头对齐 `internal/app/ui_pages.go:299-418` 的 `playlistHeader`：212 封面 +
accent 小标（榜单 / 自建歌单 / 收藏歌单）+ 30/800 标题 + 13 muted 元信息 +
胶囊动作行；返回按钮保留在页头之上（Cloudy 走标题栏，本仓库两处都可回）。

曲目行对齐 `ui_pages.go:506-610` 的 54 高行：序号（多选时换勾选框）+ 38 封面 +
歌名/歌手两行 + 宽内容区（>820）的专辑列 + 行尾时长；自建歌单的行尾只保留
「移出」（写操作依赖存在时）。列表上方加 `ui_playlist.go:517` 的
「共 N 首 · X 分钟」计数行。

歌单详情的页头（212 封面 + 标题 + 动作行 + 计数行）是虚拟列表的第 0 行，
随滚动离开视口，一屏能看到的曲目数不再被封面吃掉。多选时第 1 行是批量操作条。

行尾不再有「上移一首 / 下移一首」，改为页头「排序」胶囊的三种视图排序
（`ui/playlist_sort.go`）：默认顺序 / 按收藏时间（新→旧）/ 按歌名 / 按歌手。
排序只重排界面，不写回云端；歌名与歌手用 `golang.org/x/text/collate` 的中文
排序（codepoint 比较会把「阿」排到「不」后面）。视图排序下不挂拖动排序——
屏幕顺序与云端顺序不同源，拖出来的曲序会与所见不符；切回默认顺序即可拖动。

收藏歌单的曲目走公开端点（`pubsongs/v2/get_other_list_file_nofilt`，入参
`creator_global_id` 优先、回落 `global_id`）：云歌单端点
`v4/get_list_all_file_v3` 对 `kind=collected` 固定返回 `count=0`（服务端行为，
见 `LESSON.md` §三）。公开曲目只读，不写本地 SQLite 曲目索引。

同一套 `ui/track_list.go:detailPageHeader` / `detailTrackRow` 同时用于
`tracksPage`（榜单/推荐歌单）与 `playlistPage`，加载态改用扫光骨架。

与 Cloudy 的偏差（数据/状态所限或后续功能，不画空壳）：

- 列表内搜索、排序菜单、专辑索引、收藏/评论/分享胶囊、心动模式未接入；
- 曲目详情页的封面来自打开它的榜单/歌单卡片（`tracksCover`），没有时用占位封面；
- 自建歌单的改名/换封面/删除仍是本仓库自己的写链路（按钮位置按 Cloudy 动作行）。
