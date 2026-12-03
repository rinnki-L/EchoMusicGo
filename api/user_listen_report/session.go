package user_listen_report

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"probe/apierr"
	"probe/apiutil"
)

// sessionData 对齐 user_listen_report.rs:51-57。
type sessionData struct {
	Cookie     string `json:"cookie"`
	Clienttime uint64 `json:"clienttime"`
	Serverstr  string `json:"serverstr"`
}

// storedSession 对齐 user_listen_report.rs:58-62（内存会话，带过期）。
type storedSession struct {
	data    sessionData
	seed    string
	expires time.Time
}

// sessionCache 是进程内、有界、带 TTL 的会话缓存（对齐 ApiClient.listen_sessions）。
type sessionCache struct {
	mu    sync.Mutex
	items map[string]*storedSession
	max   int
	ttl   time.Duration
}

func newSessionCache(max int, ttl time.Duration) *sessionCache {
	return &sessionCache{items: map[string]*storedSession{}, max: max, ttl: ttl}
}

var listenSessions = newSessionCache(256, 30*time.Minute)

func (c *sessionCache) get(key string) (*storedSession, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, s := range c.items {
		if !s.expires.After(now) {
			delete(c.items, k)
		}
	}
	s, ok := c.items[key]
	return s, ok
}

func (c *sessionCache) put(key string, s *storedSession) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.items[key]; !exists && len(c.items) >= c.max {
		var oldestKey string
		var oldest time.Time
		for k, v := range c.items {
			if oldestKey == "" || v.expires.Before(oldest) {
				oldestKey, oldest = k, v.expires
			}
		}
		if oldestKey != "" {
			delete(c.items, oldestKey)
		}
	}
	c.items[key] = s
}

func (c *sessionCache) remove(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.items, key)
}

func (c *sessionCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = map[string]*storedSession{}
}

// sessionKey 对齐 user_listen_report.rs:245-251：md5(json(uuid,mid,userid,token,device_name))。
func sessionKey(id apiutil.Identity, uuid string) string {
	payload, _ := json.Marshal([]any{uuid, id.MID, id.UserID, id.Token, id.DeviceName})
	return md5Hex(payload)
}

const qrydidSignSalt = "pbKC7zn{4U*ydo2M1Rir"

// doSession 对齐 user_listen_report.rs:97-180：qrydid → /v2/gen 握手并解出会话数据。
func doSession(ctx context.Context, client Client, id apiutil.Identity, uuid string) (*storedSession, *apierr.ApiError) {
	deviceBody, err := json.Marshal(struct {
		Machine string    `json:"machine"`
		Mid     string    `json:"mid"`
		UUID    string    `json:"uuid"`
		Wh      [2]uint16 `json:"wh"`
	}{Machine: id.DeviceName, Mid: id.MID, UUID: uuid, Wh: [2]uint16{1920, 1080}})
	if err != nil {
		return nil, apierr.Encoding()
	}
	t := strconv.FormatInt(time.Now().Unix(), 10)
	sign := md5Hex(append([]byte("_t"+t+"appidand02"+qrydidSignSalt), deviceBody...))
	raw, reqErr := client.RequestCSCC(ctx, "/v3/qrydid", "POST", map[string]string{
		"appid": "and02", "_t": t, "sign": sign,
	}, deviceBody)
	if reqErr != nil {
		return nil, apierr.Coerce(reqErr)
	}
	w, apiErr := envelope(raw)
	if apiErr != nil {
		return nil, apiErr
	}
	var device struct {
		DeviceID string `json:"deviceid"`
	}
	if err := json.Unmarshal(w.Data, &device); err != nil || device.DeviceID == "" {
		return nil, apierr.Decode()
	}

	seed := randomHex()
	portrait, pkErr := apiutil.LitePKCS1Base64([]byte(uuid + "\t" + seed + "\t" +
		strconv.FormatInt(time.Now().UnixMilli(), 10) + "\t" + device.DeviceID))
	if pkErr != nil {
		return nil, apierr.Encoding()
	}
	t2 := strconv.FormatInt(time.Now().Unix(), 10)
	sign2 := md5HexStr("_t" + t2 + "appid3116s" + portrait + appKey)
	raw2, reqErr2 := client.RequestCSCC(ctx, "/v2/gen", "GET", map[string]string{
		"s": portrait, "appid": "3116", "_t": t2, "sign": sign2,
	}, nil)
	if reqErr2 != nil {
		return nil, apierr.Coerce(reqErr2)
	}
	w2, apiErr2 := envelope(raw2)
	if apiErr2 != nil {
		return nil, apiErr2
	}
	var encoded string
	if err := json.Unmarshal(w2.Data, &encoded); err != nil {
		return nil, apierr.Decode()
	}
	encrypted, decErr := base64.StdEncoding.DecodeString(encoded)
	if decErr != nil {
		return nil, apierr.Decode()
	}
	plain, aesErr := apiutil.Aes256Decrypt(encrypted, []byte(seed), []byte(uuid[:16]))
	if aesErr != nil {
		return nil, apierr.Decode()
	}
	var data sessionData
	if err := json.Unmarshal(plain, &data); err != nil {
		return nil, apierr.Decode()
	}
	if data.Cookie == "" || data.Serverstr == "" {
		return nil, apierr.Decode()
	}
	return &storedSession{data: data, seed: seed, expires: time.Now().Add(listenSessions.ttl)}, nil
}
