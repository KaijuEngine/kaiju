//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"cmp"
	"math"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/tinybvh"
)

// Leaves are actual emitters. Internal signals are area-weighted averages
// reusable across receivers. Neither emission, albedo nor light enters the split.
type cutNode struct {
	donor, left, right int
	area, diam         float64
	rgb                contactPoint
}
type cutWeight struct {
	mass float64
	full bool
	best int
}

func (e *panelExchange) cutTree(light []matrix.Vec3) []cutNode {
	ids := make([]int, len(light))
	nodes := make([]cutNode, 0, 2*len(ids)-1)
	coord := func(i, d int) float64 {
		if d < 3 {
			return float64(e.positions[i][d])
		}
		return 2 * float64(e.normals[i][d-3])
	}
	for i := range ids {
		ids[i] = i
	}
	var build func([]int) int
	build = func(ids []int) int {
		if len(ids) == 1 {
			j := ids[0]
			_, a := panelCentroid(e.poly[j])
			nodes = append(nodes, cutNode{donor: j, area: a, rgb: cacheWorld(light[j])})
			return len(nodes) - 1
		}
		var axis int
		var span, diam float64
		for d := range 6 {
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, j := range ids {
				x := coord(j, d)
				lo = min(lo, x)
				hi = max(hi, x)
			}
			w := hi - lo
			if w > span {
				axis, span = d, w
			}
			diam += w * w
		}
		slices.SortFunc(ids, func(a, b int) int { return cmp.Or(cmp.Compare(coord(a, axis), coord(b, axis)), cmp.Compare(a, b)) })
		mid := len(ids) / 2
		l, r := build(ids[:mid]), build(ids[mid:])
		a, b := nodes[l], nodes[r]
		total := a.area + b.area
		rgb := a.rgb.Scale(a.area / total).Add(b.rgb.Scale(b.area / total))
		nodes = append(nodes, cutNode{donor: -1, left: l, right: r, area: total, diam: math.Sqrt(diam), rgb: rgb})
		return len(nodes) - 1
	}
	build(ids)
	return nodes
}

func panelCut(nodes []cutNode, table []cutWeight, weights []float64, limit int, representative bool) (contactPoint, int, float64) {
	for i, n := range nodes {
		if n.donor >= 0 {
			w := weights[n.donor]
			table[i] = cutWeight{w, w > 0, i}
			continue
		}
		a, b := table[n.left], table[n.right]
		v := cutWeight{a.mass + b.mass, a.full && b.full, i}
		if !v.full {
			v.best = a.best
			if table[b.best].mass > table[a.best].mass {
				v.best = b.best
			}
		}
		table[i] = v
	}
	var full []int
	var visit func(int)
	visit = func(i int) {
		if table[i].mass == 0 {
			return
		}
		if table[i].full {
			full = append(full, i)
			return
		}
		visit(nodes[i].left)
		visit(nodes[i].right)
	}
	root := len(nodes) - 1
	visit(root)
	count := len(full)
	if count == 0 {
		return contactPoint{}, 0, 0
	}
	if !representative {
		slices.SortFunc(full, func(a, b int) int { return cmp.Compare(table[b].mass, table[a].mass) })
		full = full[:min(limit, len(full))]
	} else {
		// Split strata in descending order of mass times geometric span.
		// For a partially visible stratum pay its entire weight to one
		// completely reachable child group. No connection through a blocker.
		full = append(full[:0], root)
		for len(full) < limit {
			score := 0.
			best := -1
			for j, i := range full {
				if nodes[i].donor >= 0 {
					continue
				}
				if v := table[i].mass * max(nodes[i].diam, 1e-8); v > score {
					best, score = j, v
				}
			}
			if best < 0 {
				break
			}
			n := nodes[full[best]]
			full[best] = n.left
			if table[n.left].mass == 0 {
				full[best] = n.right
			} else if table[n.right].mass != 0 {
				full = append(full, n.right)
			}
		}
	}
	var rgb contactPoint
	var mass float64
	for _, i := range full {
		w := table[i]
		if !table[w.best].full {
			panic("invisible factor")
		}
		rgb = rgb.Add(nodes[w.best].rgb.Scale(w.mass))
		mass += w.mass
	}
	return rgb, count, mass
}

func (e *panelExchange) cut(t *testing.T, b *pieceBatch, lampSignals []matrix.Vec3, rep bool) []chartref.Estimate {
	groups := map[[4]int]int{}
	var points []chartref.Query
	for _, row := range b.rows {
		if len(row)%4 != 0 {
			t.Fatal("four-strata layout required")
		}
		for i := 0; i < len(row); i += 4 {
			var key [4]int
			for j := range key {
				key[j] = row[i+j].id
			}
			id, ok := groups[key]
			if !ok {
				id = len(points)
				groups[key] = id
				for _, j := range key {
					points = append(points, b.points[j])
				}
			}
			for j := range key {
				row[i+j].id = id + j
			}
		}
	}
	qs := transferBarycentrics(e.faces, points)
	var nodes []cutNode
	if e.pack != nil {
		e.dense = make([]matrix.Vec3, len(qs))
	} else if e.kernel == nil {
		nodes = e.cutTree(lampSignals)
	}
	out := make([]chartref.Estimate, len(qs))
	limit := 128
	if len(e.faces) > 10000 {
		limit = 28
	}
	if e.paged {
		limit = 384
		if len(e.faces) > 10000 {
			limit = 128
		}
	}
	var wg sync.WaitGroup
	var counts [4]int
	var before, after [4]float64
	for k := range counts {
		wg.Go(func() {
			table := make([]cutWeight, len(nodes))
			weights := make([]float64, len(e.basis))
			for i := 4 * k; i < len(qs); i += 16 {
				clear(weights)
				for _, q := range qs[i : i+4] {
					p, n, lift := e.data(q)
					o := p.Add(lift)
					total := 0.
					start := make([]float64, len(weights))
					for j, target := range e.basis {
						if target.Face == q.Face {
							continue
						}
						d := e.positions[j].Subtract(o)
						if n.Dot(d) <= 0 || e.normals[j].Dot(d) >= 0 {
							continue
						}
						hit, ok := e.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 1.0001})
						if !ok || hit.Prim != target.Face {
							continue
						}
						w := panelFactor(e.poly[j], cacheWorld(o), cacheWorld(n))
						start[j] = w
						total += w
					}
					scale := .25 / max(1, total)
					for j, w := range start {
						weights[j] += w * scale
					}
					before[k] += scale * total
				}
				var rgb contactPoint
				var count int
				var a float64
				if e.pack != nil {
					var full contactPoint
					rgb, count, a, full = e.pack.fit(weights, lampSignals, limit)
					for j := range 4 {
						e.dense[i+j] = matrix.NewVec3(full[0], full[1], full[2])
					}
				} else if e.kernel != nil {
					rgb, count, a = e.kernel.fit(weights, lampSignals, limit)
				} else {
					rgb, count, a = panelCut(nodes, table, weights, limit, rep)
				}
				counts[k] += count
				after[k] += a
				for j := range 4 {
					out[i+j].RGB = matrix.NewVec3(rgb[0], rgb[1], rgb[2])
				}
			}
		})
	}
	wg.Wait()
	sum := func(v [4]float64) float64 { return v[0] + v[1] + v[2] + v[3] }
	t.Logf("full factors %d rows %d limit %d mass %g/%g", counts[0]+counts[1]+counts[2]+counts[3], len(qs)/4, limit, sum(after), sum(before))
	return out
}
