package player

// 音频磁盘缓存：给分块流（stream.go 的 rangeReader）加一层按块落盘的 LRU 缓存，
// 让重复播放/来回 Seek 同一首歌时不必反复走网络。
//
// 纪律：
//   - 缓存键 = 内容作用域（URL 去掉 query 的 scheme+host+path）+ 块号，避免把签名
//     query 当键（签名每次都会变）；缓存内容不含凭证。
//   - 有容量上限（字节），超出按最近最少使用淘汰；关闭（禁用）时 Clear 清空。
//   - 任何读写失败都只是缓存未命中，绝不影响播放（调用方按 miss 处理）。
//   - 缓存为 nil / 目录不可用时，流自动退回无缓存路径（保留回退）。

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type diskEntry struct {
	size int64
	used uint64
}

// DiskCache 是按块落盘的 LRU 缓存。零值不可用，必须用 NewDiskCache。
type DiskCache struct {
	dir string
	max int64

	mu      sync.Mutex
	entries map[string]*diskEntry // 文件名（含 .blk）→ 条目
	total   int64
	clock   uint64
}

// NewDiskCache 打开（必要时创建）缓存目录。maxBytes<=0 时取默认 512 MiB。
func NewDiskCache(dir string, maxBytes int64) (*DiskCache, error) {
	if maxBytes <= 0 {
		maxBytes = 512 << 20
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	c := &DiskCache{dir: dir, max: maxBytes, entries: map[string]*diskEntry{}}
	c.scan()
	// 进程重启后目录里可能已超过上限：扫描完先按 LRU 淘汰一次到上限内。
	c.mu.Lock()
	c.evictLocked()
	c.mu.Unlock()
	return c, nil
}

// scan 统计已有缓存文件大小（进程重启后仍按上限淘汰）。
func (c *DiskCache) scan() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".blk") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		c.entries[e.Name()] = &diskEntry{size: info.Size()}
		c.total += info.Size()
	}
}

// Size 返回当前缓存占用字节。
func (c *DiskCache) Size() int64 {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.total
}

// Get 读取一块；未命中/读失败/长度不符都按 miss。
func (c *DiskCache) Get(key string, want int) ([]byte, bool) {
	if c == nil {
		return nil, false
	}
	name := cacheFileName(key)
	c.mu.Lock()
	entry, ok := c.entries[name]
	if ok {
		c.clock++
		entry.used = c.clock
	}
	c.mu.Unlock()
	if !ok {
		return nil, false
	}
	data, err := os.ReadFile(filepath.Join(c.dir, name))
	if err != nil {
		c.remove(name)
		return nil, false
	}
	if want > 0 && len(data) != want {
		// 块长不符（旧文件/损坏）：丢弃并按 miss。
		c.remove(name)
		return nil, false
	}
	return data, true
}

// Put 写入一块（内容未变则跳过），随后按上限淘汰。
func (c *DiskCache) Put(key string, data []byte) {
	if c == nil || len(data) == 0 {
		return
	}
	name := cacheFileName(key)
	path := filepath.Join(c.dir, name)
	tmp, err := os.CreateTemp(c.dir, "."+name+"-*.tmp")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return
	}
	c.mu.Lock()
	old := int64(0)
	if entry, ok := c.entries[name]; ok {
		old = entry.size
	}
	c.total += int64(len(data)) - old
	c.clock++
	c.entries[name] = &diskEntry{size: int64(len(data)), used: c.clock}
	c.evictLocked()
	c.mu.Unlock()
}

// evictLocked 淘汰最久未用的块，直到占用回到上限内。
func (c *DiskCache) evictLocked() {
	for c.total > c.max && len(c.entries) > 0 {
		var victim string
		var victimUsed uint64
		first := true
		for name, entry := range c.entries {
			if first || entry.used < victimUsed {
				victim, victimUsed, first = name, entry.used, false
			}
		}
		if victim == "" {
			return
		}
		c.total -= c.entries[victim].size
		delete(c.entries, victim)
		os.Remove(filepath.Join(c.dir, victim))
	}
}

func (c *DiskCache) remove(name string) {
	c.mu.Lock()
	if entry, ok := c.entries[name]; ok {
		c.total -= entry.size
		delete(c.entries, name)
	}
	c.mu.Unlock()
	os.Remove(filepath.Join(c.dir, name))
}

// Clear 清空缓存目录（关闭/禁用缓存时调用）。
func (c *DiskCache) Clear() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".blk") {
			continue
		}
		os.Remove(filepath.Join(c.dir, e.Name()))
	}
	c.entries = map[string]*diskEntry{}
	c.total = 0
	return nil
}

func cacheFileName(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:]) + ".blk"
}

// cacheScope 从 URL 取「去 query/fragment」的 scheme+host+path 作内容作用域，
// 这样同一文件即使签名 query 变了也命中同一缓存；解析失败退回整串。
func cacheScope(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return rawURL
	}
	return u.Scheme + "://" + u.Host + u.Path
}

// blockCacheKey 组合作用域与块号。
func blockCacheKey(scope string, idx int64) string {
	return scope + "#" + intToStr(idx)
}

func intToStr(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
