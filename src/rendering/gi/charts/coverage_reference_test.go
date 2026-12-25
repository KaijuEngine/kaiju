//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"math/rand/v2"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
)

// Grant exact geometry-dependent near coverage to the fragment while
// preserving the live player's actual projected receiver interpolation.
// A black first hit still owns its share of the cosine measure.
func TestContactCoverageReference(t *testing.T) {
	if os.Getenv("KAIJU_GI_TEXTURED_INTERVAL") == "" {
		t.Skip("requires saved textured inputs")
	}
	t.Setenv("KAIJU_GI_FLUX", "6")
	x := newTexturedIntervalFixture(t)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildProjectedPieceAtlas(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	a.MatchRing()
	if err = a.PreparePrivateFans(x.parts, l, 48000); err != nil {
		t.Fatal(err)
	}
	rows := make([]int, a.Width*a.Height)
	for i, at := range a.Taps {
		rows[at] = i + 1
	}
	w := newAreaWorld(t, x.original, x.donors)
	r := newVisibleRaster(t, x.parts, l)
	y := func(v matrix.Vec3) matrix.Float { return .2126*v[0] + .7152*v[1] + .0722*v[2] }
	checks := [][3]int{{136, 402, 436}, {136, 403, 436}, {148, 635, 443}, {148, 636, 443}, {148, 637, 443}, {148, 651, 435}, {148, 652, 435}, {160, 431, 534}, {187, 925, 0}, {161, 398, 547}, {179, 794, 0}, {133, 814, 623}, {141, 981, 684}, {304, 1051, 482}, {305, 1045, 482}, {308, 1032, 478}}
	for _, p := range checks {
		tick, px, py := p[0], p[1], p[2]
		r.project(t, visibleTourView("textured", tick))
		idx := py*visibleWidth + px
		if r.owner[idx] == 0 {
			t.Fatal("missing front face", p)
		}
		hit := r.view.origin.Add(r.view.ray(px, py).Scale(r.depth[idx]))
		q := chartref.Query{Face: int(r.owner[idx] - 1), Position: matrix.NewVec3(hit[0], hit[1], hit[2])}
		lamp, _ := visibleLamp("textured", tick)
		if lamp.Kind != incident.PointSource || lamp.ClusterRange != 0 {
			t.Fatal("unexpected lamp")
		}
		qs := []chartref.Query{q}
		weights := []matrix.Float{0}
		pieceTransferTaps(&a, q, func(at int, f matrix.Float) {
			if f <= 0 {
				return
			}
			if rows[at] == 0 {
				t.Fatal("missing tap", p, at)
			}
			req := a.Queries[rows[at]-1]
			point, _, _ := x.e.data(req)
			qs = append(qs, chartref.Query{Face: int(req.Face), Position: point})
			weights = append(weights, f)
		})
		const batches, count = 8, 8192
		data := make([][batches]apertureMoment, len(qs))
		for i, pt := range qs {
			key := uint64(pt.Face)
			for _, c := range pt.Position {
				key = (key ^ math.Float64bits(float64(c))) * 0x9e3779b97f4a7c15
				key ^= key >> 32
			}
			// Seed by player identity, trace against the public fixture.
			pt.Face = x.publicID[pt.Face]
			if x.original[pt.Face].P != x.e.faces[qs[i].Face].P {
				t.Fatal("mismatched triangle", qs[i].Face, pt.Face)
			}
			rng := rand.NewPCG(0xc5be3741, key)
			for j := range batches {
				data[i][j] = apertureBatch(w, lamp, pt, rng.Uint64(), count)
			}
		}
		var jack [batches]float64
		for skip := batches - 1; skip >= -1; skip-- {
			near, far, m := apertureMean(data[0][:], skip, count)
			var nn, ff matrix.Vec3
			var z, total matrix.Float
			for i, f := range weights[1:] {
				a, b, c := apertureMean(data[i+1][:], skip, count)
				nn.AddAssign(a.Scale(f))
				ff.AddAssign(b.Scale(f))
				z += c * f
				total += f
			}
			if matrix.Abs(total-1) > 1e-6 {
				t.Fatal("support", p, total)
			}
			var n, b matrix.Vec3
			if z < 1 {
				n = nn.Scale((1 - m) / (1 - z))
			}
			if z > 0 {
				b = ff.Scale(m / z)
			}
			truth := y(near.Add(far))
			pred := y(n.Add(b))
			if skip >= 0 {
				jack[skip] = float64(pred - truth)
				continue
			}
			var mean, variance float64
			for _, v := range jack {
				mean += v / batches
			}
			for _, v := range jack {
				variance += (v - mean) * (v - mean)
			}
			se := math.Sqrt(variance * (batches - 1) / batches)
			t.Logf("tick=%d (%d,%d) face=%d nearMass=%.6g/%.6g truthY=%.7g oldY=%.7g splitY=%.7g err=%.4g%% SE=%.4g%% nearY=%.7g/%.7g farY=%.7g/%.7g unsupported=%t", tick, px, py, q.Face, 1-m, 1-z, truth, y(nn.Add(ff)), pred, 100*(pred/truth-1), 100*se/float64(truth), y(near), y(n), y(far), y(b), m > 0 && z == 0 || m < 1 && z >= 1)
		}
	}
}
