// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Same floor, wall thickness, phases and probes as TestBilinearIsolation.
// The square is above the floor, emitting down. Neither its inclusion nor
// any visibility decision uses the camera. Donors have no reflectance.
func worldEmitter(cut matrix.Float, sealed bool) ([]Placement, []incident.Triangle, []chartref.Query) {
	parts := []Placement{
		isolationPlacement(isolationQuad{matrix.Vec3{-1, 0, -1}, matrix.Vec3{-1, 0, 1}, matrix.Vec3{1, 0, -1}}),
		isolationPlacement(isolationQuad{matrix.Vec3{-.875, .75, -.25}, matrix.Vec3{-.375, .75, -.25}, matrix.Vec3{-.875, .75, .25}}),
	}
	if sealed {
		a, b := cut-1.0/256, cut+1.0/256
		parts = append(parts, isolationPlacement(
			isolationQuad{matrix.Vec3{a, 0, -1}, matrix.Vec3{a, 0, 1}, matrix.Vec3{a, 1, -1}},
			isolationQuad{matrix.Vec3{b, 0, 1}, matrix.Vec3{b, 0, -1}, matrix.Vec3{b, 1, 1}}))
	}
	var faces []incident.Triangle
	for _, p := range parts {
		for j := 0; j < len(p.Indices); j += 3 {
			var f incident.Triangle
			for k := range f.P {
				f.P[k] = p.Positions[p.Indices[j+k]]
			}
			faces = append(faces, f)
		}
	}
	return parts, faces, worldProbes(cut, 1.0/128)
}

func worldProbes(cut, nearest matrix.Float) []chartref.Query {
	var q []chartref.Query
	for _, z := range []matrix.Float{-.25, .0625, .625} {
		for _, d := range []matrix.Float{nearest, 1.0 / 32, 1.0 / 8, 1.0 / 4} {
			for _, x := range []matrix.Float{cut - d, cut + d} {
				f := 0
				if x > z {
					f = 1
				}
				q = append(q, chartref.Query{Face: f, Position: matrix.Vec3{x, 0, z}})
			}
		}
	}
	return q
}

func worldEmission(face int, u, v matrix.Float) matrix.Vec3 {
	if face == 2 || face == 3 {
		return matrix.Vec3One()
	}
	return matrix.Vec3{}
}

type worldKey struct {
	cell [3]int
	axis int // signed principal axis, exact for every test normal
}

type worldLoss struct {
	conflicts, leaks, unsupported, missingPositive int
	worstLeak, worstLost, unavoidable              matrix.Float
}

// Give the cell an optimistic, noise-free address. Choose a supported query
// nearest its center, fixed independently of light, and store its true value.
// A perfect line-of-sight oracle can reject but cannot add another sample.
// The range/2 bound applies even to an optimal single value at this normal.
func worldCompare(t *testing.T, q []chartref.Query, normal func(int) int, truth []matrix.Float, guard func(i, j int) bool) worldLoss {
	t.Helper()
	groups := make(map[worldKey][]int)
	for i, p := range q {
		key := worldKey{axis: normal(i)}
		for k, x := range p.Position {
			key.cell[k] = int(math.Floor(float64(x) * 4))
		}
		groups[key] = append(groups[key], i)
	}
	var loss worldLoss
	for key, group := range groups {
		c := matrix.Vec3{}
		for k, x := range key.cell {
			c[k] = (matrix.Float(x) + .5) * .25
		}
		anchor := group[0]
		lo, hi := truth[anchor], truth[anchor]
		for _, i := range group {
			if q[i].Position.Subtract(c).LengthSquared() < q[anchor].Position.Subtract(c).LengthSquared() {
				anchor = i
			}
			lo, hi = min(lo, truth[i]), max(hi, truth[i])
		}
		loss.unavoidable = max(loss.unavoidable, (hi-lo)/2)
		if lo == 0 && hi > 0 {
			loss.conflicts++
		}
		for _, i := range group {
			value := truth[anchor]
			if value > 0 && truth[i] == 0 {
				loss.leaks++
				loss.worstLeak = max(loss.worstLeak, value)
			}
			if !guard(i, anchor) {
				loss.unsupported++
				if truth[i] > 0 {
					loss.missingPositive++
					loss.worstLost = max(loss.worstLost, truth[i])
				}
				continue
			}
			if (value == 0) != (truth[i] == 0) {
				t.Fatal("exact visible segment crossed an isolation boundary", i, anchor)
			}
		}
	}
	return loss
}

func worldUp(int) int { return 2 }

// Independent angular limit of six signed cosine lobes. For the axis-aligned
// floor and wall controls only one weight is nonzero. Tilt a shading normal
// 45 degrees on a +X receiver and compare to the exact cosine. Both sources
// are in the geometric hemisphere, with no occluders or spatial averaging.
func TestWorldCellsDirectional(t *testing.T) {
	n := matrix.Vec3{1, 1, 0}.Normal()
	for _, light := range []matrix.Vec3{n, {n[0], -n[1], 0}} {
		var lobes [6]matrix.Float
		var got matrix.Float
		for i, x := range light {
			lobes[2*i], lobes[2*i+1] = max(0, x), max(0, -x)
		}
		for i, w := range n {
			k := 2 * i
			if w < 0 {
				k++
			}
			got += w * w * lobes[k]
		}
		want := max(0, n.Dot(light))
		t.Logf("six-lobe %.6f exact %.6f", got, want)
		if matrix.Abs(got-want) < .29 {
			t.Fatal("expected off-axis loss or excess")
		}
	}
}

func TestWorldCellsEmitter(t *testing.T) {
	conflicts, leaks, missing := 0, 0, 0
	for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
		cut := phase / 32
		for _, sealed := range []bool{true, false} {
			_, faces, q := worldEmitter(cut, sealed)
			var vertices []matrix.Vec3
			for _, f := range faces {
				vertices = append(vertices, f.P[:]...)
			}
			tree, err := tinybvh.New(vertices, nil, tinybvh.Options{})
			if err != nil {
				t.Fatal(err)
			}
			guard := func(i, j int) bool {
				// Exact control for the vertical divider. Stay just above the floor.
				a, b := q[i].Position, q[j].Position
				ok := !tree.IsOccluded(tinybvh.Ray{Origin: a.Add(matrix.Vec3{0, 1e-5, 0}), Direction: b.Subtract(a), Limit: 1})
				if ok != (!sealed || (a[0] < cut) == (b[0] < cut)) {
					t.Fatal("segment disagrees with analytic divider", a, b)
				}
				return ok
			}
			powered, err := chartref.EvaluateEmissive(faces, nil, nil, worldEmission, q, 16384, 71)
			if err != nil {
				t.Fatal(err)
			}
			blackout, err := chartref.EvaluateEmissive(faces, nil, nil, func(int, matrix.Float, matrix.Float) matrix.Vec3 { return matrix.Vec3{} }, q, 16384, 71)
			if err != nil {
				t.Fatal(err)
			}
			step := make([]matrix.Float, len(q))
			light := make([]matrix.Float, len(q))
			var noise matrix.Float
			for i, p := range q {
				if !sealed || p.Position[0] < cut {
					step[i] = 1
				}
				light[i] = powered[i].RGB[0]
				noise = max(noise, powered[i].StdErr[0])
				if blackout[i] != (chartref.Estimate{}) || step[i] == 0 && powered[i] != (chartref.Estimate{}) || step[i] > 0 && light[i] <= 5*powered[i].StdErr[0] {
					t.Fatal("reference controls failed", p, powered[i], blackout[i])
				}
			}
			unit := worldCompare(t, q, worldUp, step, guard)
			hit := worldCompare(t, q, worldUp, light, guard)
			t.Logf("cut=%.5f sealed=%v conflict cells=%d leaks=%d guarded unsupported=%d lost positives=%d max first-hit leak/loss %.6f/%.6f max SE %.6f", cut, sealed, hit.conflicts, hit.leaks, hit.unsupported, hit.missingPositive, hit.worstLeak, hit.worstLost, noise)
			if unit.conflicts != hit.conflicts || unit.leaks != hit.leaks || unit.missingPositive != hit.missingPositive || hit.unsupported != hit.missingPositive+hit.leaks {
				t.Fatal("first hit and ideal support disagree", unit, hit)
			}
			if sealed {
				if unit.conflicts != 3 || unit.unavoidable != .5 {
					t.Fatal("same normal conflict lost", unit)
				}
				conflicts += hit.conflicts
				leaks += hit.leaks
				missing += hit.missingPositive
			} else if unit != (worldLoss{}) || hit.unsupported != 0 {
				t.Fatal("opening did not restore support")
			}
		}
	}
	t.Logf("120 sealed probes, %d conflicts, %d leaks removed, %d unsupported positives", conflicts, leaks, missing)
	if conflicts != 15 || leaks != 15 || missing != 12 {
		t.Fatal("expected incompatible sides")
	}
}

func TestWorldCellsSides(t *testing.T) {
	const cut, gap = .125, 1.0 / 64
	for _, shape := range []string{"parallel_walls", "disjoint_patches", "concave_courtyard"} {
		t.Run(shape, func(t *testing.T) {
			q := worldProbes(cut, .0625)
			axis := worldUp
			if shape == "parallel_walls" {
				q = nil
				for _, z := range []matrix.Float{-.75, .0625, .625} {
					for _, y := range []matrix.Float{0, .125, .5, 1} {
						for _, x := range []matrix.Float{cut - 1.0/256, cut + 1.0/256} {
							q = append(q, chartref.Query{Position: matrix.Vec3{x, y, z}})
						}
					}
				}
				axis = func(i int) int { return 1 - i%2 } // -X and +X
			}
			// Exact local surface support control. Between opposing arms the
			// segment crosses x=cut in empty space. The U is joined only at
			// z<=-.5, outside all test segments. Opposite wall normals occupy
			// separate lobes even when both sides lie inside one cell.
			guard := func(i, j int) bool {
				a, b := q[i].Position, q[j].Position
				if shape == "parallel_walls" {
					return a[0] == b[0]
				}
				if min(a[2], b[2]) <= -.5 || min(matrix.Abs(a[0]-cut), matrix.Abs(b[0]-cut)) < gap {
					t.Fatal("probe outside the tested arms")
				}
				return max(a[0], b[0]) <= cut-gap || min(a[0], b[0]) >= cut+gap
			}
			step, open, dark := make([]matrix.Float, len(q)), make([]matrix.Float, len(q)), make([]matrix.Float, len(q))
			for i, p := range q {
				if p.Position[0] < cut {
					step[i] = 1
				}
				open[i] = 1
			}
			one := worldCompare(t, q, axis, step, guard)
			both := worldCompare(t, q, axis, open, guard)
			none := worldCompare(t, q, axis, dark, guard)
			t.Logf("24 probes, %d conflict cells, %d guarded unsupported, %d missing with both sides lit", one.conflicts, one.unsupported, both.missingPositive)
			if shape == "parallel_walls" {
				if one != (worldLoss{}) || both != (worldLoss{}) || none != (worldLoss{}) {
					t.Fatal("opposite lobes merged")
				}
			} else if one.conflicts != 3 || one.unavoidable != .5 || one.unsupported != 6 || both.missingPositive != 6 || none.leaks != 0 || none.missingPositive != 0 {
				t.Fatal("gap crossed or unsupported positives hidden", one, both, none)
			}
		})
	}
}
