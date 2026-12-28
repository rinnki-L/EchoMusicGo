package services

// 设置与数据备份/恢复：导出/导入「偏好 + 本地缓存（搜索历史、播放现场）」。
//
// 纪律：
//   - 默认不含凭证（credentials.json 与 device 都不导出），与「错误/日志不写凭证」
//     一致；备份文件即使泄露也没有令牌。
//   - 可选加密：口令经 SHA-256(口令‖salt) 派生 32 字节密钥，AES-256-CBC + 随机 IV。
//     说明：这是「可携带的软加密」，不是对抗强攻击者的密码学保险箱。
//   - 校验版本：信封 format/version 不符直接拒绝，绝不猜测旧格式。
//   - 失败回滚：导入先快照三个数据集，任一写入失败即按快照恢复，避免半写坏档。

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"probe/apierr"
	"probe/apiutil"
	"probe/store"
)

// 备份格式标识与版本。
const (
	backupFormat  = "echo-music-go-backup"
	backupVersion = 1
)

// backupImportByteLimit 是导入信封的最大字节数：插件原始文件上限 512 MiB，
// JSON+base64 膨胀后约 683 MiB，留出偏好/播放现场余量后取 768 MiB。
// 变量仅为测试可注入小上限；生产构建不改。
var backupImportByteLimit int64 = 768 << 20

// backupPayload 是真正要备份的数据（不含任何凭证）。
type backupPayload struct {
	CreatedAtUnix int64                `json:"created_at_unix"`
	Preferences   store.Preferences    `json:"preferences"`
	SearchHistory []string             `json:"search_history"`
	PlaybackState *store.PlaybackState `json:"playback_state,omitempty"`
	// Plugins 是插件根目录（各插件包 + state.json）的快照，仅在配置了插件根时填充。
	Plugins *pluginsBackup `json:"plugins,omitempty"`
}

// backupEnvelope 是落盘外层：明文时 Data 直接是 payload JSON；加密时 Data 是密文。
type backupEnvelope struct {
	Format    string `json:"format"`
	Version   int    `json:"version"`
	Encrypted bool   `json:"encrypted"`
	Salt      string `json:"salt,omitempty"`
	IV        string `json:"iv,omitempty"`
	Data      []byte `json:"data"`
}

// BackupService 导出/导入本地设置与缓存。
type BackupService struct {
	st           *store.Store
	now          func() time.Time
	pluginRoot   string
	pluginReload func() error
}

// NewBackup 构造备份服务。
func NewBackup(st *store.Store) *BackupService {
	return &BackupService{st: st, now: time.Now}
}

// SetClock 注入时钟（测试用）。
func (s *BackupService) SetClock(now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	s.now = now
}

// SetPluginRoot 设置插件根目录：设置后备份会包含插件目录 + state，恢复时原子
// 替换该目录。传空串则备份不含插件。
func (s *BackupService) SetPluginRoot(root string) {
	s.pluginRoot = root
}

// SetPluginReload 设置插件恢复后的重载回调（生产接 plugin.Manager.Reload）。
// 恢复替换插件根目录后调用，避免内存里的旧插件表继续对外服务。
func (s *BackupService) SetPluginReload(reload func() error) {
	s.pluginReload = reload
}

// Export 生成备份字节。passphrase 非空则加密。
func (s *BackupService) Export(passphrase string) ([]byte, error) {
	if s == nil || s.st == nil {
		return nil, fmt.Errorf("services: 缺少存储")
	}
	prefs, err := store.LoadPreferences(s.st)
	if err != nil {
		return nil, err
	}
	history, err := store.LoadSearchHistory(s.st)
	if err != nil {
		return nil, err
	}
	payload := backupPayload{
		CreatedAtUnix: s.now().Unix(),
		Preferences:   prefs,
		SearchHistory: history,
	}
	if state, found, serr := store.LoadPlaybackState(s.st); serr == nil && found {
		payload.PlaybackState = &state
	}
	if s.pluginRoot != "" {
		plugins, perr := capturePlugins(s.pluginRoot)
		if perr != nil {
			return nil, perr
		}
		payload.Plugins = plugins
	}
	payloadBytes, merr := json.Marshal(payload)
	if merr != nil {
		return nil, apierr.Encoding()
	}
	env := backupEnvelope{Format: backupFormat, Version: backupVersion, Data: payloadBytes}
	if passphrase != "" {
		encrypted, salt, iv, cerr := encryptBackup(payloadBytes, passphrase)
		if cerr != nil {
			return nil, cerr
		}
		env.Encrypted = true
		env.Salt = salt
		env.IV = iv
		env.Data = encrypted
	}
	out, merr := json.Marshal(env)
	if merr != nil {
		return nil, apierr.Encoding()
	}
	return out, nil
}

// Import 解析并应用备份。passphrase 仅在加密备份时需要。
func (s *BackupService) Import(data []byte, passphrase string) error {
	if s == nil || s.st == nil {
		return fmt.Errorf("services: 缺少存储")
	}
	if int64(len(data)) > backupImportByteLimit {
		return apierr.New(apierr.KindInput, "备份文件过大")
	}
	var env backupEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return apierr.New(apierr.KindInput, "备份文件格式无效")
	}
	if env.Format != backupFormat {
		return apierr.New(apierr.KindInput, "不是本应用的备份文件")
	}
	if env.Version != backupVersion {
		return apierr.New(apierr.KindInput, "备份版本不支持")
	}
	payloadBytes := env.Data
	if env.Encrypted {
		decrypted, derr := decryptBackup(env.Data, env.Salt, env.IV, passphrase)
		if derr != nil {
			return derr
		}
		payloadBytes = decrypted
	}
	var payload backupPayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return apierr.New(apierr.KindInput, "备份内容无法解析")
	}
	return s.apply(payload)
}

// apply 写入三类数据；任一失败按快照回滚。
func (s *BackupService) apply(payload backupPayload) error {
	oldPrefs, oldPrefsFound, err := readRaw(s.st, store.PreferencesFile)
	if err != nil {
		return err
	}
	oldHistory, oldHistoryFound, err := readRaw(s.st, store.HistoryFile)
	if err != nil {
		return err
	}
	oldPlayback, oldPlaybackFound, err := readRaw(s.st, store.PlaybackStateFile)
	if err != nil {
		return err
	}
	rollback := func() {
		restoreRaw(s.st, store.PreferencesFile, oldPrefs, oldPrefsFound)
		restoreRaw(s.st, store.HistoryFile, oldHistory, oldHistoryFound)
		restoreRaw(s.st, store.PlaybackStateFile, oldPlayback, oldPlaybackFound)
	}

	if err := s.st.UpdatePreferences(func(p *store.Preferences) error {
		*p = payload.Preferences
		return nil
	}); err != nil {
		rollback()
		return err
	}
	if err := s.st.Write(store.HistoryFile, store.SearchHistory{Terms: sanitizeHistory(payload.SearchHistory)}, false); err != nil {
		rollback()
		return err
	}
	if payload.PlaybackState != nil {
		if err := store.SavePlaybackState(s.st, *payload.PlaybackState); err != nil {
			rollback()
			return err
		}
	}
	// 插件恢复：临时目录 + journal 原子替换插件根；失败则连同设置一起回滚。
	if payload.Plugins != nil {
		if err := restorePlugins(s.pluginRoot, payload.Plugins.Files); err != nil {
			rollback()
			return err
		}
		// 插件目录已被整体替换，让插件管理器按新目录重建内存表。
		if s.pluginReload != nil {
			if err := s.pluginReload(); err != nil {
				rollback()
				return err
			}
		}
	}
	return nil
}

// readRaw 读出数据集的原始 JSON 字节（用于回滚）。
func readRaw(st *store.Store, name string) (json.RawMessage, bool, error) {
	var raw json.RawMessage
	found, err := st.Read(name, &raw)
	if err != nil {
		return nil, false, err
	}
	return raw, found, nil
}

func restoreRaw(st *store.Store, name string, raw json.RawMessage, found bool) {
	if !found {
		_ = st.Remove(name)
		return
	}
	_ = st.Write(name, raw, false)
}

func sanitizeHistory(terms []string) []string {
	out := make([]string, 0, len(terms))
	seen := map[string]struct{}{}
	for _, term := range terms {
		if term == "" {
			continue
		}
		if _, dup := seen[term]; dup {
			continue
		}
		seen[term] = struct{}{}
		out = append(out, term)
		if len(out) >= store.SearchHistoryLimit {
			break
		}
	}
	return out
}

func encryptBackup(plain []byte, passphrase string) (data []byte, saltHex, ivHex string, err error) {
	salt := make([]byte, 16)
	if _, rerr := rand.Read(salt); rerr != nil {
		return nil, "", "", apierr.Encoding()
	}
	iv := make([]byte, 16)
	if _, rerr := rand.Read(iv); rerr != nil {
		return nil, "", "", apierr.Encoding()
	}
	key := deriveBackupKey(passphrase, salt)
	cipher, cerr := apiutil.Aes256Encrypt(plain, key, iv)
	if cerr != nil {
		return nil, "", "", apierr.Encoding()
	}
	return cipher, hex.EncodeToString(salt), hex.EncodeToString(iv), nil
}

func decryptBackup(data []byte, saltHex, ivHex, passphrase string) ([]byte, error) {
	if passphrase == "" {
		return nil, apierr.New(apierr.KindInput, "备份已加密，需要口令")
	}
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return nil, apierr.New(apierr.KindInput, "备份加密参数无效")
	}
	iv, err := hex.DecodeString(ivHex)
	if err != nil || len(iv) != 16 {
		return nil, apierr.New(apierr.KindInput, "备份加密参数无效")
	}
	key := deriveBackupKey(passphrase, salt)
	plain, derr := apiutil.Aes256Decrypt(data, key, iv)
	if derr != nil {
		return nil, apierr.New(apierr.KindInput, "备份口令错误或文件损坏")
	}
	return plain, nil
}

func deriveBackupKey(passphrase string, salt []byte) []byte {
	h := sha256.New()
	h.Write([]byte(passphrase))
	h.Write(salt)
	return h.Sum(nil)
}
