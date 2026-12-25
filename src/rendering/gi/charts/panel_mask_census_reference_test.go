//go:build gireference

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
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/tinybvh"
)

const maskBlockSize = 16

// Partition all actual taps, including repeated limiting values at different
// texels. Split the longest world or normal axis, with unit normal differences
// counting as 2 m. All blocks except the last contain exactly 16 receivers.
func maskBlockOrder(e *panelExchange, a *PieceAtlas) []int {
	coord := make([][6]matrix.Float, len(a.Queries))
	order := make([]int, len(coord))
	for i, q := range a.Queries {
		p, n, _ := e.data(q)
		coord[i] = [6]matrix.Float{p[0], p[1], p[2], 2 * n[0], 2 * n[1], 2 * n[2]}
		order[i] = i
	}
	var split func([]int)
	split = func(ids []int) {
		if len(ids) <= maskBlockSize {
			return
		}
		lo, hi := coord[ids[0]], coord[ids[0]]
		for _, id := range ids[1:] {
			for j, x := range coord[id] {
				lo[j], hi[j] = min(lo[j], x), max(hi[j], x)
			}
		}
		axis := 0
		for i := range lo {
			if hi[i]-lo[i] > hi[axis]-lo[axis] {
				axis = i
			}
		}
		slices.SortFunc(ids, func(i, j int) int {
			return cmp.Or(cmp.Compare(coord[i][axis], coord[j][axis]), cmp.Compare(a.Taps[i], a.Taps[j]))
		})
		k := ((len(ids) + maskBlockSize - 1) / maskBlockSize / 2) * maskBlockSize
		split(ids[:k])
		split(ids[k:])
	}
	split(order)
	return order
}

type maskBlock [maskBlockSize][4]firsthit.Query

// Match TestPieceLight's four equal-area strata for the actual atlas
// location. A texel beyond the polygon uses its supported filter footprint.
func maskFootprint(t *testing.T, a *PieceAtlas, geo []contactFace, e *panelExchange, id int) (out [4]firsthit.Query, fallback int) {
	q := a.Queries[id]
	point, _, _ := e.data(q)
	f := geo[q.Face]
	frame, err := makeCacheFrame(a.Axes[q.Face], f)
	if err != nil {
		t.Fatal(err)
	}
	p := frame.triangle
	key := a.owner(q.Face, point, &p)
	if key == cacheUnknown || p.n < 3 {
		t.Fatal("unknown receiver", id)
	}
	r := a.Rects[key]
	at := int(a.Taps[id])
	x, y := at%a.Width-r.X, at/a.Width-r.Y
	if x < 0 || y < 0 || x >= r.W || y >= r.H {
		t.Fatal("tap not in rectangle", id, key)
	}
	if r.W*r.H > 1 {
		u, v := float32(x+r.U), float32(y+r.V)
		clip := func(g cachePoly, d float32) cachePoly {
			g = g.clip(cacheLine{1, 0, -(u - d)}, false)
			g = g.clip(cacheLine{1, 0, -(u + d)}, true)
			g = g.clip(cacheLine{0, 1, -(v - d)}, false)
			return g.clip(cacheLine{0, 1, -(v + d)}, true)
		}
		p = clip(p, 1)
		if h := clip(p, .5); h.n >= 3 {
			p = h
		}
	}
	poly := make(exteriorPolygon, p.n)
	for i, uv := range p.points[:p.n] {
		poly[i] = frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
	}
	if _, area := panelCentroid(poly); !(area > 0) {
		t.Fatal("empty receiver footprint", id, key)
	}
	l, h := bisectPanel(t, poly)
	for i, side := range []exteriorPolygon{l, h} {
		left, right := bisectPanel(t, side)
		for j, sub := range []exteriorPolygon{left, right} {
			c, area := panelCentroid(sub)
			p := matrix.NewVec3(c[0], c[1], c[2])
			v, ok := a.query(int(key), f, p)
			if area == 0 || !ok || a.owner(q.Face, p, nil) != key {
				fallback++
				v, ok = a.query(int(key), f, a.Regions.Anchors[key])
				if !ok {
					t.Fatal("invalid fallback", id, key)
				}
			}
			out[2*i+j] = v
		}
	}
	return
}

type donorMask struct {
	mask   uint16
	donors int
	mass   float64
}

// Conditional upper bounds for a representation that retains or omits whole
// support masks. Every retained group gets the exact projected weight at
// every supported row for free, even if one shared scalar cannot do this.
// A fractional final group is granted for the variable-size layouts.
func maskFractional(groups []donorMask, cost func(donorMask) int) [2]float64 {
	slices.SortFunc(groups, func(a, b donorMask) int {
		return cmp.Or(cmp.Compare(b.mass*float64(cost(a)), a.mass*float64(cost(b))), cmp.Compare(a.mask, b.mask))
	})
	var out [2]float64
	for k, budget := range [2]int{345, 1932} {
		for _, g := range groups {
			n := cost(g)
			if n > budget {
				out[k] += g.mass * float64(budget) / float64(n)
				break
			}
			out[k] += g.mass
			budget -= n
		}
	}
	return out
}

type maskCensus struct {
	groups, donors, factors, need95 int
	full, total                     float64
	bare, shared, rows, terms       [2]float64
	lost                            [2]int
}

func measureMaskBlock(e *panelExchange, block *maskBlock) (c maskCensus) {
	// All taps in a block see the same 65535-or-fewer real donor panels.
	// Build the exact support mask of each donor across the receiver rows.
	byDonor := make([]donorMask, len(e.basis))
	weights := make([]float64, len(e.basis))
	for i, receiver := range block {
		for _, q := range receiver {
			p, n, lift := e.data(q)
			o := p.Add(lift)
			clear(weights)
			total := 0.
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
				weights[j] = w
				total += w
			}
			scale := .25 / max(1, total)
			for j, w := range weights {
				if w > 0 {
					byDonor[j].mask |= 1 << i
					byDonor[j].mass += w * scale
				}
			}
		}
	}
	var support uint16
	ids := map[uint16]int{}
	var groups []donorMask
	for _, d := range byDonor {
		if d.mask == 0 {
			continue
		}
		j, ok := ids[d.mask]
		if !ok {
			j = len(groups)
			ids[d.mask] = j
			groups = append(groups, donorMask{mask: d.mask})
			c.factors += bits.OnesCount16(d.mask)
		}
		support |= d.mask
		groups[j].donors++
		groups[j].mass += d.mass
		c.donors++
		c.total += d.mass
		if d.mask == 0xffff {
			c.full += d.mass
		}
	}
	c.groups = len(groups)
	slices.SortFunc(groups, func(a, b donorMask) int {
		return cmp.Or(cmp.Compare(b.mass, a.mass), cmp.Compare(a.mask, b.mask))
	})
	mass := 0.
	for _, g := range groups {
		if mass >= .95*c.total {
			break
		}
		c.need95++
		mass += g.mass
	}
	for k, budget := range [2]int{345, 1932} {
		var kept uint16
		for i, g := range groups {
			if 2*(i+1) <= budget {
				c.bare[k] += g.mass
			}
			// Mask, shared sum index and positive coefficient, 16 bits each.
			if 6*(i+1) <= budget {
				c.shared[k] += g.mass
				kept |= g.mask
			}
		}
		c.lost[k] = bits.OnesCount16(support &^ kept)
	}
	// Grant one 16-bit pointer per group. Charge 16 bits per supported
	// row, then also 16 bits per donor index and 16 bits per donor weight.
	rowBytes := func(g donorMask) int { return 4 + 2*bits.OnesCount16(g.mask) }
	c.rows = maskFractional(groups, rowBytes)
	c.terms = maskFractional(groups, func(g donorMask) int { return rowBytes(g) + 4*g.donors })
	return
}

// TestPanelMaskCensus uses fixed strata in geometric block order. Selection
// is independent of lights, visibility, materials, and the public probes.
// A mass census is not an energy or time measurement.
func TestPanelMaskCensus(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			a, err := BuildExposedPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			geo, err := contactGeometry(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			e := newPanelExchange(t, parts, l, faces, donors)
			order := maskBlockOrder(e, &a)
			count := len(order) / maskBlockSize
			const n = 24
			if count < n {
				t.Fatal("insufficient complete blocks")
			}
			var sample [n]maskBlock
			var measured [n]maskCensus
			var indices [n]int
			var fallback int
			var diam float64
			for i := range sample {
				k := (2*i + 1) * count / (2 * n)
				indices[i] = k
				ids := order[k*maskBlockSize:][:maskBlockSize]
				var span matrix.Float
				for j, id := range ids {
					qs, m := maskFootprint(t, &a, geo, e, id)
					sample[i][j] = qs
					fallback += m
					p, _, _ := e.data(a.Queries[id])
					for _, other := range ids[:j] {
						q, _, _ := e.data(a.Queries[other])
						span = max(span, p.Subtract(q).Length())
					}
				}
				diam += float64(span)
			}
			t.Logf("taps=%d complete blocks=%d remainder=%d sampled=%d rows=%d strata=4 fallback=%d parent panels=%d mean block diameter=%.4f m",
				len(order), count, len(order)%maskBlockSize, n, n*maskBlockSize, fallback, len(e.basis), diam/n)
			var wg sync.WaitGroup
			for worker := range 4 {
				wg.Go(func() {
					for i := worker; i < n; i += 4 {
						measured[i] = measureMaskBlock(e, &sample[i])
					}
				})
			}
			wg.Wait()
			var sum maskCensus
			for i, c := range measured {
				if !(c.total >= 0 && c.total <= maskBlockSize+1e-8) {
					t.Fatal("invalid projected mass", i, c.total)
				}
				t.Logf("block=%d masks=%d donors=%d supported pairs=%d masks95=%d mass=%.6f full=%.6f shared=%.6f/%.6f",
					indices[i], c.groups, c.donors, c.factors, c.need95, c.total, c.full, c.shared[0], c.shared[1])
				sum.groups += c.groups
				sum.donors += c.donors
				sum.factors += c.factors
				sum.need95 += c.need95
				sum.total += c.total
				sum.full += c.full
				for k := range c.shared {
					sum.bare[k] += c.bare[k]
					sum.shared[k] += c.shared[k]
					sum.rows[k] += c.rows[k]
					sum.terms[k] += c.terms[k]
					sum.lost[k] += c.lost[k]
				}
			}
			if !(sum.total > 0) || math.IsInf(sum.total, 0) {
				t.Fatal("empty census")
			}
			mean := func(i int) float64 { return float64(i) / n }
			t.Logf("per block mean masks=%.2f donors=%.2f masks95=%.2f full-mask mass=%.3f%%. Bytes for all: masksOnly=%.1f shared6=%.1f mask+index+rowCoefficients=%.1f donorID+weight extra=%.1f",
				mean(sum.groups), mean(sum.donors), mean(sum.need95), 100*sum.full/sum.total, mean(2*sum.groups), mean(6*sum.groups), mean(4*sum.groups+2*sum.factors), mean(4*sum.donors))
			for k, budget := range [2]int{345, 1932} {
				pct := func(x float64) float64 { return 100 * x / sum.total }
				t.Logf("%d B/block mass kept: mask-only %.3f%% shared6 %.3f%% newly empty rows %d rowCoefficients optimistic %.3f%% withTerms optimistic %.3f%%",
					budget, pct(sum.bare[k]), pct(sum.shared[k]), sum.lost[k], pct(sum.rows[k]), pct(sum.terms[k]))
			}
		})
	}
}
