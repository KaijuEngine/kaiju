package gilab

import (
	"slices"
	"testing"
)

func TestShutterSegment(t *testing.T) {
	a := shutter{true, 2, 1, 2, 2, 0, 3}
	p, d := vec{2, 1, 0}, vec{0, 0, 2}
	if !a.blocks(p, d, 1) || !a.blocks(p.Add(d), d.Scale(-1), 1) {
		t.Fatal("shutter must block in both directions")
	}
	if (shutter{}).blocks(p, d, 1) || a.blocks(p, d, .5) || a.blocks(p, vec{1, 0, 0}, 1) || a.blocks(vec{2, 1, 1}, d, 1) {
		t.Fatal("inactive, parallel or endpoint contact blocked a segment")
	}
	if !a.blocks(vec{3, 3, 0}, d, 1) || a.blocks(vec{3.01, 3, 0}, d, 1) || a.blocks(vec{2, -.1, 0}, d, 1) {
		t.Fatal("incorrect shutter bounds")
	}
}

// Compare to two ordinary black faces in a separate brute-force world.
// Their zero reflectance stops energy after the first intercepted hit.
// This oracle uses neither the shutter test nor the cache's BVH.
func TestShutterTransport(t *testing.T) {
	for _, scene := range []int{0, 2} {
		s, c := newSurface(settings{scene: scene, size: .4}, 4)
		c.enableDirect(s)
		c.direct.begin(s.light)
		var shadowed, intercepted int
		for _, phase := range []scalar{-1, 0, .45, 1} {
			a := movingShutter(scene, phase)
			s.shutter, s.transport.shutter = a, a
			oracle := *s.world
			oracle.shutter = shutter{}
			open := oracle
			oracle.faces = slices.Clone(oracle.faces)
			v := a.corners()
			for _, sign := range []scalar{-1, 1} {
				oracle.faces = append(oracle.faces, face{origin: v[0], end: v[2], axis: int(a.axis), u: 0, v: 3 - int(a.axis), sign: sign})
			}
			for i, h := range s.origins {
				if s.covered[i] {
					continue
				}
				seed := uint32(i+1) * 0x91875a4b
				var work directWork
				got := c.direct.area(s.transport, h, 4, seed, i, &work)
				if want := oracle.area(h, 4, seed); got != want {
					t.Fatalf("scene %d phase %g patch %d direct %v, expected %v", scene, phase, i, got, want)
				}
				r1, r2 := rng(seed), rng(seed)
				if s.path(h, &r1) != oracle.path(h, &r2) {
					t.Fatalf("scene %d phase %g patch %d reference disagrees with absorbing geometry", scene, phase, i)
				}
				r3 := rng(seed)
				open.path(h, &r3)
				if r1 != r3 {
					t.Fatal("intercepted path shifted the next reference sample")
				}
				f := s.faces[h.face]
				start := f.offset(h.pos)
				toLamp := s.light.center.Subtract(start)
				if a.blocks(start, toLamp, .99999) && toLamp[f.axis]*f.sign > 0 {
					shadowed++
				}
				dir := spatialDirection(f, i, seed)
				target := s.transport.trace(start, dir, 100)
				if target.face < 0 {
					continue
				}
				back := &s.faces[target.face]
				hitShutter := a.mayCross(start, back) && a.blocksHit(start, dir, back)
				if hitShutter != (oracle.trace(start, dir, 100).face >= len(s.faces)) {
					t.Fatalf("scene %d phase %g patch %d visibility did not match backing surface", scene, phase, i)
				}
				if hitShutter {
					intercepted++
				}
			}
		}
		if shadowed == 0 || intercepted == 0 {
			t.Fatalf("scene %d missing shadow or bounce intersections", scene)
		}
	}
}
