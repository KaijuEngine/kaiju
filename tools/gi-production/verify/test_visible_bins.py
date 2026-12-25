"""Offline geometry and control-pair checks for the projected bin audit."""
import unittest
from unittest.mock import patch

import numpy as np

import visible_bins as bins
import visible_film as film


class Bins(unittest.TestCase):
    def test_winding_and_front_and_rear_wall(self):
        for tick, z, sign in ((10, -2., 1), (213, 5., -1)):
            cam = film.camera(tick)
            diagonal = np.array([[-1., 0., z], [1., 2., z]])
            u = np.array([1., 1., 0.])/np.sqrt(2)
            v = sign*np.array([-1., 1., 0.])/np.sqrt(2)
            points = np.array([diagonal[0]+.625*u+.125*v, diagonal[1]-.875*u-.375*v])
            xy, depth = film.project(cam, points)
            self.assertTrue((depth > 0).all())
            expected = np.array([[2.5, .5, 1], [3.5, 1.5, -1]])
            np.testing.assert_allclose(bins.coordinates(cam, xy, diagonal), expected, atol=1e-10)
            expected[:, 2] *= -1
            np.testing.assert_allclose(bins.coordinates(cam, xy, diagonal[::-1]), expected, atol=1e-10)

    def test_crossings_exclude_diagonals_and_unmatched_controls(self):
        uv = np.tile([.3, .3, 1.], (8, 6, 1))
        uv[:, :, 0] = [.99, 1.01, .92, .95, 1.07, 1.09]
        uv[1] = uv[1][:, [1, 0, 2]]  # cross the other axis
        uv[2, :, 0] = 1.1              # same bin
        uv[3, 5, 2] = -1               # original face changes
        uv[4, 2, 1] = 1.01             # control crosses another edge
        uv[5, 4:6, 0] = 2.01           # both right endpoints in a third bin
        uv[6, :, 2] = 0                # on the shared diagonal
        uv[7, 1, 0] = np.nan
        np.testing.assert_array_equal(bins.crossings(uv), [True, True]+[False]*6)

    def test_stationary_off_and_all_six_visible(self):
        cam = film.camera(120)
        diagonal = np.array([[1.2, 0., -2.325], [4., 4., -2.325]])
        points = np.array([[741, 370]])
        off = np.zeros((720, 1280, 3), dtype=np.uint8)
        visible = np.ones(6, bool)
        with patch.object(film, "on_face", return_value=visible):
            args = cam, {}, 0, diagonal, off, points, 0
            xy = bins.pairs(*args)
            np.testing.assert_array_equal(xy[0, :, 0], [741, 742, 737, 738, 745, 746])
            visible[-1] = False
            self.assertEqual(len(bins.pairs(*args)), 0)
            visible[-1] = True
            off[370, 746, 1] = 4
            self.assertEqual(len(bins.pairs(*args)), 0)


if __name__ == "__main__":
    unittest.main()
