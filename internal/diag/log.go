package diag

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 队列语义对齐上游 echo-log（lib.rs:10,109-136）：有界 512、满即计数丢弃、
// 生产者零 I/O、单消费者批量 drain（64/次）、50ms 落盘。
const (
	queueCapacity = 512
	batchSize     = 64
	flushInterval = 50 * time.Millisecond
)

// Level 是日志级别，数值越大越严重。
type Level int8

const (
	Debug Level = iota
	Info
	Warn
	Error
)

func (l Level) String() string {
	switch l {
	case Debug:
		return "debug"
	case Warn:
		return "warn"
	case Error:
		return "error"
	default:
		return "info"
	}
}

// Entry 是一条结构化日志。Message 在落盘时才脱敏，生产者不做格式化。
type Entry struct {
	Time    time.Time `json:"t"`
	Level   string    `json:"level"`
	Target  string    `json:"target"`
	Message string    `json:"msg"`
}

// Logger 是非阻塞结构化日志器。零值不可用，用 NewLogger 构造。
type Logger struct {
	ch      chan Entry
	stop    chan struct{}
	done    chan struct{}
	path    string
	level   atomic.Int32
	dropped atomic.Uint64
	once    sync.Once
}

// NewLogger 启动消费者 goroutine。path 为空表示「只入队不落盘」（用于无配置目录时降级）。
func NewLogger(path string, min Level) *Logger {
	l := &Logger{
		ch:   make(chan Entry, queueCapacity),
		stop: make(chan struct{}),
		done: make(chan struct{}),
		path: path,
	}
	l.level.Store(int32(min))
	go l.run()
	return l
}

// Log 只做一次非阻塞入队：队列满时计数并丢弃，绝不等待生产者。
func (l *Logger) Log(level Level, target, msg string) {
	if int32(level) < l.level.Load() {
		return
	}
	select {
	case l.ch <- Entry{Time: time.Now(), Level: level.String(), Target: target, Message: msg}:
	default:
		l.dropped.Add(1)
	}
}

func (l *Logger) Debug(target, msg string) { l.Log(Debug, target, msg) }
func (l *Logger) Info(target, msg string)  { l.Log(Info, target, msg) }
func (l *Logger) Warn(target, msg string)  { l.Log(Warn, target, msg) }
func (l *Logger) Error(target, msg string) { l.Log(Error, target, msg) }

// SetLevel 调整最低级别；已入队的记录不受影响（对齐 echo-log:179-201）。
func (l *Logger) SetLevel(min Level) { l.level.Store(int32(min)) }

// Dropped 返回因队列满而丢弃的条数。
func (l *Logger) Dropped() uint64 { return l.dropped.Load() }

// Close 排空队列并关闭落盘文件；可安全重复调用。
func (l *Logger) Close() {
	l.once.Do(func() {
		close(l.stop)
		<-l.done
	})
}

// run 是唯一触碰文件的地方。批量取 64 条后一次写出，定时 flush。
func (l *Logger) run() {
	defer close(l.done)
	var f *os.File
	var w *bufio.Writer
	if l.path != "" {
		var err error
		f, err = os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			f = nil // 落盘不可用时降级为内存丢弃，不影响生产者
		} else {
			defer f.Close()
			w = bufio.NewWriterSize(f, 64*1024)
			defer w.Flush()
		}
	}
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	buf := make([]Entry, 0, batchSize)
	for {
		buf = l.collect(buf)
		if len(buf) > 0 && w != nil {
			for _, e := range buf {
				writeEntry(w, e)
			}
			buf = buf[:0]
		}
		select {
		case <-ticker.C:
			if w != nil {
				w.Flush()
			}
			l.reportDropped(w)
		case <-l.stop:
			// 收尾：无阻塞排空剩余记录后再返回。
			for {
				select {
				case e := <-l.ch:
					buf = append(buf, e)
				default:
					if w != nil {
						for _, e := range buf {
							writeEntry(w, e)
						}
						w.Flush()
					}
					return
				}
			}
		}
	}
}

// collect 先阻塞等第一条，再最多凑满 64 条；stop 也能打断首条等待。
func (l *Logger) collect(buf []Entry) []Entry {
	buf = buf[:0]
	select {
	case e := <-l.ch:
		buf = append(buf, e)
	case <-l.stop:
		return buf
	}
	for len(buf) < batchSize {
		select {
		case e := <-l.ch:
			buf = append(buf, e)
		default:
			return buf
		}
	}
	return buf
}

func writeEntry(w io.Writer, e Entry) {
	out := Entry{
		Time:    e.Time,
		Level:   e.Level,
		Target:  safeTarget(e.Target),
		Message: Redact(e.Message),
	}
	b, err := json.Marshal(out)
	if err != nil {
		return
	}
	w.Write(b)
	w.Write([]byte{'\n'})
}

func (l *Logger) reportDropped(w io.Writer) {
	n := l.dropped.Swap(0)
	if n == 0 || w == nil {
		return
	}
	writeEntry(w, Entry{
		Time:    time.Now(),
		Level:   Warn.String(),
		Target:  "diag",
		Message: fmt.Sprintf("dropped %d entries: bounded log queue full", n),
	})
}

var (
	defaultOnce sync.Once
	defaultLog  *Logger
)

// Default 返回全局日志器（懒初始化）。配置目录不可用时退化为只入队不落盘。
func Default() *Logger {
	defaultOnce.Do(func() {
		// go test 的二进制名以 .test 结尾：避免测试污染真实用户日志目录。
		if strings.HasSuffix(os.Args[0], ".test") {
			defaultLog = NewLogger("", Info)
			return
		}
		path, err := DefaultLogPath()
		if err != nil {
			defaultLog = NewLogger("", Info)
			return
		}
		defaultLog = NewLogger(path, Info)
	})
	return defaultLog
}

// CloseDefault 供进程退出前排空全局日志器。
func CloseDefault() { Default().Close() }

// stdLogWriter 把标准库 log 的输出接进结构化日志；原始行先脱敏再镜像到 stderr。
type stdLogWriter struct{}

func (stdLogWriter) Write(p []byte) (int, error) {
	line := string(p)
	Default().Log(Info, "stdlog", line)
	fmt.Fprint(os.Stderr, Redact(line))
	return len(p), nil
}

// StdLogWriter 返回一个 io.Writer，可传给 log.SetOutput。
// ui 包 init 里接管标准 log，这样既有 log.Printf 无需逐处改写即获得落盘与脱敏。
func StdLogWriter() io.Writer { return stdLogWriter{} }
