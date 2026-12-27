package audiooutput

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// commandOutput 执行外部命令并返回 stdout。stderr 只用于简短错误，不写日志。
func commandOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && len(exit.Stderr) > 0 {
			reason := strings.TrimSpace(string(exit.Stderr))
			if reason != "" {
				return nil, fmt.Errorf("%s: %s", name, reason)
			}
		}
		return nil, err
	}
	return out, nil
}
