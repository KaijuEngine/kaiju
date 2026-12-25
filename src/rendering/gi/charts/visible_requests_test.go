// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

// Count exact demand before committing to an address stream. The CPU
// locator is an oracle only. It assumes perfect depth rejection, no
// overdraw and free compaction. No locator goes in the material shader.
type requestCell struct {
	table              spanTable
	axis               int
	regular, uncertain bool
	used, valid        []uint32
}

func requestTables(t *testing.T, parts []Placement, l Layout) map[Cell]*requestCell {
	e, err := ExteriorSupport(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	contacts, err := FindContacts(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	boundary, err := Boundaries(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	cuts, err := Footprints(l, contacts.Segments, boundary)
	if err != nil {
		t.Fatal(err)
	}
	cells := make(map[Cell]*requestCell)
	budget := [2]int{1 << 28, 1 << 28}
	for key, polys := range cellPatches(t, l, e) {
		c := &requestCell{axis: -1}
		for axis := range 2 {
			s, err := spanSweep(polys, cuts[key], axis, &budget[axis])
			if err != nil {
				if budget[axis] < 0 {
					t.Fatal(err)
				}
				continue
			}
			if c.axis < 0 || len(s.regions) < len(c.table.regions) || len(s.regions) == len(c.table.regions) && s.depth < c.table.depth {
				c.table, c.axis = s, axis
			}
		}
		if c.axis < 0 || len(c.table.regions) == 0 {
			t.Fatal("no region", key)
		}
		c.regular = spanFull(c.table, cuts[key])
		c.valid = make([]uint32, len(c.table.regions))
		c.used = make([]uint32, len(c.table.regions))
		var area float64
		for _, p := range polys {
			area += p.area()
		}
		for _, r := range c.table.regions {
			area -= r.area()
			if r.lo.at(r.x0) > r.hi.at(r.x0) || r.lo.at(r.x1) > r.hi.at(r.x1) {
				c.uncertain = true
			}
		}
		c.uncertain = c.uncertain || c.table.uncertain != 0 || math.Abs(area) > 1e-10
		cells[key] = c
	}
	return cells
}

type requestCounts struct {
	pixels, grid, private, unknown, near, missing, complex int
	exactOnly                                              int
}

// Keep one count with every ambiguity paid separately and another
// granting perfect certificates for unstable cells as a lower bound.
func (a requestCounts) sites() int { return a.grid + a.private + a.unknown + a.near + a.missing }

func TestVisibleRequests(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("set KAIJU_GI_CHART_INPUT for public FP32 inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			cells := requestTables(t, parts, l)
			r := newVisibleRaster(t, parts, l)
			var peak requestCounts
			peakTick, maxTex, over, bestPeak := 0, 0, 0, 0
			var taps [512 * 256]uint32
			var hits [len(visibleTourSparse)]requestCounts
			for i, tick := range visibleTourSparse {
				v := visibleTourView(name, tick)
				r.project(t, v)
				bit := uint32(1) << i
				a := &hits[i]
				for id, f := range r.owner {
					if f == 0 {
						continue
					}
					a.pixels++
					p := v.origin.Add(r.x[id%visibleWidth].Add(r.y[id/visibleWidth]).Scale(r.depth[id]))
					idx := l.FaceChart[f-1]
					chart := l.Charts[idx]
					uv := chart.Texel(matrix.NewVec3(p[0], p[1], p[2]))
					x := max(chart.X, min(chart.X+chart.Width-2, int(math.Floor(float64(uv[0])-.5))))
					y := max(chart.Y, min(chart.Y+chart.Height-2, int(math.Floor(float64(uv[1])-.5))))
					c := cells[Cell{idx, x, y}]
					if c == nil {
						a.missing++
						continue
					}
					if c.regular && !c.uncertain {
						for j := range 4 {
							k := (y+j/2)*512 + x + j%2
							if taps[k]&bit == 0 {
								taps[k] |= bit
								a.grid++
							}
						}
						continue
					}
					local := patchPoint{float64(uv[0]) - .5 - float64(x), float64(uv[1]) - .5 - float64(y)}
					region, safe := c.table.locate(spanProject(local, c.axis), spanEpsilon)
					if len(c.table.regions) > 1 {
						a.complex++
					}
					if region < 0 {
						a.missing++
						continue
					}
					if c.uncertain {
						a.unknown++
					} else if !safe {
						a.near++
					}
					if c.used[region]&bit == 0 {
						a.exactOnly++
						c.used[region] |= bit
					}
					if !c.uncertain && safe && c.valid[region]&bit == 0 {
						c.valid[region] |= bit
						a.private++
					}
				}
				if a.pixels == 0 {
					t.Fatal("empty pose")
				}
				if a.sites() > peak.sites() {
					peak, peakTick = *a, tick
				}
				maxTex = max(maxTex, a.sites()+3*a.private)
				bestPeak = max(bestPeak, a.grid+a.exactOnly)
				if a.sites() > 32768 {
					over++
				}
				if tick == 12 {
					t.Logf("tick 12 %+v sites %d", *a, a.sites())
				}
			}
			for i := range 3 {
				if hits[i] != hits[len(hits)-3+i] {
					t.Fatal("inconsistent return", i)
				}
			}
			t.Logf("peak %d at %d %+v, private filtered peak %d, above 32768 in %d/%d, ideal located demand peak %d (excluding missing)", peak.sites(), peakTick, peak, maxTex, over, len(hits), bestPeak)
		})
	}
}
