package meshgi

import (
	"slices"
	"testing"
)

// Keep the same packed first gather used by the candidate. Then integrate
// all later orders directly on the fine graph in floating point. Repacking
// at each order here would change precision alongside the rank.
func explicitLater(g *connected) {
	copy(g.total, g.first)
	a, b := slices.Clone(g.first), g.step
	for order := 2; order <= 5; order++ {
		parallel(len(a), func(i int) {
			var sum vec
			for _, id := range g.rows[i*g.taps : (i+1)*g.taps] {
				if id != 0 {
					j := int(id) - 1
					sum.AddAssign(g.points[j].Albedo.Multiply(a[j/g.samples]))
				}
			}
			b[i] = sum.Scale(1 / scalar(g.taps))
			g.total[i].AddAssign(b[i])
		})
		a, b = b, a
	}
}

func rankScore(t *testing.T, g *connected, view string, rank, bytes int, ref []responsePoint, explicit []scalar) {
	t.Helper()
	var first, tail, total, compression heldMetric
	for i, p := range ref {
		if p.h.Instance < 0 {
			continue
		}
		x, y, _, ok := g.Components(p.h)
		f, b := luminance(x), luminance(y)
		if !(f >= 0 && b >= 0) {
			t.Fatalf("%s invalid terms %v %v", view, x, y)
		}
		target := func(k int) scalar { return luminance(p.halves[0][k].Add(p.halves[1][k])) * .5 }
		first.add(f, target(0), 0, !ok)
		tail.add(b, target(1), 0, !ok)
		total.add(f+b, target(4), 0, !ok)
		if rank == 0 {
			explicit[i] = b
		}
		compression.add(b, explicit[i], 0, !ok)
	}
	if !(first.estimate > 0 && tail.estimate > 0 && first.ref > 0 && tail.ref > 0 && compression.ref > 0) {
		t.Fatalf("%s empty rank %d control", view, rank)
	}
	// view,rank,rows,taps,response_bytes,first_brightness,first_error,
	// tail_brightness,tail_error,total_brightness,total_error,tail_vs_explicit
	t.Logf("RESPONSERANK,%s,%d,%d,%d,%d,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g,%.9g", view, rank, len(g.first), g.taps, bytes,
		first.estimate/first.ref, first.err/first.ref, tail.estimate/tail.ref, tail.err/tail.ref,
		total.estimate/total.ref, total.err/total.ref, compression.err/compression.ref)
}

// Only the projection and its compiled later response may change. Share
// the same graph, area witnesses, direct quadrature and probe references
// across all treatments. This comparison has no timing interpretation.
func rankSweep(t *testing.T, w *Scene, views []heldView, cfg Config, walks int, ranks []int) {
	t.Helper()
	f := newFactored(w, cfg, true)
	g := &f.fine
	var st Stats
	area := f.projectedArea(&st)
	g.buildRows(&st)
	g.revision = w.revision
	type observation struct {
		ref           []responsePoint
		direct, first []vec
		explicit      []scalar
	}
	obs := make([]observation, len(views))
	solver := Solver{scene: w}
	for i, v := range views {
		p := &obs[i]
		p.ref = responseReference(w, v, walks)
		g.lamp = v.l
		unit := v.l
		unit.Power = vec{1, 1, 1}
		for j, h := range g.points {
			g.direct[j] = solver.Direct(h, unit)
		}
		p.direct = slices.Clone(g.direct)
		g.propagate(&st)
		p.first = slices.Clone(g.first)
		p.explicit = make([]scalar, len(p.ref))
		explicitLater(g)
		rankScore(t, g, v.name, 0, 0, p.ref, p.explicit)
	}
	for _, rank := range ranks {
		f.rank = rank
		f.clusters(slices.Clone(area))
		if len(f.pooled)-1 != rank {
			t.Fatalf("expected %d groups, got %d", rank, len(f.pooled)-1)
		}
		f.compile(f.reduced())
		for i, v := range views {
			p := &obs[i]
			g.lamp = v.l
			copy(g.direct, p.direct)
			f.apply()
			if !slices.Equal(p.first, g.first) {
				t.Fatalf("%s rank %d changed first input", v.name, rank)
			}
			rankScore(t, g, v.name, rank, size(f.response), p.ref, p.explicit)
		}
	}
}

func TestResponseRank(t *testing.T) {
	_, gallery, c, _, cfg := experiment27(t)
	room, _, views := pleatedScene(t)
	ranks := []int{32, 128, 384}
	rankSweep(t, room, views, cfg, 1024, ranks)
	rankSweep(t, gallery, responseGallery(c), cfg, 1024, ranks)
}

func TestRankControl(t *testing.T) {
	w, _, views := pleatedScene(t)
	rankSweep(t, w, views[:1], Config{Pages: 8}, 16, []int{8, 16})
}
