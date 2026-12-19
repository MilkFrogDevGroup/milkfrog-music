#!/usr/bin/env python3
"""Resize the current app artwork for the tray and render the website from SVG.

The 0.4 holiday app icon is independent of the website's year-round logo.
Run from the repository root with Pillow and resvg (or nix).
"""

import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "resources/milkfrog.svg"

APP_ICON = ROOT / "resources/milkfrog.png"
TRAY = ROOT / "internal/app/tray/tray.png"
OUTPUTS = [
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

    with Image.open(APP_ICON) as app:
        app.resize((64, 64), Image.LANCZOS).save(TRAY, optimize=True)
    print(f"{TRAY.relative_to(ROOT)}: 64×64")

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
