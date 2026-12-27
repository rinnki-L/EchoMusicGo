package player

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// patternData 造一份可逐字节核对的大块数据（绕开随机数，失败可复现）。
func patternData(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*31 + i/251 + 7)
	}
	return b
}

// requestLog 记录测试服务器收到的 Range 头与已发送的 body 字节数。
type requestLog struct {
	mu     sync.Mutex
	ranges []string
	sent   int64
}

func (l *requestLog) addRange(v string) {
	l.mu.Lock()
	l.ranges = append(l.ranges, v)
	l.mu.Unlock()
}

func (l *requestLog) addSent(n int) {
	l.mu.Lock()
	l.sent += int64(n)
	l.mu.Unlock()
}

func (l *requestLog) snapshot() ([]string, int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.ranges...), l.sent
}

// countStart 统计 Range 起点为 start 的请求数。
func (l *requestLog) countStart(start int64) int {
	ranges, _ := l.snapshot()
	n := 0
	for _, v := range ranges {
		if s, ok := rangeStart(v); ok && s == start {
			n++
		}
	}
	return n
}

// rangeStart 解析 "bytes=N-M" 的起点。
func rangeStart(v string) (int64, bool) {
	rest, ok := strings.CutPrefix(strings.TrimSpace(v), "bytes=")
	if !ok {
		return 0, false
	}
	first, _, ok := strings.Cut(rest, "-")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(first, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

type countingWriter struct {
	http.ResponseWriter
	log *requestLog
}

func (w countingWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.log.addSent(n)
	return n, err
}

// newRangeServer 起一个支持 Range 的服务器（http.ServeContent），并记录
// 收到的 Range 与发送字节数。
func newRangeServer(t *testing.T, data []byte) (*httptest.Server, *requestLog) {
	t.Helper()
	log := &requestLog{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.addRange(r.Header.Get("Range"))
		http.ServeContent(countingWriter{w, log}, r, "test.wav", time.Time{}, bytes.NewReader(data))
	}))
	t.Cleanup(srv.Close)
	return srv, log
}

func TestRangeStreamReadSeek(t *testing.T) {
	data := patternData(3 << 20)
	srv, log := newRangeServer(t, data)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := openURL(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	defer st.Close()
	if st.mode != streamRange {
		t.Fatalf("模式 = %v，想要 range", st.mode)
	}
	if st.size != int64(len(data)) {
		t.Fatalf("长度 = %d，想要 %d", st.size, len(data))
	}

	// 开头
	got := make([]byte, 4096)
	if _, err := io.ReadFull(st, got); err != nil {
		t.Fatalf("读开头: %v", err)
	}
	if !bytes.Equal(got, data[:4096]) {
		t.Fatal("开头字节不一致")
	}

	// 中间（故意不对齐块边界）
	mid := int64(len(data)/2 + 12345)
	if pos, err := st.Seek(mid, io.SeekStart); err != nil || pos != mid {
		t.Fatalf("SeekStart = %d, %v", pos, err)
	}
	got = make([]byte, 1000)
	if _, err := io.ReadFull(st, got); err != nil {
		t.Fatalf("读中间: %v", err)
	}
	if !bytes.Equal(got, data[mid:mid+1000]) {
		t.Fatal("中间字节不一致")
	}

	// 相对定位
	if pos, err := st.Seek(-500, io.SeekCurrent); err != nil || pos != mid+500 {
		t.Fatalf("SeekCurrent = %d, %v", pos, err)
	}
	got = make([]byte, 500)
	if _, err := io.ReadFull(st, got); err != nil {
		t.Fatalf("读相对位置: %v", err)
	}
	if !bytes.Equal(got, data[mid+500:mid+1000]) {
		t.Fatal("相对定位字节不一致")
	}

	// 末尾：只读到末尾为止
	end := int64(len(data) - 10)
	if _, err := st.Seek(end, io.SeekStart); err != nil {
		t.Fatalf("SeekStart(end): %v", err)
	}
	got = make([]byte, 20)
	n, err := io.ReadFull(st, got)
	if n != 10 || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("末尾读 = %d, %v；想要 10, ErrUnexpectedEOF", n, err)
	}
	if !bytes.Equal(got[:n], data[end:]) {
		t.Fatal("末尾字节不一致")
	}

	// SeekEnd
	if pos, err := st.Seek(-4, io.SeekEnd); err != nil || pos != int64(len(data))-4 {
		t.Fatalf("SeekEnd = %d, %v", pos, err)
	}

	// 越过末尾合法，Read 返回 io.EOF
	if _, err := st.Seek(int64(len(data))+100, io.SeekStart); err != nil {
		t.Fatalf("越过末尾 Seek: %v", err)
	}
	if n, err := st.Read(got); n != 0 || err != io.EOF {
		t.Fatalf("越过末尾 Read = %d, %v；想要 0, EOF", n, err)
	}

	// 负偏移报错
	if _, err := st.Seek(-1, io.SeekStart); err == nil {
		t.Fatal("Seek 到负偏移应立即报错")
	}

	_, sent := log.snapshot()
	if sent >= int64(len(data))/2 {
		t.Fatalf("只读几 KB 却发送了 %d/%d 字节", sent, len(data))
	}
}

func TestRangeStreamDoesNotDownloadWholeFile(t *testing.T) {
	data := patternData(8 << 20)
	srv, log := newRangeServer(t, data)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := openURL(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	defer st.Close()

	if _, err := io.ReadFull(st, make([]byte, 1000)); err != nil {
		t.Fatalf("读开头: %v", err)
	}

	_, sent := log.snapshot()
	if sent >= int64(len(data))/2 {
		t.Fatalf("读取开头应远小于全长：发送 %d，全长 %d", sent, len(data))
	}
	if sent > 4*streamBlockSize {
		t.Fatalf("读取 1000 字节发送了 %d 字节（超过 4 块）", sent)
	}
}

func TestRangeStreamBlockCacheHit(t *testing.T) {
	data := patternData(4 << 20)
	srv, log := newRangeServer(t, data)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := openURL(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	defer st.Close()

	first := make([]byte, 8000)
	if _, err := io.ReadFull(st, first); err != nil {
		t.Fatalf("首次读: %v", err)
	}
	requestsForFirstBlock := log.countStart(0)
	if requestsForFirstBlock != 1 {
		t.Fatalf("首块请求数 = %d，想要 1（探测响应即首块）", requestsForFirstBlock)
	}

	if _, err := st.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek(0): %v", err)
	}
	second := make([]byte, 8000)
	if _, err := io.ReadFull(st, second); err != nil {
		t.Fatalf("重复读: %v", err)
	}
	if !bytes.Equal(second, first) {
		t.Fatal("重复读内容不一致")
	}
	if got := log.countStart(0); got != requestsForFirstBlock {
		t.Fatalf("缓存命中后首块请求数变成 %d（原 %d）", got, requestsForFirstBlock)
	}
}

func TestRangeReaderSeekIntoMiddleSkipsStart(t *testing.T) {
	data := patternData(4 << 20)
	srv, log := newRangeServer(t, data)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// 不带种子、直接从中间开始读：证明 Seek 不会从头下载。
	r := newRangeReader(ctx, srv.URL, nil, int64(len(data)), nil, nil)
	defer r.Close()

	mid := int64(2<<20 + 123)
	if _, err := r.Seek(mid, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	got := make([]byte, 100)
	if _, err := io.ReadFull(r, got); err != nil {
		t.Fatalf("读中间: %v", err)
	}
	if !bytes.Equal(got, data[mid:mid+100]) {
		t.Fatal("中间字节不一致")
	}
	if n := log.countStart(0); n != 0 {
		t.Fatalf("从中间读却请求了开头 %d 次", n)
	}
	wantStart := mid / streamBlockSize * streamBlockSize
	if n := log.countStart(wantStart); n != 1 {
		t.Fatalf("目标块（起点 %d）请求数 = %d，想要 1", wantStart, n)
	}
}

func TestRangeStreamPrefetchesNextBlock(t *testing.T) {
	data := patternData(4 << 20)
	srv, log := newRangeServer(t, data)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := openURL(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	defer st.Close()

	// 只读满第 0 块，不越过它：第 1 块应已被预读。
	if _, err := io.ReadFull(st, make([]byte, streamBlockSize)); err != nil {
		t.Fatalf("读第 0 块: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if log.countStart(streamBlockSize) > 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("顺序读第 0 块后没有预读第 1 块")
}

func TestRangeStreamCancel(t *testing.T) {
	data := patternData(4 << 20)
	var blocked atomic.Int32
	var inFlight atomic.Int32
	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inFlight.Add(1)
		defer inFlight.Add(-1)
		h := r.Header.Get("Range")
		mu.Lock()
		ranges = append(ranges, h)
		mu.Unlock()
		if start, ok := rangeStart(h); ok && start > 0 {
			blocked.Store(1)
			<-r.Context().Done() // 客户端取消后结束
			return
		}
		http.ServeContent(w, r, "test.wav", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := openURL(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	defer st.Close()

	if _, err := st.Seek(2<<20, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	errCh := make(chan error, 1)
	go func() {
		_, err := io.ReadFull(st, make([]byte, 512))
		errCh <- err
	}()

	deadline := time.Now().Add(2 * time.Second)
	for blocked.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if blocked.Load() == 0 {
		t.Fatal("服务端没有收到分块请求")
	}

	cancel()
	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("取消后 Read 错误 = %v，想要 context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("取消后 Read 没有返回")
	}

	// 取消要一并中止在途请求：服务端 handler 应已退出，不留悬挂 goroutine。
	deadline = time.Now().Add(2 * time.Second)
	for inFlight.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if n := inFlight.Load(); n != 0 {
		t.Fatalf("取消后仍有 %d 个在途请求", n)
	}
}

func TestRangeStreamClose(t *testing.T) {
	srv, _ := newRangeServer(t, patternData(1<<20))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := openURL(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("重复 Close: %v", err)
	}
	if n, err := st.Read(make([]byte, 10)); n != 0 || !errors.Is(err, errStreamClosed) {
		t.Fatalf("关闭后 Read = %d, %v", n, err)
	}
}

func TestRangeStreamCappedResponses(t *testing.T) {
	// 有的 CDN 会把一次 Range 响应截得比请求短；读取必须仍然逐字节正确。
	data := patternData(1 << 20)
	const capBytes = 64 << 10
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		start, end, ok := parseRequestRange(r.Header.Get("Range"), int64(len(data)))
		if !ok {
			http.ServeContent(w, r, "test.wav", time.Time{}, bytes.NewReader(data))
			return
		}
		if end-start+1 > capBytes {
			end = start + capBytes - 1
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
		w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
		w.WriteHeader(http.StatusPartialContent)
		w.Write(data[start : end+1])
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := openURL(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	defer st.Close()
	if st.mode != streamRange {
		t.Fatalf("模式 = %v，想要 range", st.mode)
	}

	got := make([]byte, 300<<10) // 跨两块
	if _, err := io.ReadFull(st, got); err != nil {
		t.Fatalf("读: %v", err)
	}
	if !bytes.Equal(got, data[:len(got)]) {
		t.Fatal("被截断的 Range 响应拼出的内容不一致")
	}
	if requests.Load() < 4 {
		t.Fatalf("请求数 = %d，被截断的块应分多次补齐", requests.Load())
	}
}

// parseRequestRange 解析 "bytes=N-M"，并把越界 M 收敛到文件末尾。
func parseRequestRange(v string, size int64) (start, end int64, ok bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(v), "bytes=")
	if !found {
		return 0, 0, false
	}
	first, second, found := strings.Cut(rest, "-")
	if !found {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil || start < 0 || start >= size {
		return 0, 0, false
	}
	end = size - 1
	if second != "" {
		end, err = strconv.ParseInt(second, 10, 64)
		if err != nil || end < start {
			return 0, 0, false
		}
		end = min(end, size-1)
	}
	return start, end, true
}

func TestRangeStreamSendsHeaders(t *testing.T) {
	data := patternData(2 << 20)
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("X-Test-Token"))
		mu.Unlock()
		http.ServeContent(w, r, "test.wav", time.Time{}, bytes.NewReader(data))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	headers := map[string]string{"X-Test-Token": "secret-value"}
	st, err := openURL(ctx, srv.URL, headers)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	defer st.Close()
	if _, err := io.ReadFull(st, make([]byte, 100)); err != nil {
		t.Fatalf("读开头: %v", err)
	}
	if _, err := st.Seek(1<<20, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if _, err := io.ReadFull(st, make([]byte, 100)); err != nil {
		t.Fatalf("读中间: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seen) < 2 {
		t.Fatalf("请求数 = %d，想要探测 + 至少一次分块", len(seen))
	}
	for _, v := range seen {
		if v != "secret-value" {
			t.Fatalf("请求头 = %q，想要 secret-value（Source.Headers 应沿用到每个分块请求）", v)
		}
	}
}

func TestErrorsNeverContainSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom SECRET", http.StatusInternalServerError)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rawURL := srv.URL + "/song?token=SECRET&auth=SECRET"
	_, err := openURL(ctx, rawURL, map[string]string{"X-Token": "SECRET"})
	if err == nil {
		t.Fatal("500 音源应返回错误")
	}
	for _, leak := range []string{"SECRET", "token", "auth", srv.URL} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("错误文本泄露凭证/URL：%q", err)
		}
	}

	p := New()
	if err := p.Open(ctx, Source{URL: rawURL, Headers: map[string]string{"X-Token": "SECRET"}}); err == nil {
		t.Fatal("Player.Open 对 500 音源应返回错误")
	}
}

func TestStreamFallbackBuffered(t *testing.T) {
	data := wavBytes(4000)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		// 忽略 Range，整段 200 返回。
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(data)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := openURL(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	defer st.Close()
	if st.mode != streamBuffered {
		t.Fatalf("模式 = %v，想要 buffered", st.mode)
	}
	if st.size != int64(len(data)) {
		t.Fatalf("长度 = %d，想要 %d", st.size, len(data))
	}
	got := make([]byte, len(data))
	if _, err := io.ReadFull(st, got); err != nil {
		t.Fatalf("读全量: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("全量内容不一致")
	}
	if _, err := st.Seek(100, io.SeekStart); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	part := make([]byte, 32)
	if _, err := io.ReadFull(st, part); err != nil {
		t.Fatalf("Seek 后读: %v", err)
	}
	if !bytes.Equal(part, data[100:132]) {
		t.Fatal("Seek 后内容不一致")
	}
	if hits.Load() != 1 {
		t.Fatalf("请求数 = %d，想要 1（一次拿到整首）", hits.Load())
	}
}

func TestStreamFallbackBadRange(t *testing.T) {
	data := wavBytes(2000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			http.Error(w, "no ranges", http.StatusBadRequest)
			return
		}
		w.Write(data)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := openURL(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("openURL: %v", err)
	}
	defer st.Close()
	if st.mode != streamBuffered {
		t.Fatalf("模式 = %v，想要 buffered", st.mode)
	}
	got := make([]byte, len(data))
	if _, err := io.ReadFull(st, got); err != nil {
		t.Fatalf("读全量: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatal("全量内容不一致")
	}
}

func TestPlayerOpenBufferedFallback(t *testing.T) {
	data := wavBytes(4000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(data)
	}))
	defer srv.Close()

	p := New()
	p.startPlayback = func() {}
	if err := p.Open(context.Background(), Source{URL: srv.URL}); err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer p.Close()
	if got := p.Duration(); got <= 0 {
		t.Fatalf("Duration = %v，想要 > 0", got)
	}
}
