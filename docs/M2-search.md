# 提示词 · M2 搜索端点（api/search）

## 你的任务

在 `C:\echo-music-go` 实现搜索端点，**逐字对齐** EchoMusicNext 的 `search.rs`。你负责的唯一目录：

- `api/search/`

**绝对不要碰** `domain/`、`apierr/`、`apiutil/`、`api/playback/`、`player/`、`ui/`、`main.go`、`go.mod`、`docs/`、`EchoMusicNext/`。

## 开工前必读

1. `docs/00-SHARED-CONTRACT.md` —— 类型契约、错误模型、解码纪律、签名常量。
2. 上游（只读）：`EchoMusicNext/crates/echo-api/src/module/search.rs`、`src/domain.rs`（Search* 类型）、`src/util/response.rs`、`tests/contracts.rs`（搜索相关断言在 `:118-141, 1212-1283, 2100-2179`）。

## 精确规格（已实测提取，照抄，别自创）

### 入参校验
`keyword.Trim()=="" || page==0 || page_size 不在 1..=100` → `apierr.New("input", "搜索关键词或分页参数无效")`。

### 请求
- 公共参数：`keyword`、`page`、`pagesize`、`platform=AndroidFilter`、`iscorrection=1`。
- 按 kind 分支：
  - **song** → path `/v2/search/song`，`x-router: complexsearch.kugou.com`，额外参数 `userid=<identity.UserID>`（显式带，即使是 0——注释：省略会得到 error 152）、`clientver=201`、`privilegefilter=0`、`area_code=1`、`dopicfull=1`。
  - **album** → `/v1/search/album`，`clientver=201`、`category=1`、`sorttype=0`、`searchsong=0`。
  - **author/special/lyric/mv** → `/v1/search/{author|special|lyric|mv}`，都加 `albumhide=0`、`nocollect=0`。
- `GET`，host = gateway（默认 `https://gateway.kugou.com`），`x-router` 按上（host 是网关，router 只是 header！）。
- 签名：只用通用 `apiutil.SignatureAndroid`（M1 提供），无端点特有加密。

### 响应解码
- 信封 `{status, error_code, data}`，`success(status,code)` 要求 `1/0`。
- `data` → `WirePage{page, pagesize, total, lists}`；`lists` 每行按 kind 转 DTO。
- 歌曲行 wire 字段：`Audioid`、`MixSongID`、`FileHash`、`SongName`、`Singers[{id,name}]`、`AlbumID`、`AlbumName`、`Duration`、`Image`、`Privilege` + 扁平 SongFacts（`search.rs:146-425`）。
  - `Duration` 秒 → `duration_ms = *1000`。
  - `cover_url`：模板 `{size}` 替换成 `240`。
  - `IsOriginal==1` → `original=true`（用 `util::numeric::boolean` 语义）。
  - `MixSongID` 可能是数字也可能是字符串，都要变成字符串 id（`32144422` → `"32144422"`）；缺失 → `""`。
  - 音质资源：扁平 `HQ*`/`SQ*`/`Res*` 与嵌套 `HQ`/`SQ`/`Res` 都转成 `AudioResource` quality `"320"`/`"flac"`/`"high"`；`*FileHash` 的 bitrate ×1000 → `bit_rate_bps`。
- `SearchResults` 输出是 tagged 结构：`{"kind":"songs","page":{...}}`（snake_case kind：songs/albums/artists/playlists/lyrics/mvs）。Go 用 `SearchResults{Kind string; Value any}`，序列化时对齐这个形状。

**没有回退/质量重试**，一次请求。

## 测试（表驱动，对齐上游断言）

用假 `apiutil.Client`（可注入响应字节 + 记录请求）测：
- 入参三种非法 → input 错误；
- 六种 kind 的 path / x-router / 参数名与值逐字段断言；
- `userid=0` 显式发送（不能省）；
- 解码：`song.json`（2 首，第一首 `title="晴天"`、`id="32100650"`、`duration_ms=269000`、`artists[0].id=3520`）、`song-empty.json`（0 首 total=0）、`song-page2.json`（page=2，第一首「稻香」）；
- facts：`privilege=10`、`payment_type=3`、`originality_code=1`、`rights.attr0=2134884468`、quality hash `"320"=1B56126A8A03924F1DD066259C095CBC`、`flac=0A69169202DE95AAF24A9944CCF0730D`、`high=D667BC5EE93F201126697CB3BA745009`；
- `status/error_code` 失败分支（如 error_code=152 / 36001）映射成 business 错误。

> 上游 `tests/fixtures/api/` 在本 checkout 不存在，所以无法直接跑它的 sample 测试——**自己按上面列出的断言值造 Go 测试 fixture**（JSON 字面量），不要去下载 fixture 目录。

## 验收
- `go test ./...` 全绿；一个 commit：`feat(api): 搜索端点`。
- 不确定的字段照上游 `search.rs` 行号读，**不猜**。
