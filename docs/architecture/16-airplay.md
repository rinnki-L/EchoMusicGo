# 16 · AirPlay（RAOP/AirPlay 1）能力边界与实现说明

> 对应 Phase 1（fix/w6-airplay）。代码在 `cast/airplay/`，服务编排在
> `services/cast.go`，UI 在 `ui/cast.go`，播放器 PCM 出口在 `player/tap.go`。
> 本文件是 Phase 1 的能力契约：**未实现的能力明确列出，不把「能发现」当成「能播放」**。

---

## 1. 本阶段实现范围

| 能力 | 状态 | 说明 |
| --- | --- | --- |
| `_airplay._tcp` / `_raop._tcp` mDNS 发现 | ✅ | 纯 Go、无第三方依赖；解析 PTR/SRV/TXT/A/AAAA、名称压缩指针、TXT `deviceid`/`features`/`flags`/`model`/`pk`（Phase1 不解析）等；按 deviceid 合并双记录 |
| RAOP RTSP 状态机 | ✅ | OPTIONS → ANNOUNCE → SETUP → RECORD；FLUSH/PAUSE、RECORD 恢复、TEARDOWN；CSeq/Session/User-Agent/Client-Instance/DACP-ID |
| Apple-Challenge | ✅（发送） | OPTIONS 带 16 字节随机 Base64 无填充 `Apple-Challenge`；不校验 `Apple-Response`（发送端推流不需要） |
| RSA 会话密钥交换 | ✅（et 含 1） | RSA-OAEP(SHA-1) 包裹 16 字节 AES key，写入 SDP `a=rsaaeskey`；AES-128-CBC 逐包加密 RTP 负载 |
| Digest 认证 | ✅（API） | 401 时按 RFC 2617 MD5 重试；`Session.SetPassword` 可注入密码。**UI 暂无密码输入框**，`pw=true` 设备会标「需要密码」并在连接时诚实报错 |
| 明文 RAOP（et=0/缺省） | ✅ | SDP 不带密钥，音频明文 RTP |
| ALAC | ✅（未压缩帧） | 44.1 kHz / 16-bit / stereo，352 帧/包；输出合法 ALAC uncompressed(escape) 帧与 24 字节 magic cookie；**不做压缩预测，带宽约 1.45 Mbps**，局域网可用 |
| NTP 时钟 | ✅ | `TimingServer` 响应接收器 PT=82；每秒发 PT=84 sync；RTP 时间戳从 0 起按 352 递增 |
| RTP 音频 | ✅ | PT=96、12 字节 RTP 头、marker 首包；512 包历史，PT=85 重传请求回 PT=86 |
| 音量 | ✅ | `SET_PARAMETER text/parameters`，dB（-144 = mute） |
| UI 设备列表/连接/断开 | ✅ | 协议标记 `AirPlay`；不可支持设备显示「不支持」与原因；连接失败/密码/FairPlay 直接显示简短原因 |
| 本机 PCM tap | ✅ | `player.SubscribePCM` 在解码出口（音量/增益之前）订阅；AirPlay 时本机解码继续、`SetOutputMute(true)` 静音桌面扬声器 |

---

## 2. 明确不支持（Phase 1 不做，未伪造）

| 能力 | 原因/现状 |
| --- | --- |
| **AirPlay 2** | 需要 HomeKit pair-setup/pair-verify（Curve25519/Ed25519）、二进制 plist 两阶段 SETUP、`/info` 能力协商、buffered audio；本阶段不实现。只有 `_airplay._tcp`、没有 `_raop._tcp` 的设备一律标「仅 AirPlay 2（Phase1 不支持）」 |
| **IPv6-only 接收器** | Phase 1 的 mDNS 查询/监听、RTP/control/timing 与 SDP 均为 IPv4；只有 IPv6 地址的设备会明确标「Phase1 仅支持 IPv4」并拒绝连接，不做 IPv6 回退 |
| **FairPlay / MFiSAP** | `et` 只含 3/4/5 的设备无法解密音频，Open 前拒绝（`ErrFairPlay`）；不做假解密 |
| **PTP / 多房间/组同步** | 只用 NTP 时钟；`setpeers`、PTP master/slave、AirPlay 2 多房间均未实现 |
| **AirPlay 2 buffered audio（PT=103）** | 只做 RAOP realtime（PT=96） |
| **ALAC 压缩编码** | 只输出 escape/uncompressed 帧。音质无损，但码率约等于 PCM；自适应 FIR + Rice 编码留待 Phase 2 |
| **AirPlay 元数据/封面/进度回传** | 不发送 DMAP/DAAP metadata，也不解析接收器回传的进度；UI 进度用本机播放器位置 |
| **屏幕镜像/视频/照片** | 仅音频 |
| **Apple-Challenge 响应校验** | 只发送 challenge，不要求/校验接收器的 Apple-Response |
| **RTSP 加密** | RAOP 控制通道明文；AirPlay 2 的加密 RTSP 不做 |
| **AirPlay 密码 UI** | Digest 代码可用，但没有设置页面输入密码；`pw=true` 设备在连接时提示需要密码 |

---

## 3. 协议细节（实现契约）

### 3.1 mDNS

- 查询 `_airplay._tcp.local` 与 `_raop._tcp.local`，QU 位请求单播响应；同时尝试在每个组播网卡 `ListenMulticastUDP` 监听 5353（被 avahi 占用时静默退化）。DNS-SD 的 TTL=0 goodbye 会立即删除对应 PTR/SRV/TXT/A 记录，不按默认 TTL 续命。
- `_raop._tcp` 实例名按 `AABBCCDDEEFF@Name` 解析；`deviceid`/MAC 统一为 `AA:BB:CC:DD:EE:FF`。
- 合并规则：AirPlay 记录优先名称/模型/64 位 features；RAOP 记录提供 `RAOPPort`/`et`/`cn`；地址取并集并优先 IPv4。
- 设备可支持性由 `Device.SupportsPhase1()` 判定：无 RAOP 端口 → 拒绝；`et` 无 0/1 且仅 3/4/5 → 拒绝；`et` 缺省视为明文可用。

### 3.2 RAOP 会话

- 请求 URI：`rtsp://<device-ip>/<stream-id>`（stream-id 随机 u32）；SETUP 的 `Transport`：
  `RTP/AVP/UDP;unicast;interleaved=0-1;mode=record;control_port=<local>;timing_port=<local>`。
- SDP：`m=audio 0 RTP/AVP 96`、`a=rtpmap:96 AppleLossless`、
  `a=fmtp:96 352 0 16 40 10 14 2 255 0 0 44100`、`a=min-latency:22050`。
- 加密设备：SDP 增加 `a=rsaaeskey:<标准 Base64 无填充>`、`a=aesiv:<标准 Base64 无填充>`（`base64.RawStdEncoding`，不是 URL-safe Base64）；音频包只加密完整 16 字节块，尾部明传，IV 每包重置。
- RECORD 头：`X-Apple-ProtocolVersion: 1`、`Range: npt=0-`、`RTP-Info: seq=0;rtptime=0`。
- 错误：非 2xx 统一返回 `ErrHandshake`（包含阶段与状态码，不含 URL/签名）；401 无密码 → `ErrPasswordRequired`；只 FairPlay → `ErrFairPlay`。

### 3.3 音频/时钟

- ALAC 编码器固定 44.1 kHz / 16-bit / stereo / 352 帧；`player` 侧对任意源采样率做线性插值，单声道复制双声道，>2 声道取前两路；4 秒环形缓冲，满则丢最旧。
- RTP 发送按 352/44100 秒节拍；播放器暂停时 AirPlay 会话不主动停流（Phase 1 会继续收静音帧），UI 断开用 TEARDOWN。
- 接收器 PT=82 timing request 由 `TimingServer` 回 PT=83；PT=84 sync 的 NTP 时间为本机墙钟；PT=85 重传请求最多回 64 包。

---

## 4. UI/服务行为

- 投屏面板同时列出 DLNA 与 AirPlay 设备，`Protocol` 字段区分；AirPlay 设备无需 UPnP 描述抓取，TXT 即可显示。
- 仅 AirPlay 2/FairPlay 设备仍显示在列表里，副标题写明「仅 AirPlay 2（Phase1 不支持）」或「设备只支持 FairPlay 加密（Phase1 不支持）」，按钮显示「不支持」，点击不连接。
- AirPlay 连接会：停掉已有投屏 → 建 RAOP 会话 → 启动 RTP → 订阅 PCM → 本机已有播放源时保留当前曲与进度（不重新起播），没有源时才起播队列当前曲 → 下发初始音量 → 本机输出静音。断开/失败/关闭都会解除订阅、恢复本机发声、发 TEARDOWN。
- DLNA 仍是「远端播放」：`CastService.RemotePlayback()` 为 true 时播放服务才把音源交给远端；AirPlay 为「本机解码输出路由」，`RemotePlayback()` 为 false，播放/暂停/进度仍走本机播放器。

---

## 5. 验证状态与待办

**已做（自动化，非真机）**：`go test ./cast/airplay` 覆盖 mDNS 包解析/合并、ALAC 编解码往返、PCM 重采样、RTSP 请求/响应、Digest RFC 向量、SDP、timing UDP、RTP/ALAC/重传、假 RTSP 服务器会话状态机；`go test ./services` 覆盖 AirPlay 设备合并/Protocol/本地状态；`go test ./player` 覆盖 PCM tap 与输出静音；`go test ./ui -run Cast` 覆盖不支持设备展示。

**未做（真机/真网）**：真实 AirPlay 接收器上的发现、连接、ALAC 解码、NTP 同步、AES/RSA 加密、重传、音量、连接失败原因展示。**Phase 1 不能声称「AirPlay 已真机可用」**；必须按 `docs/architecture/09-manual-checklist.md` §10.26 逐项手验。

**Phase 2 上游能力缺口（TODO）**：
- AirPlay 2 pair-setup/pair-verify、`/info`、buffered audio、PTP；
- FairPlay 解密（需要 FairPlay 协议密钥，不自行伪造）；
- ALAC 压缩预测（FIR/Rice）；
- 元数据/封面发送与接收器状态回传；
- AirPlay 密码 UI、Apple-Challenge 响应校验（如某接收器要求）。
