# 安全说明 / Security Notes

## 为什么仓库里有「腾讯微信 AppID」等固定协议常量

GitHub 的 secret scanning 会对本仓库报 `Tencent WeChat API App ID`
（`api/loginkit/openplat.go` 的 `WXLiteAppID`）。这是**误报（false positive）**，
已在 GitHub Security 面板标为 `false_positive` 关闭。

- 这些值是**酷狗 lite 客户端的固定协议标识**（`appid` / `appsecret`），不是本项目的
  账号凭证、用户 token 或私钥；它们随客户端分发，任何人抓包都能看到，本身不构成
  安全边界（上游 `EchoMusicNext` 的 `crates/echo-api/src/util/login_config.rs:2-3`
  原注释：*"These shipped provider credentials are not user tokens and are not a
  security boundary."*）。
- 本项目逐字节移植自上游 `login_config.rs`，因此数值与上游完全相同
  （`WXLiteAppID` 18 字符、`WXLiteSecret` 32 字符、`QQLiteAppID` 9 字符）。
- 同类常量还有 `apiutil/signature.go` 的签名盐与 `apiutil/timestamp.go` 的时间戳
  密钥，也是上游协议常量，不是本项目的密钥。

## 如果你要复用/分发本项目

- 不要把这些常量当作你的凭据去申请第三方能力；它们只用于复刻酷狗客户端协议。
- 本项目**不包含**任何真实用户的登录态、cookie、token。登录态存放在用户本机的
  `~/.config/echo-music-go`（不进 git、不进日志）。
- 若你 fork 后仍收到该告警，可在 Security › Secret scanning 里同样标记为
  `false positive`，或参考上表自行确认。

## 报告漏洞

如发现本项目自身的真实安全问题（不是上述协议常量），请通过 GitHub Security
Advisory 私密报告，不要开公开 issue。
