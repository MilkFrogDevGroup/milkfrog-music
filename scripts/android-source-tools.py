#!/usr/bin/env python3
"""Build a signed, optional Android source-tools APK with no app code."""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import urllib.request
import zipfile

MAVEN = "https://repo.maven.apache.org/maven2/io/github/junkfood02/youtubedl-android"
RUNTIME = "0.18.1"
YTDLP = "2026.11.23"
COMPONENTS = (
    (f"{MAVEN}/library/{RUNTIME}/library-{RUNTIME}.aar", "579b5fb480892b1abc2b218c2089699d52759cc8d7ba256bf876453f0365faef", ("libpython.so", "libpython.zip.so", "libqjs.so")),
    (f"{MAVEN}/ffmpeg/{RUNTIME}/ffmpeg-{RUNTIME}.aar", "0a87ffa6cf912b0fe76c1a99b9107f543ee2f247935fae2c71f0822eb7bc5f49", ("libffmpeg.so", "libffprobe.so", "libffmpeg.zip.so")),
    (f"https://github.com/yt-dlp/yt-dlp/releases/download/{YTDLP}/yt-dlp", "e8665ed64d6b9172773e812f891fb707a0cb1ee8d9ef4fc1acb00cabee4c5256", ()),
)
MANIFEST = '''<manifest xmlns:android="http://schemas.android.com/apk/res/android"
    package="bond.naiwagroup.music.sourcetools" android:versionCode="1" android:versionName="1">
    <uses-sdk android:minSdkVersion="26" android:targetSdkVersion="36" />
    <application android:label="奶蛙音乐补源工具" android:hasCode="false"
        android:allowBackup="false" android:extractNativeLibs="true" />
</manifest>'''


def pinned(url, digest, cache):
    path = cache / url.rsplit("/", 1)[1]
    if not path.is_file():
        with urllib.request.urlopen(url, timeout=60) as response, path.open("wb") as out:
            shutil.copyfileobj(response, out)
    with path.open("rb") as inp:
        h = hashlib.sha256()
        for block in iter(lambda: inp.read(1 << 20), b""):
            h.update(block)
    if h.hexdigest() != digest:
        raise SystemExit(f"Digest mismatch: {path.name}")
    return path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("abi", choices=("arm64-v8a", "armeabi-v7a", "x86_64"))
    parser.add_argument("output", type=Path)
    parser.add_argument("--keystore", type=Path, required=True)
    parser.add_argument("--alias", required=True)
    parser.add_argument("--cache", type=Path, default=Path("build/android-tools-cache"))
    args = parser.parse_args()
    sdk = Path(os.environ["ANDROID_HOME"])
    build_tools = sdk / "build-tools" / "36.0.0"

    def run(tool, *params):
        suffix = (".bat" if tool == "apksigner" else ".exe") if os.name == "nt" else ""
        subprocess.run([str(build_tools / (tool + suffix)), *map(str, params)], check=True)

    args.cache.mkdir(parents=True, exist_ok=True)
    args.output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as directory:
        work = Path(directory)
        manifest = work / "AndroidManifest.xml"
        manifest.write_text(MANIFEST, encoding="utf-8")
        unsigned = work / "unsigned.apk"
        aligned = work / "aligned.apk"
        run("aapt2", "link", "-I", sdk / "platforms/android-36/android.jar", "--manifest", manifest, "-o", unsigned)
        with zipfile.ZipFile(unsigned, "a", compression=zipfile.ZIP_DEFLATED) as apk:
            for url, digest, libraries in COMPONENTS:
                path = pinned(url, digest, args.cache)
                if not libraries:
                    apk.write(path, "assets/yt-dlp")
                    continue
                with zipfile.ZipFile(path) as aar:
                    for name in libraries:
                        with aar.open(f"jni/{args.abi}/{name}") as inp, apk.open(f"lib/{args.abi}/{name}", "w") as out:
                            shutil.copyfileobj(inp, out)
        run("zipalign", "-f", "4", unsigned, aligned)
        key_pass = "MYGO_ANDROID_KEY_PASSWORD" if os.environ.get("MYGO_ANDROID_KEY_PASSWORD") else "MYGO_ANDROID_KEYSTORE_PASSWORD"
        run("apksigner", "sign", "--ks", args.keystore, "--ks-key-alias", args.alias,
            "--ks-pass", "env:MYGO_ANDROID_KEYSTORE_PASSWORD", "--key-pass", "env:" + key_pass,
            "--out", args.output, aligned)
        run("apksigner", "verify", args.output)


if __name__ == "__main__":
    main()
