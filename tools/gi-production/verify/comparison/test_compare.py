"""Exercise measured short captures and adversarial timing/quality fixtures."""
import copy
import tempfile
import hashlib
from pathlib import Path
import json
import unittest
import zipfile

import compare


class Scores(unittest.TestCase):
    def test_measured_archives(self):
        for platform, result in compare.controls().items():
            saved = json.loads((compare.P1/f"stable-{platform}.json").read_text(encoding="utf8"))
            timing = result["timing"]
            self.assertEqual(timing["trials"], 3)
            self.assertEqual(timing["measured"], 120)
            self.assertEqual((result["Unity"], result["Unreal"]), ("unsupported", "unsupported"))
            for name, route in timing["routes"].items():
                for arm, actual in route["absolute_ms"].items():
                    ref = saved[name][arm + ("-published" if platform == "desktop" else "")]
                    for metric in compare.METRICS:
                        self.assertEqual(actual[metric], ref["absolute_ms"][metric])
                        if arm != "off":
                            contrast = route["contrasts"][arm+"-off"]
                            self.assertEqual(contrast["paired_ms"][metric], ref["increment_ms"][metric])
            self.assertEqual(result["diffuse_short_screen"]["motion_p95"]["status"],
                             "pass" if platform == "desktop" else "miss")

    def test_bad_captures(self):
        with zipfile.ZipFile(compare.P1/"stable-desktop.zip") as archive:
            text = archive.read("idle-0-0-off-published.csv").decode()
        for bad in (text.replace("34,", "35,", 1), text.replace(",0,", ",1,", 1),
                    text.replace("route=idle", "route=tour"), text.replace("bits=64", "bits=0"),
                    text.replace("elapsed_ns=", "elapsed_ns=9"), text.rsplit("\n", 2)[0]):
            with self.assertRaises(ValueError):
                compare.block(bad, "off", "idle")

    def test_missing_and_black(self):
        csv = ("tick,view,region,sample,weight,rr,rg,rb,er,eg,eb,supported\n"
               "34,reveal,wall,0,2,1,1,1,1,1,1,1\n34,reveal,wall,1,1,1,1,1,7,7,7,0\n"
               "35,closed,seal,1,1,0,0,0,.2,.2,.2,1\n")
        q = compare.quality(csv.encode())
        self.assertAlmostEqual(q["max_view_error"], 1/3)
        self.assertAlmostEqual(q["max_black_error"], .2)
        self.assertFalse(q["complete"])
        for bad in (csv.replace(".2", "nan"), csv.replace(".2", "-1"), csv+csv.splitlines()[-1]):
            with self.assertRaises(ValueError):
                compare.quality(bad.encode())

    def test_external_format(self):
        # Synthetic parser fixture only. No measurement or engine verdict.
        with tempfile.TemporaryDirectory() as folder:
            d = Path(folder)
            with zipfile.ZipFile(d/"timing.zip", "w") as z:
                for route in ("tour", "idle"):
                    for trial in range(3):
                        first = ["original", "off", "shared", "glossy"]
                        if trial % 2:
                            first.reverse()
                        for slot, mode in enumerate(first+first[::-1]):
                            ns = {"original":1000000, "off":1100000, "shared":1200000, "glossy":1300000}[mode]
                            z.writestr(f"{route}-{trial}-{slot}-{mode}.csv",
                                       f"# mode={mode} route={route} size=1280x720 raster=1280x720 "
                                       f"elapsed_ns={120*ns} timestamp_ns=1 bits=64 gpu=test\n"
                                       "tick,ns,sequence,gpu_ns,dropped\n" +
                                       "".join(f"{i},{ns},{i},500000,0\n" for i in range(34,154)))
            (d/"quality.csv").write_text("tick,view,region,sample,weight,rr,rg,rb,er,eg,eb,supported\n"
                                         "34,reveal,floor,0,1,1,1,1,1,1,1,1\n")
            workload = {key: "a"*64 if key.endswith("_sha256") else "test" for key in compare.MATCH}
            workload.update(display="1280x720", raster="1280x720", feature="combined", warmup=32,
                            platform="desktop", black_tolerance=0)
            doc = dict(engine="Kaiju", workload=workload, version="fixture", id="fixture", renderer="fixture",
                       build_tags="test", trace_mode="test", tier="test", compiler="test", baseline_changes="test",
                       coupled_costs="test", off_policy="test", off_verified=True, held_out=True, supported_on_device=True,
                       independent_reference=True, full_frame_boundary=True, settings_sha256="b"*64,
                       project_sha256="c"*64, build_sha256="d"*64)
            for f in ("timing.zip", "quality.csv"):
                doc[f.split(".")[0]] = dict(file=f, sha256=hashlib.sha256((d/f).read_bytes()).hexdigest())
            manifest = d/"manifest.json"
            manifest.write_text(json.dumps(doc))
            point = compare.load_point(manifest)
            self.assertEqual(point["delta"], .3)
            self.assertEqual(point["timing"]["routes"]["tour"]["contrasts"]["glossy-shared"]["paired_ms"]["ns"]["mean"], .1)
            (d/"quality.csv").write_text("tampered")
            with self.assertRaises(ValueError):
                compare.load_point(manifest)

    def test_incompatible_and_unavailable(self):
        self.assertEqual(compare.compare([], "Unreal")["status"], "unsupported")
        point = dict(manifest=dict(id="k", engine="Kaiju", workload={"driver":"a", "black_tolerance":0}),
                     quality=dict(reference_sha256="a", complete=True, max_view_error=.1,
                                  brightness_screen=True, max_black_error=0),
                     timing=dict(first_tick=34, measured=120, routes=["tour", "idle"]), delta=.2, total=1.)
        other = copy.deepcopy(point)
        other["manifest"].update(id="u", engine="Unity")
        other["manifest"]["workload"]["driver"] = "b"
        self.assertEqual(compare.compare([point,other], "Unity")["status"], "unsupported")
        other["manifest"]["workload"]["driver"] = "a"
        other["quality"]["reference_sha256"] = "b"
        self.assertEqual(compare.compare([point,other], "Unity")["status"], "unsupported")
        other["quality"]["reference_sha256"] = "a"
        other["delta"] = .5
        result = compare.compare([point,other], "Unity")
        self.assertEqual(result["qualification"], "unmeasured")
        frontier = result["cases"][0]["curves"][0]
        self.assertIsNone(frontier["max_error_at_ms"][0]["Unity"])
        self.assertEqual(frontier["ms_at_max_error"][0]["Unity"], (.5, "u"))


if __name__ == "__main__":
    unittest.main()
