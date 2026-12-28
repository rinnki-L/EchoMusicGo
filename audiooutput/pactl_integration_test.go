package audiooutput

// 真实 pactl 参数解析回归：pactl 17 不接受 `set-default-sink -- <sink>`，
// `--` 必须放在子命令之前。这里只执行无效 sink/index，确认参数被解析而不是
// 报「You have to specify ...」；不在测试里切换真实声卡。

import (
	"os/exec"
	"strings"
	"testing"
)

func TestPactlDoubleDashBeforeSubcommandParses(t *testing.T) {
	path, err := exec.LookPath("pactl")
	if err != nil {
		t.Skip("pactl 不在 PATH，跳过真实参数解析测试")
	}
	cases := [][]string{
		{"--", "set-default-sink", "__echomusic_no_such_sink__"},
		{"--", "move-sink-input", "2147483647", "__echomusic_no_such_sink__"},
	}
	for _, args := range cases {
		out, _ := exec.Command(path, args...).CombinedOutput()
		lower := strings.ToLower(string(out))
		if strings.Contains(lower, "you have to specify") {
			t.Fatalf("pactl %v 未通过参数解析: %s", args, strings.TrimSpace(string(out)))
		}
	}
}
