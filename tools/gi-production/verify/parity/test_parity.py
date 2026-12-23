"""Host-only regression checks for both disabled-renderer diagnostics."""
import json
from pathlib import Path
import unittest

import check
import gather
import active
import specialize
import inline
import bench_rays
import planes

DOCS = Path(__file__).resolve().parents[4] / "docs/research/gi/p1"
LOG = (DOCS / "parity.log").read_text(encoding="utf8")
SUMMARY = json.loads((DOCS / "parity.json").read_text(encoding="utf8"))
SPEC, VERSION = SUMMARY["spec"], SUMMARY["version"]


class ParityTests(unittest.TestCase):
    def test_measured(self):
        self.assertEqual(check.analyze(LOG, SPEC, VERSION), SUMMARY)
        for bad in (LOG.replace("barriers=32 ", "barriers=0 "), LOG.replace("tick=514 ", "tick=511 "),
                    LOG.replace("barriers=128 ", "barriers=1 "), LOG.replace(VERSION, "other")):
            with self.assertRaises(ValueError):
                check.analyze(bad, SPEC, VERSION)

    def test_coverage(self):
        pairs, separation = bench_rays.rectangle()
        self.assertEqual(pairs, {(("Bench", "Z"), ("Atrium", "Y")): 56})
        self.assertGreater(separation, 1.56)
        self.assertEqual(bench_rays.faces(848, 456)[0][1], "Atrium")

    def test_measured_planes(self):
        self.check_planes("attachments")

    def test_measured_inline(self):
        self.check_planes("inline")
        ordinary = (DOCS / "parity-attachments.log").read_text(encoding="utf8").splitlines()
        inline_log = (DOCS / "parity-inline.log").read_text(encoding="utf8").splitlines()
        def frame(row):
            fields = dict(item.split("=", 1) for item in row.split()[2:])
            return tuple(fields[k] for k in ("rgb", "color", "position", "normal"))
        expected = next(frame(line) for line in ordinary if line.startswith("AFTERLIGHT_PLANES ") and "tick=126 " in line)
        self.assertEqual({frame(line) for line in inline_log if line.startswith("AFTERLIGHT_PLANES ")}, {expected})

    def test_measured_constant(self):
        self.check_planes("constant")

    def test_measured_gather(self):
        self.check_planes("gather")

    def check_planes(self, name):
        summary = json.loads((DOCS / f"parity-{name}.json").read_text(encoding="utf8"))
        log = (DOCS / f"parity-{name}.log").read_text(encoding="utf8")
        # The launcher's APK digest is external to the game's markers.
        summary.pop("apk")
        actual = planes.analyze(log, summary["spec"], summary["version"], check.ARCHIVE)
        self.assertEqual(json.loads(json.dumps(actual)), summary)

    def test_inline_assets(self):
        root = DOCS.parents[3]
        textures = root / "src/editor/editor_embedded_content/editor_content/textures"
        for name, expected in inline.DEFAULTS.items():
            self.assertEqual(inline.sha((textures / name).read_bytes()), expected)
        with self.assertRaises(ValueError):
            inline.specialize(b"other fragment")
        with self.assertRaises(ValueError):
            inline.verified_module(DOCS / "parity.log")

    def test_measured_active(self):
        for mode in ("shared", "lookup"):
            summary = json.loads((DOCS / f"parity-active-{mode}.json").read_text(encoding="utf8"))
            log = (DOCS / f"parity-active-{mode}.log").read_text(encoding="utf8")
            summary.pop("apk")
            result = active.analyze(log, summary["spec"], summary["version"], specialize.RELAXED)
            self.assertEqual(json.loads(json.dumps(result)), summary)
            self.assertEqual(result["hdr_masks"]["base"], result["hdr"])
            self.assertEqual(result["totals"]["base"], result["hdr"])
            for event in result["events"]:
                self.assertLess(max(point["error"] for point in event["samples"]), .000161)
            for line in log.splitlines():
                if not line.startswith("AFTERLIGHT_ACTIVE "):
                    continue
                fields = dict(item.split("=", 1) for item in line.split()[2:])
                if int(fields["changed"]) == 0:
                    continue
                x0, y0, x1, y1 = map(int, fields["bounds"].split(","))
                hits = {bench_rays.faces(x, y)[0][1] for x in range(x0, x1+1) for y in range(y0, y1+1)}
                self.assertTrue(hits and hits <= {"West", "WestPier"})

    def test_active(self):
        spec = SPEC.replace("off", "lookup")
        token = spec.split(":")[-1]
        lines = [s.replace(SPEC, spec).replace("mode=off", "mode=lookup")
                 .replace("Faces:0 Sites:0 Lights:0", "Faces:276 Sites:6228 Lights:1")
                 .replace("Updates:0 Fallback: Donors:0", "Updates:1 Fallback: Donors:400")
                 for s in LOG.splitlines() if not s.startswith("AFTERLIGHT_PARITY ")]
        for tick in range(41, 229, 17):
            changed = int(tick == 228)
            parts = [f"AFTERLIGHT_ACTIVE {token} tick={tick} passes={tick} mode=lookup",
                     f"source={specialize.PATCHED} probe={active.ACTIVE} modules=4",
                     f"changed={changed} peak={changed} uv=0 base=0 fetch={changed} at=0,0",
                     f"hdr_masks=0,0,0,0,{changed},0,0,0 quads={'00'*16},{'00'*16}"]
            for key in ("atlas", "white", "floor"):
                parts.append(f"{key}={'0'*64}")
            for name, size in zip(planes.FORMATS, (3, 8, 16, 8)):
                digest = str(changed if name != "position" else 0) * 64
                parts += [f"{name}={digest}", f"{name}_pair={'00'*size},{'00'*size}"]
            lines.append(" ".join(parts))
        log = "\n".join(lines)
        result = active.analyze(log, spec, VERSION, specialize.RELAXED)
        self.assertEqual(result["hdr_masks"]["fetch"], 1)
        self.assertEqual(result["unique"]["atlas"], 1)
        for bad in (log.replace("fetch=1", "fetch=0"), log.replace("tick=228 ", "tick=230 "),
                    log.replace(active.ACTIVE, specialize.PATCHED), log.replace("modules=4", "modules=0")):
            with self.assertRaises(ValueError):
                active.analyze(bad, spec, VERSION, specialize.RELAXED)
        point = active.decode_quad((.5,.5,1,1), (.25,.25,.25,1), bytes([255]*4+[0]*12))
        self.assertEqual(point["error"], 0)

    def test_planes(self):
        token = SPEC.split(":")[-1]
        lines = [s for s in LOG.splitlines() if not s.startswith("AFTERLIGHT_PARITY ")]
        for tick in range(41, 229, 17):
            changed = int(tick == 228)
            parts = [f"AFTERLIGHT_PLANES {token} tick={tick} passes={tick-1} changed={changed}",
                     f"peak={changed} bounds=0,0,0,0 at=0,0"]
            for name, size in zip(planes.FORMATS, (3, 8, 16, 8)):
                delta = changed if name in ("rgb", "color") else 0
                digest = str(delta)*64
                before = "00"*size
                after = "00"*(size-1) + f"{delta:02x}"
                parts.extend([f"{name}={digest}", f"{name}_pair={before},{after}"])
            for name in planes.FIELDS:
                delta = changed if name == "hdr" else 0
                parts.append(f"{name}={delta},{delta}")
            lines.append(" ".join(parts))
        log = "\n".join(lines)
        result = planes.analyze(log, SPEC, VERSION, check.ARCHIVE)
        self.assertEqual(result["unique"], dict(rgb=2, color=2, position=1, normal=1))
        self.assertEqual(result["total_by_channel_and_intersection"]["hdr"], [1, 1])
        samples = [f"AFTERLIGHT_GATHER {token} tick={tick} source={gather.ORIGINAL} probe={'a'*64} "
                   "modules=1 neutral=880000 changed=0 hdr_overlap=0" for tick in range(41, 229, 17)]
        probe = "\n".join([log, *samples])
        result = planes.analyze(probe, SPEC, VERSION, check.ARCHIVE)
        self.assertEqual(result["gather"]["changed"], 0)
        for bad in (probe.replace("modules=1", "modules=0"), probe.replace("neutral=880000", "neutral=15"),
                    probe.replace("hdr_overlap=0", "hdr_overlap=1"), probe.replace(samples[0], "")):
            with self.assertRaises(ValueError):
                planes.analyze(bad, SPEC, VERSION, check.ARCHIVE)
        markers = [f"AFTERLIGHT_INLINE {token} tick={tick} source={gather.ORIGINAL} probe={inline.PROBE} "
                   "modules=4" for tick in range(41, 229, 17)]
        trial = "\n".join([log, *markers])
        self.assertFalse(planes.analyze(trial, SPEC, VERSION, check.ARCHIVE)["inline"]["stable"])
        uniform = dict(archive=check.ARCHIVE, unique={name: 1 for name in planes.FORMATS},
                       regular={i: "0"*64 for i in (60, 90, 120)})
        self.assertTrue(inline.summarize(uniform, markers, token, "0"*64)["inline"]["stable"])
        self.assertFalse(inline.summarize(uniform, markers, token, "1"*64)["inline"]["stable"])
        for bad in (trial.replace("modules=4", "modules=0"), trial.replace(markers[0], ""),
                    trial.replace(inline.PROBE, gather.ORIGINAL), trial + "\n" + "\n".join(samples)):
            with self.assertRaises(ValueError):
                planes.analyze(bad, SPEC, VERSION, check.ARCHIVE)
        for bad in (log.replace("hdr=1,1", "hdr=0,1"), log.replace("tick=228 ", "tick=229 "),
                    log.replace("peak=1 ", "peak=2 "), log.replace("xyz=0,0", "xyz=1,0")):
            with self.assertRaises(ValueError):
                planes.analyze(bad, SPEC, VERSION, check.ARCHIVE)


if __name__ == "__main__":
    unittest.main()
