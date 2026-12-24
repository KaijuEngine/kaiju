"""Check the private prediction overlay without building the editor or the SDK."""

from pathlib import Path
import re
import sys
import unittest

HERE = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(HERE))
import local_cook
import predict_cook
import triangles


class TestPredictCook(unittest.TestCase):
    def test_layout_separation(self):
        source = (triangles.ROOT / "src/materials/renderer_glsl.go").read_text(encoding="utf8")
        base = triangles.compiler(source, False)
        plain = local_cook.lattice()
        layouts = set()
        for predict in (False, True):
            renderer = local_cook.compiler(base, snap=True, predict=predict)
            atlas = (predict_cook.lattice(plain) if predict else plain).decode()
            tags = re.findall(r"w\[3\]\s*=\s*(0x[0-9a-f]+)", atlas)
            reads = re.findall(r"surfaceGI\.words\[3\]\s*==\s*(0x[0-9a-f]+)u", renderer)
            self.assertEqual(len(tags), 1)
            self.assertEqual(reads, tags)
            self.assertEqual("uint hint =" in renderer, predict)
            self.assertEqual("func localHints(" in atlas, predict)
            layouts.update(tags)
        self.assertEqual(len(layouts), 2)

    def test_fallback(self):
        baseline = local_cook.snap_fragment()
        shader = predict_cook.shader(baseline)
        # Strict interior only. A miss still traverses the ordered row and
        # reuses the predicted cell's saved edges on its normal turn.
        self.assertIn("area*1e-5 && area > 0.0", shader)
        self.assertIn("if (cell != tried) w = vec3(giEdge(", shader)
        self.assertEqual(shader.count("for (uint i = begin;"), 1)
        self.assertEqual(shader.count("begin+19u"), 1)
        for anchor in ("float area = w.x+w.y+w.z;", "uint begin ="):
            self.assertEqual(shader.count(anchor), 1)
        anchor = "float area = w.x+w.y+w.z;"
        self.assertEqual(shader[shader.index(anchor):], baseline[baseline.index(anchor):])

    def test_wrong_or_duplicated_inputs(self):
        shader = local_cook.snap_fragment()
        atlas = local_cook.lattice()
        for bad in (shader.replace("uint begin =", "uint start ="), shader + shader,
                    predict_cook.shader(shader)):
            with self.assertRaises(ValueError):
                predict_cook.shader(bad)
        for bad in (atlas.replace(b"0x4c4f434c", b"0xdeadbeef"), atlas + atlas,
                    predict_cook.lattice(atlas)):
            with self.assertRaises(ValueError):
                predict_cook.lattice(bad)


if __name__ == "__main__":
    unittest.main()
