#!/usr/bin/env python3
"""Generate RELEASE.json from the artifacts in dist/.

Usage: python3 scripts/gen-manifest.py [VERSION]
"""
import hashlib
import json
import pathlib
import re
import sys
from datetime import date

ROOT = pathlib.Path(__file__).resolve().parent.parent
DIST = ROOT / "dist"
REPO_URL = "https://github.com/terleelevanton-hash/xray-protect"

version = sys.argv[1] if len(sys.argv) > 1 else "0.1.0"

artifacts = []
for path in sorted(DIST.iterdir()):
    kind = None
    platform = arch = None
    if path.suffix == ".apk":
        m = re.match(r"Xray-protect-v(?P<ver>\d+\.\d+\.\d+)\.apk$", path.name)
        if m:
            kind, platform, arch = "android-app", "android", "universal"
    elif path.name.startswith("xray-protect-desktop-") and path.suffix == ".exe":
        m = re.match(
            r"xray-protect-desktop-v\d+\.\d+\.\d+-(?P<os>[a-z0-9]+)-(?P<arch>[a-z0-9]+)\.exe$",
            path.name,
        )
        if m:
            kind, platform, arch = "desktop-app", m.group("os"), m.group("arch")
    elif path.suffix in (".gz", ".zip"):
        m = re.match(
            r"xray-protect-(?P<ver>\d+\.\d+\.\d+)-(?P<os>[a-z0-9]+)-(?P<arch>[a-z0-9]+)"
            r"(?P<ext>\.tar\.gz|\.zip)$",
            path.name,
        )
        if m:
            kind, platform, arch = "core+panel-bundle", m.group("os"), m.group("arch")
    if not kind:
        continue
    data = path.read_bytes()
    artifacts.append({
        "name": path.name,
        "kind": kind,
        "platform": platform,
        "arch": arch,
        "size": len(data),
        "sha256": hashlib.sha256(data).hexdigest(),
        "url": f"{REPO_URL}/releases/download/v{version}/{path.name}",
    })

# core version reported by the built binary is authoritative; fall back to
# reading core/core.go
core_version = "unknown"
core_go = (ROOT / "core" / "core.go").read_text(encoding="utf-8")
m = re.search(
    r"Version_x byte = (\d+)\s+Version_y byte = (\d+)\s+Version_z byte = (\d+)",
    core_go,
)
if m:
    core_version = ".".join(m.groups())

manifest = {
    "name": "Xray-protect",
    "version": version,
    "released_at": date.today().isoformat(),
    "source": REPO_URL,
    "core": {
        "version": core_version,
        "based_on": "XTLS/Xray-core",
        "license": "MPL-2.0",
    },
    "panel": {"version": version},
    "install": {
        "linux": f"{REPO_URL}/releases/download/v{version}/xray-protect-{version}-linux-amd64.tar.gz",
        "docs": f"{REPO_URL}#быстрый-старт",
    },
    "artifacts": artifacts,
}

out = ROOT / "RELEASE.json"
out.write_text(json.dumps(manifest, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
print(f"wrote {out} ({len(artifacts)} artifacts)")
