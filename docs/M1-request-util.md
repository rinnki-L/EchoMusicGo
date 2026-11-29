# 提示词 · M1 请求底座（request / signature / crypto / verification）

## 你的任务

在 `C:\echo-music-go` 实现所有端点共用的请求底座。你负责的唯一目录：

- `apiutil/`

**绝对不要碰** `domain/`、`apierr/`（M0 的）、`api/`、`player/`、`ui/`、`main.go`、`go.mod`（加依赖前先报告用户）、`docs/`、`EchoMusicNext/`。

## 开工前必读

1. `C:\echo-music-go\docs\00-SHARED-CONTRACT.md` —— §3 Identity/Client、§4 签名常量，按它实现。
2. 上游源码（只读）：
   - `crates/echo-api/src/util/request.rs`
   - `crates/echo-api/src/util/signature.rs`
   - `crates/echo-api/src/util/crypto.rs`
   - `crates/echo-api/src/util/verification.rs`
   - `crates/echo-api/src/util/response.rs`（解码原语若 M0 没放 domain/jsonutil，你在这里提供，但**先报告用户**避免和 M0 重复）
3. `crates/echo-api/tests/network_transport.rs`、`protocol.rs` —— 请求装配/签名/响应处理的契约断言。

## 具体工作

### 1. `apiutil/signature.go`
按契约 §4 实现，盐值写死：
- `SignatureAndroid(params map[string]string, body []byte) string` —— 盐 `LnT6xpN3khm36zse0QzvmgTZ3waWdRSA`，含 body。
- `SignatureWeb(...)` —— 盐 `NVPh5oo715z5DIWAeQlhMDsWXXQV4hwt`，含 body。
- `AlbumCoverSignature(params)` —— 盐 `OIlwieks28dk2k092lksi2UIkp`，无 body。
- `TrackerKey(hash, mid string, userID uint64) string`、`CloudKey(hash string) string`。
- 算法：对 map 按 key 排序，拼 `key=value`，前后夹盐，MD5 小写 hex。**逐字对齐上游**；`tracker_key` 调用方会先小写 hash，你不要重复做。

### 2. `apiutil/request.go`
按契约 §3：
- `Identity`、`AuthenticationMode`、`Client`、`Origin`、`Endpoint`。
- `NewClient()`：默认 baseURL `https://gateway.kugou.com`。
- `Client.RequestEndpoint(ctx, identity, ep)`：
  - 校验 identity 完整性（缺字段要报错，别发半吊子请求）。
  - 注入默认参数：`appid=3116`、`clientver=11440`、`clienttime=<unix秒>`、`dfid`、`mid`、`uuid=-`；端点参数覆盖同名。
  - 按 origin 选 host（Gateway/Tracker/Lyrics/Verification/Mcloud…完整映射见 `request.rs:594-617`）。
  - 签名：`Origin` 属于 QrLogin/DeviceLogout/SumComment → Web，其余 → Android。
  - header：`User-Agent`（默认 `Android15-1070-11083-46-0-DiscoveryDRADProtocol-wifi`）、`dfid`、`mid`、可选 `clienttime`、`x-router=ep.Router`。
  - body 非空补 `Content-Type: application/json`。
  - 响应上限 16 MiB；解析 `retry-after`；检测登录过期（20018/「登录已过期」）与挑战（`verification.Challenge`），转成 `apierr.ApiError`。
  - **错误里绝不写 URL / 签名 query / token**。
- `SetTimeoutSeconds(0..=300)`、`SetTransportPort`（本地回环代理，拒绝任意上游 URL）。

### 3. `apiutil/crypto.go`
按 `crypto.rs` 逐函数移植（先做第一刀用得到的，其余留 TODO 并说明）：
- `h5_parameter_envelope`、`lite_pkcs1_base64`、`user_portrait`、`verification_envelope`、`login_envelope`、`preference_envelope`、`artist_follow_envelope`、`login_parameter_envelope`、`aes256_hex`、`decrypt_credentials`、`decode_login_credentials`、`PlaylistEnvelope`。
- AES-256-CBC / AES-128-CBC + PKCS#7；key = md5(seed) 的 ASCII hex；IV 取 hex 后 16 字符；RSA PKCS#1 v1.5 与裸 RSA + 固定公钥（`LITE_PUBLIC_KEY`，见 `crypto.rs:9`）。
- 加密/随机数不可预测的部分（seed）必须真随机，不要用固定值伪造成功。

### 4. `apiutil/verification.go`
按 `verification.rs:12-34`：`Challenge(header, bytes) *Challenge`，事件 id 优先级 `body.ssaCode` → `ssa-code` header → `body.data.event_id`；触发条件 `error_code==20028 || status==0`。

## 验收

- `go test ./...` 全绿。表驱动测试对齐上游 `tests/network_transport.rs` / `protocol.rs`：
  - 签名值精确匹配（用上游测试里的固定输入/输出向量；若上游测试没有直接向量，从 `signature.rs` 算法写独立参考实现交叉验证）。
  - 默认参数/header 装配逐字段断言。
  - origin→host 映射全覆盖。
  - 登录过期/挑战/error_code 分支全覆盖。
  - 超限响应体、超时、transport 分类。
- 一个 commit：`feat(apiutil): 请求装配与签名加密底座`。

## 纪律

- 逐函数对照 Rust 移植，不「顺手优化」参数、盐值、算法细节。
- 无法确定的写「待确认」并指出 Rust 行号，不猜。
- 依赖（如 RSA/AES 库）先报告用户再引入，写明理由；优先标准库 + 单一明确依赖。
