// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math/bits"
	"testing"
)

type supportMask [4]uint64

func maskDemand(t *testing.T, parts []Placement, l Layout, cuts map[Cell][]Cut) {
	const eps = 1.0 / 16384 // two FP32 intervals at the far edge of this atlas
	var cells [2]map[Cell]supportMask
	var pixels [2]int
	visitor := func(view int) func(demandHit) {
		cells[view] = map[Cell]supportMask{}
		return func(h demandHit) {
			pixels[view]++
			if len(cuts[h.Cell]) == 0 {
				return
			}
			m := cells[view][h.Cell]
			offset := min(15, int(h.Local[0]*16)) + 16*min(15, int(h.Local[1]*16))
			m[offset>>6] |= 1 << (offset & 63)
			cells[view][h.Cell] = m
		}
	}
	nocturneDemand(t, parts, l, visitor(0), visitor(1))
	for view, table := range cells {
		for _, res := range []int{8, 16} {
			regions, overflow, mixed, active, unavailable := 0, 0, 0, 0, 0
			for cell, m := range table {
				var occupied supportMask
				for row, word := range m {
					for word != 0 {
						bit := bits.TrailingZeros64(word) + 64*row
						word &= word - 1
						loc := (bit%16)*res/16 + ((bit/16)*res/16)*res
						occupied[loc>>6] |= 1 << (loc & 63)
					}
				}
				for row, word := range occupied {
					for word != 0 {
						idx := bits.TrailingZeros64(word) + 64*row
						word &= word - 1
						active++
						x, y := idx%res, idx/res
						u0, v0 := max(0, float64(x)/float64(res)-eps), max(0, float64(y)/float64(res)-eps)
						u1, v1 := min(1, float64(x+1)/float64(res)+eps), min(1, float64(y+1)/float64(res)+eps)
						quad := patch{{u0, v0}, {u1, v0}, {u1, v1}, {u0, v1}}
						regionsHere := []patch{quad}
						planes := 0
						for _, c := range cuts[cell] {
							if !separatesSamples(quad, c) {
								continue
							}
							planes++
							if planes > 3 {
								break
							}
							n := patchPoint{float64(c.B[1]) - float64(c.A[1]), float64(c.A[0]) - float64(c.B[0])}
							d := n[0]*float64(c.A[0]) + n[1]*float64(c.A[1])
							var next []patch
							for _, p := range regionsHere {
								if a := p.clip(n, d); a.area() > 0 {
									next = append(next, a)
								}
								if b := p.clip(n.Scale(-1), -d); b.area() > 0 {
									next = append(next, b)
								}
							}
							regionsHere = next
						}
						if planes > 3 {
							overflow++
							continue
						}
						if planes > 0 {
							mixed++
						}
						regions += len(regionsHere)
						// A rectangular four-corner patch cannot share values across a
						// separating chord. Count those needing an independent tap proof.
						if len(regionsHere) > 1 {
							unavailable += len(regionsHere)
						}
					}
				}
			}
			t.Logf("mask overdraw=%v %dx%d %d input hits, %d cut cells, %d mask bytes, %d occupied bins, %d resolved regions, %d mixed bins, %d regions need new taps, %d overflow bins", view == 1, res, res, pixels[view], len(table), len(cuts)*res*res/8, active, regions, mixed, unavailable, overflow)
		}
	}
}
