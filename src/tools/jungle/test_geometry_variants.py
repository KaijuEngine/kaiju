import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

if __package__:
    from . import geometry_variants as probes
else:
    import geometry_variants as probes


def report(ia, vs, clip, fs, phase="Late"):
    counts = dict(InputPrimitives=ia, Vertex=vs, Clipping=clip, Fragment=fs)
    stats = {prefix + surface: dict.fromkeys(counts, 0)
             for prefix in ("Early", "Late", "Shadow") for surface in ("Masked", "Solid")}
    stats["ShadowMasked"].update(InputPrimitives=20, Fragment=100)
    stats["EarlySolid"].update(InputPrimitives=30)
    stats[phase + "Masked"] = counts
    return dict(Frames=[dict(Pose=24, GPU=dict(Statistics=stats))])


class GeometryVariantsTest(unittest.TestCase):
    def test_isolation(self):
        variants = probes.variants()
        self.assertEqual(tuple(variants), probes.BUILDS)
        self.assertEqual(variants["cut"], {})
        self.assertEqual(variants["cutattrib"], {})
        self.assertEqual(variants["attrib"], variants["control"])
        for name in probes.BUILDS:
            if name not in ("cut", "cutattrib"):
                self.assertNotIn("s.revision == k.revision", variants[name][probes.SCHEDULE])
        for name in ("tiny", "skip", "discard"):
            path = probes.PIPELINE if name == "discard" else probes.DRAW
            self.assertEqual(set(variants[name]), {probes.SCHEDULE, path})
            source = variants[name][path]
            self.assertIn('renderPass.construction.Name == "opaque" && '
                          'shader.data.Fragment == "pbr_masked.frag.spv"', source)
        self.assertIn("rasterizer.RasterizerDiscardEnable = boolToVkBool(true)",
                      variants["discard"][probes.PIPELINE])
        tiny = variants["tiny"][probes.DRAW]
        self.assertIn("\nvar tinyProbeViewport = vk.Viewport{Width: 0.25", tiny)
        self.assertLess(tiny.index("&tinyProbeViewport"), tiny.index("g.renderInstanceRange(cmd, groups, shader"))
        self.assertGreater(tiny.index("&renderPass.activeSecondaryCommand().viewport"),
                           tiny.index("g.renderInstanceRange(cmd, groups, shader"))

    @patch.object(probes.subprocess, "run")
    def test_attribution_build_is_separate(self, run):
        with tempfile.TemporaryDirectory() as scratch:
            out = Path(scratch) / "build"
            probes.build_variants(out)
            self.assertEqual(run.call_count, len(probes.BUILDS))
            for call in run.call_args_list:
                cmd = call.args[0]
                name = cmd[cmd.index("-o") + 1].stem
                self.assertEqual("jungleprofile" in cmd[2], name in ("attrib", "cutattrib"))
                files = json.loads((out / f"{name}.json").read_bytes())["Replace"]
                self.assertEqual(str(probes.SCHEDULE) in files, name not in ("cut", "cutattrib"))
                self.assertTrue(all(Path(p).is_file() for p in files.values()))

    def test_expected_counts(self):
        for phase in ("Early", "Late"):
            probes.check_counters("control", report(9, 12, 6, 8, phase))
            probes.check_counters("tiny", report(9, 12, 6, 0, phase))
            probes.check_counters("discard", report(9, 12, 0, 0, phase))
            probes.check_counters("skip", report(0, 0, 0, 0, phase))

    def test_rejects_unexpected_work_or_elided_vertices(self):
        for name in ("tiny", "discard", "skip"):
            with self.assertRaisesRegex(ValueError, "pose 24"):
                probes.check_counters(name, report(9, 12, 6, 8))
        for name in ("tiny", "discard", "control"):
            with self.assertRaisesRegex(ValueError, "pose 24"):
                probes.check_counters(name, report(9, 0, 0, 0))
        with self.assertRaisesRegex(ValueError, "pose 24"):
            probes.check_counters("skip", report(9, 12, 0, 0))

    def test_shadow_draws_required(self):
        r = report(0, 0, 0, 0)
        r["Frames"][0]["GPU"]["Statistics"]["ShadowMasked"]["Fragment"] = 0
        with self.assertRaisesRegex(ValueError, "shadow"):
            probes.check_counters("skip", r)

    def test_input_assembly_guard(self):
        control = report(9, 12, 6, 8)
        probes.check_counters("skip", report(0, 0, 0, 0), control)
        probes.check_counters("discard", report(9, 12, 0, 0), control)
        with self.assertRaisesRegex(ValueError, "LateMasked"):
            probes.check_counters("tiny", report(5, 8, 4, 0), control)
        with self.assertRaisesRegex(ValueError, "clipping"):
            probes.check_counters("tiny", report(9, 12, 4, 0), control)
        with self.assertRaisesRegex(ValueError, "pose 24"):
            probes.check_counters("discard", report(9, 12, 4, 0), control)
        candidate = report(5, 8, 4, 3)
        candidate["Frames"][0]["GPU"]["Statistics"]["EarlySolid"]["InputPrimitives"] += 1
        probes.check_counters("cut", candidate, control)
        probes.check_counters("cutattrib", candidate, control)
        with self.assertRaisesRegex(ValueError, "EarlySolid"):
            probes.check_counters("attrib", candidate, control)
        candidate["Frames"][0]["GPU"]["Statistics"]["ShadowMasked"]["InputPrimitives"] += 1
        with self.assertRaisesRegex(ValueError, "ShadowMasked"):
            probes.check_counters("cut", candidate, control)
        with self.assertRaisesRegex(ValueError, "ShadowMasked"):
            probes.check_counters("cutattrib", candidate, control)


if __name__ == "__main__":
    unittest.main()
