"""Host-only checks for the stationary chart diagnostic."""
import contextlib
import io
import unittest

import receiver_pixels as pixels
import session


TOKEN = "a" * 16
VERSION = "session-charts-" + "b" * 32
ARGS = ["--serial", "test", "--apk", "test.apk", "--receiver", "charts"]


def chart_log(mode, count):
    spec = session.request("play", mode, "idle", "charts", "6", TOKEN)
    lines = [f"AFTERLIGHT_SESSION {spec}", f"AFTERLIGHT_DIAGNOSTIC charts {TOKEN}",
             f"AFTERLIGHT_BUILD {VERSION} {TOKEN}",
             "AFTERLIGHT_VIEW 720p size=1280x720 raster=1280x720"]
    faces, sites, cpu, gpu, updates = (0, 0, 0, 0, 0) if mode == "off" else (count, 1024, 16, 32, 1)
    state = (f"GI={{Faces:{faces} Sites:{sites} Lights:0 CPUBytes:{cpu} GPUBytes:{gpu} UploadedBytes:0 "
             f"Skipped:0 Updates:{updates} Fallback: Donors:0 RelativeError:0 Orders:0 FeedbackAge:0 Restored:false "
             "Applied:{Version:0 Orders:0 Temporal:false GuideOpenings:false IndirectOnly:false}}")
    for tick in pixels.ticks("charts"):
        lines.append(f"AFTERLIGHT_PIXELS {TOKEN} tick={tick} rgb={'c'*64} mode={mode} {state}")
    return spec, "\n".join(lines)


class Tests(unittest.TestCase):
    def test_material_storage(self):
        def samples(n, filtered=2, slots=24):
            return [f"AFTERLIGHT_TEXELS {TOKEN} tick={tick} bytes=2097152 uploaded={n*16384} "
                    f"images={n} slots={slots*tick} sampled={filtered*tick}" for tick in pixels.ticks("charts")]

        rows = samples(3)
        pixels.verify_texels(rows, TOKEN, "gallery")
        pixels.verify_texels(samples(4), TOKEN, "textured")
        pixels.verify_texels(samples(3, 0), TOKEN, "nocturne")
        pixels.verify_texels([], TOKEN, None)
        for bad in (rows[:-1], rows + rows[-1:], rows[::-1],
                    samples(2), samples(3, 0), samples(3, slots=0),
                    samples(3, slots=25)[:1] + rows[1:], samples(3, 3)[:1] + rows[1:],
                    [r.replace("49152", "32768") for r in rows],
                    [r.replace("2097152", "2097153") for r in rows]):
            with self.assertRaises(ValueError):
                pixels.verify_texels(bad, TOKEN, "gallery")
        for scene in ("nocturne", "textured", "unknown"):
            with self.assertRaises(ValueError):
                pixels.verify_texels(rows, TOKEN, scene)
        with self.assertRaises(ValueError):
            pixels.verify_texels(rows, TOKEN, None)

    def test_shadow_evidence(self):
        rows = [f"AFTERLIGHT_CUBE {TOKEN} tick={tick} faces=6 bytes=3145728" for tick in pixels.ticks("charts")]
        pixels.verify_cubes(rows, TOKEN, True)
        pixels.verify_cubes([], TOKEN, False)
        for bad in (rows[:-1], rows + rows[-1:], rows[::-1],
                    [r.replace("faces=6", "faces=5") for r in rows],
                    [r.replace("3145728", "3145727") for r in rows],
                    [r.replace(TOKEN, "bad") for r in rows]):
            with self.assertRaises(ValueError):
                pixels.verify_cubes(bad, TOKEN, True)
        with self.assertRaises(ValueError):
            pixels.verify_cubes(rows, TOKEN, False)

    def test_charts_cli(self):
        args = pixels.parse_args([*ARGS, "--scene", "Nocturne"])
        self.assertEqual((args.scene, args.paired, args.size), ("nocturne", True, "720p"))
        self.assertEqual(session.parse_args(["install", *ARGS, "--model", "Surface Duo 2"]).receiver, "charts")
        with contextlib.redirect_stderr(io.StringIO()):
            with self.assertRaises(SystemExit):
                pixels.parse_args(ARGS)
            with self.assertRaises(SystemExit):
                pixels.parse_args([*ARGS, "--scene", "bistro"])
            with self.assertRaises(SystemExit):
                pixels.parse_args([*ARGS, "--scene", "gallery", "--off-only"])
            with self.assertRaises(SystemExit):
                session.parse_args(["short", *ARGS, "--model", "Surface Duo 2", "--output", "unused"])

    def test_identity(self):
        info = f"package: name='{session.PACKAGE}' versionName='{VERSION}'"
        self.assertEqual(session.apk_version(info, "charts"), VERSION)
        with self.assertRaises(ValueError):
            session.apk_version(info, "spatial")
        with self.assertRaises(ValueError):
            session.apk_version(info.replace("charts", "temporal16"), "charts")
        for action, mode, route, n in [("play", "shared", "idle", "6"), ("play", "off", "tour", "6"),
                                       ("play", "off", "idle", "13"), ("short", "off", "idle", "6")]:
            with self.assertRaises(ValueError):
                session.request(action, mode, route, "charts", n, TOKEN)

    def test_coverage(self):
        for scene, count in [("gallery", 276), ("textured", 916), ("nocturne", 36308)]:
            for mode in ("off", "live", "lookup"):
                spec, log = chart_log(mode, count)
                samples = pixels.renderer_samples(log, spec, VERSION, scene)
                self.assertEqual(list(samples), [*map(str, range(60, 70)), "90", "120"])
                for bad in [log.replace("Skipped:0", "Skipped:1", 1),
                            log.replace("Fallback: ", "Fallback:failed ", 1),
                            log.replace(" Updates:", " Updates:5", 1),
                            log.replace("tick=65", "tick=66"),
                            log.replace(VERSION, VERSION + "f"), log + "\nAFTERLIGHT_INVALID paused"]:
                    with self.assertRaises(ValueError):
                        pixels.renderer_samples(bad, spec, VERSION, scene)
                if mode == "off":
                    corrupt = [log.replace("CPUBytes:0", "CPUBytes:1"), log.replace("Sites:0", "Sites:1")]
                else:
                    corrupt = [log.replace(f"Faces:{count}", "Faces:1"), log.replace("Sites:1024", "Sites:0"),
                               log.replace("Sites:1024", "Sites:1023", 1)]
                    with self.assertRaises(ValueError):
                        pixels.renderer_samples(log, spec, VERSION, "gallery" if scene != "gallery" else "textured")
                for bad in corrupt:
                    with self.assertRaises(ValueError):
                        pixels.renderer_samples(bad, spec, VERSION, scene)

    def test_arm_hashes(self):
        def arm(value):
            return dict(renderer=dict.fromkeys(map(str, pixels.ticks("charts")), value), display=[value]*3)

        modes = {mode: arm("placement" if mode == "lookup" else "off") for mode in pixels.CHART_MODES}
        self.assertEqual(pixels.paired_errors(modes, "charts"), [])
        for change in [dict(live=arm("wrong")), dict(lookup=arm("off")), dict(repeat_off=arm("wrong"))]:
            self.assertEqual(len(pixels.paired_errors(dict(modes, **change), "charts")), 2)
        modes["live"]["display"][2] = "tear"
        modes["lookup"]["renderer"]["64"] = "unstable"
        self.assertIn("display unstable within live", pixels.paired_errors(modes, "charts"))
        self.assertIn("renderer unstable within lookup", pixels.paired_errors(modes, "charts"))
        del modes["live"]
        with self.assertRaises(ValueError):
            pixels.paired_errors(modes, "charts")
