import unittest

if __package__:
    from . import profile_geometry as geo
else:
    import profile_geometry as geo


class GeometryProfileTest(unittest.TestCase):
    def test_separate_launches(self):
        jobs = list(geo.jobs())
        self.assertEqual(len(set(jobs)), len(jobs))
        self.assertEqual({name for name, trial in jobs if trial == "stats"}, set(geo.probes.BUILDS))
        for name in geo.probes.ATTRIBUTION:
            self.assertEqual([t for n, t in jobs if n == name], ["stats"])
        for name in ("control", "cut"):
            self.assertEqual([t for n, t in jobs if n == name], ["stats", "r1", "r2", "r3"])

    def test_per_draw_weighting_and_nonpaged_remainder(self):
        def row(pose, triangles, misses):
            return dict(Pose=pose, Name="plant", Prototype=5, Section=1, Band=2, MinPixels=40,
                        MaxPixels=128, Placements=triangles // 10, Triangles=triangles,
                        Vertices=triangles * 2, InputPrimitives=triangles, Vertex=triangles * 2,
                        Fragment=1, Clipping=1, Sampled=10, ClippedAway=0, NoCenter=misses,
                        UnderPixel=3, UnderQuarterPixel=2)

        def frame(pose, triangles):
            stats = dict(EarlyMasked=dict.fromkeys(geo.COUNTS, 0),
                         LateMasked=dict(InputPrimitives=triangles, Vertex=triangles * 2,
                                         Clipping=1, Fragment=1))
            return dict(Pose=pose, GPU=dict(Statistics=stats))

        rows = [row(0, 10, 0), row(1, 1000, 10)]
        frames = [frame(0, 13), frame(1, 1000)]
        bands, other = geo.attribution("attrib", rows, frames)
        self.assertEqual(len(bands), 1)
        self.assertEqual(bands[0]["EstNoCenter"], 1000)
        self.assertEqual(bands[0]["EstUnderPixel"], 303)
        self.assertEqual([r["InputPrimitives"] for r in other], [3, 0])
        with self.assertRaises(ValueError):
            geo.attribution("attrib", rows[:1], frames)
        with self.assertRaises(ValueError):
            geo.attribution("attrib", rows + rows, frames)
        for bad in (dict(Sampled=0), dict(UnderQuarterPixel=4), dict(ClippedAway=1),
                    dict(Triangles=999), dict(NoCenter=11)):
            with self.assertRaises(ValueError):
                geo.estimate(rows[1] | bad)


if __name__ == "__main__":
    unittest.main()
