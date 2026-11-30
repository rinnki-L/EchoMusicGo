#!/usr/bin/env bash
# 上游协议增量检查：对照 api/API_BASELINE.json 的哈希，判断上游哪些协议文件变了。
# 用法：
#   bash tools/check-upstream.sh           # 哈希对照（默认）
#   bash tools/check-upstream.sh --diff    # 额外输出 470c938..HEAD 的协议增量（需 unshallow）
# 见 docs/architecture/04-upstream-sync.md。
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASELINE="$ROOT/api/API_BASELINE.json"
UPSTREAM="$ROOT/../EchoMusicNext"

if [ ! -f "$BASELINE" ]; then
  echo "[check-upstream] 缺少 $BASELINE" >&2
  exit 2
fi
if [ ! -d "$UPSTREAM/crates/echo-api" ]; then
  echo "[check-upstream] 上游副本不存在: $UPSTREAM" >&2
  exit 2
fi

# 用 python（而非 python3，后者在 Windows 可能是 Store 占位符）解析 JSON 并算哈希。
PYBIN="${PYTHON:-python}"
if ! command -v "$PYBIN" >/dev/null 2>&1; then
  echo "[check-upstream] 需要 python（设置 PYTHON 环境变量可覆盖）" >&2
  exit 2
fi

"$PYBIN" - "$BASELINE" "$UPSTREAM" "${1:-}" <<'PY'
import hashlib, json, pathlib, subprocess, sys

baseline_path = pathlib.Path(sys.argv[1])
upstream = pathlib.Path(sys.argv[2])
mode = sys.argv[3]

data = json.loads(baseline_path.read_text(encoding="utf-8"))
commit = data["baseline_commit"][:8]
version = data["baseline_version"]
print(f"[check-upstream] baseline {commit} (v{version})")

changed, missing = 0, []
for rel, want in data["watch_files"].items():
    f = upstream / rel
    if not f.exists():
        print(f"  MISSING {rel}")
        missing.append(rel)
        continue
    got = hashlib.sha256(f.read_bytes()).hexdigest()
    if got != want:
        changed += 1
        print(f"  CHANGED {rel}")
        print(f"          want {want[:16]}…  got {got[:16]}…")

# 端点数量对照
mod_dir = upstream / "crates/echo-api/src/module"
mods = sorted(p.stem for p in mod_dir.glob("*.rs") if p.stem != "mod")
want_n = data["counts_at_baseline"]["endpoint_modules"]
if len(mods) != want_n:
    print(f"  MODULE COUNT {want_n} → {len(mods)}  (新增/删除端点需同步 registry)")
    changed += 1

if missing:
    print(f"[check-upstream] {len(missing)} 个受监控文件缺失")
    sys.exit(2)

if mode == "--diff":
    try:
        out = subprocess.run(
            ["git", "-C", str(upstream), "diff", "--name-only",
             data["baseline_commit"] + "..HEAD", "--", "crates/echo-api/", "docs/"],
            capture_output=True, text=True, timeout=30,
        )
        if out.returncode != 0:
            print("  (无法做历史 diff：上游可能是 shallow clone，需 git fetch --unshallow)")
            print(f"    git: {out.stderr.strip()[:200]}")
        else:
            files = [x for x in out.stdout.splitlines() if x.strip()]
            if files:
                print("  --- 协议增量文件 ---")
                for f in files:
                    print(f"    {f}")
            else:
                print("  (无协议增量)")
    except Exception as e:
        print(f"  (git diff 失败: {e})")

if changed:
    print(f"[check-upstream] {changed} 处变化 → 需人工评估并同步 Go 侧")
    sys.exit(1)
print("[check-upstream] 协议面无变化 ✓")
PY
