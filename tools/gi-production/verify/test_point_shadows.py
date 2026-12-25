"""Small independent controls for the offline Gallery shadow comparison."""
import unittest
import numpy as np

import point_shadows as shadow


class ShadowTests(unittest.TestCase):
    def test_behind_endpoint_and_parallel(self):
        boxes = {"near": (np.array([1, 0, -1]), np.array([2, 1, 1])),
                 "far": (np.array([3, -2, -2]), np.array([4, 2, 2]))}
        rays = np.array([[1, 0, 0], [2, -.5, 0], [0, 1, 0], [2, .5, 0]]).T
        hit, owner, _ = shadow.cast(np.zeros(3), rays, boxes)
        np.testing.assert_array_equal(hit, [1, 1.5, np.inf, .5])
        np.testing.assert_array_equal(owner, [0, 1, -1, 0])
        np.testing.assert_array_equal(hit < 1, [False, False, False, True])

    def test_cube_axes(self):
        # Exercise every sign, all three major axes, and off-axis texel centers.
        for sign in (-1, 1):
            for axis in range(3):
                v = np.roll([sign, 103/512, -501/512], axis)
                np.testing.assert_array_equal(shadow.cube_centers(7*v[:, None])[:, 0], v)
        with self.assertRaises(ValueError):
            shadow.cube_centers(np.zeros((3, 1)))

    def test_cube_bias_and_obstruction(self):
        lamp = np.zeros(3)
        target = np.array([[3.], [.1], [-.2]])
        boxes = {"receiver": (np.array([3., -1, -1]), np.array([4., 1, 1]))}
        self_shadow, bias = shadow.cube_prediction(lamp, target, np.ones(1), boxes)
        self.assertFalse(self_shadow[0])
        self.assertGreater(bias[0], 0)
        boxes["opaque"] = (np.array([1., -1, -1]), np.array([1.1, 1, 1]))
        blocked, _ = shadow.cube_prediction(lamp, target, np.ones(1), boxes)
        self.assertTrue(blocked[0])
        unlit, _ = shadow.cube_prediction(lamp, target, -np.ones(1), boxes)
        self.assertFalse(unlit[0])

    def test_interior_and_counts(self):
        labels = np.zeros((6, 6), dtype=int)
        labels[1, 1] = 1
        kept = shadow.interior(labels, 1)
        self.assertFalse(kept[2, 2])
        self.assertTrue(kept[3, 3])
        self.assertEqual(kept.sum(), 12)
        result = shadow.score(np.array([True, True, True, False]),
                              np.array([True, True, False, True]),
                              np.array([True, False, True, False]))
        self.assertEqual(result, dict(pixels=3, exact=2, darkened=2, missing=1, excess=1))


if __name__ == "__main__":
    unittest.main()
