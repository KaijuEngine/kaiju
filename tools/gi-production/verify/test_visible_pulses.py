"""Synthetic geometry and signal checks. No capture files or device."""
import unittest

import numpy as np

import visible_pulses as pulses


class Pulses(unittest.TestCase):
    def setUp(self):
        self.boxes = {
            "Atrium": np.array([[-4., -.2, -5.], [4., 0., 5.]]),
            "Bench": np.array([[.78, .45, -1.25], [2.98, .65, -.15]]),
            "Monolith": np.array([[-1.19, .9, -.64], [-.71, 2.04, -.16]]),
        }

    def test_projected_paths(self):
        for name, expected in (("Atrium", (754, 485)), ("Bench", (1002, 401))):
            for t in pulses.TICKS:
                pixel, screen, taps, weights = pulses.footprint(t, name, self.boxes)
                if t == 310:
                    np.testing.assert_array_equal(pixel, expected)
                self.assertEqual(screen.shape, (81, 2))
                self.assertEqual(taps.shape, (49, 4, 2))
                np.testing.assert_allclose(weights.sum(axis=1), 1.)
                self.assertTrue((weights >= 0).all())

    def test_wrong_shadow_and_camera_obstruction(self):
        self.boxes["Monolith"] += [0., 4., 0.]
        with self.assertRaisesRegex(ValueError, "floor shadow"):
            pulses.footprint(310, "Atrium", self.boxes)
        self.boxes["screen"] = np.array([[-4., 0., 1.], [4., 3., 1.1]])
        with self.assertRaisesRegex(ValueError, "coverage"):
            pulses.footprint(310, "Bench", self.boxes)

    def test_weighted_pixels(self):
        image = np.zeros((2, 2, 3), dtype=np.uint8)
        image[0, 1, 0], image[1, 0, 1], image[1, 1, 2] = 40, 80, 120
        xy = np.array([[0, 0], [1, 0], [0, 1], [1, 1]])
        box, world = pulses.sample(image, xy, xy[None], np.array([[.1, .2, .3, .4]]))
        np.testing.assert_allclose(box, [10, 20, 30])
        np.testing.assert_allclose(world, [8, 24, 48])

    def test_gain_removes_direct_variation(self):
        off = np.full((len(pulses.TICKS), 3), 60.)
        off[2, 2] += 25
        live = off+np.arange(len(pulses.TICKS))[:, None]
        live[3, 0] += 7
        row = pulses.summary(off, live)
        self.assertEqual(row["gain_curvature"], [0., 3.5, 7., 3.5, 0.])
        self.assertEqual((row["peak"], row["peak_tick"]), (7., 310))


if __name__ == "__main__":
    unittest.main()
