// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/matrix"
)

// demandHit identifies one front-facing first hit on the original mesh.
// Depth is distance along the optical axis. Local is the interpolation
// coordinate relative to the lower texel center of the owning footprint.
type demandHit struct {
	View, X, Y int
	Face       uint32
	Position   matrix.Vec3T[float64]
	Depth      float64
	Cell       Cell
	Local      patchPoint
}

type demandView struct {
	origin, right, down, forward contactPoint
	width, height                int
	focal, near, far             float64
}

func (v demandView) ray(x, y int) contactPoint {
	u := (float64(x) + .5 - .5*float64(v.width)) / v.focal
	w := (float64(y) + .5 - .5*float64(v.height)) / v.focal
	return v.forward.Add(v.right.Scale(u)).Add(v.down.Scale(w))
}

// Clip the candidate bounds only. All coverage and depth tests use rays
// against original world triangles, including those crossing the near plane.
func (v demandView) bounds(p [3]contactPoint) (x0, y0, x1, y1 int) {
	x0, y0 = v.width, v.height
	include := func(a contactPoint, depth float64) {
		x := a.Dot(v.right)*v.focal/depth + .5*float64(v.width)
		y := a.Dot(v.down)*v.focal/depth + .5*float64(v.height)
		x0, y0 = min(x0, int(math.Floor(x))), min(y0, int(math.Floor(y)))
		x1, y1 = max(x1, int(math.Ceil(x))), max(y1, int(math.Ceil(y)))
	}
	a, da := p[2], p[2].Dot(v.forward)
	for _, b := range p {
		db := b.Dot(v.forward)
		if db >= v.near {
			include(b, db)
		}
		if (da < v.near) != (db < v.near) {
			include(a.Add(b.Subtract(a).Scale((v.near-da)/(db-da))), v.near)
		}
		a, da = b, db
	}
	return max(0, x0), max(0, y0), min(v.width, x1), min(v.height, y1)
}

// Up to 65,536 original faces via contactGeometry, one reusable 12-byte
// depth/ID pair per pixel and a shared candidate budget across all views.
func probeDemand(t *testing.T, parts []Placement, l Layout, views []demandView, visit func(demandHit), overdraw ...func(demandHit)) {
	t.Helper()
	if len(views) == 0 || len(views) > 7 {
		t.Fatal("invalid demand view count")
	}
	pixels := 0
	for _, v := range views {
		if v.width < 1 || v.width > 1280 || v.height < 1 || v.height > 720 ||
			!(v.near >= .01 && v.far > v.near && v.far <= 100 && v.focal > 0 && v.focal <= 1024) {
			t.Fatal("invalid demand frustum")
		}
		pixels = max(pixels, v.width*v.height)
	}
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	depth, owner := make([]float64, pixels), make([]uint32, pixels)
	budget := 1 << 27
	for view, v := range views {
		emit := func(j int, z float64, face uint32, visit func(demandHit)) {
			x, y := j%v.width, j/v.width
			h := demandHit{View: view, X: x, Y: y, Face: face, Depth: z, Position: v.origin.Add(v.ray(x, y).Scale(z))}
			id := l.FaceChart[face]
			c := l.Charts[id]
			var offset [2]int
			for axis, n := range [2]int{c.Width, c.Height} {
				u := (h.Position[(c.axis+axis+1)%3] - float64(c.Origin[axis])) * float64(c.Scale[axis])
				u = min(max(u, 0), float64(n-1))
				offset[axis] = min(int(u), n-2)
				h.Local[axis] = u - float64(offset[axis])
			}
			h.Cell = Cell{id, c.X + offset[0], c.Y + offset[1]}
			visit(h)
		}
		clear(depth[:v.width*v.height])
		for i, f := range faces {
			p := exteriorFace(f)
			for k := range p {
				p[k] = p[k].Subtract(v.origin)
			}
			n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0]))
			k := -n.Dot(p[0])
			if k <= 0 {
				continue
			}
			x0, y0, x1, y1 := v.bounds(p)
			if x0 >= x1 || y0 >= y1 {
				continue
			}
			budget -= (x1 - x0) * (y1 - y0)
			if budget < 0 {
				t.Fatal("demand ray work cap")
			}
			// A front-facing triangle's three great-circle edge planes
			// point outwards. Reject the exterior half-space of each.
			a, b, c := p[0].Cross(p[1]), p[1].Cross(p[2]), p[2].Cross(p[0])
			tol := 1e-12 * k
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					r := v.ray(x, y)
					d := -n.Dot(r)
					if d <= 0 || a.Dot(r) > tol || b.Dot(r) > tol || c.Dot(r) > tol {
						continue
					}
					z, j := k/d, y*v.width+x
					if len(overdraw) > 0 && z >= v.near && z <= v.far {
						emit(j, z, uint32(i), overdraw[0])
					}
					// Original face order breaks coplanar ties. Independent
					// plane evaluations can differ in the last few bits.
					if z >= v.near && z <= v.far && (depth[j] == 0 || z+1e-9 < depth[j]) {
						depth[j], owner[j] = z, uint32(i)
					}
				}
			}
		}
		for j, z := range depth[:v.width*v.height] {
			if z == 0 {
				continue
			}
			emit(j, z, owner[j], visit)
		}
	}
}

// Public idle fixture in tools/gi-production/nocturne.lua. World-axis
// order is eye, +X, -X, +Y, -Y, +Z, -Z. The point shadow caster reflects
// world Y, so its two Y layers correspond to opposite world directions.
// This finite projection is a demand lower bound, not a visibility proof.
func nocturneDemand(t *testing.T, parts []Placement, l Layout, visit func(demandHit), overdraw ...func(demandHit)) {
	t.Helper()
	x, y, z := contactPoint{1, 0, 0}, contactPoint{0, 1, 0}, contactPoint{0, 0, 1}
	s, c := math.Sincos(-11.481992 * math.Pi / 180)
	views := []demandView{{
		contactPoint{0, 1.65, 4.9}, x, contactPoint{0, -c, -s}, contactPoint{0, s, -c},
		1280, 720, 360 / math.Tan(55*math.Pi/360), .05, 40,
	}}
	for _, basis := range [6][3]contactPoint{
		{z.Negative(), y, x}, {z, y, x.Negative()},
		{x, z.Negative(), y}, {x, z, y.Negative()},
		{x, y, z}, {x.Negative(), y, z.Negative()},
	} {
		views = append(views, demandView{contactPoint{-.8, 2.3, 1.1}, basis[0], basis[1], basis[2], 512, 512, 256, .01, 50})
	}
	probeDemand(t, parts, l, views, visit, overdraw...)
}

func TestDemandNearCrossingAndOwnership(t *testing.T) {
	// The tilted triangle crosses the eye and near planes. Its center
	// wins over a farther surface, a closer back face and an equal-depth
	// duplicate in another placement. Neighboring rays have no valid hit.
	triangle := func(base, tip matrix.Float) Placement {
		return Placement{
			Positions: []matrix.Vec3{{-.4, -.4, base}, {.4, -.4, base}, {0, .4, tip}},
			Indices:   []uint32{0, 1, 2},
		}
	}
	back := triangle(-.3, -.3)
	back.Indices[1], back.Indices[2] = 2, 1
	scene := []Placement{triangle(-1, -1), back, triangle(-1, .1), triangle(-1, .1)}
	l, err := BuildCompact(scene, 64, 64, 4)
	if err != nil {
		t.Fatal(err)
	}
	v := demandView{contactPoint{}, contactPoint{1, 0, 0}, contactPoint{0, -1, 0}, contactPoint{0, 0, -1}, 3, 3, 1, .25, 2}
	beyond := v
	beyond.near = 1.2
	var hits int
	probeDemand(t, scene, l, []demandView{v, beyond}, func(h demandHit) {
		hits++
		if h.View != 0 || h.Face != 2 || h.X != 1 || h.Y != 1 || math.Abs(h.Depth-.45) > 1e-7 ||
			h.Position != (contactPoint{0, 0, -h.Depth}) || h.Cell.Chart != l.FaceChart[2] {
			t.Fatal("unexpected first hit", h)
		}
	})
	if hits != 1 {
		t.Fatal("invalid number of first hits", hits)
	}
}

func TestSavedNocturneDemand(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the chartcheck.py output directory")
	}
	data, err := os.ReadFile(filepath.Join(dir, "nocturne.json"))
	if err != nil {
		t.Fatal(err)
	}
	var scene struct {
		Objects []struct {
			Placement
			Translation matrix.Vec3
		}
	}
	if err = json.Unmarshal(data, &scene); err != nil {
		t.Fatal(err)
	}
	parts := make([]Placement, len(scene.Objects))
	for i, o := range scene.Objects {
		for j, p := range o.Positions {
			o.Positions[j] = p.Add(o.Translation)
		}
		parts[i] = o.Placement
	}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	// Independent coverage.py used camera-relative inverse triangle
	// matrices at pixel centers on the same original 36,308 triangles,
	// choosing the first face within 1 nm of minimum forward depth.
	want := [7]int{741774, 114203, 111792, 0, 262144, 78238, 140214}
	faces := [7]int64{12047719123, 2063736003, 1634992998, 0, 4208225193, 1060295194, 2135789794}
	depth := [7]float64{4008804.100886165, 452286.73258007213, 474490.1788206059, 0, 589159.4025181923, 268906.13306942646, 576122.8280408011}
	lampCells := 9252
	if matrix.FloatBits == 64 {
		// Position + translation and dominant-axis classification now
		// use doubles. Recomputing both in the independent probe changes
		// chart bounds and depths but leaves all first-hit IDs intact.
		depth = [7]float64{4008804.1062150514, 452286.7340338144, 474490.1798447923, 0, 589159.4031697693, 268906.13306942646, 576122.8289370037}
		lampCells = 9239
	}
	var got [7]int
	var ids [7]int64
	var distance [7]float64
	cells := [2]map[Cell]bool{{}, {}}
	nocturneDemand(t, parts, l, func(h demandHit) {
		got[h.View]++
		ids[h.View] += int64(h.Face)
		distance[h.View] += h.Depth
		cells[min(h.View, 1)][h.Cell] = true
		if h.Cell.Chart != l.FaceChart[h.Face] || h.Local[0] < 0 || h.Local[0] > 1 || h.Local[1] < 0 || h.Local[1] > 1 {
			t.Fatal("bad demand coordinate", h)
		}
	})
	t.Logf("pixels %v, face sums %v, depths %v, eye/lamp footprints %d/%d", got, ids, distance, len(cells[0]), len(cells[1]))
	if got != want || ids != faces || len(cells[0]) != 5177 || len(cells[1]) != lampCells {
		t.Fatal("coverage disagrees with independent first-hit projection")
	}
	for i, x := range distance {
		if math.Abs(x-depth[i]) > 1e-5 {
			t.Fatal("depth mismatch", i, x, depth[i])
		}
	}
}
