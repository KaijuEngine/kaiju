//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

// Revisit all above-threshold floor crossings from the separated
// control. Also sample newly visible steps, including those that could
// move inside a leaf at the fan-to-bilinear transition. The selection
// threshold is diagnostic. A large physical lighting step can be correct.
func TestTexturedIntervalSeams(t *testing.T) {
	path, prefix := os.Getenv("KAIJU_GI_TEXTURED_INTERVAL"), os.Getenv("KAIJU_GI_TEXTURED_TOUR")
	if mode := os.Getenv("KAIJU_GI_FLUX"); path == "" || prefix == "" || mode != "5" && mode != "6" {
		t.Skip("requires conforming textured geometry and tour")
	}
	const tick, threshold = 361, .015
	x := newTexturedIntervalFixture(t)
	x.read(t, path)
	var tour texturedTour
	tour.read(t, prefix, x)
	off, live := tour.frame(t, prefix, tick, 0), tour.frame(t, prefix, tick, 1)
	field, err := firsthit.NewIntervalRanges(x.e.faces, x.materials, x.a.Queries, x.e.basis, slices.Clone(x.offsets), slices.Clone(x.words))
	if err != nil {
		t.Fatal(err)
	}
	lamp, _ := visibleLamp("textured", tick)
	lights := []incident.Source{lamp}
	values := intervalReferenceUpdate(t, &x.e, field, x.materials, x.offsets, x.words, lights, tick)
	pub := x.publish(t, tick, field.AttributionSignals(), values)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, x.parts, l)
	r.project(t, visibleTourView("textured", tick))
	old := *x
	old.a.fans = nil // same unmodified prepared rows, legacy interpolation
	query := func(i int) chartref.Query {
		p := r.view.origin.Add(r.view.ray(i%visibleWidth, i/visibleWidth).Scale(r.depth[i]))
		return chartref.Query{Face: x.publicID[r.owner[i]-1], Position: matrix.NewVec3(p[0], p[1], p[2])}
	}
	y := func(v matrix.Vec3) float64 { return .2126*float64(v[0]) + .7152*float64(v[1]) + .0722*float64(v[2]) }
	type pixel struct {
		key        uint32
		u, v       int
		prior, fan float64
	}
	px := make([]pixel, len(r.owner))
	type pair struct {
		i, j, kind int
	}
	var pairs []pair
	probes := []chartref.Query{}
	probeID := map[int]int{}
	add := func(i, j, kind int) {
		for _, k := range []int{i, j} {
			if _, ok := probeID[k]; !ok {
				probeID[k] = len(probes)
				probes = append(probes, query(k))
			}
		}
		pairs = append(pairs, pair{i, j, kind})
	}
	for _, pt := range [][2]int{{413, 650}, {955, 648}, {490, 451}, {935, 642}, {878, 638}, {908, 644}, {373, 644}, {374, 644}, {523, 120}, {861, 634}, {865, 634}} {
		at := pt[1]*visibleWidth + pt[0]
		add(at, at+visibleWidth, 0)
	}
	add(636*visibleWidth+869, 636*visibleWidth+870, 0)
	const groups = 6
	var examined [groups]int
	// Evaluate the exact shared point of two horizontally or vertically
	// adjacent cells, independently of the size of the real pixel step.
	// Curvature and discontinuity are separate failure mechanisms.
	var traces, bad [3]int
	var peak [3]float64
	traceEdge := func(i, j int) {
		a, b := px[i], px[j]
		dir := int(x.a.fans[a.key])
		if dir == 0 || matrix.Abs(a.u-b.u)+matrix.Abs(a.v-b.v) != 1 {
			return
		}
		rect := x.a.Rects[a.key]
		axis := x.a.Axes[r.owner[i]-1]
		uv := func(k int) matrix.Vec2 {
			d := query(k).Position.Subtract(axis.Origin)
			return matrix.Vec2{d.Dot(axis.U) - matrix.Float(rect.U), d.Dot(axis.V) - matrix.Float(rect.V)}
		}
		dim, loc := 0, max(a.u, b.u)-rect.U
		if a.u == b.u {
			dim, loc = 1, max(a.v, b.v)-rect.V
		}
		p, q := uv(i), uv(j)
		cross := matrix.Float(loc)
		at := p.Add(q.Subtract(p).Scale((cross - p[dim]) / (q[dim] - p[dim])))
		at[dim] = cross
		value := func(s pixel) (float64, int) {
			u, v := s.u-rect.U, s.v-rect.V
			if u < 0 || u+1 >= rect.W || v < 0 || v+1 >= rect.H {
				return 0, -1
			}
			sum := 0.
			accumulate := func(k int, w matrix.Float) { sum += float64(w) * y(packetPublished(pub, k)) }
			if fanCellTaps(&x.a, rect, dir, at, u, v, accumulate) {
				return sum, 1
			}
			fx, fy := at[0]-matrix.Float(u), at[1]-matrix.Float(v)
			for h, w := range [4]matrix.Float{(1 - fx) * (1 - fy), fx * (1 - fy), (1 - fx) * fy, fx * fy} {
				accumulate((rect.Y+v+h/2)*x.a.Width+rect.X+u+h%2, w)
			}
			return sum, 0
		}
		left, n := value(a)
		right, m := value(b)
		if n < 0 || m < 0 {
			return
		}
		delta := math.Abs(left - right)
		traces[n+m]++
		peak[n+m] = max(peak[n+m], delta)
		if !(delta <= threshold) {
			bad[n+m]++
		}
	}
	for i, id := range r.owner {
		if id == 0 || id > 276 {
			continue
		}
		q := query(i)
		key := x.a.owner(id-1, q.Position, nil)
		px[i].key = key
		if key == cacheUnknown {
			continue
		}
		axis := x.a.Axes[id-1]
		d := q.Position.Subtract(axis.Origin)
		px[i].u, px[i].v = int(math.Floor(float64(d.Dot(axis.U)))), int(math.Floor(float64(d.Dot(axis.V))))
		px[i].prior, px[i].fan = y(old.sample(q, pub)), y(x.sample(q, pub))
		for _, j := range []int{i - 1, i - visibleWidth} {
			if j < 0 || j == i-1 && i%visibleWidth == 0 || r.owner[j] == 0 || r.owner[j] > 276 || px[j].key == cacheUnknown || !equalPlanarGrid(axis, x.a.Axes[r.owner[j]-1]) {
				continue
			}
			kind := 3
			if id == 7 || id == 8 {
				kind = 1
			} else if id == 119 || id == 120 {
				kind = 2
			}
			if px[i].key == px[j].key {
				if kind != 1 {
					continue
				}
				kind = 4
				if px[i].u == px[j].u && px[i].v == px[j].v {
					kind = 5
				} else {
					traceEdge(i, j)
				}
			}
			examined[kind]++
			if math.Abs(px[i].prior-px[j].prior) > threshold || math.Abs(px[i].fan-px[j].fan) > threshold {
				add(j, i, kind)
			}
		}
	}
	t.Logf("same-key one-axis floor traces [ordinary,mixed,fan] count=%v overThreshold=%v max=%v", traces, bad, peak)
	if x.a.ring && (traces[1] == 0 || traces[2] == 0 || bad != [3]int{}) {
		t.Error("missing or inconsistent ring edge traces")
	}
	t.Logf("tick=%d pairs=%d positions=%d examined=%v", tick, len(pairs), len(probes), examined)
	rho := func(i int, u, v matrix.Float) matrix.Vec3 { return x.donors[i].reflectance(u, v) }
	var ref []chartref.Estimate
	for chunk := range slices.Chunk(probes, 1024) {
		est, err := chartref.Evaluate(x.original, lights, rho, chunk, 16384, 0xc5be3741)
		if err != nil {
			t.Fatal(err)
		}
		ref = append(ref, est...)
	}
	type stats struct {
		n, prior, fan, both, reference, badBefore, badAfter int
		maeBefore, maeAfter, worst                          float64
		peak                                                pair
	}
	var results [groups]stats
	edgeSite := make([]bool, x.a.Width*x.a.Height)
	for _, at := range x.a.Taps[len(x.a.Taps)-x.a.nFan:] {
		edgeSite[at] = true
	}
	trace := func(i int) {
		q := query(i)
		q.Face = x.faceID[q.Face]
		var mass, contribution [2]float64
		pieceTransferTaps(&x.a, q, func(at int, w matrix.Float) {
			kind := 0
			if edgeSite[at] {
				kind = 1
			}
			mass[kind] += float64(w)
			contribution[kind] += float64(w) * y(packetPublished(pub, at))
		})
		t.Logf("(%d,%d) cell=%d,%d regular/fanSite mass=%.5f Y=%.6f", i%visibleWidth, i/visibleWidth, px[i].u, px[i].v, mass, contribution)
	}
	logStep := func(p pair) {
		i, j := p.i, p.j
		a, b := px[i], px[j]
		u, v := ref[probeID[i]], ref[probeID[j]]
		t.Logf("kind=%d (%d,%d)->(%d,%d) keys=%d->%d oldY=%.6f->%.6f fanY=%.6f->%.6f refY=%.6f->%.6f stderrY<=%.6g offR=%d->%d liveR=%d->%d", p.kind, i%visibleWidth, i/visibleWidth, j%visibleWidth, j/visibleWidth, a.key, b.key, a.prior, b.prior, a.fan, b.fan, y(u.RGB), y(v.RGB), y(u.StdErr)+y(v.StdErr), off[3*i], off[3*j], live[3*i], live[3*j])
		trace(i)
		trace(j)
	}
	for _, p := range pairs {
		if p.kind == 0 {
			logStep(p)
			continue
		}
		s := &results[p.kind]
		s.n++
		a, b := px[p.i], px[p.j]
		before, after := b.prior-a.prior, b.fan-a.fan
		truth := y(ref[probeID[p.j]].RGB) - y(ref[probeID[p.i]].RGB)
		eb, ea := math.Abs(before-truth), math.Abs(after-truth)
		s.maeBefore += eb
		s.maeAfter += ea
		if math.Abs(before) > threshold {
			s.prior++
		}
		if math.Abs(after) > threshold {
			s.fan++
		}
		if math.Abs(before) > threshold && math.Abs(after) > threshold {
			s.both++
		}
		if math.Abs(truth) > threshold {
			s.reference++
		}
		if eb > threshold {
			s.badBefore++
		}
		if ea > threshold {
			s.badAfter++
		}
		if ea > s.worst {
			s.worst = ea
			s.peak = p
		}
	}
	for i, label := range [groups]string{"fixed", "floor", "pedestal", "other", "floorGrid", "floorInterior"} {
		if i == 0 {
			continue
		}
		s := results[i]
		n := float64(max(1, s.n))
		t.Logf("kind=%d %s pairs=%d flagged=%d->%d retained=%d reference=%d absErrOverThreshold=%d->%d MAE=%.6f->%.6f worst=%.6f", i, label, s.n, s.prior, s.fan, s.both, s.reference, s.badBefore, s.badAfter, s.maeBefore/n, s.maeAfter/n, s.worst)
		if s.worst > 0 {
			logStep(s.peak)
		}
	}
	if results[1].prior != 431 {
		t.Fatal("separated floor control changed")
	}
}
