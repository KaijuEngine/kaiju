//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"os"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

// Match the clamped lookup in the receiver's private rectangle. Use the
// actual atlas addresses, including zero for every unrepresented tap.
// Keep the same linear FP32 domain as TestPieceLight, before publication.
func pieceTransferTaps(a *PieceAtlas, q chartref.Query, visit func(int, matrix.Float)) {
	key := a.owner(uint32(q.Face), q.Position, nil)
	if key == cacheUnknown {
		return
	}
	r, axis := a.Rects[key], a.Axes[q.Face]
	// A first hit from a buried region can itself be buried. No
	// atlas space was allocated there, including adjacent texels.
	if r.W == 0 || r.H == 0 {
		return
	}
	d := q.Position.Subtract(axis.Origin)
	if a.polar {
		remaining := polarTaps(a, int(a.fans[key]), matrix.Vec2{d.Dot(axis.U), d.Dot(axis.V)}, visit)
		if remaining == 0 {
			return
		}
		if remaining < 1 {
			v := visit
			visit = func(at int, f matrix.Float) { v(at, f*remaining) }
		}
	}
	if len(a.fans) > 0 && a.fans[key] != 0 {
		uv := matrix.Vec2{d.Dot(axis.U) - matrix.Float(r.U), d.Dot(axis.V) - matrix.Float(r.V)}
		if fanTransferTaps(a, r, int(a.fans[key]), uv, visit) {
			return
		}
	}
	u := min(matrix.Float(r.W-1), max(0, d.Dot(axis.U)-matrix.Float(r.U)))
	v := min(matrix.Float(r.H-1), max(0, d.Dot(axis.V)-matrix.Float(r.V)))
	x, y := int(u), int(v)
	fx, fy := u-matrix.Float(x), v-matrix.Float(y)
	row := func(y int, weight matrix.Float) {
		at := (r.Y+y)*a.Width + r.X
		visit(at+x, weight*(1-fx))
		visit(at+min(x+1, r.W-1), weight*fx)
	}
	row(y, 1-fy)
	row(min(y+1, r.H-1), fy)
}

func TestEmptyPieceHasNoTransferTaps(t *testing.T) {
	a := PieceAtlas{Rects: make([]PieceRect, 1), Axes: make([]CacheAxes, 1)}
	a.Regions.Roots = []uint32{0}
	pieceTransferTaps(&a, chartref.Query{}, func(i int, w matrix.Float) {
		t.Fatalf("empty piece addressed texel %d with weight %g", i, w)
	})
}

// TestPieceTransferReference reuses the public TestPieceLight positions,
// pixel weights, seeds and hidden reflector control. Build all production
// rows before selecting probes. Rebuild the black reflector independently.
func TestPieceTransferReference(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			start := time.Now()
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			a, err := BuildPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			basis, err := BuildPieceDonors(parts, l, 65535)
			if err != nil {
				t.Fatal(err)
			}
			ready := time.Now()
			build := func(m []visibleDonor) *firsthit.Transfer {
				field, err := firsthit.NewPieceTransfer(faces, firstMaterials(m), a.Queries, basis)
				if err != nil {
					t.Fatal(err)
				}
				return field
			}
			field := build(donors)
			built := time.Now()
			words, err := firsthit.NewDeviceTransfer(field, faces, a.Taps, a.Width, a.Height)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("faces=%d rows=%d donors=%d unsupported=%d CPU=%d packed=%d setup=%v links=%v pack=%v",
				len(faces), len(a.Queries), field.Donors(), field.Unsupported(), field.Bytes(), 4*len(words), ready.Sub(start), built.Sub(ready), time.Since(built))
			var black *firsthit.Transfer
			pixels := make([]matrix.Vec3, a.Width*a.Height)
			indices := make([]int, len(pixels))
			for i, tap := range a.Taps {
				indices[tap] = i + 1
			}
			geo, err := contactGeometry(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			control := pieceField{a.Regions, a.Axes, geo, t}
			var changed, checked int
			var largest matrix.Float
			score := func(tick int, probes []chartref.Query, weights []int, rho func(int, matrix.Float, matrix.Float) matrix.Vec3, rays int, seed uint64, e *reflectorStats) {
				lamp, _ := visibleLamp(name, tick)
				lights := []incident.Source{lamp}
				ref, err := chartref.Evaluate(faces, lights, rho, probes, rays, seed)
				if err != nil {
					t.Fatal(err)
				}
				update := func(f *firsthit.Transfer) []matrix.Vec3 {
					v, changed, err := f.Update(lights)
					if err != nil || !changed || len(v) != len(a.Taps) {
						t.Fatal("invalid lamp update", tick, err)
					}
					return v
				}
				for i, v := range update(field) {
					pixels[a.Taps[i]] = v
				}
				if black != nil {
					for i, v := range update(black) {
						id := a.Taps[i]
						pixels[id] = pixels[id].Subtract(v)
					}
				}
				batch := control.samples(probes)
				old := transferBarycentrics(faces, batch.points)
				for i, q := range probes {
					// Compare every weighted barycentric position with the
					// 4096-direction TestPieceLight exposed replay.
					diff := make(map[firsthit.Query]matrix.Float)
					for _, tap := range batch.rows[i] {
						diff[old[tap.id]] += tap.weight
					}
					var value matrix.Vec3
					pieceTransferTaps(&a, q, func(at int, weight matrix.Float) {
						if id := indices[at]; id != 0 {
							diff[a.Queries[id-1]] -= weight
						}
						value.AddAssign(pixels[at].Scale(weight))
					})
					var delta matrix.Float
					for _, d := range diff {
						delta += max(d, -d)
					}
					largest = max(largest, delta)
					if delta > 1e-5 {
						changed++
					}
					checked++
					e.add(ref[i], value, visibleAlbedo(q, faces[q.Face], &donors[q.Face]), weights[i], 0, 0)
				}
			}
			report := func(label string, e reflectorStats) {
				if e.ref <= 0 || e.err.truth <= 0 {
					t.Fatal("missing reference")
				}
				t.Logf("%s Y NMAE=%.3f%% brightness=%.3f%% red=%.3f%% lost=%d/%d negative=%d", label, 100*e.err.absolute/e.err.truth, 100*e.err.estimate/e.err.truth, 100*e.got/e.ref, e.lost, e.positive, e.negative)
			}
			r := newVisibleRaster(t, parts, l)
			s := newVisibleSupport(t, parts, l)
			s.detail = newVisibleDetail(t, parts, l)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, s)
			probes := make([]chartref.Query, len(weights))
			for i := range probes {
				probes[i] = pairs[2*i]
			}
			var view, hidden reflectorStats
			score(12, probes, weights, func(i int, u, v matrix.Float) matrix.Vec3 { return donors[i].reflectance(u, v) }, 16384, 0xc5be3741, &view)
			report("tick12", view)
			if name == "gallery" {
				patch := newReflectorWorld(t, dir)
				black = build(patch.black)
				for _, x := range [][2]int{{110, 4781}, {120, 5043}, {130, 5476}, {140, 7178}, {294, 4276}, {304, 3661}, {314, 3536}, {324, 3422}} {
					lamp, _ := visibleLamp(name, x[0])
					q, weights := patch.patch(t, x[0], x[1], lamp, false)
					score(x[0], q, weights, patch.delta, 4096, 0xbd651a4+uint64(x[0]), &hidden)
				}
				report("hidden", hidden)
			}
			t.Logf("vs exposed replay: weighted tap sets differing by >1e-5: %d/%d max L1=%g", changed, checked, largest)
		})
	}
}
