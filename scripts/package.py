"""Build self-contained launchers, never archive local user profiles."""
import hashlib
import os
from pathlib import Path
import re
import subprocess
import zipfile

root = Path(__file__).resolve().parent.parent
os.chdir(root)
version = re.search(r'const version = "([0-9.]+)"', Path("deploy.go").read_text()).group(1)
dest = Path("dist")
dest.mkdir(exist_ok=True)
checksums = []
for system in ("windows", "darwin", "linux"):
    for cpu in ("amd64", "arm64"):
        name = f"CageX-{version}-{system}-{cpu}"
        binary = "CageX.exe" if system == "windows" else "CageX"
        target = dest / binary
        subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", str(target), "."],
                       env=dict(os.environ, CGO_ENABLED="0", GOOS=system, GOARCH=cpu), check=True)
        archive = dest / (name + ".zip")
        with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as z:
            def add(path, data, mode=0o644):
                info = zipfile.ZipInfo("CageX/" + path)
                info.create_system = 3
                info.external_attr = (0o100000 | mode) << 16
                z.writestr(info, data, compress_type=zipfile.ZIP_DEFLATED)
            add(binary, target.read_bytes(), 0o755)
            for doc in ("LICENSE", "README.md", "docs/desktop.png", "docs/claude-linux.png",
                        "bundle/security/LICENSE", "bundle/security/README.md"):
                add(doc, Path(doc).read_bytes())
            if system == "darwin":
                add("Start.command", '#!/bin/sh\ncd "$(dirname "$0")" || exit 1\nexec ./CageX\n', 0o755)
            if system == "windows":
                add("Start.bat", '@echo off\r\nchcp 65001 >nul\r\n"%~dp0CageX.exe"\r\nif errorlevel 1 pause\r\n')
        target.unlink()
        with zipfile.ZipFile(archive) as z:
            assert z.testzip() is None
        checksums.append(hashlib.sha256(archive.read_bytes()).hexdigest() + "  " + archive.name)
        print(name, flush=True)
(dest / "SHA256SUMS").write_text("\n".join(checksums) + "\n")
