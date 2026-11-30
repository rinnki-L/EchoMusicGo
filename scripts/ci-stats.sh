#!/usr/bin/env bash
# 把仓库的进度数字打印成 Markdown，供 CI 写进 $GITHUB_STEP_SUMMARY。
#
# 数字口径固定在这里，文档引用本节即可，避免 AGENTS.md / 各架构文档各写一份
# 然后互相漂移（历史上出现过 143 / 65 两个过期数字并存）。
#
# 用法：
#   bash scripts/ci-stats.sh            # 打印 Markdown 表格
#   bash scripts/ci-stats.sh >> "$GITHUB_STEP_SUMMARY"
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1

test_files=$(find . -name '*_test.go' -not -path './.git/*' | wc -l | tr -d ' ')
test_funcs=$(grep -rh '^func Test' . --include='*_test.go' 2>/dev/null | wc -l | tr -d ' ')
go_files=$(find . -name '*.go' -not -path './.git/*' | wc -l | tr -d ' ')
# 注册表 SnakeName 是 operation 的唯一事实源（api/registry_test.go 机检其与目录一致）。
ops=$(grep -rn 'SnakeName:' api/ --include='*.go' | grep -v _test | wc -l | tr -d ' ')

pkgs=$(go list ./... 2>/dev/null | wc -l | tr -d ' ')
# 用 go list 判断「有没有测试文件」，不重复跑一遍测试（测试由 go test 步骤负责）。
notest_list=$(go list -f '{{if and (not .TestGoFiles) (not .XTestGoFiles)}}{{.ImportPath}}{{end}}' ./... 2>/dev/null)
notest=$(printf '%s\n' "$notest_list" | grep -c . || true)
ok=$((pkgs - notest))

cat <<EOF
### 进度数字（\`scripts/ci-stats.sh\`）

| 指标 | 数值 | 口径 |
| --- | --- | --- |
| 测试文件 | $test_files | \`find . -name '*_test.go' -not -path './.git/*'\` |
| 测试函数 | $test_funcs | \`grep -rh '^func Test'\` |
| Go 文件 | $go_files | \`find . -name '*.go'\` |
| 已注册 operation | $ops | \`grep -rn 'SnakeName:' api/\`（排除 \`_test.go\`） |
| Go 包 | $pkgs | \`go list ./...\` |
| 有测试的包 | $ok | 包总数 − 无测试文件的包 |
| 无测试文件的包 | $notest | \`go list -f '{{if and (not .TestGoFiles) (not .XTestGoFiles)}}…'\` |
EOF

if [ "$notest" -gt 0 ]; then
  echo
  echo "<details><summary>无测试文件的包（会随并行开发变化）</summary>"
  echo
  printf '%s\n' "$notest_list" | grep . | sed 's/^/- `/; s/$/`/'
  echo
  echo "</details>"
fi
