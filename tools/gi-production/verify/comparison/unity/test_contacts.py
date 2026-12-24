"""Regression checks for the geometry-only contact replay."""
import unittest
import numpy as np

import contacts


class Contacts(unittest.TestCase):
    def test_crossing(self):
        boxes = np.array([[[-1., -1., -1.], [0., 1., 1.]],
                          [[.25, -1., -1.], [.250001, 1., 1.]]])
        origin = np.array([[.0001, 0., 0.]])
        targets = np.array([[[.25, 0., 0.], [.251, 0., 0.], [.1, 0., 0.]]])
        for interior, expected in ((False, [False, False, True]), (True, [True, False, True])):
            np.testing.assert_array_equal(contacts.clear(boxes, np.array([0]), origin, targets, interior),
                                          [expected])

    def test_parallel(self):
        boxes = np.array([[[-1., -1., -1.], [0., 1., 1.]], [[.25, 0., -1.], [.5, 1., 1.]]])
        origin = np.array([[.0001, 0., 0.]])
        taps = np.array([[[.75, 0., 0.], [.75, .5, 0.], [.75, -.5, 0.]]])
        np.testing.assert_array_equal(contacts.clear(boxes, np.array([0]), origin, taps, True),
                                      [[True, False, True]])

    def test_geometry_and_masks(self):
        # All six orientations, both halves and all 169 cells on a face.
        geometry = np.array([[[1., 2., 3.], [5., 7., 9.]]])
        points, axes, signs = [], [], []
        for axis in range(3):
            for sign in (-1, 1):
                for i in range(13):
                    for j in range(13):
                        for fy in (.2, .8):
                            uvw = np.zeros(3)
                            uvw[axis] = int(sign > 0)
                            uvw[(axis+1)%3] = (i+.5)/13
                            uvw[(axis+2)%3] = (j+fy)/13
                            points.append(geometry[0, 0]+(geometry[0, 1]-geometry[0, 0])*uvw)
                            axes.append(axis)
                            signs.append(sign)
        p = np.array(points)
        w, idx, q, face, index = contacts.taps(geometry, np.full(12, 13), np.array(axes),
                                               np.array(signs), np.zeros(len(points), int), p)
        np.testing.assert_allclose((q*w[:, :, None]).sum(axis=1), p, atol=1e-12)
        np.testing.assert_array_equal(np.sort(face*169+index), np.arange(12*169))
        np.testing.assert_array_equal(idx//105, np.repeat(face[:, None], 3, axis=1))


if __name__ == "__main__":
    unittest.main()
