// 本文件实现「可寻址的网络音源流」：MyGo 的 audio.OpenStream 需要
// io.ReadSeeker，而 http.Response.Body 只能 Read。
//
// 首选 HTTP Range 分块模式：打开时用一次 GET + Range 探测
// （Content-Range 给出总长度，响应体正好是开头若干块），之后按
// 256 KiB 的块按需拉取、块级 LRU 缓存、顺序读预读下一块。Seek 到中间
// 只拉目标块，不从头下载。
//
// 服务端忽略 Range（200）或长度未知时，退回整首缓冲（bytes.Reader），
// 行为与旧实现一致，只是不再是最快路径。
package player

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

const (
	// streamBlockSize 是 Range 分块模式的分块大小。
	streamBlockSize = 256 << 10
	// streamMaxBlocks 是块缓存的 LRU 上限（4 MiB）。
	streamMaxBlocks = 16
	// preloadBlocks 是 Preload 预先拉取的块数（首块 + 下一块）。
	preloadBlocks = 2
)

// 错误文本只含简要原因，不含 URL、签名 query 或 header 值（契约 §0）。
var (
	errSourceEmpty  = errors.New("player: 音源 URL 为空")
	errNoSource     = errors.New("player: 无法打开音源")
	errStreamClosed = errors.New("player: 音源流已关闭")
	errBadWhence    = errors.New("player: 无效的 Seek whence")
	errBadOffset    = errors.New("player: 无效的 Seek 偏移")
	errRangeLost    = errors.New("player: 音源中途不再支持范围请求")
	errOpenRequest  = errors.New("player: 构造音源请求失败")
	errOpenFailed   = errors.New("player: 下载音源失败")
	errOpenRead     = errors.New("player: 读取音源失败")
)

// streamMode 记录本次打开实际走了哪种模式，便于日志与测试断言。
type streamMode int

const (
	streamRange    streamMode = iota // 服务端支持 HTTP Range：分块按需读取
	streamBuffered                   // 不支持 / 长度未知：整首缓冲
)

func (m streamMode) String() string {
	switch m {
	case streamRange:
		return "range"
	case streamBuffered:
		return "buffered"
	default:
		return "unknown"
	}
}

// stream 是交给 mygoaudio.OpenStream 的可寻址流。OpenStream 发现它实现
// io.Closer 时会在关闭时一并关掉，因此 Close 会终止在途请求与预读。
type stream struct {
	rs   io.ReadSeeker
	mode streamMode
	size int64 // 总字节数；buffered 模式下等于缓冲长度
}

func (s *stream) Read(p []byte) (int, error) { return s.rs.Read(p) }

func (s *stream) Seek(offset int64, whence int) (int64, error) {
	return s.rs.Seek(offset, whence)
}

func (s *stream) Close() error {
	if c, ok := s.rs.(io.Closer); ok {
		return c.Close()
	}
	return nil
}

// preload 是一次探测的结果：URL、模式、总长度，以及开头至多
// preloadBlocks 个块。Open 命中同 key 的 preload 时以它起手，
// 首块不再重复请求。
type preload struct {
	key    string // sourceKey(src)，多次 Preload 只认最近一次
	srcURL string
	mode   streamMode
	size   int64
	blocks map[int64][]byte
	full   []byte
}

// open 用探测结果构造流。range 模式只是建立读取器，不发请求；
// 缺的块在首次读到它时才拉取。ctx 的生命周期决定流的生命周期。
// cache 非 nil 时，分块读取会先命中磁盘缓存，未命中再回源并回填。
func (pl *preload) open(ctx context.Context, headers map[string]string, cache *DiskCache) *stream {
	if pl.mode == streamBuffered {
		return &stream{rs: bytes.NewReader(pl.full), mode: streamBuffered, size: int64(len(pl.full))}
	}
	return &stream{
		rs:   newRangeReader(ctx, pl.srcURL, headers, pl.size, pl.blocks, cache),
		mode: streamRange,
		size: pl.size,
	}
}

// probe 用一次 GET + Range 探测音源，并顺带把开头至多 blocks 块读进
// 内存。206 且 Content-Range 给出总长度 → 分块模式；200 → 服务端忽略
// Range，整首缓冲。错误只给简要原因，不含 URL/header。
func probe(ctx context.Context, rawURL string, headers map[string]string, blocks int) (*preload, error) {
	if blocks < 1 {
		blocks = 1
	}
	limit := int64(blocks) * streamBlockSize
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, errOpenRequest
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	req.Header.Set("Range", "bytes=0-"+strconv.FormatInt(limit-1, 10))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, errOpenFailed
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusPartialContent {
		start, end, total, ok := parseContentRange(resp.Header.Get("Content-Range"))
		if !ok || start != 0 || end < start || (total > 0 && end >= total) {
			// 长度未知或范围不合法：放弃分块，与旧实现一样整首下载。
			resp.Body.Close()
			data, err := download(ctx, rawURL, headers)
			if err != nil {
				return nil, err
			}
			return &preload{mode: streamBuffered, srcURL: rawURL, size: int64(len(data)), full: data}, nil
		}
		data, err := readLimit(ctx, resp.Body, limit)
		if err != nil {
			return nil, err
		}
		if want := end - start + 1; int64(len(data)) > want {
			data = data[:want]
		}
		if total < int64(len(data)) {
			// 服务端声明的总长度小于实际给出：以实际数据为准，避免越界。
			total = int64(len(data))
		}
		return &preload{
			mode:   streamRange,
			srcURL: rawURL,
			size:   total,
			blocks: splitBlocks(data, total),
		}, nil
	}
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable || resp.StatusCode == http.StatusBadRequest {
		// 对 Range 头处理异常的服务端：退回整首下载，别因此判音源不可用。
		resp.Body.Close()
		data, err := download(ctx, rawURL, headers)
		if err != nil {
			return nil, err
		}
		return &preload{mode: streamBuffered, srcURL: rawURL, size: int64(len(data)), full: data}, nil
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		// 200：Range 被忽略。直接读这个响应体，省一次请求。
		data, err := readAll(ctx, resp.Body)
		if err != nil {
			return nil, err
		}
		return &preload{mode: streamBuffered, srcURL: rawURL, size: int64(len(data)), full: data}, nil
	}
	return nil, fmt.Errorf("player: 音源 HTTP 状态 %d", resp.StatusCode)
}

// parseContentRange 解析 "bytes 0-262143/12345678"。`bytes */N` 没有
// 起点，返回 ok=false（调用方回退整首下载）。
func parseContentRange(value string) (start, end, total int64, ok bool) {
	value = strings.TrimSpace(value)
	rest, found := strings.CutPrefix(value, "bytes ")
	if !found {
		return 0, 0, 0, false
	}
	rng, totalStr, found := strings.Cut(rest, "/")
	if !found || totalStr == "*" {
		return 0, 0, 0, false
	}
	first, second, found := strings.Cut(rng, "-")
	if !found {
		return 0, 0, 0, false
	}
	start, err := strconv.ParseInt(strings.TrimSpace(first), 10, 64)
	if err != nil || start < 0 {
		return 0, 0, 0, false
	}
	end, err = strconv.ParseInt(strings.TrimSpace(second), 10, 64)
	if err != nil || end < start {
		return 0, 0, 0, false
	}
	total, err = strconv.ParseInt(strings.TrimSpace(totalStr), 10, 64)
	if err != nil || total < 0 {
		return 0, 0, 0, false
	}
	return start, end, total, true
}

// splitBlocks 把探测到的开头数据切成块，索引与块边界对齐。
// 只有「整块」或「正好到文件末尾」的块可以进缓存：服务端可能把一次
// Range 响应截得比请求短，那种半块不能按块号缓存，留给按需读重新拉。
func splitBlocks(data []byte, total int64) map[int64][]byte {
	if len(data) == 0 || total <= 0 {
		return nil
	}
	if int64(len(data)) > total {
		data = data[:total]
	}
	blocks := make(map[int64][]byte, len(data)/streamBlockSize+1)
	for off := 0; off < len(data); off += streamBlockSize {
		end := min(off+streamBlockSize, len(data))
		if end-off < streamBlockSize && int64(end) < total {
			break
		}
		idx := int64(off / streamBlockSize)
		blocks[idx] = data[off:end]
	}
	return blocks
}

func readLimit(ctx context.Context, body io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, limit))
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, errOpenRead
	}
	return data, nil
}

func readAll(ctx context.Context, body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, errOpenRead
	}
	return data, nil
}

// streamBlock 是块缓存的一项。ready 关闭后 data/err 才可读（通道建立
// happens-before）；同一块只由一个 goroutine 填充，其余等待。
type streamBlock struct {
	data  []byte
	err   error
	ready chan struct{}
	used  uint64 // LRU 计数
}

func newReadyBlock(data []byte, used uint64) *streamBlock {
	b := &streamBlock{data: data, ready: make(chan struct{}), used: used}
	close(b.ready)
	return b
}

// rangeReader 是分块模式的 io.ReadSeeker。Read/Seek 按 io.ReadSeeker
// 约定不要求并发安全（MyGo 的 decoder 单 goroutine 顺序调用）；块缓存
// 本身对 Preload/预读的并发填充是安全的。
type rangeReader struct {
	url     string
	headers map[string]string
	size    int64

	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	pos    int64
	closed bool
	blocks map[int64]*streamBlock
	use    uint64

	// 磁盘缓存（可选）：非 nil 时块读取先查缓存、命中即返回、未命中回源后回填。
	cache *DiskCache
	scope string
}

func newRangeReader(ctx context.Context, rawURL string, headers map[string]string, size int64, seeds map[int64][]byte, cache *DiskCache) *rangeReader {
	ctx, cancel := context.WithCancel(ctx)
	r := &rangeReader{
		url:     rawURL,
		headers: cloneHeaders(headers),
		size:    size,
		ctx:     ctx,
		cancel:  cancel,
		blocks:  make(map[int64]*streamBlock),
		cache:   cache,
		scope:   cacheScope(rawURL),
	}
	for idx, data := range seeds {
		if len(data) == 0 {
			continue
		}
		r.use++
		r.blocks[idx] = newReadyBlock(data, r.use)
	}
	return r
}

func (r *rangeReader) blockCountLocked() int64 {
	if r.size <= 0 {
		return 0
	}
	return (r.size + streamBlockSize - 1) / streamBlockSize
}

func cloneHeaders(headers map[string]string) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	out := make(map[string]string, len(headers))
	for k, v := range headers {
		out[k] = v
	}
	return out
}

func (r *rangeReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	n := 0
	for n < len(p) {
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			return n, errStreamClosed
		}
		if err := r.ctx.Err(); err != nil {
			r.mu.Unlock()
			if n > 0 {
				return n, nil
			}
			return 0, err
		}
		pos, size := r.pos, r.size
		r.mu.Unlock()

		if pos >= size {
			if n > 0 {
				return n, nil
			}
			return 0, io.EOF
		}
		idx := pos / streamBlockSize
		off := pos % streamBlockSize
		blk, err := r.block(idx)
		if err != nil {
			if n > 0 {
				// 已读部分先返回；下一次 Read 再报错，由调用方决定重试或停。
				return n, nil
			}
			return 0, err
		}
		if int(off) >= len(blk.data) {
			// 服务端给出的数据比声明的长度短：按流结束处理。
			r.mu.Lock()
			if r.size > pos {
				r.size = pos
			}
			r.mu.Unlock()
			if n > 0 {
				return n, nil
			}
			return 0, io.EOF
		}
		c := copy(p[n:], blk.data[off:])
		r.mu.Lock()
		r.pos += int64(c)
		r.mu.Unlock()
		n += c
		r.prefetch(idx + 1)
	}
	return n, nil
}

// block 返回 idx 块，缺则同步拉取。等待期间不持锁，Close/取消能生效。
func (r *rangeReader) block(idx int64) (*streamBlock, error) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil, errStreamClosed
	}
	if err := r.ctx.Err(); err != nil {
		r.mu.Unlock()
		return nil, err
	}
	if blk, ok := r.blocks[idx]; ok {
		r.use++
		blk.used = r.use
		r.mu.Unlock()
		<-blk.ready
		if blk.err != nil {
			return nil, blk.err
		}
		return blk, nil
	}
	blk := &streamBlock{ready: make(chan struct{})}
	r.use++
	blk.used = r.use
	r.blocks[idx] = blk
	r.evictLocked(idx)
	r.mu.Unlock()

	r.fill(blk, idx)
	<-blk.ready
	if blk.err != nil {
		return nil, blk.err
	}
	return blk, nil
}

// prefetch 在顺序读取时提前拉取下一块；失败不致命，按需读时会重试。
func (r *rangeReader) prefetch(idx int64) {
	r.mu.Lock()
	if r.closed || r.ctx.Err() != nil || idx < 0 || idx >= r.blockCountLocked() {
		r.mu.Unlock()
		return
	}
	if _, ok := r.blocks[idx]; ok {
		r.mu.Unlock()
		return
	}
	blk := &streamBlock{ready: make(chan struct{})}
	r.use++
	blk.used = r.use
	r.blocks[idx] = blk
	r.evictLocked(idx)
	r.mu.Unlock()

	go r.fill(blk, idx)
}

// fill 拉取一块。优先命中磁盘缓存；未命中回源成功后再回填缓存。失败时从缓存
// 移除，让后续按需读重试；ctx 取消时在途请求一并中止（不设全局错误，避免一次
// 预读失败毒化整条流）。
func (r *rangeReader) fill(blk *streamBlock, idx int64) {
	if data, ok := r.cachedBlock(idx); ok {
		blk.data, blk.err = data, nil
		close(blk.ready)
		return
	}
	data, err := r.fetchBlock(idx)
	blk.data, blk.err = data, err
	close(blk.ready)
	if err != nil {
		r.mu.Lock()
		if r.blocks[idx] == blk {
			delete(r.blocks, idx)
		}
		r.mu.Unlock()
		return
	}
	r.storeBlock(idx, data)
}

// expectedBlockLen 返回 idx 块应有的字节数。
func (r *rangeReader) expectedBlockLen(idx int64) int {
	r.mu.Lock()
	size := r.size
	r.mu.Unlock()
	start := idx * streamBlockSize
	if start >= size {
		return 0
	}
	end := min(start+streamBlockSize, size)
	return int(end - start)
}

// cachedBlock 尝试从磁盘缓存取块；长度必须与块边界一致，否则按未命中。
func (r *rangeReader) cachedBlock(idx int64) ([]byte, bool) {
	if r.cache == nil {
		return nil, false
	}
	want := r.expectedBlockLen(idx)
	if want <= 0 {
		return nil, false
	}
	return r.cache.Get(blockCacheKey(r.scope, idx), want)
}

func (r *rangeReader) storeBlock(idx int64, data []byte) {
	if r.cache == nil || len(data) == 0 {
		return
	}
	if want := r.expectedBlockLen(idx); want > 0 && len(data) != want {
		return // 半块不入盘，交给下次按需读
	}
	r.cache.Put(blockCacheKey(r.scope, idx), data)
}

// evictLocked 在插入 keep 后把缓存压回上限。只淘汰已就绪的块，
// 在途块等待其 goroutine 收尾。
func (r *rangeReader) evictLocked(keep int64) {
	for len(r.blocks) > streamMaxBlocks {
		var victim int64 = -1
		var victimUse uint64
		for idx, blk := range r.blocks {
			if idx == keep {
				continue
			}
			select {
			case <-blk.ready:
				if victim == -1 || blk.used < victimUse {
					victim, victimUse = idx, blk.used
				}
			default:
				// 在途，跳过
			}
		}
		if victim == -1 {
			return
		}
		delete(r.blocks, victim)
	}
}

// fetchBlock 用 Range 拉取一块。只接受 206；中途变回 200 说明服务端
// 不再支持 Range，按错误上报，不在播放中途切换音源。有的 CDN 会把一次
// Range 响应截得比请求短，因此在块内循环补齐，直到拿满或服务端给空。
func (r *rangeReader) fetchBlock(idx int64) ([]byte, error) {
	r.mu.Lock()
	size := r.size
	r.mu.Unlock()
	start := idx * streamBlockSize
	if start >= size {
		return nil, io.EOF
	}
	end := min(start+streamBlockSize, size) - 1
	want := end - start + 1

	data := make([]byte, 0, want)
	for pos := start; int64(len(data)) < want; {
		req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.url, nil)
		if err != nil {
			return nil, errOpenRequest
		}
		for key, value := range r.headers {
			req.Header.Set(key, value)
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", pos, end))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			if cerr := r.ctx.Err(); cerr != nil {
				return nil, cerr
			}
			return nil, errOpenFailed
		}
		if resp.StatusCode != http.StatusPartialContent {
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				resp.Body.Close()
				return nil, errRangeLost
			}
			code := resp.StatusCode
			resp.Body.Close()
			return nil, fmt.Errorf("player: 音源 HTTP 状态 %d", code)
		}
		chunk, err := readLimit(r.ctx, resp.Body, end-pos+1)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if len(chunk) == 0 {
			break // 服务端提前收尾
		}
		data = append(data, chunk...)
		pos += int64(len(chunk))
	}
	if len(data) == 0 {
		return nil, io.EOF
	}
	return data, nil
}

// Seek 支持 Start/Current/End。越过末尾是合法的（后续 Read 返回
// io.EOF），负偏移报错；Seek 到中间只会在真正读取时拉目标块。
func (r *rangeReader) Seek(offset int64, whence int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return 0, errStreamClosed
	}
	var abs int64
	switch whence {
	case io.SeekStart:
		abs = offset
	case io.SeekCurrent:
		abs = r.pos + offset
	case io.SeekEnd:
		abs = r.size + offset
	default:
		return 0, errBadWhence
	}
	if abs < 0 {
		return 0, errBadOffset
	}
	r.pos = abs
	return abs, nil
}

// Close 关闭流：取消 ctx（中止在途请求与预读）、释放块缓存。
// 可重复调用。
func (r *rangeReader) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	r.blocks = nil
	r.mu.Unlock()
	r.cancel()
	return nil
}
