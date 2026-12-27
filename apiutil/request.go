// 请求装配与传输，逐行对齐 EchoMusicNext crates/echo-api/src/util/request.rs
// 的 send_endpoint / receive / transport_error / authentication_expiration。
//
// 纪律：ApiError 与诊断绝不嵌入 URL、签名 query、token；错误只含固定分类与计数器。
package apiutil

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"probe/apierr"
	"probe/domain/jsonutil"
)

const (
	defaultBaseURL = "https://gateway.kugou.com"
	defaultUA      = "Android15-1070-11083-46-0-DiscoveryDRADProtocol-wifi"
	maxBodyBytes   = 16 * 1024 * 1024
)

// Identity 对齐 request.rs:19-30：调用方持有的账号/设备快照。
// 故意不实现 String/Serialize，避免凭证被日志带出。
type Identity struct {
	UserID            uint64
	Token, T1         string
	MID, DFID, UUID   string
	GUID, MAC         string
	DeviceName        string
	RenderFingerprint string
}

// AuthenticationMode 对齐 request.rs:36-41：非 CurrentAccount 时注入前清空账号字段。
type AuthenticationMode int

const (
	CurrentAccount AuthenticationMode = iota
	DeviceOnly
	IndependentDevice
)

// Apply 对齐 request.rs:69-93：返回清零账号字段后的快照副本。
func (id Identity) Apply(mode AuthenticationMode) Identity {
	if mode == CurrentAccount {
		return id
	}
	id.UserID, id.Token, id.T1 = 0, "", ""
	return id
}

// Origin 对齐 request.rs:118-139：端点控制的 origin，不接收 QML 任意 URL。
type Origin string

const (
	OriginDeviceLogout    Origin = "device_logout"
	OriginRelationUser    Origin = "relation_user"
	OriginClimax          Origin = "climax"
	OriginArtistImages    Origin = "artist_images"
	OriginLyrics          Origin = "lyrics"
	OriginEffectsCatalog  Origin = "effects_catalog"
	OriginGateway         Origin = "gateway"
	OriginTracker         Origin = "tracker"
	OriginVerification    Origin = "verification"
	OriginUserService     Origin = "user_service"
	OriginConceptUserInfo Origin = "concept_user_info"
	OriginRegistration    Origin = "registration"
	OriginQrLogin         Origin = "qr_login"
	OriginVip             Origin = "vip"
	OriginLoginRetry      Origin = "login_retry"
	OriginMcloud          Origin = "mcloud"      // = upstream McloudService，契约 §3 命名
	OriginAlbumCover      Origin = "album_cover" // 动态专辑封面 CDN（album_dycover.rs:96-112）
	OriginSumComment      Origin = "sum_comment"
	OriginVideoCollect    Origin = "video_collect"
	// 自 t6a 数据线移植起新增（对齐上游 request.rs:119-130 Origin 枚举）：
	//   WebGateway 与 Gateway 同 host，但走 web 签名（request.rs:569）；
	//   MiniYueku / AudioExtend 是独立 CDN host（request.rs:614/621）。
	OriginWebGateway  Origin = "web_gateway"
	OriginMiniYueku   Origin = "mini_yueku"
	OriginAudioExtend Origin = "audio_extend"
	// OriginListenService 对齐上游 Origin::ListenService：PR300 概念听歌排行
	// (youth_listen_rank/rank_total) 的独立 host（request.rs:610）。
	OriginListenService Origin = "listen_service"
)

// endpointHost 对齐 request.rs:594-617 的完整 origin→host 映射。
func endpointHost(origin Origin, baseURL string) (string, bool) {
	switch origin {
	case OriginLyrics:
		return "https://lyrics.kugou.com", true
	case OriginRelationUser:
		return "https://relationuser.kugou.com", true
	case OriginClimax:
		return "https://expendablekmrcdn.kugou.com", true
	case OriginArtistImages:
		return "https://expendablekmr.kugou.com", true
	case OriginEffectsCatalog:
		return "http://mobilecdngz.kugou.com", true
	case OriginMcloud:
		return "https://mcloudservice.kugou.com", true
	case OriginAlbumCover:
		return "https://kmrcdn.service.kugou.com", true
	case OriginAudioExtend:
		return "https://openapicdn.kugou.com", true
	case OriginMiniYueku:
		return "https://miniyueku.kugou.com", true
	case OriginVideoCollect:
		return "https://collectservice.kugou.com", true
	case OriginListenService:
		return "https://listenservice.kugou.com", true
	case OriginGateway, OriginWebGateway, OriginDeviceLogout, OriginSumComment:
		return baseURL, true
	case OriginTracker:
		return "https://trackercdngz.kugou.com", true
	case OriginVerification:
		return "https://verifyservice.kugou.com", true
	case OriginUserService, OriginRegistration:
		return "https://userservice.kugou.com", true
	case OriginQrLogin:
		return "https://login-user.kugou.com", true
	case OriginVip:
		return "https://kugouvip.kugou.com", true
	case OriginConceptUserInfo:
		return "https://userinfoservice.kugou.com", true
	case OriginLoginRetry:
		return "https://loginserviceretry.kugou.com", true
	default:
		return "", false
	}
}

// Endpoint 对齐 request.rs:103-111。
// host 恒由 Origin 映射决定（上游 client.request 第三形参是 router，不是 host）；
// login.user.kugou.com / usercenter.kugou.com 等是 x-router 值，填 Router。
type Endpoint struct {
	Origin  Origin
	Path    string
	Router  string // x-router 头（网关转发目标），不是 host
	Method  string
	Params  map[string]string
	Body    []byte
	Headers map[string]string
}

// HttpRequest 是装配结果的可检视形态（只暴露非敏感字段的脱敏副本）。
// RequestParameters 含签名 query，仅供测试断言使用，禁止写入日志/ApiError。
type HttpRequest struct {
	Method     string
	Host       string
	Path       string
	Query      url.Values
	Headers    http.Header
	Body       []byte
	Parameters map[string]string
}

// URL 只在测试内部使用，不进入任何错误路径。
// 注意：url.Values.Encode() 会按 key 排序，而实际发送用 buildRawQuery 保序
// （签名串与发送字节一致）。本方法只用于"包含哪些参数"的断言，不能用于
// 断言原始 query 顺序；需验证顺序时直接断言 Query/Parameters 字段。
func (r *HttpRequest) URL() string {
	u := r.Host + r.Path
	if len(r.Query) > 0 {
		u += "?" + r.Query.Encode()
	}
	return u
}

// Client 对齐 request.rs:95-101：http client、超时、baseURL、监听会话。
type Client struct {
	mu        sync.RWMutex
	http      *http.Client
	timeoutMS uint64
	baseURL   string
	proxyPort uint16
	// 可选网络增强（见 doh.go / systemproxy.go）。
	dohEnabled  bool
	dohEndpoint string
	dohResolver *dohResolver
	systemProxy bool
}

// NewClient 对齐 request.rs:283-293：baseURL 默认 https://gateway.kugou.com。
func NewClient() (*Client, error) {
	c := &Client{
		baseURL:   defaultBaseURL,
		timeoutMS: 0,
	}
	if err := c.resetTransport(); err != nil {
		return nil, apierr.New(apierr.KindTransport, "无法初始化 HTTP 传输")
	}
	return c, nil
}

// resetTransport 对齐 request.rs:193-206 的 http_builder：
// 不跟随重定向（防止把签名凭证转发给另一个 host），短空闲池。
func (c *Client) resetTransport() error {
	transport := &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     10 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
	}
	if c.proxyPort != 0 {
		// 只接受本地回环代理；任意上游 URL 一律拒绝（request.rs:299-313）。
		proxyURL, err := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", c.proxyPort))
		if err != nil {
			return err
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	} else if c.systemProxy {
		// 可选：读取系统代理（环境变量优先，其次 Linux gsettings）。读不到就直连，
		// 诚实降级——不猜测、不经由不可信代理。见 systemproxy.go。
		if raw, ok := ReadSystemProxy(); ok {
			if proxyURL, perr := url.Parse(raw); perr == nil && proxyURL.Host != "" {
				transport.Proxy = http.ProxyURL(proxyURL)
			} else {
				transport.Proxy = nil
			}
		} else {
			transport.Proxy = nil
		}
	} else {
		transport.Proxy = nil // 对齐 .no_proxy()
	}
	// 可选 DoH：自定义拨号先经 DoH 解析 A/AAAA 再连 IP，TLS SNI 仍按 URL host。
	// 显式启用 DoH 时不回退系统 DNS（对齐上游「explicit DoH never falls back」）。
	if c.dohEnabled && c.dohResolver != nil {
		transport.DialContext = c.dohResolver.DialContext
	}
	c.http = &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return nil
}

// SetTransportPort 对齐 request.rs:301-313：port==0 拒绝；只设置本地回环代理。
func (c *Client) SetTransportPort(port uint16) bool {
	if port == 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.proxyPort = port
	if err := c.resetTransport(); err != nil {
		return false
	}
	return true
}

// SetTimeoutSeconds 对齐 request.rs:317-324：范围 0..=300，非有限值拒绝。
func (c *Client) SetTimeoutSeconds(seconds float64) bool {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 || seconds > 300 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.timeoutMS = uint64(math.Round(seconds * 1000))
	return true
}

// applyTimeout 对齐 request.rs:326-336：0 表示不设置超时。
func (c *Client) timeoutDuration() time.Duration {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return time.Duration(c.timeoutMS) * time.Millisecond
}

func (c *Client) client() *http.Client {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.http
}

func (c *Client) base() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.baseURL
}

// unixSeconds 对齐 request.rs:950-955。
func unixSeconds() (uint64, *apierr.ApiError) {
	n := uint64(time.Now().Unix())
	return n, nil
}

// validateIdentity 对齐 request.rs:515-521：缺 mid/dfid、账号/token 半吊子、
// 无账号却有 t1 时报错，绝不发半吊子请求。
func validateIdentity(id Identity) *apierr.ApiError {
	if id.MID == "" || id.DFID == "" ||
		(id.UserID == 0) != (id.Token == "") ||
		(id.UserID == 0 && id.T1 != "") {
		return apierr.New(apierr.KindInput, "账号或设备上下文不完整")
	}
	return nil
}

// AssembleRequest 对齐 request.rs:499-659 的纯装配部分，返回可直接检视的
// 请求（供测试逐字段断言）。不含网络，不产生凭证日志。
func (c *Client) AssembleRequest(id Identity, ep Endpoint) (*HttpRequest, *apierr.ApiError) {
	return c.assembleEndpoint(id, ep, false, false)
}

// assembleEndpoint 对齐 request.rs:499-659 的 cloud / clear_defaults 分支。
func (c *Client) assembleEndpoint(id Identity, ep Endpoint, cloud, clearDefaults bool) (*HttpRequest, *apierr.ApiError) {
	if err := validateIdentity(id); err != nil {
		return nil, err
	}
	host, ok := endpointHost(ep.Origin, c.base())
	if !ok {
		return nil, apierr.New(apierr.KindInput, "无效接口 origin")
	}

	timestamp, clockErr := unixSeconds()
	if clockErr != nil {
		return nil, clockErr
	}
	// request.rs:524-533：端点参数覆盖同名默认项。
	defaults := map[string]string{
		"appid":      "3116",
		"clientver":  "11440",
		"clienttime": strconv.FormatUint(timestamp, 10),
		"dfid":       id.DFID,
		"mid":        id.MID,
		"uuid":       "-",
	}
	if cloud && ep.Origin != OriginVideoCollect {
		delete(defaults, "uuid")
	}
	if clearDefaults {
		defaults = map[string]string{}
	}
	if (!cloud || ep.Origin == OriginVideoCollect) && !clearDefaults && id.Token != "" {
		defaults["token"] = id.Token
	}
	if (!cloud || ep.Origin == OriginVideoCollect) && !clearDefaults && id.UserID != 0 {
		defaults["userid"] = strconv.FormatUint(id.UserID, 10)
	}
	for key, value := range ep.Params {
		defaults[key] = value
	}
	if !cloud {
		var signed string
		switch ep.Origin {
		case OriginQrLogin, OriginDeviceLogout, OriginSumComment, OriginWebGateway:
			signed = SignatureWeb(defaults, ep.Body)
		default:
			signed = SignatureAndroid(defaults, ep.Body)
		}
		defaults["signature"] = signed
	}

	query := url.Values{}
	// Registration 有特殊顺序（request.rs:565-589）：dfid,mid,uuid,appid,clientver,
	// clienttime,part,platid,p，其余键，signature 最后。url.Values.Encode 会排序，
	// 因此这里额外保留一份有序键列表供 URL 生成与断言。
	orderedKeys := orderedParameterKeys(defaults, ep.Origin)
	for _, key := range orderedKeys {
		query.Set(key, defaults[key])
	}

	method := ep.Method
	if method == "" {
		method = http.MethodGet
	}
	headers := http.Header{}
	// User-Agent 优先取端点显式指定（request.rs:620-629）。
	ua := defaultUA
	for name, value := range ep.Headers {
		if strings.EqualFold(name, "user-agent") {
			ua = value
		}
	}
	headers.Set("User-Agent", ua)
	headers.Set("dfid", id.DFID)
	headers.Set("mid", id.MID)
	if ct, ok := defaults["clienttime"]; ok {
		headers.Set("clienttime", ct)
	}
	if ep.Router != "" {
		headers.Set("x-router", ep.Router)
	}
	for name, value := range ep.Headers {
		if strings.EqualFold(name, "content-type") || strings.EqualFold(name, "user-agent") {
			continue
		}
		headers.Set(name, value)
	}
	if len(ep.Body) > 0 {
		contentType := "application/json"
		for name, value := range ep.Headers {
			if strings.EqualFold(name, "content-type") {
				contentType = value
			}
		}
		headers.Set("Content-Type", contentType)
	}

	return &HttpRequest{
		Method:     method,
		Host:       host,
		Path:       ep.Path,
		Query:      query,
		Headers:    headers,
		Body:       ep.Body,
		Parameters: defaults,
	}, nil
}

// orderedParameterKeys 对齐 request.rs:564-589 的 query 顺序。
func orderedParameterKeys(params map[string]string, origin Origin) []string {
	if origin == OriginRegistration {
		const order = "dfid,mid,uuid,appid,clientver,clienttime,part,platid,p"
		keys := strings.Split(order, ",")
		var rest []string
		for key := range params {
			if !containsString(keys, key) && key != "signature" {
				rest = append(rest, key)
			}
		}
		sort.Strings(rest)
		keys = append(keys, rest...)
		if _, ok := params["signature"]; ok {
			keys = append(keys, "signature")
		}
		var out []string
		for _, key := range keys {
			if _, ok := params[key]; ok {
				out = append(out, key)
			}
		}
		return out
	}
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func containsString(list []string, needle string) bool {
	for _, item := range list {
		if item == needle {
			return true
		}
	}
	return false
}

// buildRawQuery 按 orderedKeys 生成原始 query 串（签名串必须与发送字节一致）。
func buildRawQuery(keys []string, params map[string]string) string {
	var parts []string
	for _, key := range keys {
		parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(params[key]))
	}
	return strings.Join(parts, "&")
}

// RequestMode 对齐 send_endpoint(cloud, clear_defaults)（request.rs:499-506）：
//   - Cloud：不注入 Android 签名与 uuid，token/userid 不进 query（身份在端点体/信封里）；
//   - ClearDefaults：清空 appid/clientver/clienttime/dfid/mid/uuid 等默认参数，
//     只保留端点自带的 params（是否签名仍由 Cloud 决定）。
//
// 这是端点自身的传输选择，不是调用方可控的"跳过签名"开关：api 层按上游
// 各 request_* 变体（request_cloud/request_comment/request_discovery/
// request_audio_images）固定传入。
type RequestMode struct {
	Cloud         bool
	ClearDefaults bool
}

// 与上游命名对应的四个固定模式（request.rs:239-260/406-415/430-436）。
var (
	ModeCloud         = RequestMode{Cloud: true}
	ModeComment       = RequestMode{Cloud: true, ClearDefaults: true}
	ModeDiscovery     = RequestMode{Cloud: true, ClearDefaults: true}
	ModeClearDefaults = RequestMode{ClearDefaults: true}
)

// RequestCloud 对齐 request_cloud_with_metadata（request.rs:430-436）：
// 云歌单 AES/RSA 协议，身份在信封里，无 Android 签名、无 token/userid query。
func (c *Client) RequestCloud(ctx context.Context, id Identity, ep Endpoint) ([]byte, error) {
	return c.RequestEndpointMode(ctx, id, ep, ModeCloud)
}

// RequestComment 对齐 request_comment（request.rs:239-248）：时间戳自证，
// 无默认参数、无 Android 签名。
func (c *Client) RequestComment(ctx context.Context, id Identity, ep Endpoint) ([]byte, error) {
	return c.RequestEndpointMode(ctx, id, ep, ModeComment)
}

// RequestDiscovery 对齐 request_discovery（request.rs:251-260）：概念卡请求
// 自带固定签名与时间戳，传输不注入任何默认值。
func (c *Client) RequestDiscovery(ctx context.Context, id Identity, ep Endpoint) ([]byte, error) {
	return c.RequestEndpointMode(ctx, id, ep, ModeDiscovery)
}

// RequestClearDefaults 对齐 request_audio_images / request_lyric_search
// （request.rs:383-415）：清空默认身份参数，但保留 Android 参数签名。
func (c *Client) RequestClearDefaults(ctx context.Context, id Identity, ep Endpoint) ([]byte, error) {
	return c.RequestEndpointMode(ctx, id, ep, ModeClearDefaults)
}

// RequestEndpoint 对齐 request.rs:362-371：发请求并返回响应体。
func (c *Client) RequestEndpoint(ctx context.Context, id Identity, ep Endpoint) ([]byte, error) {
	resp, err := c.RequestEndpointWithMetadata(ctx, id, ep)
	if err != nil {
		return nil, err
	}
	return resp.Bytes, nil
}

// HttpResponse 对齐 request.rs:112-116。
type HttpResponse struct {
	Bytes             []byte
	HTTPStatus        uint16
	RequestParameters map[string]string
}

// RequestEndpointMode 发一个指定传输模式的请求并返回响应体。
func (c *Client) RequestEndpointMode(ctx context.Context, id Identity, ep Endpoint, mode RequestMode) ([]byte, error) {
	resp, err := c.RequestEndpointModeWithMetadata(ctx, id, ep, mode)
	if err != nil {
		return nil, err
	}
	return resp.Bytes, nil
}

// RequestEndpointWithMetadata 保留响应状态，对齐 request.rs:374-380。
func (c *Client) RequestEndpointWithMetadata(ctx context.Context, id Identity, ep Endpoint) (*HttpResponse, error) {
	return c.RequestEndpointModeWithMetadata(ctx, id, ep, RequestMode{})
}

// RequestEndpointModeWithMetadata 对齐 send_endpoint 的完整模式（request.rs:499-759）。
func (c *Client) RequestEndpointModeWithMetadata(ctx context.Context, id Identity, ep Endpoint, mode RequestMode) (*HttpResponse, error) {
	req, apiErr := c.assembleEndpoint(id, ep, mode.Cloud, mode.ClearDefaults)
	if apiErr != nil {
		return nil, apiErr
	}
	if req.Host == "" {
		return nil, apierr.New(apierr.KindInput, "无效接口 origin")
	}
	rawQuery := buildRawQuery(orderedParameterKeys(req.Parameters, ep.Origin), req.Parameters)
	fullURL := req.Host + req.Path
	if rawQuery != "" {
		fullURL += "?" + rawQuery
	}
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, fullURL, bytes.NewReader(req.Body))
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "无效接口请求")
	}
	for name, values := range req.Headers {
		for _, value := range values {
			httpReq.Header.Add(name, value)
		}
	}

	// receive 对齐 request.rs:764-917。
	return c.receive(httpReq, req.Parameters)
}

// receive 对齐 request.rs:764-917：16 MiB 上限、retry-after、登录过期、
// 挑战、HTTP 失败，全部转成安全的 apierr.ApiError。
func (c *Client) receive(request *http.Request, parameters map[string]string) (*HttpResponse, error) {
	started := time.Now()
	timeout := c.timeoutDuration()
	if timeout > 0 {
		ctx, cancel := context.WithTimeout(request.Context(), timeout)
		defer cancel()
		request = request.WithContext(ctx)
	}
	diag := func(phase string, status *uint16, bytes int) apierr.RequestDiagnostics {
		return apierr.RequestDiagnostics{
			Phase:         phase,
			ElapsedMS:     uint64(time.Since(started).Milliseconds()),
			HTTPStatus:    status,
			ReceivedBytes: bytes,
		}
	}

	response, err := c.client().Do(request)
	if err != nil {
		return nil, classifyTransportError(err, "网络请求失败", diag("send", nil, 0))
	}
	defer response.Body.Close()
	status := uint16(response.StatusCode)

	if response.ContentLength > maxBodyBytes {
		return nil, apierr.New(apierr.KindLimit, "接口报文过大").
			WithDiagnostics(diag("response_body", &status, 0))
	}
	// 分块读取，逐块检查上限；错误信息不暴露响应内容。
	limited := io.LimitReader(response.Body, maxBodyBytes+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		return nil, classifyTransportError(err, "读取接口报文失败", diag("response_body", &status, len(body)))
	}
	if len(body) > maxBodyBytes {
		return nil, apierr.New(apierr.KindLimit, "接口报文过大").
			WithDiagnostics(diag("response_body", &status, len(body)))
	}

	retryAfter := parseRetryAfter(response.Header.Get("retry-after"))
	event := response.Header.Get("ssa-code")

	// request.rs:894-896：登录过期优先于 HTTP 状态与业务解码。
	if expired := authenticationExpiration(body); expired != nil {
		return nil, expired.WithDiagnostics(diag("response_status", &status, len(body)))
	}
	// request.rs:897-905：挑战优先于 HTTP 失败。
	if challenge := Challenge(event, body); challenge != nil {
		failure := apierr.ChallengeError(*challenge)
		// header 是事件 id，不暗示业务码；只保留响应体里实际出现的 error_code。
		if envelope, parseErr := jsonutil.Parse(body); parseErr == nil {
			if obj, ok := envelope.(map[string]any); ok {
				if code, ok := jsonutil.Signed(obj["error_code"]); ok {
					failure.Code = &code
				}
			}
		}
		return nil, failure.WithDiagnostics(diag("response_status", &status, len(body)))
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		failure := apierr.New(apierr.KindHTTP, "音乐服务 HTTP 请求失败")
		code := int64(status)
		failure.Code = &code
		failure.RetryAfterSeconds = retryAfter
		return nil, failure.WithDiagnostics(diag("response_status", &status, len(body)))
	}

	return &HttpResponse{
		Bytes:             body,
		HTTPStatus:        status,
		RequestParameters: parameters,
	}, nil
}

// authenticationExpiration 对齐 request.rs:920-940：code==20018 或 msg 含「登录已过期」。
func authenticationExpiration(bytes []byte) *apierr.ApiError {
	value, err := jsonutil.Parse(bytes)
	if err != nil {
		return nil
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	code, hasCode := jsonutil.Signed(obj["error_code"])
	message, _ := jsonutil.Text(obj["msg"])
	if !hasCode {
		code = 0
	}
	if apierr.IsLoginExpired(code, message) {
		failure := apierr.New(apierr.KindAuthentication, "账号认证无效，请重新登录")
		if hasCode {
			failure.Code = &code
		}
		return failure
	}
	return nil
}

// parseRetryAfter 对齐 request.rs:860-863：只接受纯数字秒。
func parseRetryAfter(value string) *uint64 {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	n, err := strconv.ParseUint(trimmed, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

// classifyTransportError 对齐 request.rs:140-191：只用类型化分类，不格式化
// 底层错误字符串（可能含签名 URL）。
func classifyTransportError(err error, fallback string, diagnostics apierr.RequestDiagnostics) *apierr.ApiError {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return apierr.TransportTimeout().WithDiagnostics(diagnostics)
	}
	// 读取响应体时的 context deadline 也按 timeout 归类。
	if errors.Is(err, context.DeadlineExceeded) {
		return apierr.TransportTimeout().WithDiagnostics(diagnostics)
	}

	class := apierr.ClassOther
	var urlErr *url.Error
	inner := err
	if errors.As(err, &urlErr) {
		inner = urlErr.Err
	}
	var opErr *net.OpError
	if errors.As(inner, &opErr) {
		// request.rs:173-186 的分类顺序：connect → body → decode → request → redirect → other。
		class = apierr.ClassConnect
		diagnostics.IOKind = strPtr(ioKind(inner))
	} else if errors.Is(inner, io.ErrUnexpectedEOF) || errors.Is(inner, io.EOF) {
		class = apierr.ClassBody
	} else {
		class = apierr.ClassRequest
	}
	return apierr.Transport(class, fallback).WithDiagnostics(diagnostics)
}

// ioKind 对齐 request.rs:150-166：只按类型化 syscall errno 映射 IO 类别，
// 不读取错误文本（文本可能含地址）。
func ioKind(err error) string {
	for _, errno := range connRefusedErrno() {
		if errors.Is(err, errno) {
			return "connection_refused"
		}
	}
	switch {
	case errors.Is(err, syscall.ECONNRESET):
		return "connection_reset"
	case errors.Is(err, syscall.ECONNABORTED):
		return "connection_aborted"
	case errors.Is(err, syscall.ENOTCONN):
		return "not_connected"
	case errors.Is(err, syscall.EPIPE):
		return "broken_pipe"
	case errors.Is(err, os.ErrPermission):
		return "permission_denied"
	default:
		return "other"
	}
}

func strPtr(s string) *string { return &s }

// ---------------- 供其他线复用的小工具 ----------------

// Decode 对齐 request.rs:956-965：先用共享 jsonutil，再做登录过期全局拦截。
func Decode(data []byte, v any) error {
	if expired := authenticationExpiration(data); expired != nil {
		return expired
	}
	return jsonutil.Decode(data, v)
}

// Success 对齐 request.rs:1032-1038（透传 apierr.Success）。
// 显式处理 nil，避免把 (*ApiError)(nil) 装进 error 接口造成非零误判。
func Success(status uint32, code int64) error {
	if failure := apierr.Success(status, code); failure != nil {
		return failure
	}
	return nil
}
