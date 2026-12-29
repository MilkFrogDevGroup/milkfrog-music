#!/usr/bin/env python3
"""Render resources/milkfrog.svg into every raster icon the app and website ship.

The SVG is the artwork; the PNGs and the WebP below are built from it, at the
size each one is drawn at, with the rounded corners macOS gives an app icon.
Run it from the repository root after changing the SVG.

Needs resvg (in PATH, or through `nix run nixpkgs#resvg`) and Pillow.
"""

import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "resources/milkfrog.svg"

# Where each size goes: the app icon, the tray's copy for the notification
# area on Windows and Linux, and the website's.
OUTPUTS = [
    (ROOT / "resources/milkfrog.png", 1024),
    (ROOT / "internal/app/tray/tray.png", 64),
    (ROOT / "website/public/icon.png", 1024),
    (ROOT / "website/public/apple-touch-icon.png", 512),
]

# The website's share image keeps its square, cream corners: it is drawn on a
# page, not on a desktop.
WEBP = (ROOT / "website/public/milkfrog.webp", 1200)

# macOS's app icon grid: the body fills 824 of 1024 pixels, and its corners
# round by 185.4 of the body's width.
CORNER = 185.4 / 824

# Supersampling: render and round at this multiple, then scale down, so the
# corners' curve and the artwork's edges stay smooth.
OVERSAMPLE = 4


def resvg(arguments):
    """Run resvg, from PATH or from nix, whichever is here."""
    if shutil.which("resvg"):
        return subprocess.check_output(["resvg", *arguments])
    return subprocess.check_output([
        "nix", "run", "--extra-experimental-features", "nix-command flakes",
        "nixpkgs#resvg", "--", *arguments,
    ])


def render(size):
    """The SVG drawn at size pixels square, as RGBA."""
    with tempfile.TemporaryDirectory(prefix="milkfrog-icon-") as tmp:
        drawn = Path(tmp) / "icon.png"
        resvg([str(SOURCE), str(drawn), "-w", str(size), "-h", str(size)])
        return Image.open(drawn).convert("RGBA")


def rounded(image, corner=CORNER):
    """The image with macOS's rounded corners, transparent outside them."""
    side = image.size[0]
    mask = Image.new("L", (side, side), 0)
    ImageDraw.Draw(mask).rounded_rectangle(
        [0, 0, side - 1, side - 1], radius=round(side * corner), fill=255)
    out = Image.new("RGBA", (side, side), (0, 0, 0, 0))
    out.paste(image, (0, 0), mask)
    return out


def main():
    if not SOURCE.exists():
        sys.exit(f"{SOURCE} is missing")

    square = render(1024)
    for path, size in OUTPUTS:
        big = render(size * OVERSAMPLE)
        icon = rounded(big).resize((size, size), Image.LANCZOS)
        icon.save(path, optimize=True)
        print(f"{path.relative_to(ROOT)}: {size}×{size}")

    webp, size = WEBP
    square.resize((size, size), Image.LANCZOS).save(webp, quality=90, method=6)
    print(f"{webp.relative_to(ROOT)}: {size}×{size}")


if __name__ == "__main__":
    main()
