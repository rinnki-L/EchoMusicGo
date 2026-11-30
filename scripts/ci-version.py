"""Set mygo.json's version from the CI ref, so artifacts carry the right version.

Usage:
    python scripts/ci-version.py          # auto-detect from GITHUB_REF/GITHUB_SHA
    python scripts/ci-version.py v1.2.3   # explicit tag version

Never overwrites mygo.json when the computed version is empty; CI always
supplies one, but local ad-hoc runs stay untouched.
"""

import json
import os
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CONFIG = ROOT / "mygo.json"


def version_from_env() -> str:
    ref = os.environ.get("GITHUB_REF", "")
    if ref.startswith("refs/tags/v"):
        return ref[len("refs/tags/"):].lstrip("v")
    sha = os.environ.get("GITHUB_SHA", "")[:7]
    if ref.startswith("refs/heads/") and sha:
        branch = ref[len("refs/heads/"):]
        return f"0.1.0-dev.{sha}" if branch == "main" else f"0.1.0-dev.{sha}"
    return ""


def main() -> int:
    version = sys.argv[1].lstrip("v") if len(sys.argv) > 1 else version_from_env()
    if not version:
        print("ci-version: no version computed; leaving mygo.json unchanged")
        return 0

    data = json.loads(CONFIG.read_text(encoding="utf-8"))
    old = data.get("version", "")
    data["version"] = version
    CONFIG.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"ci-version: mygo.json version {old} -> {version}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
