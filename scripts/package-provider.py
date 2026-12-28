"""Build portable, private test packages. Only build hosts need Go and Python."""

import argparse
import hashlib
import io
import os
from pathlib import Path
import subprocess
import tarfile
from tempfile import TemporaryDirectory
from zipfile import ZIP_DEFLATED, ZipFile


ROOT = Path(__file__).resolve().parents[1]
PROVIDER = ROOT / "agents" / "provider"
VERSION = "0.23.0-private"
TARGETS = ("windows-amd64", "linux-amd64", "linux-arm64", "darwin-arm64")
LAUNCH = b"""#!/bin/sh
set -eu
cd "$(dirname "$0")"
echo 'Provider console: http://127.0.0.1:9091/#setup'
./hyperlooms-agent &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' INT TERM EXIT
sleep 2
if kill -0 "$pid" 2>/dev/null; then
  if [ -x /usr/bin/open ] && [ "$(uname)" = Darwin ]; then
    /usr/bin/open 'http://127.0.0.1:9091/#setup' || true
  elif [ -x /usr/bin/xdg-open ]; then
    /usr/bin/xdg-open 'http://127.0.0.1:9091/#setup' || true
  fi
fi
wait "$pid"
trap - INT TERM EXIT
"""


def build(target, dest, commit):
    system, arch = target.split("-")
    env = dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="0")
    prefix = f"Hyperlooms-Provider-{VERSION}-{target}"
    with TemporaryDirectory(prefix="hl-provider-") as tmp:
        files = {}
        tools = ["hyperlooms-agent"]
        if system == "windows":
            tools.append("hyperlooms-launcher")
        for tool in tools:
            name = tool + (".exe" if system == "windows" else "")
            binary = Path(tmp) / name
            flags = f"-s -w -X main.version={VERSION} -X main.commit={commit}"
            if tool == "hyperlooms-launcher":
                flags += " -H=windowsgui"
            subprocess.run(
                ["go", "build", "-p", "2", "-mod=readonly", "-trimpath", "-ldflags", flags,
                 "-o", str(binary), "./cmd/" + tool],
                cwd=PROVIDER, env=env, check=True,
            )
            files[name] = binary.read_bytes()
        if system == "windows":
            path = dest / (prefix + ".zip")
            with ZipFile(path, "w", ZIP_DEFLATED) as archive:
                for name, data in files.items():
                    archive.writestr(name, data)
        else:
            path = dest / (prefix + ".tar.gz")
            files["Start.command" if system == "darwin" else "start.sh"] = LAUNCH
            with tarfile.open(path, "w:gz") as archive:
                for name, data in files.items():
                    info = tarfile.TarInfo(prefix + "/" + name)
                    info.mode = 0o755
                    info.size = len(data)
                    archive.addfile(info, io.BytesIO(data))
    checksum = hashlib.sha256(path.read_bytes()).hexdigest()
    (dest / (path.name + ".sha256")).write_text(f"{checksum}  {path.name}\n", encoding="ascii")
    print(path.name, checksum, flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--target", choices=TARGETS, action="append")
    args = parser.parse_args()
    rev = subprocess.check_output(["git", "rev-parse", "--short", "HEAD"], cwd=ROOT, text=True).strip()
    if subprocess.check_output(["git", "status", "--porcelain", "--", "agents/provider"], cwd=ROOT):
        rev += "-local"
    output = ROOT / "dist"
    output.mkdir(exist_ok=True)
    for target in args.target or TARGETS:
        build(target, output, rev)
