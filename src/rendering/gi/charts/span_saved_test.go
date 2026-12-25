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

// Two FP32 intervals at the far edge of a 512-wide atlas. This probe is
// not an error bound for the full rasterizer or the contact computation.
const spanEpsilon = 1.0 / 16384

type spanStats struct {
	regions, full, private, corners, crossings, entries, slabs       int
	depth, worst, uncertain, thin, inverted, areaErrors, capFailures int
	hits, missing, ties, near, hitRegions, invertedLarge             int
	grid                                                             map[[2]int]bool
}

func (s *spanStats) add(c Cell, table spanTable, full bool, area float64, samples patch, axis int) {
	s.regions += len(table.regions)
	s.worst = max(s.worst, len(table.regions))
	s.uncertain += table.uncertain
	s.crossings += table.crossings
	if full {
		s.full++
		for k := range 4 {
			s.grid[[2]int{c.X + k%2, c.Y + k/2}] = true
		}
	} else {
		s.private += len(table.regions)
		s.depth = max(s.depth, table.depth)
		s.entries += table.entries
		s.slabs += len(table.slabs)
	}
	for _, r := range table.regions {
		area -= r.area()
		x := .5 * (r.x0 + r.x1)
		center := patchPoint{x, .5 * (r.lo.at(x) + r.hi.at(x))}
		if r.margin(center) <= spanEpsilon {
			s.thin++
		}
		for _, u := range [2]float64{r.x0, r.x1} {
			low, high := r.lo.at(u), r.hi.at(u)
			if low > high {
				s.inverted++
				if low-high > 1e-10 {
					s.invertedLarge++
				}
			}
			if !full {
				// A triangular tip has one limiting value in this region.
				// Vertices across different regions are never shared here.
				s.corners++
				if low != high {
					s.corners++
				}
			}
		}
	}
	if math.Abs(area) > 1e-10 {
		s.areaErrors++
	}
	var seen []bool
	if len(samples) > 0 {
		seen = make([]bool, len(table.regions))
	}
	for _, p := range samples {
		s.hits++
		point := spanProject(p, axis)
		id, ok := table.locate(point, 0)
		if id < 0 {
			s.missing++
			continue
		}
		if !seen[id] {
			seen[id] = true
			s.hitRegions++
		}
		if !ok {
			s.ties++
		} else if table.regions[id].margin(point) <= spanEpsilon {
			s.near++
		}
	}
}

func spanFull(s spanTable, cuts []Cut) bool {
	if len(cuts) > 0 || len(s.regions) != 1 || s.uncertain > 0 {
		return false
	}
	r := s.regions[0]
	return r.x0 == 0 && r.x1 == 1 && r.lo.at(0) == 0 && r.lo.at(1) == 0 && r.hi.at(0) == 1 && r.hi.at(1) == 1
}

func TestSpanSaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to the saved geometry directory")
	}
	for _, name := range []string{"ceramic", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			var input struct {
				Objects []struct {
					Placement
					Translation matrix.Vec3
				}
			}
			file, err := os.ReadFile(filepath.Join(dir, name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(file, &input); err != nil {
				t.Fatal(err)
			}
			parts := make([]Placement, len(input.Objects))
			for i, o := range input.Objects {
				for j, p := range o.Positions {
					o.Positions[j] = p.Add(o.Translation)
				}
				parts[i] = o.Placement
			}
			layout, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			exterior, err := ExteriorSupport(parts, layout)
			if err != nil {
				t.Fatal(err)
			}
			polys := cellPatches(t, layout, exterior)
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
			samples := make(map[Cell]patch)
			outside := 0
			if name == "nocturne" {
				nocturneDemand(t, parts, layout, func(h demandHit) {
					if len(polys[h.Cell]) == 0 {
						outside++
						return
					}
					samples[h.Cell] = append(samples[h.Cell], h.Local)
				})
			}
			t.Logf("%d exterior cells, %d ambiguous and %d coplanar contact pairs, %d hits outside retained cells", len(polys), len(contacts.Ambiguous), len(contacts.Coplanar), outside)
			measureSpans(t, polys, cuts, samples, true)
			// Isolate the cost of a second perimeter from rounded chart
			// coordinates, distinct from the actual polygon boundaries.
			// This optimistic variant cannot certify disconnected sides
			// that project to an identical edge.
			onlyContacts, err := Footprints(layout, contacts.Segments)
			if err != nil {
				t.Fatal(err)
			}
			t.Log("optimistic, no separate projected perimeter")
			measureSpans(t, polys, onlyContacts, samples, false)
		})
	}
}

func measureSpans(t *testing.T, polys map[Cell][]patch, cuts map[Cell][]Cut, samples map[Cell]patch, sharing bool) {
	var stats [3]spanStats
	var sharingStats spanSharingStats
	for i := range stats {
		stats[i].grid = make(map[[2]int]bool)
	}
	const limit = 1 << 28
	budget := [2]int{limit, limit}
	for c, cell := range polys {
		var area float64
		for _, p := range cell {
			area += p.area()
		}
		var best spanTable
		bestAxis := -1
		for axis := range 2 {
			tab, err := spanSweep(cell, cuts[c], axis, &budget[axis])
			if err != nil {
				if budget[axis] < 0 {
					t.Fatal("fixture work cap")
				}
				stats[axis].capFailures++
				continue
			}
			stats[axis].add(c, tab, spanFull(tab, cuts[c]), area, samples[c], axis)
			if bestAxis < 0 || len(tab.regions) < len(best.regions) || len(tab.regions) == len(best.regions) && tab.depth < best.depth {
				best, bestAxis = tab, axis
			}
		}
		if bestAxis < 0 {
			stats[2].capFailures++
			continue
		}
		stats[2].add(c, best, spanFull(best, cuts[c]), area, samples[c], bestAxis)
		if sharing {
			sharingStats.measure(t, c, best, bestAxis, cuts[c], samples[c], area)
		}
	}
	if sharing {
		sharingStats.report(t, stats[2])
	}
	for i, s := range stats {
		t.Logf("%s: %d regions, max %d, %d crossings, %d full, %d shared grid taps + %d one-sided centers = %d or + %d private limiting values = %d. %d slabs, %d span references, depth %d. %d center margins <=epsilon, %d ordering uncertainties, %d inverted ends (%d above 1e-10), %d area errors, %d cap failures. %d hits in %d regions, %d missing, %d ties, %d near sides",
			[]string{"X", "Y", "fewer regions"}[i], s.regions, s.worst, s.crossings, s.full, len(s.grid), s.private, len(s.grid)+s.private, s.corners, len(s.grid)+s.corners, s.slabs, s.entries, s.depth, s.thin, s.uncertain, s.inverted, s.invertedLarge, s.areaErrors, s.capFailures, s.hits, s.hitRegions, s.missing, s.ties, s.near)
	}
	t.Logf("X/Y charged edge pairs and slab checks %d/%d", limit-budget[0], limit-budget[1])
}
