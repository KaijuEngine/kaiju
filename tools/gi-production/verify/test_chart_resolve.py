"""Run directly with python -B. No build or graphics device required."""
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch
from zipfile import ZipFile

import numpy as np
from PIL import Image

import chart_resolve as check


ARCHIVE = Path(__file__).resolve().parents[3] / "docs/research/gi/p1/general-reference.zip"


class Resolve(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.prefix = Path(folder.name) / "before"

    @unittest.skipUnless(ARCHIVE.exists(), "saved first-bounce captures unavailable")
    def test_original_nocturne_fails(self):
        with ZipFile(ARCHIVE) as archive:
            for mode in ("off", "live", "reference"):
                path = Path(f"{self.prefix}-nocturne-{mode}-idle")
                path.mkdir()
                path.with_suffix(".log").write_bytes(archive.read(f"nocturne/{mode}.log"))
                image = "off" if mode == "live" else mode
                (path / "012.png").write_bytes(archive.read(f"nocturne/{image}.png"))
        original = check.read(self.prefix, "nocturne")
        with self.assertRaisesRegex(ValueError, "914 pixels decreased"):
            check.compare("nocturne", original, original)

    def test_coverage(self):
        marker = (
            "KAIJU_CHART_REFERENCE lights=1 samples=256 valid=99757 unsupported=12415 "
            "positive=30271 rms=0.0191701887 rmsStdErr=0.000924603296\n"
            "Afterlight tick=10 mode=reference route=idle receiver=charts GI={Faces:36308 Sites:112172 "
            "Lights:1 CPUBytes:6547196 GPUBytes:6419300 UploadedBytes:0 Skipped:0 Updates:1 Fallback: "
            "Donors:0 RelativeError:0 Orders:1 FeedbackAge:0 Restored:false Applied:{Version:0 Orders:0 "
            "Temporal:false GuideOpenings:false IndirectOnly:false}}\n")
        path = Path(f"{self.prefix}-nocturne-reference-idle")
        path.mkdir()
        Image.new("RGB", (1280, 720)).save(path / "012.png")
        log = path.with_suffix(".log")
        log.write_text(marker)
        before = check.arm(self.prefix, "nocturne", "reference")
        log.write_text(marker.replace("}}", "} SiteCount:0 SiteFailure:0 CacheRejected:0 CacheDrawBytes:0}"))
        after = check.arm(self.prefix, "nocturne", "reference")
        check.compare("nocturne", (before[0], *before), (after[0], *after))
        for old, new in (("Fallback:", "Fallback:unsupported mesh"), ("Skipped:0", "Skipped:1"),
                         ("Faces:36308", "Faces:276"), ("Updates:1", "Updates:0"),
                         ("valid=99757", "valid=99756"), ("unsupported=12415", "unsupported=0"),
                         ("samples=256", "samples=0"), ("0.000924603296", "nan")):
            with self.subTest(old=old), self.assertRaises(ValueError):
                log.write_text(marker.replace(old, new))
                check.arm(self.prefix, "nocturne", "reference")

    def test_per_channel_and_matched_controls(self):
        off = np.array([[[30, 30, 30]]], dtype=np.uint8)
        stats = ["same reference metadata"]
        after = off, off + 1, stats
        old = off, np.array([[[29, 35, 35]]], dtype=np.uint8), stats
        self.assertEqual(check.compare("gallery", old, after)["before_decreases"], 1)
        with self.assertRaisesRegex(ValueError, "1 pixel decreased"):
            check.compare("gallery", after, old)
        with self.assertRaisesRegex(ValueError, "off image"):
            check.compare("gallery", old, (off + 1, off + 2, stats))
        with self.assertRaisesRegex(ValueError, "statistics"):
            check.compare("gallery", old, (off, off + 1, ["different uncertainty"]))

    def test_zero_and_inactive_reference(self):
        off = np.array([[[30, 30, 30]]], dtype=np.uint8)
        with patch.object(check, "arm", side_effect=[(off, []), (off + 1, [])]):
            with self.assertRaisesRegex(ValueError, "mapped zero"):
                check.read(self.prefix, "gallery")
        with patch.object(check, "arm", return_value=(off, [])):
            with self.assertRaisesRegex(ValueError, "positive response"):
                check.read(self.prefix, "gallery")


if __name__ == "__main__":
    unittest.main()
