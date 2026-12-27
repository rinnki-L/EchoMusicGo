package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// 插件目录与状态文件名。
const (
	manifestFileName = "plugin.json"
	stateFileName    = "state.json"
)

// 安装大小上限：总字节与单文件字节，防止把巨大/恶意目录灌进配置目录。
const (
	maxPluginBytes     = 10 << 20 // 10 MiB
	maxPluginFileBytes = 5 << 20  // 5 MiB
	maxPluginFiles     = 512
)

// ErrNotFound 表示没有该 id 的插件。
var ErrNotFound = errors.New("plugin: 未找到插件")

// ErrAlreadyInstalled 表示同 id 插件已存在。
var ErrAlreadyInstalled = errors.New("plugin: 插件已安装")

// AuthRequiredError 表示启用插件前还有未授权的权限。
type AuthRequiredError struct {
	ID      string
	Missing []string
}

func (e *AuthRequiredError) Error() string {
	return fmt.Sprintf("plugin: 插件 %s 尚有未授权权限：%s", e.ID, strings.Join(e.Missing, ", "))
}

// Entry 是一个已安装插件的运行态：清单（磁盘 plugin.json 的解析结果）+ 启停 +
// 授权 + 声明式设置值。Manifest 是唯一事实源，改了 plugin.json 重开即生效。
type Entry struct {
	Manifest    Manifest
	Dir         string
	Enabled     bool
	Granted     map[string]bool
	Settings    map[string]bool
	InstalledAt time.Time
}

// Active 报告插件的扩展点与动作是否应当生效：已启用且所有声明的权限都已授权。
func (e Entry) Active() bool {
	if !e.Enabled {
		return false
	}
	return len(e.MissingPermissions()) == 0
}

// MissingPermissions 返回已声明但尚未授权的权限（按 manifest 顺序）。
func (e Entry) MissingPermissions() []string {
	var out []string
	for _, p := range e.Manifest.Permissions {
		if !e.Granted[p] {
			out = append(out, p)
		}
	}
	return out
}

// SettingValue 返回某个声明式设置的当前值（未显式设置时回落到默认值）。
func (e Entry) SettingValue(id string) (value, ok bool) {
	for _, s := range e.Manifest.Settings {
		if s.ID == id {
			if v, set := e.Settings[id]; set {
				return v, true
			}
			return s.Default, true
		}
	}
	return false, false
}

// Manager 管理一个插件根目录。并发安全；状态持久化到 <root>/state.json，
// 插件清单以各子目录的 plugin.json 为准。
type Manager struct {
	root    string
	mu      sync.Mutex
	entries map[string]*Entry
}

// persistedState 是 state.json 的结构。
type persistedState struct {
	Schema  int              `json:"schema"`
	Plugins []persistedEntry `json:"plugins"`
}

type persistedEntry struct {
	ID          string          `json:"id"`
	Enabled     bool            `json:"enabled"`
	Granted     []string        `json:"granted,omitempty"`
	Settings    map[string]bool `json:"settings,omitempty"`
	InstalledAt time.Time       `json:"installed_at,omitempty"`
}

// OpenManager 打开（必要时创建）插件根目录，扫描已安装插件并载入状态。
func OpenManager(root string) (*Manager, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("plugin: 插件目录不能为空")
	}
	root = filepath.Clean(root)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("plugin: 无法创建插件目录: %w", err)
	}
	m := &Manager{root: root, entries: make(map[string]*Entry)}
	if err := m.reload(); err != nil {
		return nil, err
	}
	return m, nil
}

// Root 返回插件根目录。
func (m *Manager) Root() string { return m.root }

// reload 扫描磁盘重建内存表：读 state.json + 各子目录的 plugin.json。
func (m *Manager) reload() error {
	state, err := m.readState()
	if err != nil {
		return err
	}
	persisted := make(map[string]persistedEntry, len(state.Plugins))
	for _, p := range state.Plugins {
		persisted[p.ID] = p
	}

	dirs, err := os.ReadDir(m.root)
	if err != nil {
		return fmt.Errorf("plugin: 读取插件目录失败: %w", err)
	}
	entries := make(map[string]*Entry)
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(m.root, d.Name())
		manifest, err := readManifest(dir)
		if err != nil {
			// 单个插件清单损坏不影响其他插件：跳过并继续。
			continue
		}
		if manifest.ID != d.Name() {
			// 目录名必须等于 id，否则视为脏数据跳过。
			continue
		}
		e := &Entry{
			Manifest: manifest,
			Dir:      dir,
			Granted:  map[string]bool{},
			Settings: map[string]bool{},
		}
		if pe, ok := persisted[manifest.ID]; ok {
			e.Enabled = pe.Enabled
			for _, g := range pe.Granted {
				e.Granted[g] = true
			}
			for k, v := range pe.Settings {
				e.Settings[k] = v
			}
			e.InstalledAt = pe.InstalledAt
		}
		// 只保留仍被声明为合法权限的授权（manifest 变更后旧授权自动失效）。
		for p := range e.Granted {
			if _, ok := LookupPermission(p); !ok {
				delete(e.Granted, p)
			}
		}
		// 若启用但权限被撤/丢失，自动降级为停用，避免半授权运行。
		if e.Enabled && len(e.MissingPermissions()) > 0 {
			e.Enabled = false
		}
		entries[manifest.ID] = e
	}
	m.entries = entries
	return m.persistLocked()
}

// readState 读取 state.json；不存在时返回空状态。
func (m *Manager) readState() (persistedState, error) {
	var st persistedState
	path := filepath.Join(m.root, stateFileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, fmt.Errorf("plugin: 读取状态失败: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return st, nil
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return st, fmt.Errorf("plugin: 状态文件损坏: %w", err)
	}
	return st, nil
}

// persistLocked 原子写 state.json（调用方持锁）。
func (m *Manager) persistLocked() error {
	st := persistedState{Schema: SchemaVersion}
	ids := make([]string, 0, len(m.entries))
	for id := range m.entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		e := m.entries[id]
		granted := make([]string, 0, len(e.Granted))
		for p, ok := range e.Granted {
			if ok {
				granted = append(granted, p)
			}
		}
		sort.Strings(granted)
		st.Plugins = append(st.Plugins, persistedEntry{
			ID:          e.Manifest.ID,
			Enabled:     e.Enabled,
			Granted:     granted,
			Settings:    e.Settings,
			InstalledAt: e.InstalledAt,
		})
	}
	data, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("plugin: 编码状态失败: %w", err)
	}
	tmp, err := os.CreateTemp(m.root, "."+stateFileName+"-*.tmp")
	if err != nil {
		return fmt.Errorf("plugin: 创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("plugin: 写状态失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("plugin: 写状态失败: %w", err)
	}
	if err := os.Rename(tmpName, filepath.Join(m.root, stateFileName)); err != nil {
		return fmt.Errorf("plugin: 提交状态失败: %w", err)
	}
	return nil
}

// List 返回全部已安装插件（按名称、id 排序的副本）。
func (m *Manager) List() []Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Entry, 0, len(m.entries))
	for _, e := range m.entries {
		out = append(out, cloneEntry(e))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Manifest.Name != out[j].Manifest.Name {
			return out[i].Manifest.Name < out[j].Manifest.Name
		}
		return out[i].Manifest.ID < out[j].Manifest.ID
	})
	return out
}

// Get 返回单个插件的副本。
func (m *Manager) Get(id string) (Entry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return Entry{}, false
	}
	return cloneEntry(e), true
}

// InstallDir 从本地目录安装插件：读该目录的 plugin.json → 校验 → 复制到
// <root>/<id>。安装后默认停用、未授权，需用户授权后再启用。
func (m *Manager) InstallDir(srcDir string) (Entry, error) {
	srcDir = filepath.Clean(srcDir)
	info, err := os.Stat(srcDir)
	if err != nil {
		return Entry{}, fmt.Errorf("plugin: 无法访问安装目录: %w", err)
	}
	if !info.IsDir() {
		return Entry{}, errors.New("plugin: 安装源不是目录")
	}
	manifest, err := readManifest(srcDir)
	if err != nil {
		return Entry{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.entries[manifest.ID]; exists {
		return Entry{}, ErrAlreadyInstalled
	}
	dest := filepath.Join(m.root, manifest.ID)
	if _, err := os.Stat(dest); err == nil {
		return Entry{}, fmt.Errorf("plugin: 目标目录已存在: %s", manifest.ID)
	}
	if err := copyPluginTree(srcDir, dest); err != nil {
		_ = os.RemoveAll(dest)
		return Entry{}, err
	}

	e := &Entry{
		Manifest:    manifest,
		Dir:         dest,
		Enabled:     false,
		Granted:     map[string]bool{},
		Settings:    map[string]bool{},
		InstalledAt: time.Now(),
	}
	m.entries[manifest.ID] = e
	if err := m.persistLocked(); err != nil {
		delete(m.entries, manifest.ID)
		_ = os.RemoveAll(dest)
		return Entry{}, err
	}
	return cloneEntry(e), nil
}

// Uninstall 卸载插件：删除其目录并清除状态。
func (m *Manager) Uninstall(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return ErrNotFound
	}
	if !isSubdir(m.root, e.Dir) {
		return fmt.Errorf("plugin: 目录越界，拒绝删除: %s", e.Dir)
	}
	if err := os.RemoveAll(e.Dir); err != nil {
		return fmt.Errorf("plugin: 删除插件目录失败: %w", err)
	}
	delete(m.entries, id)
	return m.persistLocked()
}

// SetEnabled 启用/停用插件。启用前要求全部权限已授权，否则返回 *AuthRequiredError。
func (m *Manager) SetEnabled(id string, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return ErrNotFound
	}
	if enabled {
		if missing := e.MissingPermissions(); len(missing) > 0 {
			return &AuthRequiredError{ID: id, Missing: missing}
		}
	}
	e.Enabled = enabled
	return m.persistLocked()
}

// SetPermissions 覆盖某插件的授权集合（只接受该插件声明过的权限）。撤销后若
// 已不满足启用条件，则自动停用。
func (m *Manager) SetPermissions(id string, granted []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return ErrNotFound
	}
	declared := map[string]bool{}
	for _, p := range e.Manifest.Permissions {
		declared[p] = true
	}
	next := map[string]bool{}
	for _, p := range granted {
		if !declared[p] {
			return fmt.Errorf("plugin: 权限 %q 未被插件声明", p)
		}
		next[p] = true
	}
	e.Granted = next
	if e.Enabled && len(e.MissingPermissions()) > 0 {
		e.Enabled = false
	}
	return m.persistLocked()
}

// SetSetting 更新一个声明式设置值。
func (m *Manager) SetSetting(id, key string, value bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return ErrNotFound
	}
	found := false
	for _, s := range e.Manifest.Settings {
		if s.ID == key {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("plugin: 未声明的设置项 %q", key)
	}
	if e.Settings == nil {
		e.Settings = map[string]bool{}
	}
	e.Settings[key] = value
	return m.persistLocked()
}

// ActiveEntries 返回已启用且已完整授权的插件副本（扩展点只能来自这些插件）。
func (m *Manager) ActiveEntries() []Entry {
	all := m.List()
	out := make([]Entry, 0, len(all))
	for _, e := range all {
		if e.Active() {
			out = append(out, e)
		}
	}
	return out
}

// ---- 复制与校验辅助 ----

// readManifest 读取并校验目录里的 plugin.json。
func readManifest(dir string) (Manifest, error) {
	var m Manifest
	path := filepath.Join(dir, manifestFileName)
	fi, err := os.Lstat(path)
	if err != nil {
		return m, fmt.Errorf("plugin: 缺少 %s: %w", manifestFileName, err)
	}
	if fi.Mode()&fs.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return m, fmt.Errorf("plugin: %s 必须是普通文件", manifestFileName)
	}
	if fi.Size() > maxPluginFileBytes {
		return m, fmt.Errorf("plugin: %s 过大", manifestFileName)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return m, fmt.Errorf("plugin: 读取 %s 失败: %w", manifestFileName, err)
	}
	if err := decodeManifest(data, &m); err != nil {
		return m, fmt.Errorf("plugin: 解析 %s 失败: %w", manifestFileName, err)
	}
	if err := m.Validate(); err != nil {
		return m, err
	}
	return m, nil
}

// decodeManifest 严格解码清单：未知字段直接拒绝。这样作者写下 "render"/"qml"
// 等本仓库不支持的渲染字段时会在安装/加载时看到明确错误，而不是被静默忽略。
func decodeManifest(data []byte, m *Manifest) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(m); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("清单只能包含一个 JSON 对象")
		}
		return err
	}
	return nil
}

// copyPluginTree 把 srcDir 复制到 dest，跳过符号链接，限制总大小与文件数。
func copyPluginTree(srcDir, dest string) error {
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return fmt.Errorf("plugin: 创建目标目录失败: %w", err)
	}
	var total int64
	var count int
	return filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("plugin: 安装源含越界路径 %q", rel)
		}
		target := filepath.Join(dest, rel)
		if d.Type()&fs.ModeSymlink != 0 {
			// 不跟随符号链接：既防越界读，也防写出配置目录。
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		count++
		if count > maxPluginFiles {
			return fmt.Errorf("plugin: 文件数超过上限 %d", maxPluginFiles)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxPluginFileBytes {
			return fmt.Errorf("plugin: 文件 %q 超过单文件上限", rel)
		}
		total += info.Size()
		if total > maxPluginBytes {
			return fmt.Errorf("plugin: 插件总大小超过上限 %d 字节", maxPluginBytes)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// isSubdir 报告 child 是否位于 root 之内（用于卸载前的越界保护）。
func isSubdir(root, child string) bool {
	rel, err := filepath.Rel(root, child)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}

// cloneEntry 深拷贝 Entry，避免调用方改动内部 map。
func cloneEntry(e *Entry) Entry {
	out := *e
	out.Granted = make(map[string]bool, len(e.Granted))
	for k, v := range e.Granted {
		out.Granted[k] = v
	}
	out.Settings = make(map[string]bool, len(e.Settings))
	for k, v := range e.Settings {
		out.Settings[k] = v
	}
	return out
}
