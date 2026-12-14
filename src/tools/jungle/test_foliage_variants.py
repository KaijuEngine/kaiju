from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

if __package__:
    from . import foliage_variants as probes
else:
    import foliage_variants as probes


class FoliageVariantsTest(unittest.TestCase):
    def test_preserves_coverage(self):
        source = probes.SOURCE.read_text(encoding="utf-8")
        prefix = source[source.index("void main()"):source.index("alpha = 1.0;")]
        for name, shader in probes.variants(source).items():
            with self.subTest(name=name):
                self.assertIn(prefix, shader)
                self.assertEqual(shader.count("discard;"), 1)
                self.assertIn("processGBuffer(", shader)
                self.assertIn("processFinalColor(", shader)

    def test_detects_source_drift(self):
        source = probes.SOURCE.read_text(encoding="utf-8")
        for expression in ("alpha < 0.5", "textures[2]", "vec3 V ="):
            with self.assertRaises(ValueError):
                probes.variants(source.replace(expression, "changed"))

    def test_rejects_unsafe_output(self):
        with self.assertRaises(ValueError):
            probes.compile_variants(probes.SHIPPED.parent)
        with tempfile.TemporaryDirectory() as root:
            with self.assertRaises(FileExistsError):
                probes.compile_variants(Path(root))

    @unittest.skipUnless(all(shutil.which(tool) for tool in ("glslc", "spirv-val", "spirv-dis")),
                         "Vulkan SDK required")
    def test_optimized_samples(self):
        with tempfile.TemporaryDirectory() as root:
            out = Path(root) / "probes"
            probes.compile_variants(out)
            for name, gradients, coarse in (("control", 3, 0), ("coarse", 0, 3),
                                            ("material", 3, 0), ("coverage", 0, 0)):
                with self.subTest(name=name):
                    asm = subprocess.check_output(["spirv-dis", out / f"{name}.spv"], text=True)
                    self.assertNotIn("EarlyFragmentTests", asm)
                    before, after = asm.split("OpKill")
                    self.assertEqual(before.count("OpImageSampleImplicitLod"), 1)
                    self.assertEqual(after.count(" Grad "), gradients)
                    self.assertEqual(after.count(" Lod "), coarse)
                    if name in ("coverage", "material"):
                        self.assertEqual(after.count("OpImageSample"), gradients)


if __name__ == "__main__":
    unittest.main()
