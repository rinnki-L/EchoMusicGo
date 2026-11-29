# 提示词 · M3 播放取址链（api/playback）

## 你的任务

在 `C:\echo-music-go` 实现播放取址链（三步：user_verify → song_auth → tracker URL），**逐字对齐** EchoMusicNext。你负责的唯一目录：

- `api/playback/`

**绝对不要碰** `domain/`、`apierr/`、`apiutil/`、`api/search/`、`player/`、`ui/`、`main.go`、`go.mod`、`docs/`、`EchoMusicNext/`。

## 开工前必读
1. `docs/00-SHARED-CONTRACT.md` —— 尤其 §4 签名（`tracker_key`）、§6 播放类型。
2. 上游（只读）：
   - `src/module/song_url_auth_merge.rs`（编排）
   - `src/module/user_verify.rs`（第 1 步）
   - `src/module/song_auth.rs`（第 2 步）
   - `src/module/song_url_auth.rs`（第 3 步）
   - `src/util/signature.rs`（tracker_key）
   - `tests/protocol.rs`、`tests/contracts.rs` 播放相关断言。

## 精确规格（实测提取，照抄）

### 编排 `Resolve(ctx, client, identity, query) (*domain.PlaybackSource, error)`
1. 校验 `hash` 长度 32 且全 ASCII hex，否则 `input` 错误「歌曲 hash 无效」。
2. 取 user authorization：
   - `query.authorization` 非空 → 直接用；
   - 否则调 `user_verify::authorization(client, identity)`：path `/v1/user_verify`、`GET`、`x-router: trackercdngz.kugou.com`、参数 `module_id=51`，取其 `.authorization`（`valid=false` 或空 auth 按业务错误处理）。
3. `song_auth::authorize(hash, song_id, user_auth)`。
4. `song_url_auth::resolve(query, song_auth)` → `PlaybackSource`。

**无质量回退循环**；`automatic` 在 wire 上归一为 `128`。取消上下文要终止整条链，不留后台请求。

### 第 2 步 song_auth
- `GET /v1/authorization`，`x-router: trackercdngz.kugou.com`，参数：`authorization=<user_auth>`、`module_id=51`、`album_audio_id=<song_id>`、`clientver=11561`、`hash=<小写 hash>`。
- 响应信封 `status/error_code/data`，`success(1,0)`；`data.auth`（text 解码）、`data.open_time`（scalar → u64）。
- `auth` 为空 → `authentication` 错误「无法取得歌曲授权」，附 diagnostics `phase="song_authorization_response"`、`service_status=<status>`。
- 源码 `song_auth.rs:38` 有一处占位符 `data.auth,`（真实赋值表达式运行时替换）——**按占位符原样保留**，在代码里写 `authorization: data.auth,`（若 Go 语法不接受，写成 `// TODO: upstream placeholder data.auth,` 并临时取 `data.auth`，同时在 commit body 标注这一处与上游不一致）。不要猜它是什么。

### 第 3 步 tracker URL
- `GET /tracker/v5/url`，**无 x-router**，host = gateway。
- quality 映射（`tracker_quality`，照抄）：
  `standard→"128"` `higher→"320"` `flac→"flac"` `hires→"high"` `viper_tape→"viper_tape"` `viper_clear→"viper_clear"` `viper_atmos→"viper_atmos"` `automatic→"128"`。
  effect 覆盖：`piano→magic_piano`、`vocal/accompaniment→magic_acappella`、`subwoofer→magic_subwoofer`、`ancient→magic_ancient`、`surnay→magic_surnay`、`dj→magic_dj`、`none` 不改。
- hash 先转小写。
- 参数（逐字）：`album_id=<query.AlbumID>`、`area_code=1`、`module=`、`hash=<小写>`、`need_m=0`、`ssa_flag=is_fromtrack`、`version=11430`、`open_time=<auth.opens_at>`、`ptype=0`、`need_ogg=1`、`page_id=967177915`、`auth=<auth.authorization>`、`mtype=0`、`quality=<tracker_quality>`、`album_audio_id=<query.SongID>`、`behavior=play`、`pid=411`、`module_id=51`、`cmd=26`、`ppage_id=<query.OriginPage>`、`clientver=11561`、`pidversion=3001`、`cdnBackup=1`、`key=<TrackerKey(小写hash, identity.MID, identity.UserID)>`。
- 签名：通用 `SignatureAndroid` + `TrackerKey`（M1 提供）。`TrackerKey("0123456789abcdef0123456789abcdef","fixture-device",123) == "8f19054f7ee833dcf695433c4c6815c9"`（上游 `protocol.rs:116-141` 的固定向量，直接拿来测）。
- 响应解码：先读 `Status{status, error_code}`；`status != 1` → `business` 错误「音乐服务未返回播放地址」，code = error_code，diagnostics `phase="tracker_response"`、`service_status=<status>`；**msg/data/URL/auth 绝不进错误**。
  - `status==1` 再解 `Wire`：`hash`、`url→urls`、`backupUrl→backup_urls`、`fileSize→file_size_bytes`、`bitRate→bit_rate_bps`、`timeLength` 秒 → `duration_ms = *1000`、`std_hash_time→standard_duration_ms`（已是毫秒，**不乘**）、`extName`、`fileName`、`fileHead`、`volume`、`volume_peak`、`volume_gain`。
  - 错误时 diagnostics 挂 `quality=<tracker_quality>`。

### 错误码语义（对齐上游测试）
- 匿名授权 → `business` `code=35002`，message「获取歌曲播放授权失败」，phase `user_authorization_response`。
- 无效 token → `authentication` `code=35005`。
- `status=0,error_code=35005` 的 user_verify → `authentication`。

## 测试（表驱动，对齐上游断言）

用假 client 注入响应字节：
- hash 校验（长度/非 hex）；
- 三步调用顺序 + 每步参数/header 逐字段断言；
- quality/effect 全量映射向量（含 `automatic→128`、`magic_*`）；
- `TrackerKey` 固定向量；
- tracker 失败：`{"status":2,"error_code":"20010"}` → business code=20010、phase=tracker_response、service_status=2，错误文本**不含** msg/auth/URL；
- 解码：`duration_ms=271000`、`standard_duration_ms=271151`、`bit_rate_bps=0`（不合成）、`file_size_bytes=3091245`、2 urls + 1 backup；flac：`file_size_bytes=34000137`、`bit_rate_bps=1003000`、`file_head=100`；
- 匿名/无效 token 错误码分支。

> 上游 `tests/fixtures/api/` 在本 checkout 不存在，按上面断言值自造 Go fixture JSON，不下载。

## 验收
- `go test ./...` 全绿；一个 commit：`feat(api): 播放取址链`。
- 不确定的读上游源码行号，不猜；占位符按原样保留并标注。
