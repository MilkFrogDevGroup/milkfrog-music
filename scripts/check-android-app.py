#!/usr/bin/env python3
"""Check that every Android ABI ships the direct-audio runtime, without FFmpeg."""
import argparse
from pathlib import Path, PurePosixPath
from zipfile import ZipFile

ABIS = {"arm64-v8a", "armeabi-v7a", "x86_64"}
RUNTIME = {"libmygoapp.so", "libpython.so", "libpython.zip.so", "libqjs.so"}

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--abi", choices=sorted(ABIS), help="ABI of a per-architecture build")
parser.add_argument("artifacts", type=Path, nargs="+")
args = parser.parse_args()
expected = {args.abi} if args.abi else ABIS
artifacts = [p for p in args.artifacts if p.suffix in (".apk", ".aab")]
if not artifacts:
    raise SystemExit("No Android artifact to verify")
for path in artifacts:
    bundle = path.suffix == ".aab"
    size = path.stat().st_size
    if not bundle and args.abi and size >= 42_000_000:
        raise SystemExit(f"{path}: primary APK must be smaller than 42 MB ({size} bytes)")
    with ZipFile(path) as archive:
        names = set(archive.namelist())
    base = "base/" if bundle else ""
    if f"{base}assets/milkfrog-tools/yt-dlp" not in names:
        raise SystemExit(f"{path}: missing bundled yt-dlp script")
    forbidden = {name for name in names if PurePosixPath(name).name.startswith(("libffmpeg", "libffprobe"))}
    if forbidden:
        raise SystemExit(f"{path}: unexpected FFmpeg payload: {sorted(forbidden)}")
    lib_prefix = f"{base}lib/"
    shipped = {name[len(lib_prefix):].split("/")[0] for name in names if name.startswith(lib_prefix) and name.endswith(".so")}
    if shipped != expected:
        raise SystemExit(f"{path}: unexpected ABI set: {sorted(shipped)}")
    for abi in shipped:
        missing = {lib for lib in RUNTIME if f"{lib_prefix}{abi}/{lib}" not in names}
        if missing:
            raise SystemExit(f"{path}: missing runtime for {abi}: {sorted(missing)}")
    print(f"{path}: {size} bytes, bundled YouTube runtime for {', '.join(sorted(shipped))}, no FFmpeg")
