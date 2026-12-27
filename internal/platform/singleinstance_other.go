//go:build !unix

package platform

// 非 unix 平台暂不做单实例（Windows 的命名互斥/管道与 macOS 的分布式锁需另写）。
// 返回 Primary 让应用正常启动；诚实降级，不伪造单实例。
import (
	"fmt"
	"os"
	"path/filepath"
)

// Result 是单实例获取结果。
type Result int

const (
	Primary Result = iota
	Activated
	Failed
)

// Instance 在非 unix 平台上无实际端点。
type Instance struct{}

// Acquire 在非 unix 平台上直接返回 Primary（不做单实例）。
func Acquire(dir, openURL string) (Result, *Instance, error) { return Primary, &Instance{}, nil }

// OnActivate 空实现。
func (i *Instance) OnActivate(fn func(url string)) {}

// Close 空实现。
func (i *Instance) Close() error { return nil }

// DataDir 返回应用数据目录。
func DataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("platform: 无法确定配置目录: %w", err)
	}
	return filepath.Join(base, "echo-music-go"), nil
}
