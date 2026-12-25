//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// A color fetch over a face lattice requires the original four rows,
// including clamps, wherever any point in a 25 cm cell can be shaded.
// Store symbolic source addresses, never the colors of a particular lamp.
type irradianceCell struct {
	keys              [4]int
	seen, mixed, fast bool
}

type irradianceGrid struct {
	w, h  int
	cells []irradianceCell
	knots []int
}

func irradianceKeys(r PieceRect, x, y, width int) (keys [4]int) {
	for i := range 4 {
		u, v := x+i%2-r.U, y+i/2-r.V
		keys[i] = 1 + r.X + min(max(u, 0), r.W-1) + width*(r.Y+min(max(v, 0), r.H-1))
	}
	return
}

func (g *irradianceGrid) at(x, y, i int) int {
	return x + i%2 + (y+i/2)*(g.w+1)
}

func (g *irradianceGrid) build(a *PieceAtlas, face int, frame cacheFrame, tapped []bool) {
	g.w, g.h = a.Axes[face].Cols, a.Axes[face].Rows
	g.cells = make([]irradianceCell, g.w*g.h)
	g.knots = make([]int, (g.w+1)*(g.h+1))
	// Traverse the whole continuous face, not just the samples in the
	// public poses. Expand both sides of a cut for FP32 sign uncertainty.
	var descend func(cachePoly, uint32)
	descend = func(p cachePoly, k uint32) {
		if p.n < 3 {
			return
		}
		if k != cacheUnknown && k&cacheBranch != 0 {
			n := a.Regions.Nodes[k&^cacheBranch:]
			l := cacheLine{math.Float32frombits(n[0]), math.Float32frombits(n[1]), math.Float32frombits(n[2])}
			e := 8 * float32(matrix.FloatEpsilon) * (1 + matrix.Abs(l[0])*float32(g.w) + matrix.Abs(l[1])*float32(g.h) + matrix.Abs(l[2]))
			descend(p.clip(cacheLine{l[0], l[1], l[2] - e}, true), n[3])
			descend(p.clip(cacheLine{l[0], l[1], l[2] + e}, false), n[4])
			return
		}
		lo, hi := p.points[0], p.points[0]
		for _, q := range p.points[1:p.n] {
			for i := range 2 {
				lo[i] = min(lo[i], q[i])
				hi[i] = max(hi[i], q[i])
			}
		}
		for y := max(0, int(lo[1])); y < min(g.h, int(math.Ceil(hi[1]))); y++ {
			row := p.clip(cacheLine{0, 1, -float32(y)}, false)
			row = row.clip(cacheLine{0, 1, -float32(y + 1)}, true)
			for x := max(0, int(lo[0])); x < min(g.w, int(math.Ceil(hi[0]))); x++ {
				cell := row.clip(cacheLine{1, 0, -float32(x)}, false)
				cell = cell.clip(cacheLine{1, 0, -float32(x + 1)}, true)
				if cell.n < 3 {
					continue
				}
				c := &g.cells[x+g.w*y]
				if k == cacheUnknown || a.Rects[k].W == 0 {
					c.seen, c.mixed = true, true
					continue
				}
				keys := irradianceKeys(a.Rects[k], x, y, a.Width)
				c.mixed = c.mixed || c.seen && c.keys != keys
				c.keys, c.seen = keys, true
				for _, v := range keys {
					if !tapped[v-1] {
						c.mixed = true
					}
				}
			}
		}
	}
	descend(frame.triangle, a.Regions.Roots[face])
	// Alpha 1 on all four corners of every mixed cell. Even a tap with
	// zero weight after hardware quantization cannot erase the exception.
	// Mark any competing known knot assignments too.
	for j, c := range g.cells {
		if !c.seen {
			continue
		}
		for i, v := range c.keys {
			k := &g.knots[g.at(j%g.w, j/g.w, i)]
			if c.mixed || *k != 0 && *k != v {
				*k = -1
			} else {
				*k = v
			}
		}
	}
	for j, c := range g.cells {
		ok := c.seen && !c.mixed
		for i, v := range c.keys {
			ok = ok && g.knots[g.at(j%g.w, j/g.w, i)] == v
		}
		g.cells[j].fast = ok
	}
}

// The first screen grants free positioning of every knot and the exact
// fractional coordinates of the original hardware read. Repacking can
// lose precision. It cannot resolve a disagreement about the source row.
func TestAffineIrradiance(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_INTERVAL_INPUT")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires Gallery 08e9cdfa")
	}
	a, parts, _, _, _, _ := intervalReferenceRead(t, dir, path, newReflectorWorld(t, dir))
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	tapped := make([]bool, a.Width*a.Height)
	for _, v := range a.Taps {
		tapped[v] = true
	}
	grids := make([]irradianceGrid, len(geo))
	placement := PieceAtlas{Rects: make([]PieceRect, len(geo))}
	var safeCells, mixedCells, known, knots, live int
	for face, f := range geo {
		frame, err := makeCacheFrame(a.Axes[face], f)
		if err != nil {
			t.Fatal(err)
		}
		g := &grids[face]
		g.build(a, face, frame, tapped)
		use := false
		for _, c := range g.cells {
			if c.fast {
				safeCells++
				use = true
			}
			if c.mixed {
				mixedCells++
			} else if c.seen {
				known++
			}
		}
		if use {
			placement.Rects[face] = PieceRect{W: g.w + 1, H: g.h + 1}
			knots += len(g.knots)
			for _, v := range g.knots {
				if v > 0 {
					live++
				}
			}
		}
	}
	// Keep the actual original fallback positions. Price a second image
	// and every active fenced upload. CPU alias per knot and one offset
	// pair per face. This is before allocation alignment and retirement.
	if err := placement.pack(); err != nil {
		t.Fatal(err)
	}
	texels := placement.Width * placement.Height
	t.Logf("faces=%d mixedCells=%d singleOwnerCells=%d fullFastCells=%d activeKnots=%d faceSlots=%d second=%dx%d", len(geo), mixedCells, known, safeCells, live, knots, placement.Width, placement.Height)
	for _, slots := range []int{3, 6, 10} {
		t.Logf("slots=%d extraBytes=%d", slots, (slots+1)*8*texels+4*knots+8*len(geo))
	}
	r := newVisibleRaster(t, parts, l)
	var total, certified, optimistic, hits, fast, missing int
	perPart := make([][2]int, len(parts))
	for _, tick := range visibleTourSparse {
		r.project(t, visibleTourView("gallery", tick))
		var qcount, qfast, qpure int
		for y := 0; y < visibleHeight; y += 2 {
			for x := 0; x < visibleWidth; x += 2 {
				occupied, coherent, pure := false, true, true
				for lane := range 4 {
					u, v := x+lane%2, y+lane/2
					i := v*visibleWidth + u
					if r.owner[i] == 0 {
						continue
					}
					face := int(r.owner[i] - 1)
					occupied = true
					hits++
					perPart[face/12][0]++
					p := r.view.origin.Add(r.x[u].Add(r.y[v]).Scale(r.depth[i]))
					w := matrix.NewVec3(p[0], p[1], p[2])
					axis, g := a.Axes[face], &grids[face]
					d := w.Subtract(axis.Origin)
					fx, fy := d.Dot(axis.U), d.Dot(axis.V)
					ix, iy := int(fx), int(fy)
					if fx < 0 || fy < 0 || ix >= g.w || iy >= g.h {
						coherent, pure = false, false
						continue
					}
					c := g.cells[iy*g.w+ix]
					pure = pure && c.seen && !c.mixed
					if !c.fast {
						coherent = false
						continue
					}
					key := a.owner(uint32(face), w, nil)
					if key == cacheUnknown || a.Rects[key].W == 0 || irradianceKeys(a.Rects[key], ix, iy, a.Width) != c.keys {
						missing++
						continue
					}
					perPart[face/12][1]++
					fast++
				}
				if !occupied {
					continue
				}
				qcount++
				if coherent {
					qfast++
				}
				if pure {
					qpure++
				}
			}
		}
		total += qcount
		certified += qfast
		optimistic += qpure
		t.Logf("tick=%d quads=%d coherent=%d singleOwner=%d", tick, qcount, qfast, qpure)
	}
	for i, p := range perPart {
		t.Logf("placement=%d hits=%d fast=%d", i, p[0], p[1])
	}
	t.Logf("poses=%d hits=%d fast=%d mismatches=%d quads=%d certified=%d (%.3f%%) idealCellSelection=%d (%.3f%%)", len(visibleTourSparse), hits, fast, missing, total, certified, 100*float64(certified)/float64(total), optimistic, 100*float64(optimistic)/float64(total))
	if missing != 0 {
		t.Fatal("invalid fast support")
	}
	if 5*certified < 4*total {
		t.Log("REJECT insufficient coherent quads")
	}
}
