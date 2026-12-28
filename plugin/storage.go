package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
)

// 每插件私有存储的位置与上限。数据放在插件根目录下独立的 .data/<id>/，
// 与插件代码目录分离：升级/重装代码不会碰数据，卸载时可整体清理。
const (
	dataDirName       = ".data"
	dataFileName      = "values.json"
	maxDataKeyLen     = 128
	maxDataValueBytes = 64 << 10 // 单个值 64 KiB
	maxDataTotalBytes = 1 << 20  // 全部值 1 MiB
	maxDataKeys       = 512
	maxDataFileBytes  = 2 << 20 // 含 JSON 结构开销
)

var dataKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// ErrPluginInactive 表示插件未启用，不能访问其私有存储。
var ErrPluginInactive = errors.New("plugin: 插件未启用")

// PermissionRequiredError 表示缺少访问某能力所需的权限授权。
type PermissionRequiredError struct {
	PluginID   string
	Permission string
}

func (e *PermissionRequiredError) Error() string {
	return fmt.Sprintf("plugin: 插件 %s 未授予 %s 权限", e.PluginID, e.Permission)
}

// DataStore 是一个插件专属的 JSON KV 存储。所有方法并发安全；写入走临时文件 +
// 原子 rename，不会留下半写入的 values.json。
type DataStore struct {
	pluginID string
	dir      string
	mu       sync.Mutex
	values   map[string]json.RawMessage
	loaded   bool
}

type dataFile struct {
	Schema int                        `json:"schema"`
	Values map[string]json.RawMessage `json:"values"`
}

func newDataStore(pluginID, dir string) *DataStore {
	return &DataStore{pluginID: pluginID, dir: dir}
}

// Dir 返回插件数据目录（供受控子进程通过 ECHO_PLUGIN_DATA 使用）。
func (d *DataStore) Dir() string { return d.dir }

func (d *DataStore) loadLocked() error {
	if d.loaded {
		return nil
	}
	// 先读入临时 map，全部校验通过后才替换缓存并标记 loaded。否则一次失败
	// 会把空 map 留在 d.values 并让后续 Get 静默返回空数据、Set 覆盖坏文件。
	d.values = nil
	values, err := d.readValuesLocked()
	if err != nil {
		d.loaded = false
		return err
	}
	d.values = values
	d.loaded = true
	return nil
}

// readValuesLocked 读取并校验 values.json；文件不存在视为空数据。
func (d *DataStore) readValuesLocked() (map[string]json.RawMessage, error) {
	path := filepath.Join(d.dir, dataFileName)
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("plugin: 读取插件数据失败: %w", err)
	}
	if info.Size() > maxDataFileBytes {
		return nil, errors.New("plugin: 插件数据文件过大")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("plugin: 读取插件数据失败: %w", err)
	}
	var file dataFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("plugin: 插件数据文件损坏: %w", err)
	}
	if file.Schema != 1 {
		return nil, fmt.Errorf("plugin: 插件数据版本不支持: %d", file.Schema)
	}
	if file.Values == nil {
		file.Values = map[string]json.RawMessage{}
	}
	var total int
	for key, value := range file.Values {
		if !dataKeyPattern.MatchString(key) {
			return nil, fmt.Errorf("plugin: 插件数据含非法键 %q", key)
		}
		if len(value) > maxDataValueBytes {
			return nil, fmt.Errorf("plugin: 插件数据值 %q 过大", key)
		}
		total += len(key) + len(value)
	}
	if len(file.Values) > maxDataKeys || total > maxDataTotalBytes {
		return nil, errors.New("plugin: 插件数据超过大小上限")
	}
	return file.Values, nil
}

func (d *DataStore) saveLocked() error {
	if err := os.MkdirAll(d.dir, 0o700); err != nil {
		return fmt.Errorf("plugin: 创建插件数据目录失败: %w", err)
	}
	file := dataFile{Schema: 1, Values: d.values}
	data, err := json.Marshal(file)
	if err != nil {
		return fmt.Errorf("plugin: 编码插件数据失败: %w", err)
	}
	if len(data) > maxDataFileBytes {
		return errors.New("plugin: 插件数据超过大小上限")
	}
	tmp, err := os.CreateTemp(d.dir, ".values-*.tmp")
	if err != nil {
		return fmt.Errorf("plugin: 创建插件数据临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("plugin: 设置插件数据权限失败: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("plugin: 写插件数据失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("plugin: 写插件数据失败: %w", err)
	}
	if err := os.Rename(tmpName, filepath.Join(d.dir, dataFileName)); err != nil {
		return fmt.Errorf("plugin: 提交插件数据失败: %w", err)
	}
	return nil
}

func validateDataKey(key string) error {
	if len(key) > maxDataKeyLen || !dataKeyPattern.MatchString(key) {
		return fmt.Errorf("plugin: 数据键 %q 非法（1–%d 位字母/数字/点/下划线/连字符）", key, maxDataKeyLen)
	}
	return nil
}

// Get 返回一个键的 JSON 值副本。
func (d *DataStore) Get(key string) (json.RawMessage, bool, error) {
	if err := validateDataKey(key); err != nil {
		return nil, false, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.loadLocked(); err != nil {
		return nil, false, err
	}
	value, ok := d.values[key]
	if !ok {
		return nil, false, nil
	}
	return append(json.RawMessage(nil), value...), true, nil
}

// Set 把一个 Go 值序列化为 JSON 后写入键。value 必须可 JSON 编码。
func (d *DataStore) Set(key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("plugin: 数据值无法序列化: %w", err)
	}
	return d.SetRaw(key, raw)
}

// SetRaw 写入一个已编码的 JSON 值（必须是合法 JSON）。
func (d *DataStore) SetRaw(key string, value json.RawMessage) error {
	if err := validateDataKey(key); err != nil {
		return err
	}
	if len(value) == 0 || !json.Valid(value) {
		return errors.New("plugin: 数据值必须是合法 JSON")
	}
	if len(value) > maxDataValueBytes {
		return fmt.Errorf("plugin: 单个数据值不得超过 %d 字节", maxDataValueBytes)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.loadLocked(); err != nil {
		return err
	}
	if _, exists := d.values[key]; !exists && len(d.values) >= maxDataKeys {
		return fmt.Errorf("plugin: 数据键数量不得超过 %d", maxDataKeys)
	}
	total := 0
	for k, v := range d.values {
		if k == key {
			continue
		}
		total += len(k) + len(v)
	}
	total += len(key) + len(value)
	if total > maxDataTotalBytes {
		return fmt.Errorf("plugin: 插件数据总大小不得超过 %d 字节", maxDataTotalBytes)
	}
	d.values[key] = append(json.RawMessage(nil), value...)
	return d.saveLocked()
}

// Delete 删除一个键，返回它是否存在。
func (d *DataStore) Delete(key string) (bool, error) {
	if err := validateDataKey(key); err != nil {
		return false, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.loadLocked(); err != nil {
		return false, err
	}
	if _, ok := d.values[key]; !ok {
		return false, nil
	}
	delete(d.values, key)
	return true, d.saveLocked()
}

// Keys 返回全部键（字典序副本）。
func (d *DataStore) Keys() ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.loadLocked(); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(d.values))
	for key := range d.values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys, nil
}

// Clear 删除该插件的全部数据。
func (d *DataStore) Clear() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.loadLocked(); err != nil {
		return err
	}
	d.values = map[string]json.RawMessage{}
	return d.saveLocked()
}

// Data 返回某插件的数据存储。权限门控：插件必须已启用（Active）且已授权
// storage 权限；否则返回 *PermissionRequiredError 或 ErrPluginInactive。
func (m *Manager) Data(id string) (*DataStore, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return nil, ErrNotFound
	}
	if !e.HasPermission(string(PermStorage)) {
		return nil, &PermissionRequiredError{PluginID: id, Permission: string(PermStorage)}
	}
	if !e.Active() {
		return nil, ErrPluginInactive
	}
	if store := m.dataStores[id]; store != nil {
		return store, nil
	}
	store := newDataStore(id, filepath.Join(m.root, dataDirName, id))
	m.dataStores[id] = store
	return store, nil
}

// PurgeData 显式删除某插件的全部私有数据（卸载时自动调用）。
func (m *Manager) PurgeData(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[id]; !ok {
		return ErrNotFound
	}
	return m.removeDataLocked(id)
}

// removeDataLocked 删除数据目录并丢弃缓存实例（调用方持锁）。
func (m *Manager) removeDataLocked(id string) error {
	delete(m.dataStores, id)
	dir := filepath.Join(m.root, dataDirName, id)
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("plugin: 删除插件数据失败: %w", err)
	}
	return nil
}
