"""Offline U3 regression checks. No player or renderer is started."""
from contextlib import redirect_stdout
from hashlib import sha256
import io
import json
from pathlib import Path
import unittest
from unittest.mock import Mock, patch
import zipfile

import calibrate as c


U3 = c.KAIJU.with_name("unreal-linear.zip")


class CalibrationTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with zipfile.ZipFile(U3) as z:
            cls.scene = json.loads(z.read("Gallery.json"))
            cls.log = z.read("light/tour/off.log").decode()
            cls.query = z.read("noquery/door/shared.log").decode()

    def reject(self, log, arm="light", route="tour", mode="off"):
        with self.assertRaises(ValueError):
            c.inspect_log(log, self.scene, arm, route, mode)

    def test_archive_and_direct_gate(self):
        self.assertEqual(sha256(U3.read_bytes()).hexdigest(),
                         "4614817e5415be6d73782b881cadd0ba6942390414b0586fd64b9abbed39377c")
        stream = io.StringIO()
        with redirect_stdout(stream):
            c.replay(U3)
        reports = [json.loads(line) for line in stream.getvalue().splitlines()]
        self.assertEqual([row["arm"] for row in reports], ["light", "noshadow", "noquery"])
        self.assertEqual([row["passes"] for row in reports], [False, False, True])
        self.assertEqual(sum(x > .05 for x in reports[0]["gaps"].values()), 25)
        self.assertEqual({t for t,v in reports[1]["gaps"].items() if v > .05}, {"door/041", "door/121"})
        self.assertAlmostEqual(max(reports[2]["gaps"].values()), .045884663)
        for row in reports:
            self.assertEqual(len(row["added_y"]), 28)
            for tick in ("tour/325", "tour/328", "tour/360", "door/081"):
                a, b = row["added_y"][tick]
                self.assertEqual(a, 0.)
                self.assertGreater(b, 0.)

    def test_repeated_exit_and_wrong_order(self):
        lines = self.log.splitlines()
        # The first build rendered the last requested plane again on exit.
        self.reject("\n".join([*lines, lines[-2]]))
        self.reject("\n".join([*lines[:-2], lines[-1]]))
        self.reject("\n".join([*lines[:-3], lines[-2], lines[-3], lines[-1]]))
        self.reject("\n".join([*lines[:-1], lines[-2], lines[-1]]))

    def test_identity_and_bad_samples(self):
        cases = [
            ("shadows=1", "shadows=0"), ("route=tour", "route=door"),
            ("lumen=0", "lumen=1"), ("poses=360", "poses=3600"),
            ("method=0", "method=1"), ("tick=10 ", "tick=9 "),
            ("exposure=1.00000000", "exposure=1.01"),
            ("exposure=1.00000000", "exposure=nan"),
            ("eye=-349.01507", "eye=349.01507"),
            ("eye=-349.01507", "eye=nan"),
            ("complete tick=372", "complete tick=3720"),
            ("Level SM6", "Level SM5"), ("Allow:1", "Allow:0"),
            ("HardwareRayTracing:0", "HardwareRayTracing:1"),
        ]
        for old, new in cases:
            with self.subTest(old=old, new=new):
                self.assertIn(old, self.log)
                self.reject(self.log.replace(old, new))

    def test_conflicting_and_malformed_events(self):
        for event in ("calibrated shadows=0", "start route=tour lumen=1 poses=360",
                      "complete tick=372", "linear invalid"):
            with self.subTest(event=event):
                self.reject(self.log + "\nLogTemp: Display: Afterlight " + event)
        for extra in ("LogConfig: Set CVar [[r.Lumen.HardwareRayTracing:1]]",
                      "LogTemp: Error: Readback failed", "Afterlight linear malformed"):
            with self.subTest(extra=extra), self.assertRaises(ValueError):
                c.inspect_log(extra+"\n"+self.log, self.scene, "light", "tour", "off", raw=True)

    def test_queries_and_fixed_door_eye(self):
        marker = 'r.AllowOcclusionQueries = "false"'
        self.assertIn(marker, self.query)
        self.reject(self.query, "noshadow", "door", "shared")
        for value in ("", marker+"\n"+marker, marker.replace("false", "true")):
            self.reject(self.query.replace(marker, value), "noquery", "door", "shared")
        self.reject(self.query.replace("eye=-260.", "eye=-261."), "noquery", "door", "shared")

    def test_raw_capture_inventory(self):
        with zipfile.ZipFile(U3) as z:
            source = Mock()
            source.read_bytes.return_value = z.read("Gallery.json")
        frames = [Path(f"{t:03}.rgba16") for t in c.ticks("tour")]
        for inventory in (frames[:-1], frames+[Path("373.rgba16")]):
            with patch.object(Path, "read_text", return_value=self.log), \
                 patch.object(Path, "iterdir", return_value=inventory), \
                 self.assertRaisesRegex(ValueError, "inventory"):
                c.disk_samples(Path("unused"), source)

    def test_wrong_archive_metadata_or_grid(self):
        with zipfile.ZipFile(U3) as z:
            data = {key: z.read(key) for key in z.namelist()}
        sample = "light/tour/off/010.rgba16"
        metadata = json.loads(data["manifest.json"])
        for key, bad in (
            ("Gallery.json", data["Gallery.json"]+b" "),
            ("manifest.json", json.dumps(dict(metadata, extra={})).encode()),
            (sample, bytes(len(data[sample]))),
            (sample, data[sample][:-2]),
        ):
            damaged = io.BytesIO()
            with zipfile.ZipFile(damaged, "w") as z:
                for name, content in data.items():
                    z.writestr(name, bad if name == key else content)
            with self.subTest(key=key), self.assertRaises(ValueError):
                c.replay(damaged)
        data[sample] = bytes(len(data[sample]))
        with self.assertRaisesRegex(ValueError, "raw capture mismatch"):
            c.replay(U3, data)


if __name__ == "__main__":
    unittest.main()
