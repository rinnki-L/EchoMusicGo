package embeddedcover

// 有界磁盘封面缓存：内容寻址（文件名 = 图片内容 SHA-256 + 扩展名），索引落
// index.json，按容量/条目数/年龄做 LRU 淘汰并清理孤立文件。语义对齐上游
// b46fd2f services/library/EmbeddedCoverCache.cpp 的 State::sweep/storeFile。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Limits 是缓存上限，字段含义与上游 EmbeddedCoverCache::Limits 一致。
type Limits struct {
	Bytes     int64         // 总字节上限
	Entries   int           // 条目上限
	Age       time.Duration // 记录最大存活期
	FileBytes int64         // 单文件上限
}

// DefaultLimits 对齐上游默认值（128 MiB / 512 / 30 天 / 8 MiB）。
func DefaultLimits() Limits {
	return Limits{Bytes: 128 << 20, Entries: 512, Age: 30 * 24 * time.Hour, FileBytes: 8 << 20}
}

type record struct {
	Scope    string   `json:"scope"`
	File     string   `json:"file"`
	Keys     []string `json:"keys"`
	Created  int64    `json:"created"`
	Used     int64    `json:"used"`
	Bytes    int64    `json:"bytes"`
	Modified int64    `json:"modified"`
}

// Cache 是并发安全的有界磁盘封面缓存。
type Cache struct {
	dir    string
	limits Limits
	scope  string

	mu    sync.Mutex
	index []record
	ready bool
}

// New 打开/创建缓存目录并加载索引，随后做一次清理。目录不存在会创建（0700）。
func New(dir string, limits Limits) (*Cache, error) {
	if limits.Bytes <= 0 {
		limits.Bytes = DefaultLimits().Bytes
	}
	if limits.Entries <= 0 {
		limits.Entries = DefaultLimits().Entries
	}
	if limits.Age <= 0 {
		limits.Age = DefaultLimits().Age
	}
	if limits.FileBytes <= 0 {
		limits.FileBytes = DefaultLimits().FileBytes
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	c := &Cache{dir: dir, limits: limits, scope: hashKey("")}
	c.load()
	if err := c.Sweep(); err != nil {
		return nil, err
	}
	return c, nil
}

// SetScope 切换到某个账号作用域（空串表示匿名）。键哈希会带上作用域，避免
// 不同账号的同一路径互相命中。
func (c *Cache) SetScope(account string) {
	c.mu.Lock()
	c.scope = hashKey(account)
	c.mu.Unlock()
}

// Key 返回某标识在当前作用域下的缓存键（SHA-256 hex）。
func (c *Cache) Key(identity string) string {
	c.mu.Lock()
	scope := c.scope
	c.mu.Unlock()
	d := sha256.Sum256([]byte(scope + "\n" + identity))
	return hex.EncodeToString(d[:])
}

// Put 把一张封面写进缓存，返回落盘路径。keys 为若干标识（最多取前 2 个非空），
// 同一作用域下旧记录会被替换。data 必须是可识别的图片，否则返回 ErrUnsupported。
func (c *Cache) Put(identities []string, data []byte) (string, error) {
	if len(data) == 0 {
		return "", ErrNoCover
	}
	if int64(len(data)) > c.limits.FileBytes || int64(len(data)) > c.limits.Bytes {
		return "", errors.New("embeddedcover: 封面超过缓存单文件上限")
	}
	ext := ExtFromBytes(data)
	if ext == "" {
		return "", ErrUnsupported
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + "." + ext
	dest := filepath.Join(c.dir, name)
	if err := writeFileAtomic(dest, data); err != nil {
		return "", err
	}
	info, err := os.Stat(dest)
	if err != nil {
		return "", err
	}

	keys := c.hashIdentities(identities)
	if len(keys) == 0 {
		return dest, nil
	}
	now := time.Now().UnixMilli()
	c.mu.Lock()
	c.ensure()
	kept := c.index[:0]
	for _, r := range c.index {
		if r.Scope == c.scope && intersects(r.Keys, keys) {
			continue
		}
		kept = append(kept, r)
	}
	c.index = append(kept, record{
		Scope:    c.scope,
		File:     name,
		Keys:     keys,
		Created:  now,
		Used:     now,
		Bytes:    int64(len(data)),
		Modified: info.ModTime().UnixMilli(),
	})
	c.sweepLocked(now)
	c.saveLocked()
	c.mu.Unlock()
	return dest, nil
}

// StoreFromAudio 从本地音频文件抽内嵌封面并存缓存；无内嵌封面返回 ErrNoCover。
func (c *Cache) StoreFromAudio(identities []string, audioPath string) (string, error) {
	pic, err := ExtractFile(audioPath)
	if err != nil {
		return "", err
	}
	return c.Put(identities, pic.Data)
}

// Lookup 按标识查缓存，命中返回图片文件路径；过期的命中会被跳过。
func (c *Cache) Lookup(identities []string) (string, bool) {
	keys := c.hashIdentities(identities)
	if len(keys) == 0 {
		return "", false
	}
	now := time.Now().UnixMilli()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensure()
	changed := false
	var found string
	for i := range c.index {
		r := &c.index[i]
		if r.Scope != c.scope {
			continue
		}
		key := ""
		for _, k := range keys {
			if contains(r.Keys, k) {
				key = k
				break
			}
		}
		if key == "" {
			continue
		}
		if now < r.Created || now-r.Created >= c.limits.Age.Milliseconds() {
			continue
		}
		if r.Used < now {
			r.Used = now
			changed = true
		}
		found = filepath.Join(c.dir, r.File)
		break
	}
	if changed {
		c.saveLocked()
	}
	return found, found != ""
}

// Sweep 执行一次清理（按年龄/容量/条目淘汰并删除孤立文件）。
func (c *Cache) Sweep() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensure()
	c.sweepLocked(time.Now().UnixMilli())
	c.saveLocked()
	return nil
}

func (c *Cache) hashIdentities(identities []string) []string {
	c.mu.Lock()
	scope := c.scope
	c.mu.Unlock()
	seen := make(map[string]struct{})
	var out []string
	for _, id := range identities {
		if id == "" {
			continue
		}
		d := sha256.Sum256([]byte(scope + "\n" + id))
		key := hex.EncodeToString(d[:])
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
		if len(out) == 2 {
			break
		}
	}
	return out
}

func (c *Cache) ensure() {
	if c.ready {
		return
	}
	c.ready = true
	c.loadLocked()
}

func (c *Cache) load() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ensure()
}

func (c *Cache) loadLocked() {
	path := filepath.Join(c.dir, "index.json")
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() > 1<<20 {
		return
	}
	buf := make([]byte, info.Size())
	if _, err := ioReadFull(f, buf); err != nil {
		return
	}
	var doc struct {
		Version int      `json:"version"`
		Entries []record `json:"entries"`
	}
	if json.Unmarshal(buf, &doc) != nil || doc.Version != 1 {
		return
	}
	for _, r := range doc.Entries {
		if len(c.index) >= 512 {
			break
		}
		if !validFile(r.File) || len(r.Keys) == 0 || r.Bytes <= 0 || r.Bytes > c.limits.FileBytes {
			continue
		}
		if r.Scope == "" {
			continue
		}
		r.Keys = r.Keys[:min(2, len(r.Keys))]
		c.index = append(c.index, r)
	}
}

func (c *Cache) sweepLocked(now int64) {
	// 1) 丢弃失效记录（过期、文件缺失/尺寸或 mtime 不符）。
	alive := c.index[:0]
	for _, r := range c.index {
		if r.Created <= 0 || r.Created > now || now-r.Created >= c.limits.Age.Milliseconds() {
			continue
		}
		info, err := os.Lstat(filepath.Join(c.dir, r.File))
		if err != nil || !info.Mode().IsRegular() || info.Size() != r.Bytes ||
			info.ModTime().UnixMilli() != r.Modified {
			continue
		}
		alive = append(alive, r)
	}
	c.index = alive
	// 2) 按最近使用排序，按条目/容量保留，同文件只计一次空间。
	sort.SliceStable(c.index, func(i, j int) bool { return c.index[i].Used > c.index[j].Used })
	files := make(map[string]struct{})
	var bytes int64
	retained := make([]record, 0, len(c.index))
	for _, r := range c.index {
		extra := r.Bytes
		if _, ok := files[r.File]; ok {
			extra = 0
		}
		if len(retained) >= c.limits.Entries || bytes+extra > c.limits.Bytes {
			continue
		}
		retained = append(retained, r)
		files[r.File] = struct{}{}
		bytes += extra
	}
	c.index = retained
	// 3) 删除本缓存拥有但已不在保留集中的文件（含中断写入的孤儿）。
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !validFile(name) {
			continue
		}
		if _, ok := files[name]; ok {
			continue
		}
		_ = os.Remove(filepath.Join(c.dir, name))
	}
}

func (c *Cache) saveLocked() {
	doc := struct {
		Version int      `json:"version"`
		Entries []record `json:"entries"`
	}{Version: 1, Entries: c.index}
	b, err := json.Marshal(doc)
	if err != nil {
		return
	}
	_ = writeFileAtomic(filepath.Join(c.dir, "index.json"), b)
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// validFile 校验缓存文件名：64 位 hex + 受支持扩展名。对齐 validFile()。
func validFile(name string) bool {
	if len(name) != 64+1+3 && len(name) != 64+1+4 {
		return false
	}
	for i := 0; i < 64; i++ {
		ch := name[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return false
		}
	}
	if name[64] != '.' {
		return false
	}
	switch name[65:] {
	case "png", "jpg", "gif", "webp":
		return true
	}
	return false
}

func intersects(a, b []string) bool {
	for _, x := range a {
		if contains(b, x) {
			return true
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func hashKey(s string) string {
	d := sha256.Sum256([]byte(s))
	return hex.EncodeToString(d[:])
}
