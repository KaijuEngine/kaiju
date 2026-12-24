"""Archive and simulated point witness checks. Does not launch a collector."""
import io
import json
from pathlib import Path
import sys
import unittest
from unittest.mock import mock_open, patch
import zipfile

import duo_receiver as d
import receiver_witness as w


class DuoTests(unittest.TestCase):
    def test_prior_archives(self):
        result = d.replay("display", d.DISPLAY)
        self.assertEqual(result["unique_accepted_launches"], 44)
        self.assertEqual(result["timing_ms"]["tour"]["shared"]["increment"]["p95"], 16.963958)
        with zipfile.ZipFile(d.R8) as z:
            def read(name):
                return z.read("gi-bary8-id-" + name)
            meta = d.parse(read("short/manifest.json"))
            tokens = set()
            d.motion(d.parse(read("motion.json")), meta, "r8", tokens)
            r8 = d.timing(read, meta, "r8", tokens)
            self.assertEqual(len(tokens), 40)
            self.assertEqual(r8["tour"]["shared"]["increment"]["p95"], 9.355937)

    def test_points(self):
        for route in ("tour", "idle"):
            rows = [f"AFTERLIGHT_POINT {i} {i if route == 'tour' else 1}" for i in range(33, 153)]
            d.check_points(rows, route, "proven")
            for altered in (rows[:-1], rows[:1] + rows, [*rows[:65], "AFTERLIGHT_POINT 98 97", *rows[66:]]):
                with self.assertRaises(ValueError):
                    d.check_points(altered, route, "proven")
            with self.assertRaises(ValueError):
                d.check_points(rows, route, "hints")

    def test_blackout(self):
        with zipfile.ZipFile(d.R8) as z:
            data = d.parse(z.read("gi-bary8-id-motion.json"))
        for t in (324, 325, 326, 360, 361):
            record = next(s for s in data["launches"][1] if f" tick={t} " in s)
            active = not 325 <= t <= 360
            count = {324: 324, 325: 325, 326: 325, 360: 325, 361: 326}[t]
            shadow = (f"PointUpdates:{count} PointFaces:276 PointCPUBytes:20256 PointGPUBytes:6912 "
                      f"PointRingBytes:40960 PointUploadedBytes:{6912 if active or t == 325 else 0} "
                      f"PointRasterNS:12000 PointActive:{str(active).lower()} ")
            state = "{" + shadow + record.split(" GI={")[1]
            d.state(state, "proven", "shared", t, moving=True)
            for broken in (state.replace("PointActive:", "PointActive:false PointActive:"),
                           state.replace("PointRingBytes:40960", "PointRingBytes:8192"),
                           state.replace(f"PointUpdates:{count}", f"PointUpdates:{count-1}")):
                with self.assertRaises(ValueError):
                    d.state(broken, "proven", "shared", t, moving=True)

    def test_paired_wrapper(self):
        def simulated_collector():
            with zipfile.ZipFile(d.R8) as z:
                for slot, mode in enumerate(w.MODES):
                    path = f"gi-bary8-id-short/idle-0-{[0,2,1,5][slot]}-{mode}.log"
                    log = d.lines(z.read(path))
                    log[0] = log[0].replace("short:", "play:")
                    spec, version = log[0].split()[1], log[2].split()[1]
                    token = spec.split(":")[-1]
                    state = ("{PointUpdates:1 PointFaces:276 PointCPUBytes:20256 PointGPUBytes:6912 "
                             "PointRingBytes:8192 PointUploadedBytes:0 PointRasterNS:1000 PointActive:true "
                             + next(s.split(" GI={")[1] for s in log if s.startswith("Afterlight tick=60 ")))
                    markers = [s for s in log if s.startswith(("AFTERLIGHT_SESSION ", "AFTERLIGHT_BUILD ",
                                                              "AFTERLIGHT_VIEW ", "AFTERLIGHT_DIAGNOSTIC "))]
                    rows = [f"AFTERLIGHT_PIXELS {token} tick={t} rgb={'a'*64} mode={mode} GI={state}" for t in d.IDLE]
                    text = "\n".join([*markers, "foreign text", *rows])
                    self.assertEqual(len(w.pixels.renderer_samples(text, spec, version)), 12)

        out = io.StringIO()
        with patch.object(w.pixels, "main", simulated_collector), patch.object(
                sys, "argv", ["wrapper", "--witness", "offline.json", "--paired"]), patch.object(
                Path, "open", mock_open()) as opened:
            w.main()
            for call in opened.return_value.write.call_args_list:
                out.write(call.args[0])
        self.assertNotIn("foreign text", out.getvalue())
        self.assertEqual([len(r) for r in json.loads(out.getvalue())], [16]*4)


if __name__ == "__main__":
    unittest.main()
