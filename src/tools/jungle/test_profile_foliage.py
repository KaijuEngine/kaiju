from copy import deepcopy
import unittest

if __package__:
    from . import profile_foliage as foliage
else:
    import profile_foliage as foliage


class FoliageProfileTest(unittest.TestCase):
    def test_separate_counters(self):
        jobs = list(foliage.jobs())
        self.assertEqual(len(set(jobs)), len(jobs))
        for probe in foliage.PROBES:
            trials = [trial for size, name, trial in jobs if size == foliage.UHD and name == probe]
            self.assertEqual(trials, ["r1", "r2", "r3", "stats"])
        for size in foliage.profile.SIZES:
            self.assertIn((size, "control", "stats"), jobs)

    def test_counter_attribution(self):
        stats = {"PreciseOcclusion": True}
        for i, group in enumerate(("EarlyMasked", "LateMasked", "EarlySolid", "LateSolid",
                                   "ShadowMasked", "ShadowSolid")):
            stats[group] = dict(Vertex=1 << i, Clipping=2 << i, Fragment=3 << i, SamplesPassed=4 << i)
        counts = foliage.profile.invocations(stats)
        self.assertEqual(counts["CameraMaskedSamplesPassed"], 12)
        self.assertEqual(counts["CameraMaskedFragment"], 9)
        self.assertEqual(counts["CameraSolidClipping"], 24)
        self.assertEqual(counts["ShadowMaskedSamplesPassed"], 64)
        del stats["PreciseOcclusion"]
        for group in list(stats.values()):
            del group["SamplesPassed"]
        old = foliage.profile.invocations(stats)
        self.assertIsNone(old["CameraMaskedSamplesPassed"])
        self.assertEqual(old["CameraMaskedFragment"], 9)

    def test_workload_ignores_timing_but_checks_scene_work(self):
        report = dict(CameraSHA256="camera", Frames=[dict(
            Staged=12, Streaming={"UploadedBytes": 5}, Placements={"UploadedBytes": 6},
            GPU=dict(FullCascades=1, Pages=24, ShadowDispatches=12, OpaqueMS=12))])
        other = deepcopy(report)
        other["Frames"][0]["GPU"]["OpaqueMS"] = 10
        self.assertEqual(foliage.workload(report), foliage.workload(other))
        other["Frames"][0]["Streaming"]["UploadedBytes"] += 1
        self.assertNotEqual(foliage.workload(report), foliage.workload(other))

    def test_rejects_missing_occlusion_samples_on_traversal(self):
        counts = dict(Vertex=4, Clipping=2, Fragment=12, SamplesPassed=0)
        stats = {phase + surface: counts.copy() for phase in ("Early", "Late", "Shadow")
                 for surface in ("Masked", "Solid")}
        report = dict(Frames=[dict(Pose=12, GPU=dict(Statistics=stats))])
        with self.assertRaisesRegex(ValueError, "unavailable"):
            foliage.profile.missing_samples(report)
        stats["PreciseOcclusion"] = True
        self.assertEqual(foliage.profile.missing_samples(report), [12])
        stats["LateMasked"]["SamplesPassed"] = 5
        self.assertEqual(foliage.profile.missing_samples(report), [])
        frame = deepcopy(report["Frames"][0])
        frame["Pose"] = 13
        frame["GPU"]["Statistics"]["LateMasked"]["SamplesPassed"] = 0
        report["Frames"].append(frame)
        with self.assertWarnsRegex(UserWarning, "rejecting occlusion"):
            rows = list(foliage.profile.counter_rows(report, foliage.UHD, "control"))
        for row in rows:
            self.assertIsNone(row["CameraMaskedSamplesPassed"])
            self.assertEqual(row["CameraMaskedFragment"], 24)


if __name__ == "__main__":
    unittest.main()
