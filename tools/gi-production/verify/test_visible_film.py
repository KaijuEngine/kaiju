"""Analytic controls for offline wall tracking. No engine, video or device."""
import unittest
from unittest.mock import patch

import numpy as np

import visible_film as film


class Film(unittest.TestCase):
    def test_projection_and_return(self):
        points = np.array([[1.54, .98, -2.325], [0., 2., 5.]])
        for tick, pixel in ((142, (984, 365)), (143, (1010, 368)), (144, (1039, 370))):
            cam = film.camera(tick)
            xy, depth = film.project(cam, points)
            np.testing.assert_array_equal(xy[0].round(), pixel)
            np.testing.assert_allclose(cam[0]+film.rays(cam, xy).T*depth[:, None], points, rtol=0, atol=1e-12)
        self.assertLess(film.project(film.camera(213), points)[1][0], 0)
        np.testing.assert_allclose(film.project(film.camera(10), points)[0], film.project(film.camera(370), points)[0])

    def test_diagonal_excludes_ties_and_dispatch_edges(self):
        for line in (np.array([1, .39, -832.5]), np.array([-.23, 1, -351.25])):
            points, k = film.diagonal_pairs(line)
            self.assertGreater(len(points), 100)
            a = points @ line[:2] + line[2]
            b = a + line[k]
            self.assertTrue((a*b < 0).all())
            self.assertTrue(((points[:, k]+1) % 8 != 0).all())
        self.assertEqual(len(film.diagonal_pairs(np.array([1., 0., -700.]))[0]), 0)

    def test_depth_and_opaque_obstruction(self):
        cam = film.camera(361)
        boxes = {"wall": (np.array([-4, 0, -3]), np.array([4, 4, -2])),
                 "column": (np.array([-.25, 0, -.5]), np.array([.25, 4, 0]))}
        np.testing.assert_array_equal(film.on_face(cam, np.array([[640, 360], [830, 360]]), boxes, 0), [False, True])

    def test_spatial_control(self):
        off = np.full((100, 100, 3), 100, dtype=np.uint8)
        live = off.copy()
        live[:, 48:, 0] += 14
        off[31, 48, 0] += 6
        with patch.object(film, "on_face", side_effect=lambda c, p, b, w: np.ones(len(p), bool)):
            loc, values = film.pair_samples(None, None, 0, off, live, np.array([[47, 25], [47, 31]]), 0, 4)
        np.testing.assert_array_equal(loc, [[47, 25]])
        np.testing.assert_array_equal(values, [[14, 0, 0]])

    def test_world_curvature_excludes_silhouettes_and_unstable_off(self):
        hist = []
        for tick, red in enumerate((54, 31, 55)):
            off = np.full((4, 3), 100, dtype=np.int16)
            off[1, 0] += 10*tick
            live = off.copy()
            live[:, 0] += red
            live[3, 0] = 120+3*tick
            hist.append((np.full((4, 2), tick), np.array([True, True, tick != 1, True]), off, live))
        valid, gain, disabled, enabled = film.curvature(hist)
        np.testing.assert_array_equal(valid, [True, False, False, True])
        np.testing.assert_array_equal(gain, [47, 0])
        np.testing.assert_array_equal(disabled, [0, 0])
        np.testing.assert_array_equal(enabled, gain)
        summary = film.Distribution()
        summary.add(gain, 143, hist[1][0][valid])
        result = summary.result()
        self.assertEqual((result["p95"], result["peak"], result["ge8"]), (23.5, 23.5, 1))


if __name__ == "__main__":
    unittest.main()
