"""Offline rejection tests for the Unity timing and linear diagnostics."""
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import numpy as np

import linear
import player


class Measurements(unittest.TestCase):
    def test_order(self):
        blocks = list(player.blocks())
        self.assertEqual(len(blocks), 24)
        for i in range(0, len(blocks), 4):
            mirror = ["off", "on", "on", "off"]
            if blocks[i][1] == 1:
                mirror = ["on", "off", "off", "on"]
            self.assertEqual([b[-1] for b in blocks[i:i+4]], mirror)

    def test_timing(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "timing.csv"
            content = ("# route=Tour shared=True size=1280x720 graphics=Vulkan version=6000.7.1f1 frequency=10000000\n"
                       "tick,host_ticks\n" + "".join(f"{i},12000\n" for i in range(34, 154)))
            path.write_text(content)
            self.assertEqual(player.read(path, "tour", "on"), [1.2]*120)
            for old, new in [("Vulkan", "D3D11"), ("1280", "1279"), ("True", "False"), ("6000.7", "6000.2"),
                             ("10000000", "0"), ("153,12000", ""), ("34,12000", "34,0"), ("40,12000", "39,12000")]:
                path.write_text(content.replace(old, new))
                with self.assertRaises(ValueError):
                    player.read(path, "tour", "on")

    def test_launch_fails_on_disabled_pass(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp)
            (path/"run.log").write_text("Afterlight Tour Vulkan 1280x720 GI=False multi=True patches=True\n"
                                       "Afterlight capture complete")
            with patch.object(player.subprocess, "run") as run, self.assertRaises(ValueError):
                player.launch(path/"game.exe", path, "tour", "on", "run", True)
            self.assertNotIn("-galleryOff", run.call_args.args[0])

    def test_direct(self):
        bright, black = np.ones(2), np.zeros(2)
        self.assertEqual(linear.direct(black, black, black), ("", ""))
        self.assertEqual(linear.direct(bright, bright, bright), (1, 0))
        for invalid in (black, -bright, [np.nan, 0], [np.inf, 0], []):
            with self.assertRaises(ValueError):
                linear.direct(bright, np.array(invalid), bright)
        with self.assertRaises(ValueError):
            linear.direct(black, black, bright)
        linear.check([.05]*25)
        for gaps in ([.01]*24, [.01]*26, [.01]*24+[.05001]):
            with self.assertRaises(ValueError):
                linear.check(gaps)

    def test_published_linear(self):
        root = Path(__file__).resolve().parents[5]
        linear.replay(root / "docs/research/gi/p1/unity-linear.zip")


if __name__ == "__main__":
    unittest.main()
