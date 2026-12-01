"""Set the single source of truth for the app version from the CI ref.

Usage:
    python scripts/ci-version.py          # auto-detect from GITHUB_REF/GITHUB_SHA
    python scripts/ci-version.py v1.2.3   # explicit tag version

Writes the same version to mygo.json (package metadata / artifact names) and
internal/version/VERSION (embedded into the binary, shown on the About page).
Never overwrites either file when the computed version is empty; CI always
supplies one, but local ad-hoc runs stay untouched.
"""

import json
import os
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CONFIG = ROOT / "mygo.json"
VERSION_FILE = ROOT / "internal" / "version" / "VERSION"


def version_from_env() -> str:
    ref = os.environ.get("GITHUB_REF", "")
    if ref.startswith("refs/tags/v"):
        return ref[len("refs/tags/"):].lstrip("v")
    sha = os.environ.get("GITHUB_SHA", "")[:7]
    if ref.startswith("refs/heads/") and sha:
        return f"0.1.0-dev.{sha}"
    return ""


def main() -> int:
    version = sys.argv[1].lstrip("v") if len(sys.argv) > 1 else version_from_env()
    if not version:
        print("ci-version: no version computed; leaving version files unchanged")
        return 0

    data = json.loads(CONFIG.read_text(encoding="utf-8"))
    old = data.get("version", "")
    data["version"] = version
    CONFIG.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    if VERSION_FILE.exists():
        VERSION_FILE.write_text(version + "\n", encoding="utf-8")
    print(f"ci-version: mygo.json + VERSION {old} -> {version}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
