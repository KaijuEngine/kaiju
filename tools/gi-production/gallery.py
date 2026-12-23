"""Make the grouped Wavefront interior and a repeatable limestone floor texture."""
from pathlib import Path
from random import Random
import json
import struct
import sys
import zlib

# Individual, centered meshes keep a useful pivot when placed in Stage.
# Entries specify name, finish, center and dimensions (metres).
parts = [
    ("Atrium", "Limestone", (0, -.10, 0), (8, .2, 10)),
    ("Soffit", "Plaster", (0, 4.1, 0), (8, .2, 10)),
    ("West", "Plaster", (-4.1, 2, 0), (.2, 4, 10)),
    ("Vermilion", "Vermilion", (-3.94, 2, 2.6), (.12, 3.8, 3.6)),
    ("South", "Plaster", (0, 2, 5.1), (8, 4, .2)),
    ("North", "Plaster", (0, 2, -5.1), (8, 4, .2)),
    ("WestPier", "Plaster", (-2.6, 2, -2.5), (2.8, 4, .35)),
    ("EastPier", "Plaster", (2.6, 2, -2.5), (2.8, 4, .35)),
    ("Lintel", "Plaster", (0, 3.45, -2.5), (2.4, 1.1, .35)),
    ("Step", "Limestone", (0, .09, -3.55), (2.4, .18, 2.9)),
    ("Recess", "Vermilion", (0, 1.62, -4.92), (1.6, 2.45, .15)),
    ("Plinth", "Plaster", (-.95, .45, -.4), (1, .9, 1)),
    ("Monolith", "Gunmetal", (-.95, 1.47, -.4), (.48, 1.14, .48)),
    ("Bench", "Plaster", (1.88, .55, -.7), (2.2, .20, 1.1)),
    ("FootLeft", "Gunmetal", (1.06, .225, -.7), (.12, .45, .88)),
    ("FootRight", "Gunmetal", (2.7, .225, -.7), (.12, .45, .88)),
    ("Partition", "Plaster", (4.1, 2, 0), (.2, 4, 10)),
    ("VaultFloor", "Plaster", (5.7, -.1, 0), (3, .2, 6)),
    ("VaultCeiling", "Plaster", (5.7, 4.1, 0), (3, .2, 6)),
    ("VaultNorth", "Plaster", (5.7, 2, -3.1), (3, 4, .2)),
    ("VaultSouth", "Plaster", (5.7, 2, 3.1), (3, 4, .2)),
    ("VaultEast", "Plaster", (7.3, 2, 0), (.2, 4, 6)),
    ("Control", "Plaster", (5.7, .45, -.4), (1, .9, 1)),
]


def gallery(folder):
    vertex = 1
    with (folder / "Gallery.obj").open("w", encoding="ascii", newline="\n") as obj:
        for name, _, _, size in parts:
            print("o", name, file=obj)
            for axis in range(3):
                u, v = (axis + 1) % 3, (axis + 2) % 3
                for side in (-1, 1):
                    normal = [0, 0, 0]
                    normal[axis] = side
                    for x, y in ((0, 0), (1, 0), (1, 1), (0, 1)):
                        p = list(normal)
                        p[u], p[v] = (2*x-1)*side, 2*y-1
                        print("v", *(a*b/2 for a, b in zip(p, size)), file=obj)
                        print("vt", x*size[u], y*size[v], file=obj)
                        print("vn", *normal, file=obj)
                    print("f", *(f"{i}/{i}/{i}" for i in range(vertex, vertex+4)), file=obj)
                    vertex += 4


def limestone(folder):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    rng = Random(107)
    scanlines = bytearray()
    for y in range(128):
        scanlines.append(0)
        for x in range(128):
            grain = rng.randrange(-8, 9)
            tone = 134 if min(x, y) < 2 else 223 + grain - (x + y) // 16
            scanlines.extend((tone, tone, tone))
    png = b"\x89PNG\r\n\x1a\n"
    png += chunk(b"IHDR", struct.pack(">IIBBBBB", 128, 128, 8, 2, 0, 0, 0))
    png += chunk(b"IDAT", zlib.compress(scanlines)) + chunk(b"IEND", b"")
    (folder / "Stone.png").write_bytes(png)


if __name__ == "__main__":
    folder = Path(sys.argv[1]) / "Imports"
    folder.mkdir(exist_ok=True)
    gallery(folder)
    limestone(folder)
    print(json.dumps([dict(name=n, finish=m, position=p) for n, m, p, _ in parts]))
