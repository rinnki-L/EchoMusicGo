// Package store 是本地持久化层，按数据形态分两套：
//
//   - JSON（本文件 + preferences.go）：设备身份、账号凭证、音量/音质/主题、
//     搜索历史。目录 0700，凭证 0600，其余 0644；写入走"同目录临时文件 +
//     rename"，避免半截文件；文件名白名单校验，防止调用方把路径拼进目录。
//   - SQLite（library.go / library_schema.go）：歌曲、歌单、曲目索引、播放
//     历史等需要按歌单/时间查询、分页、去重的数据（modernc.org/sqlite，纯 Go）。
//
// 决策依据：docs/architecture/06-delivery-plan.md §1.5。
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// 固定数据集名。新增数据集时在此登记，避免散落的字符串。
const (
	DeviceFile      = "device"
	CredentialsFile = "credentials"
	HistoryFile     = "search_history"
)

// Store 绑定一个存储目录；零值不可用，必须用 Open。
//
// prefsMu 只串行化「偏好读 → 改 → 写」整段（UpdatePreferences / SavePreferences），
// 让并发调用不会各读旧值再整份覆盖回去。Read/Write 本身不加锁：单次读取靠
// rename 原子性拿到旧文件或新文件，不读半截。
type Store struct {
	dir     string
	prefsMu sync.Mutex
	// writeObserver 在每次进入 Write 时回调数据集名（诊断/测试用）。
	writeObserver func(name string)
}

// DefaultDir 返回应用默认存储目录（$XDG_CONFIG_HOME/echo-music-go 或
// os.UserConfigDir 对应位置）。
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("store: 无法确定配置目录: %w", err)
	}
	return filepath.Join(base, "echo-music-go"), nil
}

// Open 打开（必要时创建）存储目录，权限 0700。
func Open(dir string) (*Store, error) {
	if dir == "" {
		var err error
		if dir, err = DefaultDir(); err != nil {
			return nil, err
		}
	}
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("store: 无法创建目录: %w", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("store: 无法访问目录: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("store: 存储路径不是目录")
	}
	return &Store{dir: dir}, nil
}

// Dir 返回存储目录（只读用途）。
func (s *Store) Dir() string { return s.dir }

// ObserveWrites 挂一个写入观察钩子：每次进入 Write 时以数据集名回调一次，
// 内容未变而被 Write 跳过时同样算一次（因为调用方仍发起了一次写请求）。
// 只供诊断与测试；nil 清除。钩子不在实例锁内，实现不要回调本 Store。
func (s *Store) ObserveWrites(fn func(name string)) {
	if s == nil {
		return
	}
	s.writeObserver = fn
}

// Read 读取一个数据集；文件不存在时返回 found=false, err=nil。
// 已存在但内容损坏时返回错误，调用方自行决定是否重置——绝不静默覆盖。
func (s *Store) Read(name string, v any) (found bool, err error) {
	path, err := s.path(name)
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: 读取 %s 失败: %w", name, err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return false, fmt.Errorf("store: %s 内容为空", name)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return false, fmt.Errorf("store: %s 不是有效 JSON: %w", name, err)
	}
	return true, nil
}

// Write 原子写入一个数据集。private=true 时文件权限 0600（凭证），否则 0644。
func (s *Store) Write(name string, v any, private bool) error {
	if s.writeObserver != nil {
		s.writeObserver(name)
	}
	path, err := s.path(name)
	if err != nil {
		return err
	}
	// 紧凑编码：存档是机器读的，不需要缩进；1000 首的播放现场 JSON 因此约小 30%。
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("store: 编码 %s 失败: %w", name, err)
	}
	mode := os.FileMode(0o644)
	if private {
		mode = 0o600
	}

	// 内容未变则跳过整轮原子写（临时文件 + fsync + rename）：定时保存同一份
	// 内容（如暂停时的播放现场）时最省。权限也要一致才跳过，避免历史版本留下
	// 的错误权限被一直保留。
	if existing, rerr := os.ReadFile(path); rerr == nil && bytes.Equal(existing, data) {
		if info, serr := os.Stat(path); serr == nil && info.Mode().Perm() == mode {
			return nil
		}
	}

	// CreateTemp 固定 0600；需要更宽权限时再显式 Chmod，避免先宽后窄的窗口。
	tmp, err := os.CreateTemp(s.dir, "."+name+"-*.tmp")
	if err != nil {
		return fmt.Errorf("store: 创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("store: 写入 %s 失败: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("store: 同步 %s 失败: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("store: 关闭 %s 失败: %w", name, err)
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("store: 设置 %s 权限失败: %w", name, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		// Windows 的 rename 不覆盖已存在文件；其他平台失败就保留原文件不动。
		if runtime.GOOS == "windows" {
			if removeErr := os.Remove(path); removeErr == nil || errors.Is(removeErr, os.ErrNotExist) {
				if retryErr := os.Rename(tmpName, path); retryErr == nil {
					return nil
				}
			}
		}
		os.Remove(tmpName)
		return fmt.Errorf("store: 替换 %s 失败: %w", name, err)
	}
	return nil
}

// Remove 删除一个数据集；不存在视为成功。
func (s *Store) Remove(name string) error {
	path, err := s.path(name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("store: 删除 %s 失败: %w", name, err)
	}
	return nil
}

// path 校验数据集名并拼接文件路径。
// 只允许小写字母/数字/下划线/连字符，强制 .json 后缀，杜绝路径穿越。
func (s *Store) path(name string) (string, error) {
	if name == "" || len(name) > 64 {
		return "", errors.New("store: 数据集名无效")
	}
	// 首字符必须是字母或数字：避免生成隐藏文件（.x.json）或以 - 开头的怪名。
	if !(name[0] >= 'a' && name[0] <= 'z') && !(name[0] >= '0' && name[0] <= '9') {
		return "", fmt.Errorf("store: 数据集名 %q 首字符非法", name)
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return "", fmt.Errorf("store: 数据集名 %q 含非法字符", name)
	}
	return filepath.Join(s.dir, name+".json"), nil
}
