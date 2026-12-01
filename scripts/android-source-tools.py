#!/usr/bin/env python3
"""Stage SHA-256-pinned YouTube runtime files for the main Android app."""
import argparse
import hashlib
from pathlib import Path
import shutil
import subprocess
import tempfile
import urllib.request
import zipfile

MAVEN = "https://repo.maven.apache.org/maven2/io/github/junkfood02/youtubedl-android"
RUNTIME = "0.18.1"
YTDLP = "2026.11.23"
ABIS = ("arm64-v8a", "armeabi-v7a", "x86_64")
LIBRARIES = ("libpython.so", "libpython.zip.so", "libqjs.so")


def pinned(url, digest, cache):
    def verify(path):
        with path.open("rb") as inp:
            return hashlib.file_digest(inp, "sha256").hexdigest() == digest

    path = cache / url.rsplit("/", 1)[1]
    if not path.is_file() or not verify(path):
        with tempfile.NamedTemporaryFile(dir=cache, delete=False) as file:
            tmp = Path(file.name)
        try:
            with urllib.request.urlopen(url, timeout=60) as response, tmp.open("wb") as out:
                shutil.copyfileobj(response, out)
            if not verify(tmp):
                raise SystemExit(f"Digest mismatch: {path.name}")
            tmp.replace(path)
        finally:
            tmp.unlink(missing_ok=True)
    return path


def stage_ytdlp(script, asset, experimental_ejs_cache):
    if not experimental_ejs_cache:
        shutil.copyfile(script, asset)
        return

    # Patch only the verified zipapp staged for this build, not the download cache.
    member = "yt_dlp/extractor/youtube/jsc/_builtin/ejs.py"
    patch = Path(__file__).resolve().parent.parent / "patches" / "yt-dlp-android-ejs-cache.patch"
    with tempfile.TemporaryDirectory() as directory, zipfile.ZipFile(script) as source:
        source.extract(member, directory)
        subprocess.run(["patch", "--batch", "--fuzz=0", "-p1", "-i", str(patch)], cwd=directory, check=True)
        fixed = (Path(directory) / member).read_bytes()
        with script.open("rb") as inp:
            asset.write_bytes(inp.read(min(info.header_offset for info in source.infolist())))
        with zipfile.ZipFile(asset, "a") as target:
            for info in source.infolist():
                target.writestr(info, fixed if info.filename == member else source.read(info))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    parser.add_argument("--cache", type=Path, default=Path("build/android-tools-cache"))
    parser.add_argument("--experimental-ejs-cache", action="store_true")
    args = parser.parse_args()
    args.cache.mkdir(parents=True, exist_ok=True)
    aar = pinned(f"{MAVEN}/library/{RUNTIME}/library-{RUNTIME}.aar",
                 "579b5fb480892b1abc2b218c2089699d52759cc8d7ba256bf876453f0365faef", args.cache)
    script = pinned(f"https://github.com/yt-dlp/yt-dlp/releases/download/{YTDLP}/yt-dlp",
                    "e8665ed64d6b9172773e812f891fb707a0cb1ee8d9ef4fc1acb00cabee4c5256", args.cache)
    asset = args.output / "assets" / "milkfrog-tools" / "yt-dlp"
    asset.parent.mkdir(parents=True, exist_ok=True)
    stage_ytdlp(script, asset, args.experimental_ejs_cache)
    license_dir = args.output / "assets" / "licenses"
    license_dir.mkdir(parents=True, exist_ok=True)
    opencc = Path(__file__).resolve().parent.parent / "internal" / "unlock" / "opencc" / "LICENSE"
    shutil.copyfile(opencc, license_dir / "OpenCC.txt")
    with zipfile.ZipFile(aar) as archive:
        for abi in ABIS:
            for name in LIBRARIES:
                entry = f"jni/{abi}/{name}"
                dest = args.output / entry
                dest.parent.mkdir(parents=True, exist_ok=True)
                with archive.open(entry) as inp, dest.open("wb") as out:
                    shutil.copyfileobj(inp, out)


if __name__ == "__main__":
    main()
