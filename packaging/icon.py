#!/usr/bin/env python3
"""Put a new icon in everywhere on Windows, the Mac, the Pi and in the Store: needs Pillow and gcc-mingw-w64-x86-64.

    python packaging/icon.py icon.png                     square, with a transparent background. Pixel art at its own size is fine
    python packaging/icon.py icon.png --small small.png   a simpler drawing for 32 pixels and under

The phone and TV apps have drawings of their own, in mobile and tv.
"""

from __future__ import annotations

import argparse
import base64
import io
import subprocess
from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
SIZES = 16, 20, 24, 32, 40, 48, 64, 256        # what Windows asks for, at the usual screen scales


def at(picture: Image.Image, size: int) -> Image.Image:
    """Pixel art grows by whole steps, so that its pixels stay square and sharp."""
    if size > picture.width:
        step = -(-size // picture.width)
        picture = picture.resize((picture.width * step,) * 2, Image.NEAREST)
    return picture if picture.width == size else picture.resize((size, size), Image.LANCZOS)


def png(picture: Image.Image) -> bytes:
    out = io.BytesIO()
    picture.save(out, "PNG")
    return out.getvalue()


def main() -> None:
    ap = argparse.ArgumentParser(description="Put a new icon in everywhere")
    ap.add_argument("picture", type=Path)
    ap.add_argument("--small", type=Path)
    args = ap.parse_args()
    big = Image.open(args.picture).convert("RGBA")
    small = Image.open(args.small).convert("RGBA") if args.small else big
    if any(p.width != p.height for p in (big, small)):
        raise SystemExit("The icon has to be square")

    (ROOT / "packaging/studio-1024.png").write_bytes(png(at(big, 1024)))         # the Mac and the Store make theirs from it
    (ROOT / "internal/hub/extension/icon.png").write_bytes(png(at(big, 512)))    # in Claude's app
    drawn = [at(small if size <= 32 else big, size) for size in SIZES]
    drawn[-1].save(ROOT / "packaging/studio.ico", sizes=[(s, s) for s in SIZES], append_images=drawn[:-1])
    subprocess.run(["x86_64-w64-mingw32-windres", "studio.rc", "-O", "coff", "-o", ROOT / "icon_windows_amd64.syso"], cwd=ROOT / "packaging", check=True)
    page = base64.b64encode(png(at(small, 64))).decode()                         # a browser's tab, and the window's own corner
    (ROOT / "internal/hub/web/icon.svg").write_text(
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><image width="64" height="64" style="image-rendering:pixelated" href="data:image/png;base64,{page}"/></svg>\n', encoding="utf-8")


if __name__ == "__main__":
    main()
