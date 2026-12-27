//go:build unix

package platform

// 单实例守卫：以数据目录内的 flock 保证「每用户每数据目录仅一个进程」，第二个
// 进程通过 Unix domain socket 把「激活/打开链接」转发给主进程后退出。语义参照
// 上游 b46fd2f services/platform/SingleInstance.cpp（QLockFile + QLocalServer），
// 这里用标准库 flock + net.UnixListener 等价实现。
//
// 边界：只做「重复启动聚焦已有 + 转发 URL」，不复制上游的 QLocalSocket 编码。

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Result 是单实例获取结果。
type Result int

const (
	// Primary 表示本进程成为唯一实例，继续启动。
	Primary Result = iota
	// Activated 表示已有实例并已把激活/链接转发过去，本进程应退出。
	Activated
	// Failed 表示获取实例锁失败（无法判定），调用方可选择继续或退出。
	Failed
)

const (
	instanceLockName = "instance.lock"
	instanceSockName = "instance.sock"
	activateTimeout  = 5 * time.Second
	maxPayloadBytes  = 8192
)

// Instance 是主实例持有的锁 + 本地服务端点。
type Instance struct {
	dir      string
	lockFile *os.File
	sock     *net.UnixListener
	sockPath string

	mu       sync.Mutex
	activate func(url string)
	pending  []string
	closed   bool
	closeOne sync.Once
}

// Acquire 尝试成为唯一实例。dir 为数据目录；openURL 非空时第二个进程会把它
// 转发给主进程。返回 Activated 时 inst 为 nil，调用方应退出。
func Acquire(dir, openURL string) (Result, *Instance, error) {
	if dir == "" {
		return Failed, nil, errors.New("platform: 数据目录为空")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Failed, nil, err
	}
	lockPath := filepath.Join(dir, instanceLockName)
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return Failed, nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		// 锁被占用：作为第二实例转发激活后退出。
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			f.Close()
			if ferr := forwardActivation(dir, openURL); ferr != nil {
				return Failed, nil, ferr
			}
			return Activated, nil, nil
		}
		f.Close()
		return Failed, nil, err
	}
	// 成为主实例：建立本地 socket。先清理崩溃残留的 socket 文件。
	sockPath := filepath.Join(dir, instanceSockName)
	if _, err := os.Stat(sockPath); err == nil {
		_ = os.Remove(sockPath)
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		f.Close()
		return Failed, nil, err
	}
	_ = os.Chmod(sockPath, 0o600)
	inst := &Instance{dir: dir, lockFile: f, sockPath: sockPath}
	inst.sock = ln.(*net.UnixListener)
	go inst.serve()
	return Primary, inst, nil
}

// isURL forward payload.
func forwardActivation(dir, openURL string) error {
	sockPath := filepath.Join(dir, instanceSockName)
	deadline := time.Now().Add(activateTimeout)
	var lastErr error
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("unix", sockPath, 200*time.Millisecond)
		if err != nil {
			lastErr = err
			time.Sleep(20 * time.Millisecond)
			continue
		}
		payload := "activate\n"
		if openURL != "" {
			payload = "open-url " + openURL + "\n"
		}
		_ = conn.SetDeadline(time.Now().Add(activateTimeout))
		if _, err := conn.Write([]byte(payload)); err != nil {
			conn.Close()
			return err
		}
		reply := make([]byte, len("accepted\n"))
		n, _ := conn.Read(reply)
		conn.Close()
		if string(reply[:n]) == "accepted\n" {
			return nil
		}
		lastErr = errors.New("platform: 已有实例未应答")
	}
	if lastErr == nil {
		lastErr = errors.New("platform: 已有实例未响应")
	}
	return lastErr
}

func (i *Instance) serve() {
	for {
		conn, err := i.sock.Accept()
		if err != nil {
			i.mu.Lock()
			closed := i.closed
			i.mu.Unlock()
			if closed {
				return
			}
			continue
		}
		go i.handle(conn)
	}
}

func (i *Instance) handle(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(activateTimeout))
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil || len(line) > maxPayloadBytes || !strings.HasSuffix(line, "\n") {
		return
	}
	body := strings.TrimSuffix(line, "\n")
	url := ""
	switch {
	case body == "activate":
	case strings.HasPrefix(body, "open-url "):
		url = strings.TrimSpace(strings.TrimPrefix(body, "open-url "))
	default:
		return
	}
	i.dispatch(url)
	if _, err := conn.Write([]byte("accepted\n")); err != nil {
		return
	}
}

func (i *Instance) dispatch(url string) {
	i.mu.Lock()
	if i.activate == nil {
		if len(i.pending) < 16 {
			i.pending = append(i.pending, url)
		}
		i.mu.Unlock()
		return
	}
	fn := i.activate
	i.mu.Unlock()
	fn(url)
}

// OnActivate 注册激活回调；注册前到达的请求会立即补齐。fn 接收转发来的 URL
// （仅聚焦时为空串）。
func (i *Instance) OnActivate(fn func(url string)) {
	if i == nil {
		return
	}
	i.mu.Lock()
	i.activate = fn
	pending := i.pending
	i.pending = nil
	i.mu.Unlock()
	for _, url := range pending {
		fn(url)
	}
}

// Close 关闭端点、删除 socket 并释放锁。
func (i *Instance) Close() error {
	if i == nil {
		return nil
	}
	var err error
	i.closeOne.Do(func() {
		i.mu.Lock()
		i.closed = true
		i.mu.Unlock()
		if i.sock != nil {
			_ = i.sock.Close()
		}
		_ = os.Remove(i.sockPath)
		if i.lockFile != nil {
			_ = syscall.Flock(int(i.lockFile.Fd()), syscall.LOCK_UN)
			err = i.lockFile.Close()
		}
	})
	return err
}

// DataDir 返回单实例使用的数据目录（与日志/崩溃目录同根）。
func DataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("platform: 无法确定配置目录: %w", err)
	}
	return filepath.Join(base, "echo-music-go"), nil
}
