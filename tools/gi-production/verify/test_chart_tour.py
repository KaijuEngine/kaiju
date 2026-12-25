"""Run directly with python -B. Uses synthetic logs and no renderer."""
from pathlib import Path
import tempfile
import unittest

import chart_tour


def tour(mode, receiver="charts", fallback="", *, scene="nocturne", shadows=False, texels=False):
    active = mode != "off" and not fallback
    faces, sites = {"gallery": (276, 19132), "textured": (916, 19360), "nocturne": (36308, 112172)}[scene]
    counts = f"Faces:{faces} Sites:{sites} Lights:0 CPUBytes:6285168 GPUBytes:6419300" if active else (
        "Faces:0 Sites:0 Lights:0 CPUBytes:0 GPUBytes:0")
    lines = []
    for tick in range(10, 373):
        if tick in (10, 60, 180):
            if texels:
                images, uploaded, headers, slots = {
                    "gallery": (3, 49152, 2, 38),
                    "textured": (4, 65536, 4, 32),
                    "nocturne": (3, 49152, 1, 40),
                }[scene]
                lines.append(
                    f"AFTERLIGHT_MATERIAL_TEXELS tick={tick} {{Enabled:true GPUBytes:2097152 Images:{images} "
                    f"CapturedBytes:{uploaded} Headers:{headers} ActiveGroups:{10*tick} ActiveSlots:{slots*tick} "
                    f"ImageSlots:{(40-slots)*tick} Invalidations:0 Rejected:0}}")
            if shadows:
                lines.append(f"AFTERLIGHT_POINT_SHADOWS tick={tick} "
                             "{Published:1 Faces:6 Overflow:0 Invalid:0 Bytes:3145728 Fallback:}")
            lines.append(
                f"Afterlight tick={tick} mode={mode} route=tour receiver={receiver} GI={{{counts} "
                f"UploadedBytes:0 Skipped:0 Updates:{int(active)} Fallback:{fallback} Donors:0 "
                "RelativeError:0 Orders:0 FeedbackAge:0 Restored:false Applied:{Version:0 Orders:0 "
                "Temporal:false GuideOpenings:false IndirectOnly:false}}")
        value = (tick - 10) % 360 + 10
        if mode == "lookup" and active:
            value += 1000
        lines.append(f"AFTERLIGHT_RGB tour {mode} {tick} 1280x720 1280x720 {value:064x} {value}")
    return "\n".join(lines) + "\n"


class ChartTour(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.prefix = Path(directory.name) / "nocturne"
        self.paths = {mode: Path(f"{self.prefix}-{mode}-tour.log") for mode in ("off", "live", "lookup")}
        for mode, path in self.paths.items():
            path.write_text(tour(mode))

    def test_original_off(self):
        original = self.prefix.with_name("original-off-tour.log")
        source = tour("off", "spatial")
        original.write_text(source)
        result = chart_tour.verify("nocturne", self.prefix, original)
        self.assertEqual(result["mapped_zero_equal"], 363)
        self.assertEqual(result["placement_brighter"], 363)
        self.assertEqual(result["original_off"]["ticks"], [])
        original.write_text(source.replace(f"{61:064x}", f"{900:064x}"))
        result = chart_tour.verify("nocturne", self.prefix, original)
        self.assertEqual(result["original_off"], {"ticks": [61], "different_frames": 1})
        with self.assertRaisesRegex(ValueError, "candidate off"):
            chart_tour.verify("nocturne", self.prefix, self.paths["off"])

    def test_inactive_cache(self):
        trailer = " SiteCount:0 SiteFailure:0 CacheRejected:0 CacheDrawBytes:0"
        for mode, path in self.paths.items():
            path.write_text(tour(mode).replace("}}", "}"+trailer+"}"))
        chart_tour.verify("nocturne", self.prefix)
        for field in ("CacheRejected", "CacheDrawBytes"):
            with self.subTest(field=field), self.assertRaises(ValueError):
                self.paths["lookup"].write_text(tour("lookup").replace("}}", "}"+trailer.replace(field+":0",field+":4")+"}"))
                chart_tour.verify("nocturne", self.prefix)

    def test_chart1_nocturne_fallback(self):
        # An unsupported virtual mesh rendered the ordinary raster in both mapped arms.
        reason = "surface charts require ordinary static PBR geometry with atlas shaders"
        for mode in ("live", "lookup"):
            with self.subTest(mode=mode):
                self.paths[mode].write_text(tour(mode, fallback=reason))
                with self.assertRaisesRegex(ValueError, "fallback at 10: " + reason):
                    chart_tour.verify("nocturne", self.prefix)
                self.paths[mode].write_text(tour(mode))

    def test_marker_controls(self):
        original = self.prefix.with_name("shadow-off-tour.log")
        for scene in ("gallery", "textured", "nocturne"):
            for shadows, texels in ((True, False), (False, True), (True, True)):
                with self.subTest(scene=scene, shadows=shadows, texels=texels):
                    original.write_text(tour("off", scene=scene, shadows=shadows))
                    for mode, path in self.paths.items():
                        path.write_text(tour(mode, scene=scene, shadows=shadows, texels=texels))
                    result = chart_tour.verify(scene, self.prefix, original, shadows=shadows, texels=texels)
                    self.assertEqual(result["original_off"]["different_frames"], 0)
                    self.assertEqual((result["point_shadows"], result["material_texels"]), (shadows, texels))
                    for bad in ((not shadows, texels), (shadows, not texels)):
                        with self.assertRaises(ValueError):
                            chart_tour.verify(scene, self.prefix, shadows=bad[0], texels=bad[1])

    def test_marker_rejections(self):
        path = self.paths["lookup"]
        source = tour("lookup", scene="gallery", shadows=True, texels=True)
        for old, new in (
            ("TEXELS tick=60", "TEXELS tick=10"), ("SHADOWS tick=60", "SHADOWS tick=10"),
            ("Enabled:true", "Enabled:false"), ("GPUBytes:2097152", "GPUBytes:2097153"),
            ("Images:3 CapturedBytes:49152 Headers:2", "Images:2 CapturedBytes:32768 Headers:1"),
            ("Images:3", "Images:2"), ("CapturedBytes:49152", "CapturedBytes:32768"),
            ("Headers:2", "Headers:1"), ("ActiveGroups:100", "ActiveGroups:0"),
            ("ActiveSlots:380", "ActiveSlots:379"), ("ActiveSlots:380", "ActiveSlots:-1"),
            ("ActiveSlots:380 ImageSlots:20", "ActiveSlots:400 ImageSlots:0"),
            ("ActiveGroups:600 ActiveSlots:2280 ImageSlots:120", "ActiveGroups:100 ActiveSlots:380 ImageSlots:20"),
            ("Invalidations:0", "Invalidations:1"), ("Rejected:0", "Rejected:1"),
            ("Published:1", "Published:0"), ("Faces:6", "Faces:5"),
            ("Overflow:0", "Overflow:1"), ("Invalid:0", "Invalid:1"),
            ("Bytes:3145728", "Bytes:3145727"), ("Bytes:3145728", "Bytes:3194880"),
            ("Fallback:}", "Fallback:unsupported}"),
        ):
            with self.subTest(old=old, new=new):
                self.assertIn(old, source)
                path.write_text(source.replace(old, new, 1))
                with self.assertRaises(ValueError):
                    chart_tour.read(path, "gallery", "lookup", shadows=True, texels=True)

    def test_material_coverage_by_fixture(self):
        for scene, old, new in (
            ("textured", "Images:4 CapturedBytes:65536", "Images:3 CapturedBytes:49152"),
            ("textured", "ActiveSlots:320 ImageSlots:80", "ActiveSlots:400 ImageSlots:0"),
            ("nocturne", "ActiveSlots:400 ImageSlots:0", "ActiveSlots:399 ImageSlots:1"),
        ):
            with self.subTest(scene=scene, old=old):
                path = self.paths["off"]
                source = tour("off", scene=scene, texels=True)
                self.assertIn(old, source)
                path.write_text(source.replace(old, new, 1))
                with self.assertRaisesRegex(ValueError, "invalid material storage"):
                    chart_tour.read(path, scene, "off", texels=True)

    def test_invalid_records(self):
        for old, new in (
            ("tick=60", "tick=61"), ("receiver=charts", "receiver=spatial"),
            ("Faces:36308", "Faces:10496"), ("Sites:112172", "Sites:0"),
            ("Skipped:0", "Skipped:1"), ("Updates:1", "Updates:0"),
            ("Fallback: Donors", "Fallback:unsupported Donors"),
            ("1280x720 1280x720", "640x360 1280x720"),
            ("1280x720 1280x720", "1280x720 640x360"),
            ("tour live 80 ", "tour live 79 "), ("tour live 80 ", "tour off 80 "),
            (f"{60:064x}", "f" * 63), (f"{60:064x}", f"{61:064x}"),
            (f"{60:064x} 60", f"{60:064x} 999999999"), (" 12\n", " 11\n"),
        ):
            with self.subTest(old=old, new=new):
                self.paths["live"].write_text(tour("live").replace(old, new, 1))
                with self.assertRaises(ValueError):
                    chart_tour.read(self.paths["live"], "nocturne", "live")
        for change in (tour("live").split("AFTERLIGHT_RGB tour live 372")[0], tour("live") + "extra\n"):
            self.paths["live"].write_text(change)
            with self.assertRaises(ValueError):
                chart_tour.read(self.paths["live"], "nocturne", "live")

    def test_each_frame_matters(self):
        for mode, value in (("live", 61), ("lookup", 1061)):
            for replacement in (f"{900:064x} 61", f"{61:064x} 900"):
                with self.subTest(mode=mode, replacement=replacement):
                    source = tour(mode)
                    self.paths[mode].write_text(source.replace(f"{value:064x} {value}", replacement))
                    with self.assertRaisesRegex(ValueError, "at 61"):
                        chart_tour.verify("nocturne", self.prefix)
                    self.paths[mode].write_text(source)


if __name__ == "__main__":
    unittest.main()
