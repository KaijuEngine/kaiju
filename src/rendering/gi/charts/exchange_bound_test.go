// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"cmp"
	"math"
	"math/bits"
	"os"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/tinybvh"
)

// Conditional lower bound, independent of the hierarchy. Require a stored
// two-way exchange covering every mutually visible diffuse witness pair.
// Each endpoint cluster stays in one chart and has diameter <= eta times
// the minimum distance between clusters. Singletons always qualify.
//
// Farthest-first insertion gives each anchor a spacing to all predecessors
// on its chart. Count (a,b) only when BOTH spacings exceed eta*|a-b|.
// Two counted pairs cannot share an exchange. Different chart pairs are
// incompatible. For equal chart pairs, take a chart where the two endpoints
// differ. Their separation exceeds eta times the shorter connection, hence
// the diameter limit. Reciprocal paths count once, including near pairs.
//
// This bounds the discrete FP32 segment control, not continuous visibility
// or image error. No inference of all-segments clearance from one ray.
// Cross-chart clustering, dropped paths, analytic and implicit exchanges
// are different models. The bound says nothing about their storage.
func TestExchangeBound(t *testing.T) { exchangeBound(t, false) }

// TestExchangeMaskedBound relaxes the diameter test for masks. Terminals
// are fixed, chart-local spatial groups of eight (last group may be short).
// A terminal pair with both a reciprocal clear and a reciprocal blocked
// facing segment MUST use a 16-byte mask. No refinement below a mixed
// terminal or cross-terminal mask packing. Every other terminal may choose
// an unrestricted 16-byte mask OR fully clear 8-byte interactions with
// eta=1/2. Full interactions may cross terminals within the same chart.
func TestExchangeMaskedBound(t *testing.T) { exchangeBound(t, true) }

type exchangeSite struct {
	p, o, n     matrix.Vec3
	face, chart uint32
	spacing2    float64
	terminal    int
}

func exchangeBound(t *testing.T, masked bool) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r, _, _ := cacheFixture(t, parts, l)
			s := newVisibleSupport(t, parts, l)
			faces, donors := visibleDonors(t, dir, name, parts)
			type site = exchangeSite
			rows := make([][]site, len(l.Charts))
			for i, p := range r.Anchors {
				f := r.Faces[i]
				c, n := l.FaceChart[f], s.normals[f]
				q := chartref.Query{Face: int(f), Position: p}
				if visibleAlbedo(q, faces[f], &donors[f]) != (matrix.Vec3{}) {
					rows[c] = append(rows[c], site{p, p.Add(n.Scale(1e-5)), n, f, c, math.Inf(1), 0})
				}
			}
			var terminals [][]site
			blocks := map[[2]int]int{}
			if masked {
				for _, row := range rows {
					exchangeTerminals(row, &terminals)
				}
			}
			dist2 := func(a, b site) float64 {
				return cacheWorld(a.p).Subtract(cacheWorld(b.p)).LengthSquared()
			}
			var order []site
			for _, row := range rows {
				for len(row) > 0 {
					a := row[0]
					order = append(order, a)
					row = row[1:]
					best := 0
					for i := range row {
						row[i].spacing2 = min(row[i].spacing2, dist2(row[i], a))
						if row[i].spacing2 > row[best].spacing2 {
							best = i
						}
					}
					if len(row) > 0 {
						row[0], row[best] = row[best], row[0]
					}
				}
			}
			slices.SortFunc(order, func(a, b site) int { return cmp.Compare(b.spacing2, a.spacing2) })
			clear := func(a, b site) bool {
				h, ok := s.tree.Intersect(tinybvh.Ray{Origin: a.o, Direction: b.p.Subtract(a.o), Limit: 1.0001})
				return ok && h.Prim == b.face && h.T > .9999
			}
			// Descending spacing means only neighbors within four times
			// this point's spacing can contribute at eta=1/4 or larger.
			type cell [3]int
			side := math.Inf(1)
			grid := map[cell][]int{}
			key := func(p matrix.Vec3) cell {
				var c cell
				for k, x := range p {
					c[k] = int(math.Floor(float64(x) / side))
				}
				return c
			}
			var eligible, facing, chartOnly, half, quarter int64
			for i, a := range order {
				if a.spacing2 == 0 {
					break
				}
				if 64*a.spacing2 < side*side {
					side = 4 * math.Sqrt(a.spacing2)
					grid = map[cell][]int{}
					for j, b := range order[:i] {
						c := key(b.p)
						grid[c] = append(grid[c], j)
					}
				}
				c := key(a.p)
				for k := range 27 {
					d := cell{c[0] + k%3 - 1, c[1] + k/3%3 - 1, c[2] + k/9 - 1}
					for _, j := range grid[d] {
						b := order[j]
						length2 := dist2(a, b)
						if a.chart == b.chart || length2 >= 15.999*a.spacing2 {
							continue
						}
						eligible++
						v := b.p.Subtract(a.p)
						if a.n.Dot(v) <= 1e-5 || b.n.Dot(v) >= -1e-5 {
							continue
						}
						facing++
						if !clear(a, b) || !clear(b, a) {
							continue
						}
						quarter++
						if masked {
							key := [2]int{min(a.terminal, b.terminal), max(a.terminal, b.terminal)}
							count := blocks[key]
							if length2 < 3.999*a.spacing2 {
								count++
							}
							blocks[key] = count
						}
						if length2 < 3.999*a.spacing2 {
							half++
						}
						if math.IsInf(a.spacing2, 1) {
							chartOnly++
						}
					}
				}
				grid[c] = append(grid[c], i)
			}
			if chartOnly > half || half > quarter || quarter > facing || facing > eligible || quarter == 0 {
				t.Fatal("invalid exchange counts")
			}
			t.Logf("%d diffuse anchors, %d candidate pairs, %d facing, %d rejected or uncertain. Chart roots %d, eta=1/2 >=%d (%d B), eta=1/4 >=%d (%d B), budget 500000",
				len(order), eligible, facing, facing-quarter, chartOnly, half, half*8, quarter, quarter*8)
			if masked {
				exchangeMasks(t, s.tree, terminals, blocks, half)
			}
		})
	}
}

// Cut at a multiple of eight along the widest world axis. Sort indices
// only, keeping the original witness order for the unmasked comparison.
func exchangeTerminals(row []exchangeSite, terminals *[][]exchangeSite) {
	indices := make([]int, len(row))
	for i := range indices {
		indices[i] = i
	}
	var split func([]int)
	split = func(ids []int) {
		if len(ids) <= 8 {
			if len(ids) == 0 {
				return
			}
			group := make([]exchangeSite, len(ids))
			for j, id := range ids {
				row[id].terminal = len(*terminals)
				group[j] = row[id]
			}
			*terminals = append(*terminals, group)
			return
		}
		lo, hi := row[ids[0]].p, row[ids[0]].p
		for _, id := range ids[1:] {
			lo, hi = matrix.Vec3Min(lo, row[id].p), matrix.Vec3Max(hi, row[id].p)
		}
		span, axis := hi.Subtract(lo), 0
		for k := 1; k < 3; k++ {
			if span[k] > span[axis] {
				axis = k
			}
		}
		slices.SortFunc(ids, func(a, b int) int {
			return cmp.Or(cmp.Compare(row[a].p[axis], row[b].p[axis]), cmp.Compare(a, b))
		})
		mid := (len(ids) + 7) / 16 * 8
		split(ids[:mid])
		split(ids[mid:])
	}
	split(indices)
}

func exchangeMasks(t *testing.T, tree *tinybvh.BVH, terminals [][]exchangeSite, blocks map[[2]int]int, half int64) {
	// A quarter witness seeds the search for a mixed block but cannot
	// itself justify charging a full interaction at eta=1/2. All unvisited
	// blocks are free. Misses, endpoints and grazing pairs are uncertain.
	segment := func(a, b exchangeSite) int {
		h, ok := tree.Intersect(tinybvh.Ray{Origin: a.o, Direction: b.p.Subtract(a.o), Limit: 1.0001})
		if ok && h.Prim == b.face && h.T > .9999 {
			return 1
		}
		if ok && h.Prim != b.face && h.Prim != a.face && h.T > .0001 && h.T < .9999 {
			return -1
		}
		return 0
	}
	type block struct{ i, j, hits int }
	work := make([]block, 0, len(blocks))
	for key, hits := range blocks {
		work = append(work, block{key[0], key[1], hits})
	}
	type stats struct{ hits, mixed, allClear, uncertain, full, optional, lost int64 }
	var counts [4]stats
	var workers sync.WaitGroup
	for w := range counts {
		workers.Go(func() {
			c := &counts[w]
			for _, pair := range work[w*len(work)/4 : (w+1)*len(work)/4] {
				c.hits += int64(pair.hits)
				var clear, blocked uint64
				a, b := terminals[pair.i], terminals[pair.j]
				for i, x := range a {
					for j, y := range b {
						v := y.p.Subtract(x.p)
						if x.n.Dot(v) <= 1e-5 || y.n.Dot(v) >= -1e-5 {
							continue
						}
						bit := uint64(1) << (8*i + j)
						f, r := segment(x, y), segment(y, x)
						if f == 1 && r == 1 {
							clear |= bit
						} else if f == -1 && r == -1 {
							blocked |= bit
						}
					}
				}
				if clear == 0 {
					c.lost++
				}
				if blocked != 0 {
					c.mixed++
					continue
				}
				if bits.OnesCount64(clear) == len(a)*len(b) {
					c.allClear++
				} else {
					c.uncertain++
				}
				if pair.hits > 2 {
					c.optional++
				} else {
					c.full += int64(pair.hits)
				}
			}
		})
	}
	workers.Wait()
	var total stats
	for _, c := range counts {
		total.hits += c.hits
		total.mixed += c.mixed
		total.allClear += c.allClear
		total.uncertain += c.uncertain
		total.full += c.full
		total.optional += c.optional
		total.lost += c.lost
	}
	if total.lost != 0 || total.hits != half || total.mixed+total.allClear+total.uncertain != int64(len(work)) {
		t.Fatal("invalid reciprocal masks", total, half)
	}
	t.Logf("%d terminals, %d seeded blocks: %d mixed mandatory masks, %d discrete clear, %d uncertain. Optimistic additional %d masks and %d full records, >=%d bytes vs 4000000",
		len(terminals), len(work), total.mixed, total.allClear, total.uncertain, total.optional, total.full,
		16*(total.mixed+total.optional)+8*total.full)
}
