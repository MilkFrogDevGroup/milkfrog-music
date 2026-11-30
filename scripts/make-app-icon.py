#!/usr/bin/env python3
"""Crop logo.png's outer white padding with FFmpeg; keep interior whites intact."""

from collections import deque
import json
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "resources/logo.png"
OUTPUT = ROOT / "resources/milkfrog.png"


def main():
    info = json.loads(subprocess.check_output([
        "ffprobe", "-v", "error", "-select_streams", "v:0",
        "-show_entries", "stream=width,height", "-of", "json", str(SOURCE),
    ]))["streams"][0]
    width, height = info["width"], info["height"]
    rgb = subprocess.check_output([
        "ffmpeg", "-v", "error", "-i", str(SOURCE),
        "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1",
    ])
    # Only remove near-white pixels connected to the outside. A global color
    # key would also punch holes in the illustration's pale details.
    alpha = bytearray([255]) * (width * height)
    border = set(range(width)) | set(range((height - 1) * width, height * width))
    border |= set(range(0, width * height, width))
    border |= set(range(width - 1, width * height, width))
    pending = deque(border)
    visited = bytearray(width * height)
    while pending:
        i = pending.popleft()
        if visited[i]:
            continue
        visited[i] = 1
        pixel = rgb[i * 3:i * 3 + 3]
        if min(pixel) < 248 or max(pixel) - min(pixel) > 8:
            continue
        alpha[i] = 0
        x, y = i % width, i // width
        if x:
            pending.append(i - 1)
        if x + 1 < width:
            pending.append(i + 1)
        if y:
            pending.append(i - width)
        if y + 1 < height:
            pending.append(i + width)

    # Preserve the square aspect ratio rather than stretching the illustration.
    points = [i for i, value in enumerate(alpha) if value]
    if not points:
        raise ValueError("logo contains no foreground")
    left, right = min(i % width for i in points), max(i % width for i in points)
    top, bottom = min(i // width for i in points), max(i // width for i in points)
    side = max(right - left + 1, bottom - top + 1)
    x, y = (left + right + 1 - side) // 2, (top + bottom + 1 - side) // 2
    with tempfile.TemporaryDirectory(prefix="milkfrog-icon-") as tmp:
        mask = Path(tmp) / "alpha.pgm"
        mask.write_bytes(f"P5\n{width} {height}\n255\n".encode() + alpha)
        subprocess.run([
            "ffmpeg", "-v", "error", "-y", "-i", str(SOURCE), "-i", str(mask),
            "-filter_complex",
            f"[0:v][1:v]alphamerge,crop={side}:{side}:{x}:{y}:exact=1,"
            "scale=1024:1024:flags=lanczos,format=rgba[out]",
            "-map", "[out]", "-frames:v", "1", str(OUTPUT),
        ], check=True)
    print(f"{OUTPUT}: cropped {side}x{side} at ({x}, {y}), exported 1024x1024 RGBA")


if __name__ == "__main__":
    main()
