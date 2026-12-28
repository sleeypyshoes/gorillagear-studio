#!/usr/bin/env python3
"""Put a new icon in everywhere on Windows, the Mac, the Pi and in the Store: needs Pillow and gcc-mingw-w64-x86-64.

    python packaging/icon.py icon.png [more.png ...]     square, with a transparent background
    python packaging/icon.py packaging/icons/{32,24,16}.png --tile packaging/icons/tile.png        as it is now

Give as many drawings as there are: a size that has its own is used as it is. Pixel art (nothing over 64 pixels) only ever grows by whole
steps, so its pixels stay square and sharp. --tile is what the Mac and the Store show, if that has to have a background.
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


def at(drawings: dict[int, Image.Image], size: int) -> Image.Image:
    if size in drawings:
        return drawings[size]
    if max(drawings) > 64:
        return drawings[min((w for w in drawings if w > size), default=max(drawings))].resize((size, size), Image.LANCZOS)
    width = max((w for w in drawings if w <= size), key=lambda w: (size // w * w, w), default=0)       # the one that fills the most
    if not width:
        raise SystemExit(f"There is no drawing small enough for {size} pixels")
    wide = size // width * width
    out = Image.new("RGBA", (size, size))
    out.paste(drawings[width].resize((wide, wide), Image.NEAREST), ((size - wide) // 2,) * 2)
    return out


def png(picture: Image.Image) -> bytes:
    out = io.BytesIO()
    picture.save(out, "PNG")
    return out.getvalue()


def main() -> None:
    ap = argparse.ArgumentParser(description="Put a new icon in everywhere")
    ap.add_argument("drawings", type=Path, nargs="+")
    ap.add_argument("--tile", type=Path)
    args = ap.parse_args()
    drawings, tile = ({p.width: p for p in (Image.open(f).convert("RGBA") for f in files if f)} for files in (args.drawings, [args.tile]))
    if any(p.width != p.height for p in (*drawings.values(), *tile.values())):
        raise SystemExit("The icon has to be square")

    (ROOT / "packaging/studio-1024.png").write_bytes(png(at(tile or drawings, 1024)))   # the Mac and the Store make theirs from it
    (ROOT / "internal/hub/extension/icon.png").write_bytes(png(at(tile or drawings, 512)))      # in Claude's app
    drawn = [at(drawings, size) for size in SIZES]
    drawn[-1].save(ROOT / "packaging/studio.ico", sizes=[(s, s) for s in SIZES], append_images=drawn[:-1])
    subprocess.run(["x86_64-w64-mingw32-windres", "studio.rc", "-O", "coff", "-o", ROOT / "icon_windows_amd64.syso"], cwd=ROOT / "packaging", check=True)
    page = base64.b64encode(png(at(drawings, 64))).decode()                         # a browser's tab, and the window's own corner
    (ROOT / "internal/hub/web/icon.svg").write_text(
        f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><image width="64" height="64" style="image-rendering:pixelated" href="data:image/png;base64,{page}"/></svg>\n', encoding="utf-8")


if __name__ == "__main__":
    main()
