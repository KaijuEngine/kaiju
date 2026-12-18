"""Bake device-pixel masks alongside Kaiju MSDF metrics. See docs/engine/fonts."""

import argparse
import io
from pathlib import Path
import struct
import zipfile

import freetype as ft
from PIL import Image


def glyph_indices(face, metrics):
    """Require the same outlines' advance widths as the existing layout."""
    count, = struct.unpack_from("<I", metrics)
    for i in range(count):
        code, advance = struct.unpack_from("<If", metrics, 36 + i * 40)
        index = face.get_char_index(code)
        if not index:
            raise ValueError(f"missing U+{code:04X}")
        width = face.get_advance(index, ft.FT_LOAD_NO_SCALE)
        if abs(width / face.units_per_EM - advance) > 0.00001:
            raise ValueError(f"advance mismatch for U+{code:04X}, check font version")
        yield code, index


def strike(face, glyphs, size, light):
    face.set_pixel_sizes(0, size)
    identity = ft.Matrix(65536, 0, 0, 65536)
    # Keep horizontal positions fractional. FreeType light hinting aligns
    # vertical features without forcing every stem onto integer columns.
    flags = ft.FT_LOAD_RENDER | ft.FT_LOAD_TARGET_LIGHT | ft.FT_LOAD_NO_BITMAP
    width = max(256, size * 32)
    x, y, row = 0, 8, 0  # The runtime reserves eight rows above the glyphs.
    records = bytearray()
    masks = []
    for code, index in glyphs:
        records.extend(struct.pack("<I", code))
        for phase in range(4):
            face.set_transform(identity, ft.Vector(16 * phase, 0))
            face.load_glyph(index, flags)
            slot = face.glyph
            bitmap = slot.bitmap
            w, h = bitmap.width, bitmap.rows
            if x + w > width:
                x, y, row = 0, y + row, 0
            if w and h:
                if bitmap.pixel_mode != ft.FT_PIXEL_MODE_GRAY or bitmap.pitch != w:
                    raise ValueError(f"unexpected bitmap format for U+{code:04X}")
                masks.append((x, y, Image.frombytes("L", (w, h), bytes(bitmap.buffer))))
            records.extend(struct.pack("<hhHHHH", slot.bitmap_left, slot.bitmap_top, x, y, w, h))
            x += w
            row = max(row, h)
    height = y + row
    if max(width, height) > 8192:
        raise ValueError("strike exceeds runtime atlas limits")
    atlas = Image.new("L", (width, height))
    for left, top, mask in masks:
        atlas.paste(mask, (left, top))
    if light and size < 19:
        # A light stem can be less than one device pixel wide. Keep it
        # visible without enlarging the glyph or shifting the bearings.
        gain = min(0.6, (19 - size) * 0.08)
        atlas = atlas.point([round(c + gain * c * (1 - c / 255)) for c in range(256)])
    png = io.BytesIO()
    atlas.save(png, format="PNG")
    return struct.pack("<HH", width, height) + records, png.getvalue()


def generate(source, metrics, light=False):
    face = ft.Face(str(source))
    glyphs = sorted(glyph_indices(face, metrics.read_bytes()))
    data = io.BytesIO()
    with zipfile.ZipFile(data, "w") as archive:
        for size in range(8, 33):
            records, png = strike(face, glyphs, size, light)
            for ext, contents in (("bin", records), ("png", png)):
                # Fixed timestamps and platform metadata for reproducible output.
                entry = zipfile.ZipInfo(f"{size}.{ext}")
                entry.create_system = 3
                archive.writestr(entry, contents, compress_type=zipfile.ZIP_DEFLATED)
    output = metrics.with_suffix(".strikes.zip")
    output.write_bytes(data.getvalue())
    print(f"{output.name}: {len(glyphs)} glyphs, {output.stat().st_size} bytes", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="matching TrueType font")
    parser.add_argument("metrics", type=Path, help="existing .bin next to the output archive")
    parser.add_argument("--light", action="store_true", help="lift small light-weight strokes")
    args = parser.parse_args()
    if args.metrics.suffix != ".bin":
        parser.error("metrics must be a Kaiju .bin file")
    generate(args.source, args.metrics, args.light)
