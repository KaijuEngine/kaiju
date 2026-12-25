// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// World charts, activated by frustum only. Count all exposed layers before
// depth testing. Neither arm uses nearest-hit samples or previous visibility.
// This is a capacity screen for the existing finite-span decomposition only.
type frustumPose struct {
	eye        contactPoint
	view, proj matrix.Mat4
}

// Fully inside requires strict FP32 margin, front facing and positive clip Z.
// The conservative outer test admits either near-plane convention and all
// uncertain sides. It can retain a corner miss, by design.
func (v frustumPose) classify(poly []contactPoint, normal contactPoint, pad float64) (inside, possible bool) {
	facing := normal.Dot(v.eye.Subtract(poly[0]))
	if facing < -pad {
		return false, false
	}
	inside = facing > pad
	outside := 63
	for _, p := range poly {
		coord := func(i int) float64 {
			return float64(v.view[i])*p[0] + float64(v.view[i+4])*p[1] + float64(v.view[i+8])*p[2] + float64(v.view[i+12])
		}
		x, y, d := coord(0)*float64(v.proj[0]), coord(1)*float64(v.proj[5]), coord(2)
		z, w := d*float64(v.proj[10])+float64(v.proj[14]), -d
		inside = inside && z > pad
		for i, s := range [6]float64{w + x, w - x, w + y, w - y, w + z, w - z} {
			if s >= -pad {
				outside &^= 1 << i
			}
			inside = inside && s > pad
		}
	}
	return inside, outside == 0
}

type frustumCell struct {
	pieces         []patch
	inside, active uint32
}

// Recover the exact world plane for each clipped piece separately. A chart
// may bend across multiple faces. A cell goes in the inner set only if every
// positive-area piece is in view, and in the outer set if any piece might be.
func frustumCells(t *testing.T, name string, parts []Placement, l Layout, e Exterior) map[Cell]*frustumCell {
	var poses [len(visibleTourSparse)]frustumPose
	for i, tick := range visibleTourSparse {
		_, view, proj := visibleCamera(name, tick)
		poses[i] = frustumPose{visibleTourView(name, tick).origin, view, proj}
	}
	faces, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	cells := make(map[Cell]*frustumCell)
	var depths []cellDepth
	var observed map[Cell]uint32
	if os.Getenv("KAIJU_GI_CURRENT_DEPTH") == "1" {
		depths, observed = visibleDepths(t, name, parts, l)
	}
	budget := 1 << 24
	for i, face := range e.Faces {
		c := l.Charts[l.FaceChart[face]]
		k := c.axis % 3
		p := exteriorFace(faces[face])
		n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
		if !(math.Abs(n[k]) > .5) {
			t.Fatal("invalid dominant axis", face)
		}
		scale := 8.
		for _, a := range p {
			for _, x := range a {
				scale = max(scale, math.Abs(x))
			}
		}
		// Reserve the atlas side uncertainty and an additional camera
		// transform margin. These are diagnostic, not hardware proofs.
		pad := 64*float64(matrix.FloatEpsilon)*scale + 8*spanEpsilon/float64(min(c.Scale[0], c.Scale[1]))
		poly := Exterior{Faces: e.Faces[i : i+1], Offsets: e.Offsets[i : i+2], Corners: e.Corners}
		for key, polys := range cellPatches(t, l, poly) {
			cell := cells[key]
			if cell == nil {
				cell = &frustumCell{inside: 1<<len(poses) - 1}
				cells[key] = cell
			}
			for _, piece := range polys {
				budget -= len(piece)
				if budget < 0 {
					t.Fatal("frustum polygon work cap")
				}
				cell.pieces = append(cell.pieces, piece)
				world := make([]contactPoint, len(piece))
				for j, q := range piece {
					x := &world[j]
					x[(k+1)%3] = (q[0]+float64(key.X-c.X))/float64(c.Scale[0]) + float64(c.Origin[0])
					x[(k+2)%3] = (q[1]+float64(key.Y-c.Y))/float64(c.Scale[1]) + float64(c.Origin[1])
					x[k] = n.Dot(p[0].Subtract(*x)) / n[k]
				}
				for j, v := range poses {
					in, live := v.classify(world, n, pad)
					if !in {
						cell.inside &^= 1 << j
					}
					if live && (depths == nil || depths[j].possible(world, pad)) {
						cell.active |= 1 << j
					}
				}
			}
		}
	}
	if depths != nil {
		missing, falseCull := 0, 0
		for key, bits := range observed {
			if cells[key] == nil {
				missing++
				continue
			}
			if bits&^cells[key].active != 0 {
				falseCull++
			}
		}
		for key, c := range cells {
			c.inside = observed[key]
			c.active |= c.inside
		}
		t.Logf("current-depth mode: inner mask = exact visible cells, outer = conservative 4x4 depth. %d observed, %d outside support, %d missed before union", len(observed), missing, falseCull)
	}
	return cells
}

type frustumCount struct {
	grid, connected, wide, kernel, private, uncertain int
}

func TestVisibleFrustum(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT for public FP32 inputs")
	}
	for _, name := range []string{"nocturne", "gallery", "textured"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			e, err := ExteriorSupport(parts, layout)
			if err != nil {
				t.Fatal(err)
			}
			contacts, err := FindContacts(parts, layout)
			if err != nil {
				t.Fatal(err)
			}
			boundary, err := Boundaries(parts, layout)
			if err != nil {
				t.Fatal(err)
			}
			cuts, err := Footprints(layout, contacts.Segments, boundary)
			if err != nil {
				t.Fatal(err)
			}
			cells := frustumCells(t, name, parts, layout, e)
			const all = len(visibleTourSparse)
			var counts [all + 1][2]frustumCount
			var grid [512 * 256][2]uint32
			var stats spanSharingStats
			budget := [2]int{1 << 28, 1 << 28}
			for key, c := range cells {
				if c.inside&^c.active != 0 {
					t.Fatal("frustum inverted")
				}
				var area float64
				for _, p := range c.pieces {
					area += p.area()
				}
				var best spanTable
				axis := -1
				for i := range 2 {
					tab, err := spanSweep(c.pieces, cuts[key], i, &budget[i])
					if err != nil {
						if budget[i] < 0 {
							t.Fatal(err)
						}
						continue
					}
					if axis < 0 || len(tab.regions) < len(best.regions) || len(tab.regions) == len(best.regions) && tab.depth < best.depth {
						best, axis = tab, i
					}
				}
				if axis < 0 || len(best.regions) == 0 {
					t.Fatal("unresolved span cell", key)
				}
				masks := [2]uint32{c.inside | 1<<all, c.active | 1<<all}
				if spanFull(best, cuts[key]) {
					for j := range 4 {
						idx := (key.Y+j/2)*512 + key.X + j%2
						for arm, m := range masks {
							grid[idx][arm] |= m
						}
					}
					continue
				}
				before := stats
				stats.measure(t, key, best, axis, cuts[key], nil, area)
				for i := range counts {
					for arm, m := range masks {
						if m&(1<<i) == 0 {
							continue
						}
						v := &counts[i][arm]
						v.connected += stats.components - before.components
						v.wide += stats.wideComponents - before.wideComponents
						v.kernel += stats.groups - before.groups
						v.uncertain += stats.uncertainRegions - before.uncertainRegions
						v.private += len(best.regions)
					}
				}
			}
			for _, masks := range grid {
				for i := range counts {
					for arm, m := range masks {
						if m&(1<<i) != 0 {
							counts[i][arm].grid++
						}
					}
				}
			}
			world := counts[all][1]
			t.Logf("world %d cells, %d private+grid, %d kernel+grid, %d wide+grid. %d ambiguous and %d coplanar pairs", len(cells), world.private+world.grid, world.kernel+world.grid, world.wide+world.grid, len(contacts.Ambiguous), len(contacts.Coplanar))
			const activeCap, packedCap = 32768, 131072
			var peaks, ticks [6]int
			var misses [6]int
			for i, tick := range visibleTourSparse {
				in, out := counts[i][0], counts[i][1]
				values := [6]int{in.grid + in.connected, in.grid + in.wide, in.grid + in.kernel, out.grid + out.kernel, out.grid + out.private, out.grid + 4*out.private}
				for k, n := range values {
					if n > peaks[k] {
						peaks[k], ticks[k] = n, tick
					}
					if n > activeCap {
						misses[k]++
					}
				}
				if tick == 12 {
					t.Logf("tick 12 counts %v outer grid %d reserved uncertain spans %d", values, out.grid, out.uncertain)
				}
			}
			t.Logf("[inside connected, inside wide, inside kernel, outer kernel, outer private, outer 2x2] incl grid peaks %v at ticks %v; poses above %d sites %v of %d; peak 2x2 exceeds %d texels=%t; RGBA16F peak %d bytes before address, geometry, padding or retirement", peaks, ticks, activeCap, misses, all, packedCap, peaks[5] > packedCap, 8*peaks[5])
		})
	}
}
