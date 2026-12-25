// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

// This diagnostic tests the representation limit of ordinary bilinear filtering.
// It supplies exact values at supported texel centers, with no visibility noise,
// temporal reuse, padding heuristics or contributions from outside the surface.
// A passing diagnostic reproduces the expected errors, not a GI quality pass.
type isolationQuad struct {
	start, endU, endV matrix.Vec3
}

func (q isolationQuad) at(u, v matrix.Float) matrix.Vec3 {
	return q.start.Add(q.endU.Subtract(q.start).Scale(u)).Add(q.endV.Subtract(q.start).Scale(v))
}

func isolationPlacement(quads ...isolationQuad) Placement {
	var p Placement
	for _, q := range quads {
		i := uint32(len(p.Positions))
		p.Positions = append(p.Positions, q.start, q.endU, q.at(1, 1), q.endV)
		p.Indices = append(p.Indices, i, i+1, i+2, i, i+2, i+3)
	}
	return p
}

// Recover world-space support from the actual three projected corners.
// All stimuli are affine quads. No assumption about the projection axis.
func (q isolationQuad) surface(c Chart, coord matrix.Vec2) (matrix.Vec3, bool) {
	a := c.Texel(q.start)
	b := c.Texel(q.endU).Subtract(a)
	d := c.Texel(q.endV).Subtract(a)
	p := coord.Subtract(a)
	det := b[0]*d[1] - b[1]*d[0]
	u := (p[0]*d[1] - p[1]*d[0]) / det
	v := (b[0]*p[1] - b[1]*p[0]) / det
	return q.at(u, v), u >= 0 && u <= 1 && v >= 0 && v <= 1
}

type isolationProbe struct {
	quad  int
	point matrix.Vec3
}

func isolationErrors(t *testing.T, groups [][]isolationQuad, probes []isolationProbe,
	cut matrix.Float, charts int, wantLeak, wantLoss float64) {
	t.Helper()
	const tolerance = 1e-6
	var objects []Placement
	var quads []isolationQuad
	for _, group := range groups {
		objects = append(objects, isolationPlacement(group...))
		quads = append(quads, group...)
	}
	layout, err := Build(objects, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(layout.FaceChart) != 2*len(quads) || len(layout.Charts) != charts {
		t.Fatalf("got %d faces in %d charts, want %d in %d", len(layout.FaceChart),
			len(layout.Charts), 2*len(quads), charts)
	}
	// Store all three exact states at each covered center. Keep unseal and
	// blackout on the same receiver layout to isolate filter error.
	const sealed, open, blackout = 0, 1, 2
	type tap struct {
		chart uint32
		light [3]float64
	}
	atlas := make(map[[2]int]tap)
	for i, q := range quads {
		id := layout.FaceChart[2*i]
		if layout.FaceChart[2*i+1] != id {
			t.Fatalf("quad %d split across charts", i)
		}
		c := layout.Charts[id]
		for y := c.Y; y < c.Y+c.Height; y++ {
			for x := c.X; x < c.X+c.Width; x++ {
				point, ok := q.surface(c, matrix.Vec2{matrix.Float(x) + .5, matrix.Float(y) + .5})
				if !ok {
					continue
				}
				key := [2]int{x, y}
				value := tap{chart: id, light: [3]float64{0, 1, 0}}
				if point[0] < cut {
					value.light[sealed] = 1
				}
				if old, found := atlas[key]; found && old != value {
					t.Fatalf("ambiguous support at %v: %v vs %v", key, old, value)
				}
				atlas[key] = value
			}
		}
	}
	var leak, loss float64
	compact, err := BuildCompact(objects, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	contacts, err := FindContacts(objects, compact)
	if err != nil || len(contacts.Ambiguous)+len(contacts.Coplanar) != 0 {
		t.Fatal("ambiguous test contacts", err)
	}
	boundary, err := Boundaries(objects, compact)
	if err != nil {
		t.Fatal(err)
	}
	cells, err := Footprints(compact, contacts.Segments, boundary)
	if err != nil {
		t.Fatal(err)
	}
	var rampError float64
	redirected := 0
	var dark, lit int
	for _, sample := range probes {
		id := layout.FaceChart[2*sample.quad]
		c := layout.Charts[id]
		coord := c.Texel(sample.point)
		world, ok := quads[sample.quad].surface(c, coord)
		if !ok || world.Subtract(sample.point).Length() > tolerance {
			t.Fatalf("probe %v outside quad %d", sample.point, sample.quad)
		}
		x, y := float64(coord[0])-.5, float64(coord[1])-.5
		// Independently evaluate the compact lookup against the same truth
		// taps. The control above retains its padded addressing.
		cc := compact.Charts[id]
		uv := cc.Texel(sample.point)
		cx := min(int(uv[0]-.5), cc.X+cc.Width-2)
		cy := min(int(uv[1]-.5), cc.Y+cc.Height-2)
		f := uv.Subtract(matrix.Vec2{matrix.Float(cx) + .5, matrix.Float(cy) + .5})
		tx, ty := cx+c.X-cc.X, cy+c.Y-cc.Y
		if pieces := cells[Cell{id, cx, cy}]; len(pieces) > 0 {
			// Compare the independent edge values to the original redirect.
			strip, covered := NewStrip(pieces)
			if !covered {
				t.Fatalf("unsupported straight contact %v", pieces)
			}
			side, local, validStrip := strip.Locate(f)
			if !validStrip {
				t.Fatal("lost probe at contact", sample)
			}
			var recovered matrix.Vec2
			for k := range 4 {
				v := matrix.Vec2{matrix.Float(k % 2), matrix.Float(k / 2)}
				w := (1 - matrix.Abs(v[0]-local[0])) * (1 - matrix.Abs(v[1]-local[1]))
				point := strip.Point(side, v)
				recovered = recovered.Add(point.Scale(w))
				if w == 0 {
					continue
				}
				source, _ := quads[sample.quad].surface(cc, point.Add(matrix.Vec2{matrix.Float(cx) + .5, matrix.Float(cy) + .5}))
				if (source[0]-cut)*(sample.point[0]-cut) <= 0 {
					t.Fatalf("strip crossed seal %v %v", source, sample.point)
				}
			}
			if matrix.Abs(recovered[0]-f[0]) > tolerance || matrix.Abs(recovered[1]-f[1]) > tolerance {
				t.Fatal("strip lost affine ramp")
			}
			b, ok := Separate(pieces)
			if !ok {
				t.Fatal("unresolved test cut", pieces)
			}
			var valid uint8
			for k := range 4 {
				if tap, found := atlas[[2]int{tx + k%2, ty + k/2}]; found && tap.chart == id {
					valid |= 1 << k
				}
			}
			f, ok = b.Redirect(f, b.Support(), valid)
			if !ok {
				t.Fatal("unsupported test probe", sample, b)
			}
			redirected++
		}
		var result [3]float64
		for k := range 4 {
			w := (1 - math.Abs(float64(f[0])-float64(k%2))) * (1 - math.Abs(float64(f[1])-float64(k/2)))
			if w == 0 {
				continue
			}
			tap, found := atlas[[2]int{tx + k%2, ty + k/2}]
			if !found || tap.chart != id {
				t.Fatal("missing compact tap")
			}
			for i, v := range tap.light {
				result[i] += w * v
			}
		}
		goal := [3]float64{0, 1, 0}
		if sample.point[0] < cut {
			goal[0] = 1
		}
		for i, v := range result {
			if math.Abs(v-goal[i]) > tolerance {
				t.Fatal("one-sided lookup failed", sample, result)
			}
		}
		// Affine ramp with slope one per metre across each chart.
		for k, q := range []float64{x, y} {
			rampError = max(rampError, math.Abs(float64([]int{tx, ty}[k])+float64(f[k])-q)/float64(c.Scale[k]))
		}
		var light [3]float64
		for dy := range 2 {
			for dx := range 2 {
				key := [2]int{int(x) + dx, int(y) + dy}
				weight := (1 - math.Abs(float64(key[0])-x)) * (1 - math.Abs(float64(key[1])-y))
				if weight == 0 {
					continue
				}
				texel, ok := atlas[key]
				if !ok || texel.chart != id {
					t.Fatalf("unsupported tap %v at %v", key, sample.point)
				}
				for state, value := range texel.light {
					light[state] += weight * value
				}
			}
		}
		if math.Abs(light[open]-1) > tolerance || light[blackout] != 0 || !(light[sealed] >= 0 && light[sealed] <= 1) {
			t.Fatalf("invalid controls at %v: %v", sample.point, light)
		}
		if sample.point[0] < cut {
			lit++
			loss = max(loss, 1-light[sealed])
		} else {
			dark++
			leak = max(leak, light[sealed])
		}
	}
	t.Logf("cut=%g, %d dark / %d lit probes, max leak %.6f, max positive loss %.6f, redirected %d, ramp error %.6f", cut, dark, lit, leak, loss, redirected, rampError)
	if redirected == 0 && rampError > tolerance {
		t.Fatal("uncut ramp changed")
	}
	if dark != 12 || lit != 12 || math.Abs(leak-wantLeak) > tolerance || math.Abs(loss-wantLoss) > tolerance {
		t.Fatalf("expected 12 probes per side and maxima %.6f / %.6f", wantLeak, wantLoss)
	}
}

func TestBilinearIsolation(t *testing.T) {
	floor := func(x0, x1, z0, z1 matrix.Float) isolationQuad {
		return isolationQuad{matrix.Vec3{x0, 0, z0}, matrix.Vec3{x0, 0, z1}, matrix.Vec3{x1, 0, z0}}
	}
	const halfWall = 1.0 / 256
	walls := func(x matrix.Float) []isolationQuad {
		a, b := x-halfWall, x+halfWall
		return []isolationQuad{
			{matrix.Vec3{a, 0, -1}, matrix.Vec3{a, 0, 1}, matrix.Vec3{a, 1, -1}},
			{matrix.Vec3{b, 0, 1}, matrix.Vec3{b, 0, -1}, matrix.Vec3{b, 1, 1}},
		}
	}
	probes := func(x matrix.Float, left, right int, nearest matrix.Float) []isolationProbe {
		var samples []isolationProbe
		for _, z := range []matrix.Float{-.25, .0625, .625} {
			for _, d := range []matrix.Float{nearest, 1.0 / 32, 1.0 / 8, 1.0 / 4} {
				samples = append(samples, isolationProbe{left, matrix.Vec3{x - d, 0, z}},
					isolationProbe{right, matrix.Vec3{x + d, 0, z}})
			}
		}
		return samples
	}
	t.Run("continuous_floor", func(t *testing.T) {
		const near = 1.0 / 128
		for _, phase := range []float64{.125, .25, .5, .75, .875} {
			x := matrix.Float(phase / 4)
			// The bracketing centers at 0 and 0.25 store 1 and 0. Between
			// them the interpolant is 1-4x regardless of the blocker phase.
			isolationErrors(t, [][]isolationQuad{{floor(-1, 1, -1, 1)}, walls(x)},
				probes(x, 0, 0, near), x, 3, 1-phase-4*near, phase-4*near)
		}
	})
	const x, gap = .125, 1.0 / 64
	t.Run("parallel_walls", func(t *testing.T) {
		var samples []isolationProbe
		for _, z := range []matrix.Float{-.75, .0625, .625} {
			for _, y := range []matrix.Float{0, .125, .5, 1} {
				samples = append(samples, isolationProbe{0, matrix.Vec3{x - halfWall, y, z}},
					isolationProbe{1, matrix.Vec3{x + halfWall, y, z}})
			}
		}
		isolationErrors(t, [][]isolationQuad{walls(x)}, samples, x, 2, 0, 0)
	})
	left, right := floor(-1, x-gap, -.5, 1), floor(x+gap, 1, -.5, 1)
	t.Run("disjoint_patches", func(t *testing.T) {
		isolationErrors(t, [][]isolationQuad{{left, right}}, probes(x, 0, 1, .0625), x, 2, 0, 0)
	})
	t.Run("concave_courtyard", func(t *testing.T) {
		// Join the same arms beyond the probes. The gap contains no texel
		// centers. Every tap has surface support even when it crosses the gap.
		u := []isolationQuad{left, right, floor(-1, x-gap, -1, -.5),
			floor(x-gap, x+gap, -1, -.5), floor(x+gap, 1, -1, -.5)}
		isolationErrors(t, [][]isolationQuad{u}, probes(x, 0, 1, .0625), x, 1, .375, .375)
	})
}
