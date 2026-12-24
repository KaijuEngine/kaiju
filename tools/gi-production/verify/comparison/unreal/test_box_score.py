"""Offline regression checks for the corrected box-shadow calibration."""
from hashlib import sha256
import json
import unittest

import numpy as np

import box_score as b


class BoxTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.path = b.UNREAL.with_name("box-linear.zip")
        cls.data = b.unpack(cls.path)

    def test_controls(self):
        self.assertEqual(sha256(self.path.read_bytes()).hexdigest(),
                         "5652955325910aeaf934a2069c04bd3c552dcf3da2529511b10a353fb7e720cc")
        rows = list(b.score(self.data))
        b.verify(rows)
        self.assertEqual(sum(r["hits"] for r in rows), 403158)
        self.assertEqual(sum(r["blocked"] for r in rows), 119941)
        self.assertEqual(sum(r["samples"] for r in rows), 315166)
        self.assertEqual([r["pose"] for r in rows if (r["native"] or 0) > .05], ["door/041", "door/121"])
        self.assertEqual(sum(r["residuals"] for r in rows), 75506)
        for field, value in (("noquery", .051), ("wrong", 1), ("interval_misses", 1), ("unchanged_wrong", 1)):
            with self.subTest(field=field), self.assertRaises(ValueError):
                b.verify([{**rows[0], field: value}, *rows[1:]])

    def test_capture_tampering(self):
        log = self.data["door/off.log"].decode().splitlines()
        for changed in (log[:-1], log + log[-1:], [s.replace("door off", "door shared") for s in log],
                        [s.replace("PointActive:true", "PointActive:false") for s in log],
                        [s.replace("Fallback: ", "Fallback:bad ") for s in log]):
            with self.assertRaises(ValueError):
                b.validate_log("door", "off", changed)
        with self.assertRaises(ValueError):
            b.validate({**self.data, "tour/off/010.rgba16": self.data["tour/off/040.rgba16"]})
        meta = json.loads(self.data["manifest.json"])
        meta["tour/shared/325.rgba16"]["peak"] = .125
        with self.assertRaises(ValueError):
            b.validate({**self.data, "manifest.json": json.dumps(meta).encode()})

    def test_raw_and_increments(self):
        for value in (np.inf, np.nan, -1.):
            raw = np.zeros((720, 1280, 4), dtype="<f2")
            raw[0, 0, 0] = value  # outside the compact grid
            with self.assertRaises(ValueError):
                b.grid(raw.tobytes())
        a, c, d, e = np.array([[1., 1.], [2., 2.], [0., 1.], [.875, 1.99]])
        result = b.increments(a, c, d, e)
        self.assertEqual(result["unchanged_wrong"], 1)
        self.assertEqual(result["interval_misses"], 1)


if __name__ == "__main__":
    unittest.main()
