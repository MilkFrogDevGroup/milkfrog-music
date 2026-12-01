#!/usr/bin/env python3
"""Fail a release if a main Android artifact ships the optional runtimes."""
import sys
from pathlib import Path
from zipfile import ZipFile

artifacts = [Path(p) for p in sys.argv[1:] if Path(p).suffix in (".apk", ".aab")]
if not artifacts:
    raise SystemExit("No Android artifact to verify")
for path in artifacts:
    size = path.stat().st_size
    if path.suffix == ".apk" and size >= 32_000_000:
        raise SystemExit(f"{path}: primary APK must be smaller than 32 MB ({size} bytes)")
    with ZipFile(path) as apk:
        shipped = {name.rsplit("/", 1)[-1] for name in apk.namelist()}
    optional = shipped & {"libpython.so", "libpython.zip.so", "libffmpeg.so", "libffmpeg.zip.so",
                          "libffprobe.so", "libqjs.so", "yt-dlp"}
    if optional:
        raise SystemExit(f"{path}: unexpected packaged source tools: {sorted(optional)}")
    print(f"{path}: {size} bytes, no optional source tools")
