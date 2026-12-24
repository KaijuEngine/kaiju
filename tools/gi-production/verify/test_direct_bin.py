"""Exercise every proposed bin against neighboring float32 boundary values."""
from bisect import bisect_right
from pathlib import Path
import struct
import sys
import unittest

HERE = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(HERE))
import local_cook
import predict_cook
import triangles


def real(x):
    return struct.unpack("<f", struct.pack("<f", x))[0]


def neighbor(x, up):
    if x == 0:
        return (1 if up else -1) * 2**-149
    word = struct.unpack("<I", struct.pack("<f", x))[0]
    return struct.unpack("<f", struct.pack("<I", word + (1 if up == (x > 0) else -1)))[0]


def check_axis(lo, hi, n):
    # localChart rounds each cut upward to the next representable lower bound.
    cuts = []
    for i in range(n):
        exact = lo + (hi - lo)*i/n
        cut = real(exact)
        cuts.append(neighbor(cut, True) if cut < exact else cut)
    attempts = 0
    for edge in cuts + [hi]:
        for p in (neighbor(edge, False), edge, neighbor(edge, True)):
            p = min(max(p, lo), hi)
            ref = bisect_right(cuts, p) - 1
            first, last = 0, n
            for _ in range(4):
                if last-first <= 1:
                    break
                mid = (first+last)//2
                if p >= cuts[mid]:
                    first = mid
                else:
                    last = mid
            if first != ref:
                raise AssertionError((first, ref, p))
            for guess in range(n):
                high = cuts[min(guess + 1, n - 1)]
                accept = p >= cuts[guess] and (guess == n-1 or p < high)
                if accept != (guess == ref):
                    raise AssertionError((p, ref, guess, cuts))
                attempts += 1
    return attempts


class TestDirectBin(unittest.TestCase):
    def test_cuts(self):
        for n in range(1, 14):
            for lo, hi in [(-5., 5.), (0., .125), (-8., -1.), (-5.6, 2.4), (1., 1.00001)]:
                self.assertEqual(check_axis(real(lo), real(hi), n), n*(n+1)*3)

    def test_shader(self):
        ordinary = predict_cook.shader(local_cook.snap_fragment())
        result = predict_cook.direct_bin(ordinary)
        anchor = "uint bin ="
        self.assertEqual(result[result.index(anchor):], ordinary[ordinary.index(anchor):])
        for token in ("min(guess+1u, finalBin)", "p.x < highCut.x", "p.y < highCut.y",
                      "greaterThanEqual(p, lowCut)", "first = guess;", "k < 4 &&"):
            self.assertEqual(result.count(token), 1)
        for broken in [result, ordinary + ordinary, ordinary.replace(anchor, "int bin =")]:
            with self.assertRaises(ValueError):
                predict_cook.direct_bin(broken)
        source = (triangles.ROOT/"src/materials/renderer_glsl.go").read_text(encoding="utf8")
        base = triangles.compiler(source, False)
        with self.assertRaises(ValueError):
            local_cook.compiler(base, direct_bin=True)
        code = local_cook.compiler(base, snap=True, predict=True, direct_bin=True)
        self.assertIn("0x50524544u", code)
        self.assertIn("first = guess;", code)


if __name__ == "__main__":
    if len(sys.argv) > 1 and Path(sys.argv[1]).is_dir():
        folder = Path(sys.argv.pop(1))
        for name in ("false.display", "true.display"):
            data = (folder/name).read_bytes()
            offsets = set(struct.unpack_from("<276H", data)) - {0}
            if len(offsets) != 21:
                raise ValueError("unexpected chart count")
            total = 0
            for offset in sorted(offsets):
                x, X, y, Y, nv, nt, n, refs = struct.unpack_from("<4f4H", data, offset)
                if not (1 <= n <= 13 and x < X and y < Y):
                    raise ValueError("invalid table")
                total += check_axis(x, X, n) + check_axis(y, Y, n)
            print(name, len(offsets), total)
    unittest.main()
