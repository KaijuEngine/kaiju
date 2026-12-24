"""Exercise segment boundaries independently of the lighting capture."""
import unittest
import numpy as np
from shadow_ceiling import visible


class Visibility(unittest.TestCase):
    def test_exclude_receiver_and_behind(self):
        lamp = np.array([0.,0.,0.])
        boxes = [(np.array([1.,-1.,-1.]), np.array([2.,1.,1.]))]
        rays = np.array([[1.,0.,0.], [3.,0.,0.], [-3.,0.,0.], [0.,4.,0.],
                         [1.,2.,0.], [3.,3.,0.], [1.00001,0.,0.]])
        np.testing.assert_array_equal(visible(lamp, rays, boxes, 1.e-7),
                                      [True, False, True, True, True, False, False])
        self.assertTrue(visible(lamp, rays[-1:], boxes, 1.e-4)[0])

    def test_thin_occluder_and_parallel_boundary(self):
        box = [(np.array([1.,-1.,-1.]), np.array([1.001,1.,1.]))]
        rays = np.array([[4.,0.,0.], [0.,2.,3.]])
        np.testing.assert_array_equal(visible(np.array([0.,1.,0.]),rays,box,1.e-7),[False,True])
        np.testing.assert_array_equal(visible(np.array([0.,1.01,0.]),rays,box,1.e-7),[True,True])


if __name__ == "__main__":
    unittest.main()
