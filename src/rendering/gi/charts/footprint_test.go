// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestSafeFootprints(t *testing.T) {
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
		m, err := MapCenters(parts, l, width, width, true)
		if err != nil {
			t.Fatal(err)
		}
		mask, err := SafeFootprints(parts, l, m, width, width)
		if err != nil {
			t.Fatal(err)
		}
		return l, m, mask
	}
	t.Run("reopened", func(t *testing.T) {
		l, m, mask := check(slab)
		if m.Valid != 81 {
			t.Fatal(m.Valid)
		}
		for i, s := range m.Sites {
			if mask[i] != s.Valid {
				t.Fatal("lost open perimeter or admitted unsupported center", s)
			}
		}
		if got, err := SafeFootprints([]Placement{slab}, l, m, width, width/2); err == nil || got != nil {
			t.Fatal("accepted inconsistent map")
		}
	})
	for _, gap := range []matrix.Float{0, .000005} {
		// A continuous floor crosses the wall on both triangles. The
		// second wall misses the surface but touches the lifted links.
		wall := isolationPlacement(isolationQuad{matrix.Vec3{.125, gap, -1}, matrix.Vec3{.125, gap, 1}, matrix.Vec3{.125, 1, -1}})
		_, m, mask := check(slab, wall)
		for i, s := range m.Sites {
			if s.Valid && s.Placement == 0 && mask[i] != (matrix.Abs(s.Position[0]-.125) > .25) {
				t.Fatal("wrong barrier support", gap, s, mask[i])
			}
		}
	}
	t.Run("other_face", func(t *testing.T) {
		// A finite blocker entirely on triangle 1 inside the footprint
		// of a shared center owned by triangle 0. It misses all grid edges.
		wall := isolationPlacement(isolationQuad{matrix.Vec3{.125, 0, .05}, matrix.Vec3{.125, 0, .1}, matrix.Vec3{.125, 1, .05}})
		l, m, mask := check(slab, wall)
		c := l.Charts[0]
		i := (c.Y+4)*width + c.X + 4
		if !m.Sites[i].Valid || m.Sites[i].Face != 0 || mask[i] || !mask[i-2] {
			t.Fatal("missed blocker inside neighboring face or lost clear support")
		}
	})
	t.Run("concave", func(t *testing.T) {
		const a, b = .125 - 1.0/64, .125 + 1.0/64
		u := isolationPlacement(floor(-1, a, -.5, 1), floor(b, 1, -.5, 1),
			floor(-1, a, -1, -.5), floor(a, b, -1, -.5), floor(b, 1, -1, -.5))
		l, m, mask := check(u)
		if len(l.Charts) != 1 || m.Valid != 81 {
			t.Fatal("expected a connected chart without missing centers")
		}
		for i, s := range m.Sites {
			if s.Valid && s.Position[2] >= 0 && mask[i] != (matrix.Abs(s.Position[0]-.125) > .25) {
				t.Fatal("wrong gap support", s, mask[i])
			}
		}
	})
}

func TestSafeFootprintsSaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT for public FP32 inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		parts := visibleParts(t, dir, name)
		l, err := BuildCompact(parts, 512, 256, 4)
		if err != nil {
			t.Fatal(name, err)
		}
		m, err := MapCenters(parts, l, 512, 256, true)
		if err != nil {
			t.Fatal(name, err)
		}
		mask, err := SafeFootprints(parts, l, m, 512, 256)
		if err != nil {
			t.Fatal(name, err)
		}
		n := 0
		for i, ok := range mask {
			if ok {
				if !m.Sites[i].Valid {
					t.Fatal("accepted invalid center")
				}
				n++
			}
		}
		if n == 0 || n == m.Valid {
			t.Fatal(name, n, m.Valid)
		}
		t.Logf("%s: %d safe / %d direct, %d outside", name, n, m.Valid, m.Outside)
		// Measure geometric support before transport. A partially covered
		// pixel still loses energy if rejected taps are displayed as zero.
		r := newVisibleRaster(t, parts, l)
		s := newVisibleSupport(t, parts, l)
		r.project(t, visibleTourView(name, 12))
		var hits, missing, links int
		var mass float64
		for j, id := range r.owner {
			if id == 0 {
				continue
			}
			hits++
			c := l.Charts[l.FaceChart[id-1]]
			ray := r.x[j%visibleWidth].Add(r.y[j/visibleWidth])
			q := r.view.origin.Add(ray.Scale(r.depth[j]))
			p := matrix.NewVec3(q[0], q[1], q[2])
			uv := c.Texel(p)
			x := min(max(int(uv[0]-.5), c.X), c.X+c.Width-2)
			y := min(max(int(uv[1]-.5), c.Y), c.Y+c.Height-2)
			var total float64
			for k := range 4 {
				u, v := x+k%2, y+k/2
				i := v*512 + u
				if !mask[i] {
					continue
				}
				dx := math.Abs(float64(uv[0]) - float64(u) - .5)
				dy := math.Abs(float64(uv[1]) - float64(v) - .5)
				w := max(0, 1-dx) * max(0, 1-dy)
				if w == 0 {
					continue
				}
				total += w
				links++
				start := p.Add(s.normals[id-1].Scale(1e-5))
				dir := m.Sites[i].Position.Subtract(p)
				if dir != (matrix.Vec3{}) && s.tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: dir, Limit: 1}) {
					t.Fatal(name, "blocked segment", j, id-1, i, p, m.Sites[i])
				}
			}
			if total == 0 {
				missing++
			}
			mass += total
		}
		if hits == 0 || links == 0 {
			t.Fatal(name, "no visible support")
		}
		t.Logf("%s tick 12: no support %d/%d, mean covered weight %.4f, %d clear segments", name, missing, hits, mass/float64(hits), links)
	}
}

// TestFootprintCeiling grants a free directional choice of adjacent anchors
// for each original pixel. One grid of cell centers and a second, staggered
// grid of corners share the fixed budget. Move off boundary edges into the
// selected face. Never infer safety of a bilinear read from a single clear
// segment. All costs of identifying the side and support are still unpaid.
func TestFootprintCeiling(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart inputs")
	}
	const width, height, capacity = 512, 256, 32767
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		parts := visibleParts(t, dir, name)
		l, err := BuildCompact(parts, width, height, 2)
		if err != nil {
			t.Fatal(name, err)
		}
		r := newVisibleRaster(t, parts, l)
		s := newVisibleSupport(t, parts, l)
		corners, err := Addresses(parts, l, width, height)
		if err != nil {
			t.Fatal(err)
		}
		rows := make([][]uint32, len(l.Charts))
		for i, id := range l.FaceChart {
			rows[id] = append(rows[id], uint32(i))
		}
		type anchor struct {
			at   int
			face uint32
			p    matrix.Vec3
		}
		var primary, edge, interior []anchor
		base := 0
		for _, m := range parts {
			end := base + len(m.Indices)/3
			for id, c := range l.Charts {
				if i := int(rows[id][0]); i < base || i >= end {
					continue
				}
				for phase := range 2 {
					for y := c.Y; y < c.Y+c.Height-1+phase; y++ {
						for x := c.X; x < c.X+c.Width-1+phase; x++ {
							o := 1 - .5*float64(phase)
							h := findCenter(m, base, rows[id], corners, float64(x)+o, float64(y)+o, true)
							if h.ambiguous || h.distance2 > .5 {
								continue
							}
							f := r.faces[h.face]
							var p matrix.Vec3
							for j, w := range h.weights {
								p = p.Add(f.p[j].Scale(matrix.Float(w)))
							}
							mid := f.p[0].Add(f.p[1]).Add(f.p[2]).Scale(1.0 / 3)
							d := mid.Subtract(p)
							p = p.Add(d.Scale(.01 / max(.1, d.Length())))
							a := anchor{phase*width*height + y*width + x, h.face, p}
							if phase == 0 {
								primary = append(primary, a)
							} else if x == c.X || y == c.Y || x == c.X+c.Width-1 || y == c.Y+c.Height-1 || !h.inside {
								edge = append(edge, a)
							} else {
								interior = append(interior, a)
							}
						}
					}
				}
			}
			base = end
		}
		var sites []anchor
		indices := make([]uint16, 2*width*height)
		for _, list := range [][]anchor{primary, edge, interior} {
			take := min(len(list), capacity-len(sites))
			for i := range take {
				a := list[(2*i+1)*len(list)/(2*take)]
				sites = append(sites, a)
				indices[a.at] = uint16(len(sites))
			}
		}
		t.Logf("%s primary %d shifted edge %d interior %d used %d", name, len(primary), len(edge), len(interior), len(sites))
		views := []int{12}
		if os.Getenv("KAIJU_GI_VISIBLE_FULL") == "1" {
			views = visibleTourSparse[:]
		}
		var total, missing, near, local, tested int
		var worst float64
		for _, tick := range views {
			r.project(t, visibleTourView(name, tick))
			var hits, holes int
			for j, id := range r.owner {
				if id == 0 {
					continue
				}
				hits++
				c := l.Charts[l.FaceChart[id-1]]
				q := r.view.origin.Add(r.x[j%visibleWidth].Add(r.y[j/visibleWidth]).Scale(r.depth[j]))
				p := matrix.NewVec3(q[0], q[1], q[2])
				uv := c.Texel(p)
				start := p.Add(s.normals[id-1].Scale(1e-5))
				best := matrix.FloatMax
				for phase := range 2 {
					o := 1 - .5*matrix.Float(phase)
					x0, y0 := int(matrix.Floor(uv[0]-o)), int(matrix.Floor(uv[1]-o))
					for k := range 4 {
						x, y := x0+k%2, y0+k/2
						if x < c.X || y < c.Y || x >= c.X+c.Width-1+phase || y >= c.Y+c.Height-1+phase {
							continue
						}
						key := indices[phase*width*height+y*width+x]
						if key == 0 {
							continue
						}
						a := sites[key-1]
						d := a.p.Subtract(p)
						if d.LengthSquared() >= best || s.normals[id-1].Dot(s.normals[a.face]) <= 0 {
							continue
						}
						to := a.p.Add(s.normals[a.face].Scale(1e-5)).Subtract(start)
						tested++
						if to != (matrix.Vec3{}) && s.tree.IsOccluded(tinybvh.Ray{Origin: start, Direction: to, Limit: 1}) {
							continue
						}
						best = d.LengthSquared()
					}
					if phase == 0 && best < matrix.FloatMax {
						local++
					}
				}
				if best == matrix.FloatMax {
					holes++
				} else if best <= .25*.25 {
					near++
				}
			}
			total += hits
			missing += holes
			worst = max(worst, float64(holes)/float64(hits))
		}
		if total == 0 || local == 0 {
			t.Fatal("no samples")
		}
		t.Logf("%s %d views: hits %d primary %d near %d missing %d (%.3f%% worst %.3f%%), tested %d", name, len(views), total, local, near, missing, 100*float64(missing)/float64(total), 100*worst, tested)
	}
}

// Diagnostic only. Clip actual receiver support to the reconstruction grid,
// including triangles without a single covered texel center. Each cell is
// priced only if some exterior area remains. No camera or lighting inputs.
type patchPoint = matrix.Vec2T[float64]
type patch []patchPoint

func (p patch) area() float64 {
	a := 0.
	for i := 2; i < len(p); i++ {
		u, v := p[i-1].Subtract(p[0]), p[i].Subtract(p[0])
		a += u[0]*v[1] - u[1]*v[0]
	}
	return math.Abs(a) * .5
}
func (p patch) clip(c patchPoint, d float64) patch {
	if len(p) == 0 {
		return nil
	}
	var out patch
	a := p[len(p)-1]
	x := a[0]*c[0] + a[1]*c[1] - d
	for _, b := range p {
		y := b[0]*c[0] + b[1]*c[1] - d
		if x*y < 0 {
			out = append(out, a.Add(b.Subtract(a).Scale(x/(x-y))))
		}
		if y >= 0 {
			out = append(out, b)
		}
		a, x = b, y
	}
	return out
}
func cellPatches(t *testing.T, l Layout, e Exterior) map[Cell][]patch {
	pieces := map[Cell][]patch{}
	budget := 1 << 24
	for i, f := range e.Faces {
		id := l.FaceChart[f]
		c := l.Charts[id]
		x0, y0, x1, y1 := c.Width, c.Height, 0, 0
		var input patch
		for _, v := range e.Corners[e.Offsets[i]:e.Offsets[i+1]] {
			var pos patchPoint
			for k := range 2 {
				pos[k] = (v[(c.axis+k+1)%3] - float64(c.Origin[k])) * float64(c.Scale[k])
			}
			x0 = min(x0, int(math.Floor(pos[0])))
			x1 = max(x1, int(math.Ceil(pos[0])))
			y0 = min(y0, int(math.Floor(pos[1])))
			y1 = max(y1, int(math.Ceil(pos[1])))
			input = append(input, pos)
		}
		for y := max(y0, 0); y < min(y1, c.Height-1); y++ {
			row := input.clip(patchPoint{0, 1}, float64(y)).clip(patchPoint{0, -1}, -float64(y+1))
			for x := max(x0, 0); x < min(x1, c.Width-1); x++ {
				budget -= 1 + len(row)
				if budget < 0 {
					t.Fatal("cell projection work cap")
				}
				q := row.clip(patchPoint{1, 0}, float64(x)).clip(patchPoint{-1, 0}, -float64(x+1))
				if q.area() == 0 {
					continue
				}
				for j := range q {
					q[j] = q[j].Subtract(patchPoint{float64(x), float64(y)})
				}
				cell := Cell{id, x + c.X, y + c.Y}
				pieces[cell] = append(pieces[cell], q)
			}
		}
	}
	return pieces
}

// Price each occupied polygon of the arrangement of supporting lines.
// Extending a finite edge can split a connected patch, but cannot join
// disconnected sides. Never use this optimistic count to certify a join.
func checkFootprints(t *testing.T, l Layout, parts []Placement, e Exterior, name string) {
	r, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Boundaries(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	cuts, err := Footprints(l, r.Segments, b)
	if err != nil {
		t.Fatal(err)
	}
	if name == "nocturne" {
		observedFootprints(t, parts, l, cuts)
		finiteDemand(t, parts, l, cuts)
		maskDemand(t, parts, l, cuts)
	}
	byCell := cellPatches(t, l, e)
	finiteGeometry(t, byCell, cuts)
	type endpoint struct {
		id         uint32
		point      patchPoint
		side, axis int
	}
	ends := map[endpoint]bool{}
	original := map[[2]int]bool{}
	regular, strips, complexCells, regions, worst, unresolved, small := 0, 0, 0, 0, 0, 0, 0
	budget := 1 << 26
	for c, ps := range byCell {
		var area float64
		for _, p := range ps {
			area += p.area()
		}
		chords := cuts[c]
		s, isStrip := NewStrip(chords)
		if area < 1e-12 {
			small++
		}
		if len(chords) == 0 && area >= 1-1e-7 || isStrip {
			for k := range 4 {
				original[[2]int{c.X + k%2, c.Y + k/2}] = true
			}
			if !isStrip {
				regular++
				continue
			}
			strips++
			for side := range 2 {
				for k := range 2 {
					v := s.Point(side, matrix.Vec2{matrix.Float(k), 1})
					pt := patchPoint{float64(c.X) + float64(v[0]), float64(c.Y) + float64(v[1])}
					ends[endpoint{c.Chart, pt, side, s.Axis}] = true
				}
			}
			continue
		}
		complexCells++
		if len(chords) > 64 {
			unresolved++
			continue
		}
		// An occupied sign pattern is one convex domain. Count even very
		// small pieces, and account separately for roundoff near a line.
		type region struct {
			p   patch
			key uint64
		}
		var pieces []region
		for _, p := range ps {
			pieces = append(pieces, region{p, 0})
		}
		for j, ch := range chords {
			n := patchPoint{float64(ch.B[1]) - float64(ch.A[1]), float64(ch.A[0]) - float64(ch.B[0])}
			d := n[0]*float64(ch.A[0]) + n[1]*float64(ch.A[1])
			var next []region
			for _, a := range pieces {
				budget -= len(a.p)
				if budget < 0 || len(next) > 16384 {
					t.Fatal("footprint arrangement budget")
				}
				if left := a.p.clip(n, d); left.area() > 0 {
					next = append(next, region{left, a.key})
				}
				if right := a.p.clip(n.Scale(-1), -d); right.area() > 0 {
					next = append(next, region{right, a.key | 1<<j})
				}
			}
			pieces = next
		}
		found := map[uint64]bool{}
		for _, a := range pieces {
			found[a.key] = true
		}
		regions += len(found)
		worst = max(worst, len(found))
	}
	t.Logf("footprints: %d occupied (%d subprecision), %d regular, %d strips, %d grid and %d limiting values, %d complex with %d domains (max %d), %d unresolved. At 3 per domain: %d", len(byCell), small, regular, strips, len(original), len(ends), complexCells, regions, worst, unresolved, len(original)+len(ends)+regions*3)
}
