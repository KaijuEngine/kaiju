// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestInteriorFootprints(t *testing.T) {
	const width = 32
	floor := func(x0, x1, z0, z1 matrix.Float) isolationQuad {
		return isolationQuad{matrix.Vec3{x0, 0, z0}, matrix.Vec3{x0, 0, z1}, matrix.Vec3{x1, 0, z0}}
	}
	slab := isolationPlacement(floor(-1, 1, -1, 1))
	check := func(parts ...Placement) (Layout, CenterMap, []bool) {
		t.Helper()
		l, err := BuildCompact(parts, width, width, 4)
		if err != nil {
			t.Fatal(err)
		}
		m, err := MapCenters(parts, l, width, width, false)
		if err != nil {
			t.Fatal(err)
		}
		mask, err := InteriorFootprints(parts, l, m, width, width)
		if err != nil {
			t.Fatal(err)
		}
		return l, m, mask
	}
	for _, gap := range []matrix.Float{0, .000005} {
		for _, x := range []matrix.Float{-1, -.999995, .125, 1} {
			wall := isolationPlacement(isolationQuad{matrix.Vec3{x, gap, -1}, matrix.Vec3{x, gap, 1}, matrix.Vec3{x, 1, -1}})
			l, m, mask := check(slab, wall)
			c := l.Charts[0]
			for i, s := range m.Sites {
				if !s.Valid || s.Placement != 0 {
					continue
				}
				tx := matrix.Float(i/width-c.Y)/c.Scale[1] + c.Origin[1]
				want := matrix.Abs(x) == 1 || matrix.Abs(tx-x) > .265625
				if mask[i] != want {
					t.Fatalf("x %g gap %g texelX %g got %t", x, gap, tx, mask[i])
				}
				if mask[i] && tx == x && s.Position[0] == x {
					t.Fatal("sample left on contact", s)
				}
			}
		}
	}
	wall := isolationPlacement(isolationQuad{matrix.Vec3{.125, 0, .05}, matrix.Vec3{.125, 0, .1}, matrix.Vec3{.125, 1, .05}})
	l, _, mask := check(slab, wall)
	c := l.Charts[0]
	i := (c.Y+4)*width + c.X + 4
	if mask[i] || !mask[i-2] {
		t.Fatal("small interior barrier")
	}
	const a, b = .125 - 1.0/64, .125 + 1.0/64
	u := isolationPlacement(floor(-1, a, -.5, 1), floor(b, 1, -.5, 1), floor(-1, a, -1, -.5), floor(a, b, -1, -.5), floor(b, 1, -1, -.5))
	_, m, mask := check(u)
	for i, s := range m.Sites {
		if s.Valid && s.Position[2] >= 0 && mask[i] != (matrix.Abs(s.Position[0]-.125) > .25) {
			t.Fatal("crossed U gap", s)
		}
	}
	tri := Placement{Positions: []matrix.Vec3{{0, 0, 0}, {0, 0, 2}, {2, 0, 0}}, Indices: []uint32{0, 1, 2}}
	l, m, mask = check(tri)
	i = (l.Charts[0].Y+4)*width + l.Charts[0].X + 5
	if !mask[i] || !m.Sites[i].Valid || m.Sites[i].Position[0]+m.Sites[i].Position[2] >= 2 || m.Sites[i].Weights[0] <= 0 {
		t.Fatal("outside texel not moved onto triangle", m.Sites[i])
	}
}

func TestInteriorFootprintsSaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 exports")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		parts := visibleParts(t, dir, name)
		w, h := 256, 128
		layout, err := BuildCompact(parts, w, h, 4)
		if err != nil {
			h = 256
			layout, err = BuildCompact(parts, w, h, 2)
		}
		if err != nil {
			t.Fatal(err)
		}
		m, err := MapCenters(parts, layout, w, h, false)
		if err != nil {
			t.Fatal(err)
		}
		before, err := SafeFootprints(parts, layout, m, w, h)
		if err != nil {
			t.Fatal(err)
		}
		mask, err := InteriorFootprints(parts, layout, m, w, h)
		if err != nil {
			t.Fatal(err)
		}
		var used, prior int
		for i, ok := range mask {
			if before[i] {
				prior++
				if !ok {
					t.Fatal("lost previous support")
				}
			}
			if ok {
				used++
				if !m.Sites[i].Valid || layout.FaceChart[m.Sites[i].Face] != m.Sites[i].Chart {
					t.Fatal("invalid interior site")
				}
			}
		}
		t.Logf("%s safe %d, interior %d", name, prior, used)
		r := newVisibleRaster(t, parts, layout)
		s := newVisibleSupport(t, parts, layout)
		planar := footprintPlanes(layout, r.faces)
		rows := make([][]uint32, len(layout.Charts))
		for face, chart := range layout.FaceChart {
			rows[chart] = append(rows[chart], uint32(face))
		}
		category := make([]int, len(layout.Charts))
		proof := interiorProof{faces: r.faces, layout: layout}
		for id, chart := range layout.Charts {
			switch {
			case !planar[id]:
				category[id] = 0
			case len(rows[id]) > 64:
				category[id] = 1
			case !proof.convex(chart, rows[id]):
				category[id] = 2
			case proof.bounds.lo[chart.axis%3] != proof.bounds.hi[chart.axis%3]:
				category[id] = 3
			default:
				category[id] = 4
			}
		}
		var byChart [5]int
		views := []int{12}
		if os.Getenv("KAIJU_GI_VISIBLE_FULL") == "1" {
			views = visibleTourSparse[:]
		}
		var total, holes, links int
		var mass float64
		for _, tick := range views {
			r.project(t, visibleTourView(name, tick))
			for j, id := range r.owner {
				if id == 0 {
					continue
				}
				total++
				q := r.view.origin.Add(r.x[j%visibleWidth].Add(r.y[j/visibleWidth]).Scale(r.depth[j]))
				p := matrix.NewVec3(q[0], q[1], q[2])
				c := layout.Charts[layout.FaceChart[id-1]]
				uv := c.Texel(p)
				x := min(max(int(uv[0]-.5), c.X), c.X+c.Width-2)
				y := min(max(int(uv[1]-.5), c.Y), c.Y+c.Height-2)
				sum := matrix.Float(0)
				for k := range 4 {
					a, b := x+k%2, y+k/2
					i := b*w + a
					if !mask[i] {
						continue
					}
					weight := max(0, 1-matrix.Abs(uv[0]-matrix.Float(a)-.5)) * max(0, 1-matrix.Abs(uv[1]-matrix.Float(b)-.5))
					if weight == 0 {
						continue
					}
					sum += weight
					links++
					start := p.Add(s.normals[id-1].Scale(1e-5))
					d := m.Sites[i].Position.Subtract(p)
					if d != (matrix.Vec3{}) && s.tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: d, Limit: 1}) {
						t.Fatal(name, "blocked link", j, id-1, p, m.Sites[i], "new", !before[i])
					}
				}
				if sum == 0 {
					holes++
					byChart[category[layout.FaceChart[id-1]]]++
				}
				mass += float64(sum)
			}
		}
		if total == 0 || links == 0 {
			t.Fatal(name, "no measured links")
		}
		t.Logf("%s %d views: %d clear links, %d/%d missing, mean weight %.5f", name, len(views), links, holes, total, mass/float64(total))
		t.Logf("missing by chart [bent/uncertain, >64 faces, nonconvex, tilted convex, axis convex]: %v", byChart)
	}
}
