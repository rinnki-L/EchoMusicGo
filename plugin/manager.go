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
	"strconv"
	"strings"
	"sync"
	"time"
)

// 插件目录与状态文件名。
const (
	manifestFileName = "plugin.json"
	stateFileName    = "state.json"
	stagingPrefix    = ".install-"
	// updateBackupPrefix 是 UpdateDir 原子替换时的旧目录备份前缀。
	updateBackupPrefix = ".update-"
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

// Active 报告插件的扩展点与动作是否应当生效：已启用、平台兼容且所有声明的
// 权限都已授权。
func (e Entry) Active() bool {
	if !e.Enabled || !e.Manifest.SupportsCurrentPlatform() {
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

// HasPermission 报告插件是否有效持有权限 p：只有当前清单声明且授权集合包含时
// 才成立。清单删掉权限后，持久化状态里的旧授权不能继续放行动作或数据访问。
func (e Entry) HasPermission(p string) bool {
	if !e.Granted[p] {
		return false
	}
	for _, declared := range e.Manifest.Permissions {
		if declared == p {
			return true
		}
	}
	return false
}

// retainDeclaredPermissions 从授权集合里删除当前清单未声明的权限（原地修改）。
// 清单是唯一事实源：更新或重载后，旧清单留下的授权立即失效。
func retainDeclaredPermissions(granted map[string]bool, manifest Manifest) {
	declared := make(map[string]bool, len(manifest.Permissions))
	for _, p := range manifest.Permissions {
		declared[p] = true
	}
	for p := range granted {
		if !declared[p] {
			delete(granted, p)
		}
	}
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
	root       string
	mu         sync.Mutex
	entries    map[string]*Entry
	dataStores map[string]*DataStore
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
	m := &Manager{
		root:       root,
		entries:    make(map[string]*Entry),
		dataStores: make(map[string]*DataStore),
	}
	m.cleanupStaging()
	if err := m.reload(); err != nil {
		return nil, err
	}
	return m, nil
}

// cleanupStaging 清理上次崩溃遗留的安装暂存目录与更新备份（best effort）。
// 更新备份只在「旧目录已移走、新目录尚未发布」的窗口存在：目标插件目录
// 缺失时把它恢复回去，否则说明发布已完成，备份可直接删除。
func (m *Manager) cleanupStaging() {
	dirs, err := os.ReadDir(m.root)
	if err != nil {
		return
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		path := filepath.Join(m.root, d.Name())
		switch {
		case strings.HasPrefix(d.Name(), stagingPrefix):
			_ = os.RemoveAll(path)
		case strings.HasPrefix(d.Name(), updateBackupPrefix):
			m.recoverUpdateBackup(path)
		}
	}
}

// recoverUpdateBackup 处理 UpdateDir 中断留下的旧插件备份。
func (m *Manager) recoverUpdateBackup(path string) {
	manifest, err := readManifest(path)
	if err != nil || strings.TrimSpace(manifest.ID) == "" {
		_ = os.RemoveAll(path)
		return
	}
	dest := filepath.Join(m.root, manifest.ID)
	if !isSubdir(m.root, dest) {
		return
	}
	if _, err := os.Stat(dest); err == nil {
		_ = os.RemoveAll(path) // 新目录已发布，旧备份过期
		return
	}
	if err := os.Rename(path, dest); err != nil {
		// 恢复失败时保留备份，下次启动再试。
		return
	}
}

// Root 返回插件根目录。
func (m *Manager) Root() string { return m.root }

// Reload 按当前磁盘内容重建内存表（插件恢复/外部替换目录后调用）。会重新
// 读取 state.json 与各插件清单，并丢弃已缓存的私有数据存储，避免旧值残留。
func (m *Manager) Reload() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupStaging()
	m.dataStores = make(map[string]*DataStore)
	return m.reload()
}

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
		// 按当前清单重建授权集合：清单删掉的权限不再保留授权（旧授权自动失效）。
		retainDeclaredPermissions(e.Granted, manifest)
		// 平台不兼容（例如配置目录从别的系统拷来）时禁止启用。
		if !manifest.SupportsCurrentPlatform() {
			e.Enabled = false
		}
		// 若启用但权限被撤/丢失，自动降级为停用，避免半授权运行。
		if e.Enabled && len(e.MissingPermissions()) > 0 {
			e.Enabled = false
		}
		entries[manifest.ID] = e
	}
	m.entries = entries
	// 依赖可能在磁盘上被手工删除/升级：重载时统一关闭不再成立的启用状态。
	m.normalizeEnabledLocked()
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
//
// 安装前会做依赖预检：必需依赖必须已安装且版本匹配，不能与已安装插件冲突；
// 可选依赖缺失不阻断。真正的「依赖必须已启用」检查在 SetEnabled。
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
	if !manifest.SupportsCurrentPlatform() {
		return Entry{}, fmt.Errorf("plugin: 插件 %s 仅支持 %s，当前平台为 %s",
			manifest.ID, manifest.PlatformLabel(), CurrentPlatform())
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
	if err := m.checkInstallDependenciesLocked(manifest); err != nil {
		return Entry{}, err
	}

	// 安装事务：先复制到 root 下的暂存目录 → 校验源与副本一致 → 原子 rename 发布。
	// 任一步失败都只清理暂存，不会留下 <root>/<id> 的半装目录。
	staging, err := os.MkdirTemp(m.root, stagingPrefix+manifest.ID+"-")
	if err != nil {
		return Entry{}, fmt.Errorf("plugin: 创建安装暂存目录失败: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(staging)
		}
	}()
	sourceDigest, err := hashPluginTree(srcDir)
	if err != nil {
		return Entry{}, fmt.Errorf("plugin: 校验安装源失败: %w", err)
	}
	if err := copyPluginTree(srcDir, staging); err != nil {
		return Entry{}, err
	}
	if _, err := verifyStagedPluginTree(staging, sourceDigest, manifest); err != nil {
		return Entry{}, err
	}
	if err := os.Rename(staging, dest); err != nil {
		return Entry{}, fmt.Errorf("plugin: 发布插件目录失败: %w", err)
	}
	committed = true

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

// UpdateDir 从本地目录更新已安装插件：与 InstallDir 相同的清单校验、依赖
// 预检、暂存副本校验，成功后原子替换插件目录，保留启停/授权/设置状态。
// 版本不强制递增（市场层负责判断是否有更新，本地导入允许手动升降级）。
func (m *Manager) UpdateDir(srcDir string) (Entry, error) {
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
	if !manifest.SupportsCurrentPlatform() {
		return Entry{}, fmt.Errorf("plugin: 插件 %s 仅支持 %s，当前平台为 %s",
			manifest.ID, manifest.PlatformLabel(), CurrentPlatform())
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	existing, ok := m.entries[manifest.ID]
	if !ok {
		return Entry{}, ErrNotFound
	}
	if err := m.checkInstallDependenciesLocked(manifest); err != nil {
		return Entry{}, err
	}
	dest := filepath.Join(m.root, manifest.ID)
	if !isSubdir(m.root, dest) {
		return Entry{}, errors.New("plugin: 更新目标目录越界")
	}
	staging, err := os.MkdirTemp(m.root, stagingPrefix+manifest.ID+"-")
	if err != nil {
		return Entry{}, fmt.Errorf("plugin: 创建更新暂存目录失败: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.RemoveAll(staging)
		}
	}()
	sourceDigest, err := hashPluginTree(srcDir)
	if err != nil {
		return Entry{}, fmt.Errorf("plugin: 校验更新源失败: %w", err)
	}
	if err := copyPluginTree(srcDir, staging); err != nil {
		return Entry{}, err
	}
	if _, err := verifyStagedPluginTree(staging, sourceDigest, manifest); err != nil {
		return Entry{}, err
	}
	backup := filepath.Join(m.root, updateBackupPrefix+manifest.ID+"-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := os.Rename(dest, backup); err != nil {
		return Entry{}, fmt.Errorf("plugin: 备份旧插件目录失败: %w", err)
	}
	if err := os.Rename(staging, dest); err != nil {
		_ = os.Rename(backup, dest)
		return Entry{}, fmt.Errorf("plugin: 发布更新目录失败: %w", err)
	}
	// 保留状态；只保留新清单仍声明的授权/设置。
	oldEntry := cloneEntry(existing)
	retainDeclaredPermissions(existing.Granted, manifest)
	declaredSettings := map[string]bool{}
	for _, s := range manifest.Settings {
		declaredSettings[s.ID] = true
	}
	for id := range existing.Settings {
		if !declaredSettings[id] {
			delete(existing.Settings, id)
		}
	}
	existing.Manifest = manifest
	existing.Dir = dest
	if !manifest.SupportsCurrentPlatform() || (existing.Enabled && len(existing.MissingPermissions()) > 0) {
		existing.Enabled = false
	}
	m.normalizeEnabledLocked()
	if err := m.persistLocked(); err != nil {
		// 状态写失败：回滚目录（旧目录仍在 backup），内存状态回到旧清单。
		_ = os.RemoveAll(dest)
		_ = os.Rename(backup, dest)
		*existing = oldEntry
		m.normalizeEnabledLocked()
		return Entry{}, err
	}
	committed = true
	_ = os.RemoveAll(backup)
	return cloneEntry(existing), nil
}

// Uninstall 卸载插件：删除其目录、清理插件私有数据并清除状态。若仍有已启用
// 插件依赖它，拒绝卸载并列出依赖者。
func (m *Manager) Uninstall(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return ErrNotFound
	}
	if dependents := m.enabledDependentsLocked(id); len(dependents) > 0 {
		return &DependentsError{PluginID: id, Dependents: dependents, Action: "卸载"}
	}
	if !isSubdir(m.root, e.Dir) {
		return fmt.Errorf("plugin: 目录越界，拒绝删除: %s", e.Dir)
	}
	if err := os.RemoveAll(e.Dir); err != nil {
		return fmt.Errorf("plugin: 删除插件目录失败: %w", err)
	}
	if err := m.removeDataLocked(id); err != nil {
		return err
	}
	delete(m.entries, id)
	return m.persistLocked()
}

// SetEnabled 启用/停用插件。启用前要求全部权限已授权且依赖图可解析；
// 停用前要求没有其他已启用插件依赖它。否则返回 *AuthRequiredError /
// *DependencyError / *DependentsError。
func (m *Manager) SetEnabled(id string, enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return ErrNotFound
	}
	if enabled {
		if !e.Manifest.SupportsCurrentPlatform() {
			return fmt.Errorf("plugin: 插件 %s 仅支持 %s，当前平台为 %s",
				id, e.Manifest.PlatformLabel(), CurrentPlatform())
		}
		if missing := e.MissingPermissions(); len(missing) > 0 {
			return &AuthRequiredError{ID: id, Missing: missing}
		}
		result := m.resolveLocked(&e.Manifest, true)
		if message := result.ErrorFor(id); message != "" {
			return &DependencyError{PluginID: id, Message: message}
		}
	} else if dependents := m.enabledDependentsLocked(id); len(dependents) > 0 {
		return &DependentsError{PluginID: id, Dependents: dependents}
	}
	e.Enabled = enabled
	return m.persistLocked()
}

// SetPermissions 覆盖某插件的授权集合（只接受该插件声明过的权限）。撤销后若
// 已不满足启用条件，则自动停用；依赖它的插件也会随之停用（依赖图不再成立）。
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
	m.normalizeEnabledLocked()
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
// 顺序是依赖图拓扑序：被依赖的插件排在前面，扩展点聚合因此稳定。
func (m *Manager) ActiveEntries() []Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := m.resolveLocked(nil, false)
	out := make([]Entry, 0, len(result.Order))
	seen := map[string]bool{}
	for _, id := range result.Order {
		e, ok := m.entries[id]
		if !ok || !e.Active() || result.ErrorFor(id) != "" {
			continue
		}
		out = append(out, cloneEntry(e))
		seen[id] = true
	}
	// 理论上所有活动插件都在 Order 里；防御性兜底，避免解析异常时丢扩展点。
	// 依赖图报错的插件不能进兜底：Active() 只看启停/平台/权限，不看依赖。
	rest := make([]*Entry, 0)
	for id, e := range m.entries {
		if !seen[id] && e.Active() && result.ErrorFor(id) == "" {
			rest = append(rest, e)
		}
	}
	sort.Slice(rest, func(i, j int) bool {
		if rest[i].Manifest.Name != rest[j].Manifest.Name {
			return rest[i].Manifest.Name < rest[j].Manifest.Name
		}
		return rest[i].Manifest.ID < rest[j].Manifest.ID
	})
	for _, e := range rest {
		out = append(out, cloneEntry(e))
	}
	return out
}

// Resolve 返回当前已启用插件的依赖解析结果（拓扑顺序与逐插件错误）。
func (m *Manager) Resolve() Resolution {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.resolveLocked(nil, false)
}

// resolveLocked 构建已安装清单列表并解析依赖图。extra 非 nil 时把它注入为
// 候选清单（安装预检 / 启用预检），enabledExtra 决定它是否按已启用参与解析。
func (m *Manager) resolveLocked(extra *Manifest, enabledExtra bool) Resolution {
	manifests := make([]Manifest, 0, len(m.entries)+1)
	enabled := map[string]bool{}
	for id, e := range m.entries {
		manifests = append(manifests, e.Manifest)
		if e.Enabled {
			enabled[id] = true
		}
	}
	if extra != nil {
		// 预检已有插件时用候选清单替换同 id 的旧清单，避免被当成重复 ID。
		replaced := false
		for i := range manifests {
			if manifests[i].ID == extra.ID {
				manifests[i] = *extra
				replaced = true
				break
			}
		}
		if !replaced {
			manifests = append(manifests, *extra)
		}
		if enabledExtra {
			enabled[extra.ID] = true
		}
	}
	return ResolveDependencies(manifests, enabled)
}

// normalizeEnabledLocked 关闭所有因依赖图不成立而不能再启用的插件（例如被
// 卸载/撤权的依赖导致依赖者失效）。权限缺失同样会在这里被兜底停用。
func (m *Manager) normalizeEnabledLocked() {
	for {
		result := m.resolveLocked(nil, false)
		changed := false
		for id := range result.Errors {
			e := m.entries[id]
			if e != nil && e.Enabled {
				e.Enabled = false
				changed = true
			}
		}
		for _, e := range m.entries {
			if e.Enabled && (!e.Manifest.SupportsCurrentPlatform() || len(e.MissingPermissions()) > 0) {
				e.Enabled = false
				changed = true
			}
		}
		if !changed {
			return
		}
	}
}

// enabledDependentsLocked 返回已启用且把 id 声明为必需依赖的插件 id（排序）。
func (m *Manager) enabledDependentsLocked(id string) []string {
	var out []string
	for otherID, e := range m.entries {
		if otherID == id || !e.Enabled {
			continue
		}
		if _, ok := e.Manifest.Dependencies[id]; ok {
			out = append(out, otherID)
		}
	}
	sort.Strings(out)
	return out
}

// checkInstallDependenciesLocked 做安装前依赖预检：必需依赖必须已安装且版本
// 匹配；不能与任何已安装插件互相冲突；不能形成必需依赖环。可选依赖缺失放行。
func (m *Manager) checkInstallDependenciesLocked(manifest Manifest) error {
	var problems []string
	for _, dep := range sortedKeys(manifest.Dependencies) {
		constraint := manifest.Dependencies[dep]
		installed, ok := m.entries[dep]
		if !ok {
			problems = append(problems, fmt.Sprintf("缺少依赖插件 %s（%s），请先安装", dep, constraint))
			continue
		}
		if !VersionMatches(constraint, installed.Manifest.Version) {
			problems = append(problems, fmt.Sprintf("依赖 %s 要求 %s，已安装 %s",
				dep, constraint, installed.Manifest.Version))
		}
	}
	for _, dep := range sortedKeys(manifest.Conflicts) {
		if installed, ok := m.entries[dep]; ok && VersionMatches(manifest.Conflicts[dep], installed.Manifest.Version) {
			problems = append(problems, fmt.Sprintf("与已安装插件 %s 冲突", dep))
		}
	}
	// 反向冲突：已安装插件声明与本次插件冲突。
	for id, e := range m.entries {
		if constraint, ok := e.Manifest.Conflicts[manifest.ID]; ok &&
			VersionMatches(constraint, manifest.Version) {
			problems = append(problems, fmt.Sprintf("已安装插件 %s 声明与 %s 冲突", id, manifest.ID))
		}
	}
	if len(problems) == 0 {
		if cycle := installDependencyCycle(m.entries, manifest); len(cycle) > 0 {
			problems = append(problems, "依赖存在循环："+strings.Join(cycle, " → "))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return &DependencyError{PluginID: manifest.ID, Message: strings.Join(problems, "；")}
	}
	return nil
}

// installDependencyCycle 检查把 manifest 加入后是否存在只走必需依赖的环，
// 返回环上的 id（含 manifest.ID）；无环返回 nil。
func installDependencyCycle(entries map[string]*Entry, manifest Manifest) []string {
	graph := map[string][]string{}
	for id, e := range entries {
		for dep := range e.Manifest.Dependencies {
			graph[id] = append(graph[id], dep)
		}
	}
	for dep := range manifest.Dependencies {
		graph[manifest.ID] = append(graph[manifest.ID], dep)
	}
	state := map[string]int{} // 0=未访问 1=访问中 2=完成
	var stack []string
	var cycle []string
	var visit func(string) bool
	visit = func(id string) bool {
		switch state[id] {
		case 1:
			// 找到环：从 stack 中截取到 id。
			start := 0
			for i, item := range stack {
				if item == id {
					start = i
					break
				}
			}
			cycle = append(append([]string(nil), stack[start:]...), id)
			return true
		case 2:
			return false
		}
		state[id] = 1
		stack = append(stack, id)
		deps := append([]string(nil), graph[id]...)
		sort.Strings(deps)
		for _, dep := range deps {
			if _, ok := entries[dep]; !ok && dep != manifest.ID {
				continue
			}
			if visit(dep) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		state[id] = 2
		return false
	}
	if visit(manifest.ID) {
		return cycle
	}
	return nil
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
		if !info.Mode().IsRegular() {
			return fmt.Errorf("plugin: 文件 %q 不是普通文件", rel)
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
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("plugin: 文件 %q 不是普通文件", src)
	}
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
