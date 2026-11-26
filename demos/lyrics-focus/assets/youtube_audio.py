"""Download a separate YouTube audio track, never transcode or demux with FFmpeg."""
import argparse
import json
import os
from pathlib import Path
from urllib.parse import urlparse

# No fallback to a combined video, HLS, unknown codec, or FFmpeg downloader.
AUDIO_FORMAT = (
    "bestaudio[ext=m4a][vcodec=none][acodec!=none][protocol=https]/"
    "bestaudio[ext=webm][vcodec=none][acodec!=none][protocol=https]"
)


def options(output, quickjs=None):
    opts = {
        "format": AUDIO_FORMAT,
        "outtmpl": str(Path(output) / "audio.%(ext)s"),
        "noplaylist": True,
        "quiet": True,
        "noprogress": True,
        "no_warnings": True,
        "fixup": "never",
        "postprocessors": [],
        "external_downloader": {"default": "native"},
        "socket_timeout": 20,
        "retries": 1,
        "fragment_retries": 1,
        "overwrites": True,
        "continuedl": False,
        "cachedir": False,
        "js_runtimes": {"quickjs": {"path": quickjs}} if quickjs else {},
        "remote_components": set(),
    }
    return opts


def validate_selection(info):
    if info.get("vcodec") != "none" or info.get("acodec") in (None, "none"):
        raise ValueError("需要独立音轨；不回退到含视频文件，不调用 FFmpeg 拆轨")
    if info.get("ext") not in ("m4a", "webm") or info.get("protocol") != "https":
        raise ValueError("需要可直接下载的 M4A/WebM 音轨")
    if info.get("requested_formats") or info.get("entries") or info.get("is_live"):
        raise ValueError("不支持合并格式、播放列表或直播")


def download(url, output, quickjs=None):
    from yt_dlp import YoutubeDL
    parsed = urlparse(url)
    if parsed.scheme != "https" or parsed.hostname not in (
        "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be"
    ):
        raise ValueError("请输入 HTTPS YouTube 视频地址")
    Path(output).mkdir(parents=True, exist_ok=True)
    with YoutubeDL(options(output, quickjs)) as ydl:
        # Inspect selected format before downloading: no combined-video fallback.
        info = ydl.extract_info(url, download=False)
        validate_selection(info)
        info = ydl.process_ie_result(info, download=True)
        validate_selection(info)
        path = Path(ydl.prepare_filename(info)).resolve()
    if path.parent != Path(output).resolve() or not path.is_file() or path.stat().st_size == 0:
        raise ValueError("音轨下载未完成")
    return {"path": str(path), "format_id": info["format_id"], "ext": info["ext"],
            "acodec": info["acodec"], "vcodec": info["vcodec"],
            "duration": info.get("duration"), "bytes": path.stat().st_size}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--probe", action="store_true")
    parser.add_argument("--url")
    parser.add_argument("--output")
    parser.add_argument("--quickjs")
    args = parser.parse_args()
    if args.probe:
        import certifi
        import yt_dlp.version
        from importlib.metadata import version
        print(json.dumps({"yt_dlp": yt_dlp.version.__version__,
                          "ejs": version("yt-dlp-ejs"), "ca": os.path.isfile(certifi.where())}))
    else:
        if not args.url or not args.output:
            parser.error("--url and --output are required")
        print(json.dumps(download(args.url, args.output, args.quickjs)))


if __name__ == "__main__":
    main()
