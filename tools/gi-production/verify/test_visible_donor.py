"""Analytic positive and rejection controls, independent of a player build."""
import unittest

import numpy as np

import visible_donor as donor


class HiddenDonorTests(unittest.TestCase):
    def setUp(self):
        self.boxes = {
            "Vermilion": np.array([[-4., .1, .8], [-3.88, 3.9, 4.4]]),
            "EastPier": np.array([[1.2, 0., -2.675], [4., 4., -2.325]]),
            "Monolith": np.array([[-1.19, .9, -.64], [-.71, 2.04, -.16]]),
        }

    def test_visibility(self):
        for tick in (*donor.POWERED, donor.BLACKOUT):
            (y, x), z = donor.patch(tick, self.boxes)
            self.assertGreater(len(y), 3000)
            self.assertEqual(len(y), len(x))
            self.assertLess(z, 1.4)
        with self.assertRaisesRegex(ValueError, "on screen"):
            donor.patch(donor.PANEL, self.boxes)
        # Move the blocker without changing the camera or receiver.
        self.boxes["Monolith"] += [0, 2, 0]
        with self.assertRaisesRegex(ValueError, "direct illumination"):
            donor.patch(120, self.boxes)

    def test_hidden_path_obstruction(self):
        # A short divider between the red panel and EastPier. It does
        # not change camera coverage or the direct shadow.
        self.boxes["divider"] = np.array([[-2.4, 0., 1.8], [-2.3, 4., 2.4]])
        with self.assertRaisesRegex(ValueError, "blocked receiver"):
            donor.patch(120, self.boxes)

    def test_attribution(self):
        off = np.full((12, 3), 90, dtype=np.uint8)
        direct = np.full_like(off, 100)
        black = off, direct
        lit = off, direct+np.array([8, 1, 1], np.uint8)
        self.assertEqual(donor.difference(lit, black, 110)["red_excess"], 7)
        # Positive GI alone, a neutral increment and a changed direct
        # contribution cannot establish transfer from this red donor.
        for other in (lit, (off, lit[1]-3), (off-1, direct)):
            with self.assertRaises(ValueError):
                donor.difference(lit, other, 110)
        with self.assertRaises(ValueError):
            donor.difference((off, off), black, donor.BLACKOUT)
        self.assertEqual(donor.difference((off, off), (off, off), donor.BLACKOUT)["red_positive"], 0)
