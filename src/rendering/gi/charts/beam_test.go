// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math/rand/v2"
	"testing"

	"kaijuengine.com/matrix"
)

func TestBeamCoverage(t *testing.T) {
	wall := [3]contactPoint{{-1, -1, 1}, {1, -1, 1}, {0, 1, 1}}
	behind := exteriorPolygon{{-.2, -.2, 2}, {.2, -.2, 2}, {.2, .2, 2}, {-.2, .2, 2}}
	for _, c := range []struct {
		name   string
		eye    contactPoint
		region exteriorPolygon
		want   beamClass
	}{
		{"umbra", contactPoint{}, behind, beamBlocked},
		{"other side", contactPoint{0, 0, 2}, exteriorPolygon{{0, 0, 0}, {0, .3, 0}, {.1, 0, 0}}, beamBlocked},
		{"near donor", contactPoint{}, exteriorPolygon{{0, 0, .1}, {0, .3, .5}, {.1, 0, .9}}, beamClear},
		{"donor behind eye", contactPoint{}, exteriorPolygon{{0, 0, -2}, {0, .3, -2}, {.1, 0, -2}}, beamClear},
		{"partial depth", contactPoint{}, exteriorPolygon{{0, 0, .9}, {0, .3, 1.2}, {.1, 0, .9}}, beamMixed},
		{"all vertices miss but shadow inside", contactPoint{}, exteriorPolygon{{-4, -4, 2}, {4, -4, 2}, {0, 4, 2}}, beamMixed},
		{"donor edge separator", contactPoint{}, exteriorPolygon{{-2, 3, 2}, {2, 3, 2}, {0, 4, 2}}, beamClear},
		{"tangent to apex", contactPoint{}, exteriorPolygon{{0, 2, 2}, {2, 3, 2}, {0, 4, 2}}, beamMixed},
		{"coplanar eye", contactPoint{0, 0, 1}, behind, beamMixed},
		{"endpoint tie", contactPoint{}, exteriorPolygon{{0, 0, 1}, {0, .3, 1}, {.1, 0, 1}}, beamMixed},
		{"near endpoint", contactPoint{}, exteriorPolygon{{0, 0, 1 + 1e-12}, {0, .3, 1.2}, {.1, 0, 1.1}}, beamMixed},
		{"empty", contactPoint{}, nil, beamMixed},
	} {
		for _, offset := range []contactPoint{{}, {500, -30, 900}} {
			region := make(exteriorPolygon, len(c.region))
			for j, p := range c.region {
				region[j] = p.Add(offset)
			}
			for i := 0; i < 3; i++ {
				for _, j := range []int{1, 2} {
					blocker := [3]contactPoint{wall[i].Add(offset), wall[(i+j)%3].Add(offset), wall[(i+3-j)%3].Add(offset)}
					if got := beamCoverage(c.eye.Add(offset), region, blocker); got != c.want {
						t.Fatalf("%s offset=%v triangle=%v got=%v want=%v", c.name, offset, blocker, got, c.want)
					}
				}
			}
		}
	}
	wall[2] = wall[1]
	if beamCoverage(contactPoint{}, behind, wall) != beamMixed {
		t.Fatal("degenerate blocker certified")
	}
}

func TestBeamNarrowLifts(t *testing.T) {
	// A wall 5 µm after the origin is beyond the adaptive lift but
	// behind an eye lifted by the legacy fixed epsilon.
	r := exteriorPolygon{{-1e-6, 0, 1}, {1e-6, 0, 1}, {0, 1e-6, 1}}
	b := [3]contactPoint{{-1e-6, -1, 5e-6}, {1e-6, -1, 5e-6}, {0, 1, 5e-6}}
	for _, c := range []struct {
		z    float64
		want beamClass
	}{
		{1e-6, beamBlocked}, {5e-6, beamMixed}, {10e-6, beamClear},
	} {
		if got := beamCoverage(contactPoint{0, 0, c.z}, r, b); got != c.want {
			t.Fatalf("lift=%g got=%v want=%v", c.z, got, c.want)
		}
	}
}

type beamGridPoint = matrix.Vec3T[int64]

// An independent two-sided segment/triangle test. The fixture coordinates
// span at most 2^12 units after scaling. All integer triple products and
// sums therefore fit in int64. Contact on an edge counts as a hit.
func beamWitness(eye, q beamGridPoint, wall [3]beamGridPoint) (hit, known bool) {
	d := q.Subtract(eye)
	u, v, w := wall[1].Subtract(wall[0]), wall[2].Subtract(wall[0]), eye.Subtract(wall[0])
	p, h := d.Cross(v), w.Cross(u)
	den := u.Dot(p)
	a, b, t := w.Dot(p), d.Dot(h), v.Dot(h)
	if den == 0 {
		return false, t != 0
	}
	if den < 0 {
		den, a, b, t = -den, -a, -b, -t
	}
	return a >= 0 && b >= 0 && a+b <= den && t >= 0 && t <= den, true
}

func TestBeamExactWitnesses(t *testing.T) {
	rng := rand.New(rand.NewPCG(239, 28))
	jitter := func() int64 { return int64(rng.IntN(257)) - 128 }
	var certified [3]int
	for iteration := range 4096 {
		eye := beamGridPoint{jitter(), jitter(), -128}
		corner := [3]beamGridPoint{{jitter(), jitter(), 128}, {jitter(), jitter(), 128}, {jitter(), jitter(), 128}}
		z := jitter()
		wall := [3]beamGridPoint{{jitter(), jitter(), z}, {jitter(), jitter(), jitter()}, {jitter(), jitter(), jitter()}}
		if iteration%4 == 0 {
			wall = [3]beamGridPoint{{-128, -128, z}, {128, -128, z}, {0, 128, z}}
		}
		scale := float64(1.0 / 128)
		if iteration%3 == 0 {
			scale = 1.0 / (1 << 20)
		}
		offset := contactPoint{float64(jitter()), float64(jitter()), float64(jitter())}
		world := func(x beamGridPoint) contactPoint {
			return contactPoint{float64(x[0]), float64(x[1]), float64(x[2])}.Scale(scale).Add(offset)
		}
		p := exteriorPolygon{world(corner[0]), world(corner[1]), world(corner[2])}
		b := [3]contactPoint{world(wall[0]), world(wall[1]), world(wall[2])}
		got := beamCoverage(world(eye), p, b)
		b[0], b[2] = b[2], b[0]
		reversed := beamCoverage(world(eye), p, b)
		for i := range wall {
			wall[i] = wall[i].Scale(8)
		}
		for i := int64(0); i <= 8; i++ {
			for j := int64(0); j <= 8-i; j++ {
				q := corner[0].Scale(i).Add(corner[1].Scale(j)).Add(corner[2].Scale(8 - i - j))
				hit, known := beamWitness(eye.Scale(8), q, wall)
				for _, c := range [2]beamClass{got, reversed} {
					if !known || c == beamMixed {
						continue
					}
					certified[c]++
					if hit != (c == beamBlocked) {
						t.Fatalf("iteration=%d i=%d j=%d hit=%v classification=%v", iteration, i, j, hit, c)
					}
				}
			}
		}
	}
	if certified[beamClear] < 1000 || certified[beamBlocked] < 1000 {
		t.Fatal("insufficient clear or blocked witnesses", certified)
	}
	t.Logf("exact two-sided witnesses clear=%d blocked=%d", certified[beamClear], certified[beamBlocked])
}
