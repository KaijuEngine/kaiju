package gilab

import (
	"cmp"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

type holdoutPoint struct {
	probe
	contrast scalar
}

// Sample one jittered location per 32-pixel cell. Quarter-pixel offsets
// avoid both the standard study probes and the camera discovery samples.
// The reference uses continuous paths and the brute-force geometry.
func spatialHoldout(w *world, scene int, salt uint32) []holdoutPoint {
	const columns = vw / 32
	points := make([]holdoutPoint, columns*(vh/32))
	parallel(len(points), func(i int) {
		seed := uint32(1+i+scene*len(points))*0x85ebca6b ^ salt
		r := rng(seed)
		x := scalar(32*(i%columns)+int(32*r.next())) + .25
		y := scalar(32*(i/columns)+int(32*r.next())) + .25
		p := &points[i]
		p.h = w.pick(x/vw, y/vh)
		if p.h.face < 0 {
			return
		}
		trace := func(h hit, samples int, r rng) vec {
			var sum vec
			for range samples {
				path := w.path(h, &r)
				sum = sum.Add(path.sum(bounces, false).Subtract(path[0]))
			}
			return sum.Scale(1 / scalar(samples))
		}
		p.ref = trace(p.h, 4096, rng(seed^0x519c5ad7))

		// Rank local brightness contrast using separate pilot samples.
		// Replaying the same pilot directions at nearby points reduces
		// spurious differences on flat surfaces. No cache sees them.
		pilot := rng(seed ^ 0xd168aaad)
		center := luminance(trace(p.h, 512, pilot))
		for _, d := range [4][2]scalar{{-6, 0}, {6, 0}, {0, -6}, {0, 6}} {
			u, v := x+d[0], y+d[1]
			if u < 0 || v < 0 || u >= vw || v >= vh {
				continue
			}
			h := w.pick(u/vw, v/vh)
			if h.face >= 0 {
				p.contrast = max(p.contrast, matrix.Abs(center-luminance(trace(h, 512, pilot))))
			}
		}
	})
	return slices.DeleteFunc(points, func(p holdoutPoint) bool { return p.h.face < 0 })
}

type holdoutScores [6]scalar

// Indirect RGB MAE at updates 32 and 96. Also report update 96 by
// contrast quartile, signed luminance bias, and mean absolute RGB change
// over the final 16 transitions with fixed camera and lighting.
func scoreHoldout(s *solution, c *surfaceCache, points []probe) holdoutScores {
	estimate := func(h hit) vec { return c.estimate(s, h) }
	previous := make([]vec, len(points))
	var early, flicker scalar
	for frame := 1; frame <= 96; frame++ {
		c.advance(s, -1)
		if frame == 32 {
			c.prepare(s, bounces, false, false)
			early, _ = probeError(points, false, estimate)
		}
		if frame < 80 {
			continue
		}
		c.prepare(s, bounces, false, false)
		for i, p := range points {
			got := estimate(p.h)
			if frame > 80 {
				for _, delta := range got.Subtract(previous[i]) {
					flicker += matrix.Abs(delta)
				}
			}
			previous[i] = got
		}
	}
	q := len(points) / 4
	final, light := probeError(points, false, estimate)
	high, _ := probeError(points[len(points)-q:], false, estimate)
	low, _ := probeError(points[:q], false, estimate)
	var ref scalar
	for _, p := range points {
		ref += luminance(p.ref)
	}
	return holdoutScores{early, final, high, low, light - ref/scalar(len(points)), flicker / scalar(16*3*len(points))}
}

// TestSpatialHoldout is an opt-in paired comparison. Contrast labels are
// relative to each scene. Report every result, including regressions.
func TestSpatialHoldout(t *testing.T) {
	if os.Getenv("KAIJU_GI_HOLDOUT") != "1" {
		t.Skip("set KAIJU_GI_HOLDOUT=1 to compare four-ray caches against 4096 paths per point")
	}
	log := func(name, mode string, m holdoutScores) {
		t.Logf("%s / %s   MAE32 %.7f   MAE96 %.7f   high %.7f   low %.7f   Y bias %+.7f   flicker %.7f",
			name, mode, m[0], m[1], m[2], m[3], m[4], m[5])
	}
	modes := [...]string{"adaptive", "spatial", "predictive", "selective", "direct", "pipeline", "hold", "events", "uniform", "ranked", "speed", "temporal", "confidence", "localized", "guided", "visibility", "correction", "recovery", "simplified"}
	var totals [len(modes)]holdoutScores
	for scene, name := range scenes {
		o, cam := (studyConfig{kind: convergence, scene: scene}).pose(0)
		w := fixture(o)
		w.camera = cam
		// Retain the sequence that revealed missed silhouettes and
		// include two independent sequences for validation.
		var ranked []holdoutPoint
		for _, salt := range []uint32{0x3c6ef372, 0x429bf716, 0xafcf8ae5} {
			ranked = append(ranked, spatialHoldout(w, scene, salt)...)
		}
		slices.SortStableFunc(ranked, func(a, b holdoutPoint) int { return cmp.Compare(a.contrast, b.contrast) })
		points := make([]probe, len(ranked))
		for i, p := range ranked {
			points[i] = p.probe
		}
		q := len(points) / 4
		if q == 0 {
			t.Fatalf("insufficient visible points in %s", name)
		}
		t.Logf("%s   %d visible points   %d per contrast quartile", name, len(points), q)
		hits := make([]hit, vw*vh)
		parallel(vh, func(y int) {
			for x := range vw {
				hits[y*vw+x] = w.pick((scalar(x)+.5)/vw, (scalar(y)+.5)/vh)
			}
		})
		for mode, label := range modes {
			s, c := newSurface(o, 4)
			s.camera = cam
			enableQualityMode(t, s, c, label)
			c.discover(s, hits, false)
			m := scoreHoldout(s, c, points)
			var peak scalar
			var worst probe
			for i, p := range points {
				d := matrix.Abs(luminance(c.estimate(s, p.h).Subtract(p.ref)))
				if i == 0 || d > peak {
					peak, worst = d, p
				}
			}
			id := s.patch(worst.h)
			t.Logf("Worst point %s %s: face %s id %d age %d pos %v estimate %v reference %v", name, label, s.faces[worst.h.face].name, id, c.age(id), worst.h.pos, c.estimate(s, worst.h), worst.ref)
			for j := range m {
				if matrix.IsNaN(m[j]) || matrix.IsInf(m[j], 0) {
					t.Fatalf("%s / %s non-finite score %d", name, label, j)
				}
				totals[mode][j] += m[j] / scalar(len(scenes))
			}
			log(name, label, m)
		}
	}
	for i, mode := range modes {
		log("Mean across fixtures", mode, totals[i])
	}
}
