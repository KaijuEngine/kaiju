//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math/bits"
	"os"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

type fanFrame struct {
	tick int
	lit  []byte // packet members with positive outgoing light
}

type fanEdges struct {
	list, blocks, rows int
}

type fanEnergy struct {
	positive, blocks95, rows95 int
}

var fanTicks = [...]int{12, 46, 136} // integration witness and both lamp extrema

// Keep complete packet membership, even between placements. A list for one
// packet visits every block that sees any member. A perfect dynamic skip
// oracle visits only blocks where a *lit* member has positive support.
func fanRoute(t *testing.T, name string, e *panelExchange) ([]fanFrame, [3][]float64) {
	n := (len(e.basis) + 7) / 8
	union, all := make([]byte, n), make([]byte, n)
	for j, id := range e.pack.ids {
		if j != id {
			t.Fatal("expected contiguous packet order")
		}
		all[j/8] |= 1 << (j % 8)
	}
	var route []fanFrame
	var energy [3][]float64
	for tick := 10; tick <= 372; tick++ {
		lamp, power := visibleLamp(name, tick)
		rgb := e.signals(t, lamp, nil)
		if len(rgb) != len(e.basis) {
			t.Fatal("signal count", len(rgb))
		}
		lit := make([]byte, n)
		k := slices.Index(fanTicks[:], tick)
		if k >= 0 {
			energy[k] = make([]float64, len(rgb))
		}
		for j, v := range rgb {
			if v == (matrix.Vec3{}) {
				continue
			}
			if power == 0 {
				t.Fatal("nonzero blackout", tick, j)
			}
			lit[j/8] |= 1 << (j % 8)
			union[j/8] |= 1 << (j % 8)
			if k >= 0 {
				energy[k][j] = .2126*float64(v[0]) + .7152*float64(v[1]) + .0722*float64(v[2])
			}
		}
		if power != 0 {
			route = append(route, fanFrame{tick, lit})
		}
	}
	return append(route, fanFrame{0, union}, fanFrame{-1, all}), energy
}

// Optimistic data-dependent pruning. Supply exact Y and weights for free.
// Count whole packets needed to retain 95% of Y without reweighting. This
// is conditional on these rows, groups, and loss rule.
func fanNeed95(y []float64) int {
	total := 0.
	for _, v := range y {
		total += v
	}
	if total == 0 {
		return 0
	}
	slices.Sort(y)
	sum := 0.
	for j := len(y) - 1; j >= 0; j-- {
		sum += y[j]
		if sum >= .95*total {
			return len(y) - j
		}
	}
	panic("invalid energy")
}

func measureFanBlock(e *panelExchange, block *maskBlock, route []fanFrame, energy [3][]float64) ([]fanEdges, [3]fanEnergy) {
	c := make([]fanEdges, len(route))
	n := len(route[0].lit)
	rows, seen := make([]byte, n), make([]byte, n)
	weight := make([]float64, len(e.basis))
	var costs [3]fanEnergy
	var rowY, blockY [3][]float64
	for k := range energy {
		rowY[k], blockY[k] = make([]float64, n), make([]float64, n)
	}
	for _, receiver := range block {
		clear(rows)
		for _, q := range receiver {
			p, n, lift := e.data(q)
			o := p.Add(lift)
			clear(weight)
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
				weight[j] = w
				total += w
			}
			scale := .25 / max(1, total)
			for j, w := range weight {
				if w <= 0 {
					continue
				}
				rows[j/8] |= 1 << (j % 8)
				for k := range energy {
					rowY[k][j/8] += scale * w * energy[k][j]
				}
			}
		}
		for j, m := range rows {
			if m == 0 {
				continue
			}
			seen[j] |= m
			for i, f := range route {
				if f.lit[j]&m != 0 {
					c[i].rows++
				}
			}
			for k := range energy {
				blockY[k][j] += rowY[k][j]
			}
		}
		for k := range energy {
			need := fanNeed95(rowY[k])
			if need > 0 {
				costs[k].positive++
			}
			costs[k].rows95 += need
			clear(rowY[k])
		}
	}
	for j, m := range seen {
		if m == 0 {
			continue
		}
		for i, f := range route {
			if f.lit[j] != 0 {
				c[i].list++
			}
			if f.lit[j]&m != 0 {
				c[i].blocks++
			}
		}
	}
	for k := range energy {
		costs[k].blocks95 = fanNeed95(blockY[k])
	}
	return c, costs
}

// TestPanelFanout prices explicit reverse packet lists. Report measured
// counts for the sampled blocks separately from extrapolations. Even a
// 16-bit block ID alone omits support, weights, list heads and accumulation.
func TestPanelFanout(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	t.Setenv("KAIJU_GI_PANEL_CUT", "packet")
	for _, name := range []string{"gallery", "nocturne"} {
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
			restart := 0
			for i, j := range e.pack.offsets[1:] {
				restart += (j - e.pack.offsets[i] + 7) / 8
			}
			order := maskBlockOrder(e, &a)
			count := len(order) / maskBlockSize
			const n = 24
			if count < n {
				t.Fatal("insufficient complete blocks")
			}
			var sample [n]maskBlock
			var fallback int
			for i := range sample {
				k := (2*i + 1) * count / (2 * n)
				for j, id := range order[k*maskBlockSize:][:maskBlockSize] {
					qs, m := maskFootprint(t, &a, geo, e, id)
					sample[i][j] = qs
					fallback += m
				}
			}
			scale := float64(count) / n
			t.Logf("rows=%d complete=%d remainder=%d sample=%dx%d strata=4 fallback=%d scale=%.4f donors=%d packets=%d restartPerPlacement=%d", len(order), count, len(order)%maskBlockSize, n, maskBlockSize, fallback, scale, len(e.basis), (len(e.basis)+7)/8, restart)
			route, energy := fanRoute(t, name, e)
			var measured [n][]fanEdges
			var costs [n][3]fanEnergy
			var wg sync.WaitGroup
			for worker := range 4 {
				wg.Go(func() {
					for i := worker; i < n; i += 4 {
						measured[i], costs[i] = measureFanBlock(e, &sample[i], route, energy)
					}
				})
			}
			wg.Wait()
			active := len(route) - 2
			t.Logf("powered=%d blackout=%d", active, 363-active)
			var stats [5][]int
			peak := 0
			for i, f := range route {
				var v [5]int
				for _, m := range f.lit {
					v[0] += bits.OnesCount8(m)
					if m != 0 {
						v[1]++
					}
				}
				for _, block := range measured {
					v[2] += block[i].list
					v[3] += block[i].blocks
					v[4] += block[i].rows
				}
				if v[2] < v[3] || v[3] > v[4] {
					t.Fatal("invalid edge counts", v)
				}
				if i < active {
					for k, x := range v {
						stats[k] = append(stats[k], x)
					}
					if v[3] > stats[3][peak] {
						peak = i
					}
				} else {
					t.Logf("%s donors=%d packets=%d sample(list/blocks/rows)=%d/%d/%d projected block IDs=%.3f MB", []string{"tour union", "all geometry"}[i-active], v[0], v[1], v[2], v[3], v[4], 2*scale*float64(v[3])/1e6)
				}
			}
			t.Logf("peak block tick=%d projected blocks per lit packet=%.1f", route[peak].tick, scale*float64(stats[3][peak])/float64(stats[1][peak]))
			for i, label := range []string{"lit donors", "lit packets", "sample visited blocks", "sample contributing blocks", "sample contributing rows"} {
				s := stats[i]
				slices.Sort(s)
				sum := 0
				for _, v := range s {
					sum += v
				}
				avg := float64(sum) / float64(active)
				t.Logf("%s mean=%.1f p95=%d max=%d", label, avg, s[(95*active-1)/100], s[active-1])
				if i >= 2 {
					t.Logf("projected mean=%.0f max=%.0f", avg*scale, float64(s[active-1])*scale)
				}
			}
			for k, tick := range fanTicks {
				var c fanEnergy
				for _, v := range costs {
					c.positive += v[k].positive
					c.blocks95 += v[k].blocks95
					c.rows95 += v[k].rows95
				}
				t.Logf("tick=%d sample positive rows=%d need95 block/row=%d/%d projected 2B block IDs=%.3f MB 4B row records=%.3f MB", tick, c.positive, c.blocks95, c.rows95, scale*float64(c.blocks95)*2/1e6, scale*float64(c.rows95)*4/1e6)
			}
		})
	}
}
