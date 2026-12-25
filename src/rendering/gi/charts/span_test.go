// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"errors"
	"math"
	"math/bits"
	"slices"
	"sort"
	"testing"

	"kaijuengine.com/matrix"
)

// Diagnostic point location in the union of projected exterior polygons.
// Endpoints and actual intersections are sweep events. A contact splits
// only the part of a slab where it exists. Extend a trapezoid through an
// unrelated event only if both of its supports remain identical.
type spanLine struct{ a, b patchPoint }

func (s spanLine) at(x float64) float64 {
	if x == s.a[0] {
		return s.a[1]
	}
	if x == s.b[0] {
		return s.b[1]
	}
	return s.a[1] + (s.b[1]-s.a[1])*((x-s.a[0])/(s.b[0]-s.a[0]))
}

func (s spanLine) same(other spanLine) bool {
	return s == other || orientPatch(s.a, s.b, other.a) == 0 && orientPatch(s.a, s.b, other.b) == 0
}

type spanRegion struct {
	x0, x1 float64
	lo, hi spanLine
}

func (r spanRegion) area() float64 {
	return .5 * (r.x1 - r.x0) * ((r.hi.at(r.x0) - r.lo.at(r.x0)) + (r.hi.at(r.x1) - r.lo.at(r.x1)))
}

// A positive margin certifies the side in the projected coordinates
// only. It cannot establish visibility over a curved world-space surface.
func (r spanRegion) margin(p patchPoint) float64 {
	dist := func(s spanLine) float64 {
		return orientPatch(s.a, s.b, p) / math.Hypot(s.b[0]-s.a[0], s.b[1]-s.a[1])
	}
	return min(p[0]-r.x0, r.x1-p[0], dist(r.lo), -dist(r.hi))
}

type spanSlab struct {
	x0, x1 float64
	ids    []int // bottom to top
}

type spanTable struct {
	regions                              []spanRegion
	slabs                                []spanSlab
	crossings, depth, uncertain, entries int
}

// The upper-bound search admits the right limit at event ties. The margin
// check below rejects that limit unless the same region spans the event.
func (s spanTable) locate(p patchPoint, epsilon float64) (int, bool) {
	i := sort.Search(len(s.slabs), func(i int) bool { return s.slabs[i].x1 > p[0] })
	if i == len(s.slabs) || p[0] < s.slabs[i].x0 {
		return -1, false
	}
	row := s.slabs[i].ids
	j := sort.Search(len(row), func(i int) bool { return s.regions[row[i]].hi.at(p[0]) > p[1] })
	if j == len(row) || p[1] < s.regions[row[j]].lo.at(p[0]) {
		return -1, false
	}
	id := row[j]
	return id, s.regions[id].margin(p) > epsilon
}

func spanProject(p patchPoint, axis int) patchPoint {
	return patchPoint{p[axis], p[1-axis]}
}

var errSpanLimit = errors.New("span diagnostic capacity")

func spanSweep(polygons []patch, cuts []Cut, axis int, budget *int) (spanTable, error) {
	var result spanTable
	type source struct {
		spanLine
		delta int
		cut   bool
	}
	var edges []source
	add := func(a, b patchPoint, winding int) {
		if a == b {
			return
		}
		if slices.Compare(a[:], b[:]) > 0 {
			a, b, winding = b, a, -winding
		}
		edges = append(edges, source{spanLine{a, b}, winding, winding == 0})
	}
	if len(cuts) > 4096 {
		return result, errSpanLimit
	}
	for _, p := range polygons {
		if len(p) < 3 || len(edges)+len(p)+len(cuts) > 4096 {
			return result, errSpanLimit
		}
		var orientation float64
		for i := 2; i < len(p); i++ {
			orientation += orientPatch(p[0], p[i-1], p[i])
		}
		w := cmp.Compare(orientation, 0.)
		if w == 0 {
			result.uncertain++
			continue
		}
		if axis == 1 {
			w = -w
		}
		for i, a := range p {
			add(spanProject(a, axis), spanProject(p[(i+1)%len(p)], axis), w)
		}
	}
	for _, c := range cuts {
		add(patchPoint{float64(c.A[axis]), float64(c.A[1-axis])}, patchPoint{float64(c.B[axis]), float64(c.B[1-axis])}, 0)
	}
	// Cancel opposite internal edges shared by projected triangles. Always
	// preserve the cut flag, including a divider exactly on a shared edge.
	slices.SortFunc(edges, func(a, b source) int {
		return cmp.Or(slices.Compare(a.a[:], b.a[:]), slices.Compare(a.b[:], b.b[:]))
	})
	unique := edges[:0]
	for _, e := range edges {
		if n := len(unique); n > 0 && unique[n-1].spanLine == e.spanLine {
			unique[n-1].delta += e.delta
			unique[n-1].cut = unique[n-1].cut || e.cut
		} else {
			unique = append(unique, e)
		}
	}
	edges = slices.DeleteFunc(unique, func(e source) bool { return !e.cut && e.delta == 0 })
	*budget -= len(edges) * len(edges)
	if *budget < 0 {
		return result, errSpanLimit
	}
	var events []float64
	var vertical []spanLine
	for i, a := range edges {
		events = append(events, a.a[0], a.b[0])
		if len(events) > 16384 {
			return result, errSpanLimit
		}
		if a.a[0] == a.b[0] {
			vertical = append(vertical, a.spanLine)
			continue
		}
		for _, b := range edges[i+1:] {
			lo, hi := max(a.a[0], b.a[0]), min(a.b[0], b.b[0])
			if lo >= hi {
				continue
			}
			d0, d1 := a.at(lo)-b.at(lo), a.at(hi)-b.at(hi)
			if d0*d1 >= 0 {
				continue
			}
			x := lo + (hi-lo)*(d0/(d0-d1))
			if !(x > lo && x < hi) {
				result.uncertain++
				continue
			}
			events = append(events, x)
			result.crossings++
			if len(events) > 16384 {
				return result, errSpanLimit
			}
		}
	}
	slices.Sort(events)
	events = slices.Compact(events)
	type event struct {
		y    float64
		edge source
	}
	active := make([]event, 0, len(edges))
	for i := 1; i < len(events); i++ {
		x0, x1 := events[i-1], events[i]
		x := .5 * (x0 + x1)
		if x <= x0 || x >= x1 {
			result.uncertain++
			continue
		}
		*budget -= len(edges)
		if *budget < 0 {
			return result, errSpanLimit
		}
		active = active[:0]
		for _, e := range edges {
			if e.a[0] < x && x < e.b[0] {
				active = append(active, event{e.at(x), e})
			}
		}
		slices.SortFunc(active, func(a, b event) int { return cmp.Compare(a.y, b.y) })
		current := spanSlab{x0: x0, x1: x1}
		var previous []int
		if n := len(result.slabs); n > 0 && result.slabs[n-1].x1 == x0 {
			previous = result.slabs[n-1].ids
		}
		emit := func(lo, hi spanLine) {
			r := spanRegion{x0, x1, lo, hi}
			// Compare spans in vertical order. At a crossing two supports
			// swap order and cannot be merged just because their heights tie.
			for len(previous) > 0 && result.regions[previous[0]].hi.at(x0) <= lo.at(x0) {
				previous = previous[1:]
			}
			if len(previous) > 0 {
				old := &result.regions[previous[0]]
				if old.lo.same(lo) && old.hi.same(hi) {
					*budget -= len(vertical)
					blocked := false
					for _, v := range vertical {
						if v.a[0] == x0 && v.a[1] < hi.at(x0) && v.b[1] > lo.at(x0) {
							blocked = true
							break
						}
					}
					if !blocked {
						old.x1 = x1
						current.ids = append(current.ids, previous[0])
						previous = previous[1:]
						return
					}
				}
			}
			current.ids = append(current.ids, len(result.regions))
			result.regions = append(result.regions, r)
		}
		var floor spanLine
		winding := 0
		for len(active) > 0 {
			e := active[0]
			before := winding
			cut := false
			for len(active) > 0 && active[0].y == e.y {
				f := active[0].edge
				if !e.edge.same(f.spanLine) {
					result.uncertain++
				}
				winding += f.delta
				cut = cut || f.cut
				active = active[1:]
			}
			if winding < 0 || winding > 1 {
				result.uncertain++
			}
			if before > 0 && (winding <= 0 || cut) {
				emit(floor, e.edge.spanLine)
			}
			if winding > 0 && (before <= 0 || cut) {
				floor = e.edge.spanLine
			}
		}
		if winding != 0 {
			result.uncertain++
		}
		result.entries += len(current.ids)
		if result.entries > 1<<18 || *budget < 0 {
			return result, errSpanLimit
		}
		result.depth = max(result.depth, bits.Len(uint(len(current.ids))))
		result.slabs = append(result.slabs, current)
	}
	result.depth += bits.Len(uint(len(result.slabs)))
	return result, nil
}

func TestSpanIsolation(t *testing.T) {
	box := func(x0, y0, x1, y1 float64) patch { return patch{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} }
	full := box(0, 0, 1, 1)
	var loop []Cut
	square := []matrix.Vec2{{.45, .45}, {.45, .55}, {.55, .55}, {.55, .45}}
	for i, a := range square {
		loop = append(loop, Cut{a, square[(i+1)%4]})
	}
	for _, c := range []struct {
		name            string
		polys           []patch
		cuts            []Cut
		area            float64
		want            [2]int
		inside, outside patch
	}{
		{"full", []patch{{{0, 0}, {1, 0}, {1, 1}}, {{0, 0}, {0, 1}, {1, 1}}}, nil, 1, [2]int{1, 1}, patch{{.4, .6}}, nil},
		{"closed loop", []patch{full}, loop, 1, [2]int{5, 5}, patch{{.125, .6}, {.5, .5}, {.875, .4}}, nil},
		{"unrelated events", []patch{box(0, 0, 1, .25), box(.25, .5, .75, .75)}, nil, .375, [2]int{2, 2}, patch{{.25, .1}, {.5, .6}}, nil},
		{"corridor", []patch{full}, []Cut{{A: matrix.Vec2{.45, 0}, B: matrix.Vec2{.45, 1}}, {A: matrix.Vec2{.55, 0}, B: matrix.Vec2{.55, 1}}}, 1, [2]int{3, 3}, patch{{.2, .4}, {.5, .4}, {.8, .4}}, nil},
		{"hole", []patch{box(0, 0, 1, .25), box(0, .75, 1, 1), box(0, .25, .25, .75), box(.75, .25, 1, .75)}, nil, .75, [2]int{4, 4}, patch{{.125, .125}, {.5, .125}, {.875, .875}, {.5, .875}}, patch{{.5, .5}}},
		{"separate", []patch{box(.1, .2, .15, .4), box(.8, .7, .9, .8)}, nil, .02, [2]int{2, 2}, patch{{.12, .35}, {.86, .72}}, patch{{.5, .5}}},
		{"crossing", []patch{full}, []Cut{{A: matrix.Vec2{0, 0}, B: matrix.Vec2{1, 1}}, {A: matrix.Vec2{0, 1}, B: matrix.Vec2{1, 0}}}, 1, [2]int{6, 6}, patch{{.3, .1}, {.3, .49}, {.7, .49}, {.7, .9}}, nil},
		{"endpoint", []patch{full}, []Cut{{A: matrix.Vec2{.5, .25}, B: matrix.Vec2{.5, .75}}}, 1, [2]int{2, 4}, patch{{.25, .4}, {.75, .4}}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			for axis := range 2 {
				budget := 1 << 16
				table, err := spanSweep(c.polys, c.cuts, axis, &budget)
				if err != nil || table.uncertain != 0 || len(table.regions) != c.want[axis] {
					t.Fatalf("axis %d got %d spans, %d uncertainties, error %v", axis, len(table.regions), table.uncertain, err)
				}
				var area float64
				for _, r := range table.regions {
					area += r.area()
				}
				if math.Abs(area-c.area) > 1e-10 {
					t.Fatal("lost coverage", area)
				}
				owners := map[int]bool{}
				for _, p := range c.inside {
					id, ok := table.locate(spanProject(p, axis), 0)
					if !ok {
						t.Fatal("uncovered positive sample", p, axis)
					}
					if len(c.cuts) > 0 && owners[id] {
						t.Fatal("opposing samples share a region", p, axis)
					}
					owners[id] = true
				}
				for _, p := range c.outside {
					if _, ok := table.locate(spanProject(p, axis), 0); ok {
						t.Fatal("covered gap", p, axis)
					}
				}
				for _, cut := range c.cuts {
					p := patchPoint{(float64(cut.A[0]) + float64(cut.B[0])) / 2, (float64(cut.A[1]) + float64(cut.B[1])) / 2}
					if _, ok := table.locate(spanProject(p, axis), 1e-8); ok {
						t.Fatal("accepted divider tie", p)
					}
				}
			}
		})
	}
	budget := 1
	if _, err := spanSweep([]patch{full}, nil, 0, &budget); err != errSpanLimit {
		t.Fatal("work limit")
	}
}
