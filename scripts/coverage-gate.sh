#!/usr/bin/env bash
# 按包覆盖率门禁：解析 `go test -cover` 的输出，逐包对比 scripts/coverage-thresholds.txt。
#
# 用法：
#   go test -race -coverprofile=cover.out ./... | tee /tmp/test.out
#   bash scripts/coverage-gate.sh /tmp/test.out
#   bash scripts/coverage-gate.sh --suggest /tmp/test.out   # 按当前实测打印建议阈值
#
# 设计：
#   - 阈值不是全局一个数：协议/解析/加密/存储层留 2pp 余量，业务层 3pp，UI/装配层 8pp。
#   - 每个有测试的包都必须有阈值条目；新增包未登记会失败，避免「新包无人看」。
#   - 无测试文件的包不产生 coverage 行，由 docs/architecture/14-testing.md 记录豁免理由。
#   - `--suggest` 只打印、不写盘；调整阈值必须人工过目并提交。
set -euo pipefail

cd "$(dirname "$0")/.." || exit 1
thresholds="scripts/coverage-thresholds.txt"
suggest=0
if [ "${1:-}" = "--suggest" ]; then
  suggest=1
  shift
fi
input="${1:--}"
if [ "$input" = "-" ]; then
  data="$(cat)"
else
  data="$(cat "$input")"
fi

# 从测试输出提取：包路径 + 语句覆盖率（无测试文件/无语句的包不出现）。
parsed="$(printf '%s\n' "$data" | sed -nE \
  's/^ok[[:space:]]+([^[:space:]]+)[[:space:]]+([0-9.]+s|\(cached\))[[:space:]]+coverage: ([0-9.]+)% of statements.*/\1 \3/p')"
if [ -z "$parsed" ]; then
  echo "coverage-gate: 输入里没有 coverage 行；请确认用了 go test -cover 并把输出传进来" >&2
  exit 2
fi

margin_for() {
  case "$1" in
    probe | probe/ui) echo 8.0 ;;
    probe/services | probe/player | probe/internal/*) echo 3.0 ;;
    *) echo 2.0 ;;
  esac
}

if [ "$suggest" -eq 1 ]; then
  echo "# 由 scripts/coverage-gate.sh --suggest 生成（余量：协议 2pp / 业务 3pp / UI·装配 8pp）"
  printf '%s\n' "$parsed" | while read -r pkg cov; do
    m="$(margin_for "$pkg")"
    awk -v p="$pkg" -v c="$cov" -v m="$m" 'BEGIN {
      t = c - m; if (t < 0) t = 0;
      printf "%s %.1f\n", p, t
    }'
  done | sort
  exit 0
fi

if [ ! -f "$thresholds" ]; then
  echo "coverage-gate: 缺少 $thresholds" >&2
  exit 2
fi

declare -A threshold
while read -r pkg val _; do
  case "$pkg" in '' | '#'*) continue ;; esac
  threshold["$pkg"]="$val"
done < "$thresholds"

status=0
count=0
while read -r pkg cov; do
  count=$((count + 1))
  want="${threshold[$pkg]:-}"
  if [ -z "$want" ]; then
    echo "::error::coverage-gate: 包 $pkg 未登记阈值；请运行 --suggest 并人工确认后加入 $thresholds"
    status=1
    continue
  fi
  if awk -v c="$cov" -v w="$want" 'BEGIN { exit !(c + 0 < w + 0) }'; then
    echo "::error::coverage-gate: $pkg 覆盖率 ${cov}% 低于阈值 ${want}%"
    status=1
  fi
done <<< "$parsed"

if [ "$status" -ne 0 ]; then
  exit 1
fi
echo "coverage-gate: $count 个有测试的包均达到分层阈值"
