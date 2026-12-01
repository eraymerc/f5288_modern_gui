#!/usr/bin/env python3
"""Rasterise and package the F5288 Control app icon.

Sources of truth are the hand-written icon.svg (master) and icon-small.svg
(pixel-snapped variant for the smallest sizes). This script never edits them.

Needs: rsvg-convert (librsvg) and Python 3 with Pillow (Pillow is used for the
.icns and the optional contact sheet only; the .ico is written by hand).

Usage:
    python3 build_icons.py [--sheet /path/to/contact_sheet.png]
"""
import argparse
import shutil
import struct
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
MASTER = HERE / "icon.svg"
SMALL = HERE / "icon-small.svg"
PNG_DIR = HERE / "png"

SIZES = [16, 24, 32, 48, 64, 128, 256, 512, 1024]
SMALL_MAX = 32                      # sizes <= this use icon-small.svg
ICO_SIZES = [16, 24, 32, 48, 64, 128, 256]


def png_path(size: int) -> Path:
    return PNG_DIR / f"icon-{size}.png"


def render(src: Path, size: int, out: Path) -> None:
    subprocess.run(["rsvg-convert", "-w", str(size), "-h", str(size),
                    "-f", "png", "-o", str(out), str(src)], check=True)


def write_ico(out: Path, sizes) -> None:
    """ICO container with PNG-compressed entries (Vista+), one per size."""
    blobs = [png_path(s).read_bytes() for s in sizes]
    header = struct.pack("<HHH", 0, 1, len(sizes))
    offset = 6 + 16 * len(sizes)
    entries = b""
    for s, blob in zip(sizes, blobs):
        dim = 0 if s >= 256 else s  # 0 means 256
        entries += struct.pack("<BBBBHHII", dim, dim, 0, 0, 1, 32, len(blob), offset)
        offset += len(blob)
    out.write_bytes(header + entries + b"".join(blobs))


def write_icns(out: Path) -> bool:
    try:
        from PIL import Image
    except ImportError:
        print("Pillow not available: skipping icon.icns", file=sys.stderr)
        return False
    imgs = [Image.open(png_path(s)).convert("RGBA") for s in (16, 32, 64, 128, 256, 512, 1024)]
    # Pillow picks the provided image of the matching pixel size for each ICNS
    # slot (it writes ic07-ic14 only, so 16@2x uses the pixel-snapped 32 px PNG).
    imgs[-1].save(out, format="ICNS", append_images=imgs[:-1])
    return True


def contact_sheet(out: Path) -> None:
    from PIL import Image, ImageDraw

    pad, zoom = 24, 8
    bands = [("#f4f5f7", "#15181c"), ("#0f1114", "#e6e9ed")]  # app light / dark bg
    native = [Image.open(png_path(s)).convert("RGBA") for s in SIZES if s <= 256]
    zoomed = [Image.open(png_path(s)).convert("RGBA").resize((s * zoom, s * zoom), Image.NEAREST)
              for s in (16, 24, 32)]
    big = Image.open(png_path(512)).convert("RGBA")

    row1_w = sum(i.width for i in native) + pad * (len(native) + 1)
    row2_w = sum(i.width for i in zoomed) + big.width + pad * 5
    band_w = max(row1_w, row2_w)
    band_h = pad * 3 + 256 + big.height
    sheet = Image.new("RGBA", (band_w, band_h * len(bands)))
    for b, (bg, _fg) in enumerate(bands):
        y0 = b * band_h
        ImageDraw.Draw(sheet).rectangle([0, y0, band_w, y0 + band_h], fill=bg)
        x = pad
        for im in native:  # row 1: native sizes, bottom-aligned
            sheet.alpha_composite(im, (x, y0 + pad + 256 - im.height))
            x += im.width + pad
        x, y = pad, y0 + pad * 2 + 256
        for im in zoomed:  # row 2: 8x nearest-neighbour of 16/24/32, then 512
            sheet.alpha_composite(im, (x, y))
            x += im.width + pad
        sheet.alpha_composite(big, (x, y))
    sheet.save(out)


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--sheet", type=Path, help="also write a contact sheet PNG here")
    args = ap.parse_args()

    PNG_DIR.mkdir(exist_ok=True)
    for s in SIZES:
        render(SMALL if s <= SMALL_MAX else MASTER, s, png_path(s))
    shutil.copyfile(png_path(1024), HERE / "appicon.png")
    write_ico(HERE / "icon.ico", ICO_SIZES)
    icns = write_icns(HERE / "icon.icns")
    if args.sheet:
        contact_sheet(args.sheet)
    print("wrote png/, appicon.png, icon.ico" + (", icon.icns" if icns else ""))


if __name__ == "__main__":
    main()
