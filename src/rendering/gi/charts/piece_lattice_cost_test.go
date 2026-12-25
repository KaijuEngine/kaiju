//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
)

// Enumerate every integer tap with nonzero bilinear weight somewhere on
// the continuous convex piece. A boundary-only touch has zero weight.
// Clip in the exact order used by pieceField.samples. A nonempty sliver
// that cannot hold its own guarded FP32 sample still consumes an address
// but aliases the piece anchor. Unknown leaves receive no allocation.
func TestPieceLatticeCost(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	t.Setenv("KAIJU_GI_SPATIAL_PIECES", "1")
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			b := newPieceField(t, parts, l)
			r := &b.r
			points := map[chartref.Query]uint32{}
			lattice := map[[3]int]bool{}
			var small, large, rect, rows, slots, fallback, escaped, cross, holes int
			var maxW, maxH, maxSlots, maxPoints, maxRect, maxFace int
			minOrigin, maxOrigin := 0, 0
			perFace := make([]int, len(r.Roots))
			check := make([]chartref.Query, len(r.Faces))
			for k, id := range r.Faces {
				q := chartref.Query{Face: int(id), Position: r.Anchors[k]}
				check[k] = q
				f, p, key := b.region(q)
				if key != uint32(k) || p.n < 3 {
					t.Fatal("anchor did not recover its piece", k, key)
				}
				add := func(x matrix.Vec3) {
					tap := chartref.Query{Face: int(id), Position: x}
					if prev, found := points[tap]; found {
						if prev != key {
							cross++
						}
						return
					}
					_, _, owner := b.region(tap)
					if owner != key {
						escaped++
					}
					points[tap] = key
					perFace[id]++
					maxFace = max(maxFace, perFace[id])
				}
				lo, hi := p.points[0], p.points[0]
				var span float64
				for j, x := range p.points[:p.n] {
					for i := range 2 {
						lo[i] = min(lo[i], x[i])
						hi[i] = max(hi[i], x[i])
					}
					for _, y := range p.points[:j] {
						d := x.Subtract(y)
						span = max(span, matrix.Vec2Dot(d, d))
					}
				}
				// Match UV units and the inclusive threshold in the
				// lighting screen, not world-space diameter rounded to cm.
				if span <= 1 {
					small++
					add(q.Position)
					continue
				}
				large++
				x0, x1 := int(math.Floor(lo[0])), int(math.Ceil(hi[0]))
				y0, y1 := int(math.Floor(lo[1])), int(math.Ceil(hi[1]))
				width, height := x1-x0+1, y1-y0+1
				minOrigin, maxOrigin = min(minOrigin, x0, y0), max(maxOrigin, x0, y0)
				maxW, maxH = max(maxW, width), max(maxH, height)
				rect += width * height
				maxRect = max(maxRect, width*height)
				rows += height
				first, before := slots, len(points)
				for y := y0; y <= y1; y++ {
					last := x0 - 1
					for x := x0; x <= x1; x++ {
						// The rectangle axes were tested by the floor/ceil
						// bounds. Test all remaining separating axes.
						if !pieceLatticeOverlap(&p, float64(x), float64(y)) {
							continue
						}
						if last >= x0 {
							holes += x - last - 1
						}
						last = x
						slots++
						lattice[[3]int{int(id), x, y}] = true
						h := p.clip(cacheLine{1, 0, -float32(x - 1)}, false)
						h = h.clip(cacheLine{1, 0, -float32(x + 1)}, true)
						h = h.clip(cacheLine{0, 1, -float32(y - 1)}, false)
						h = h.clip(cacheLine{0, 1, -float32(y + 1)}, true)
						point, ok := matrix.Vec3{}, false
						if h.n >= 3 {
							point, ok = f.anchor(&h, cacheUV{float64(x), float64(y)})
						}
						if !ok {
							fallback++
							point = q.Position
						}
						add(point)
					}
					if last < x0 {
						t.Fatal("empty interior row", k, y)
					}
				}
				maxSlots = max(maxSlots, slots-first)
				maxPoints = max(maxPoints, len(points)-before)
			}
			// Small leaf keys address a value directly. Large keys address
			// a uint32 start plus two biased origins and two dimensions.
			// A clipped row adds local x/count and a 16-bit relative start.
			// Each additional stream (row table or remap) needs its own
			// 32-bit start per lattice. All remap entries count as support.
			header := 8
			if minOrigin < -1 || maxOrigin > 254 || maxW > 255 || maxH > 255 {
				header = 12
			}
			rowBytes := 4
			if maxSlots > 65535 || maxW > 255 {
				rowBytes = 8
			}
			remap := 1
			if maxPoints > 256 {
				remap = 2
			}
			if maxPoints > 65536 {
				remap = 4
			}
			base := 4*(len(r.Roots)+len(r.Nodes)) + 32*len(r.Roots)
			dense := base + header*large
			sparse := dense + 4*large + rowBytes*rows
			dedup := sparse + 4*large + remap*slots
			t.Logf("faces %d nodes %d constant %d lattice pieces %d. Large bounding rectangles %d cells, rows %d, active slots %d, row holes %d. Shared face-coordinate excess %d",
				len(r.Roots), len(r.Nodes)/5, small, large, rect, rows, slots, holes, slots-len(lattice))
			t.Logf("slots including constants %d, fallback calls %d, repeated physical samples %d, distinct face/FP32 samples %d, escaped %d, cross-piece aliases %d",
				slots+small, fallback, slots+small-len(points), len(points), escaped, cross)
			t.Logf("piece maxima width %d height %d area %d active slots %d distinct %d, origin range [%d,%d], max samples per face %d",
				maxW, maxH, maxRect, maxSlots, maxPoints, minOrigin, maxOrigin, maxFace)
			t.Logf("support/publication logical B (one RGBA16F copy). Root/node/axes %d, headers %d, clipped row metadata incl offsets %d, local remap incl offsets %d. Dense %d/%d, clipped %d/%d, deduplicated %d/%d. Separate 16 B query stream %d",
				base, header*large, sparse-dense, dedup-sparse, dense, 8*(small+rect), sparse, 8*(small+slots), dedup, 8*len(points), 16*len(points))
			if escaped+cross+holes != 0 {
				t.Fatal("invalid lattice ownership or layout")
			}
			// Cross-check the exhaustive inventory against the actual
			// quality reader at every anchor. These probes do not define
			// the lattice's extent.
			batch := b.samples(check)
			if batch.stranded != 0 {
				t.Fatal("anchor stranded", batch.stranded)
			}
			for _, tap := range batch.points {
				if _, ok := points[tap]; !ok {
					t.Fatal("quality tap absent", tap)
				}
			}
			t.Logf("verified %d quality-reader anchor taps", len(batch.points))
		})
	}
}

func pieceLatticeOverlap(p *cachePoly, x, y float64) bool {
	a := p.points[p.n-1]
	for _, b := range p.points[:p.n] {
		e := b.Subtract(a)
		if e != (cacheUV{}) && e[0]*(y-a[1])-e[1]*(x-a[0])+math.Abs(e[0])+math.Abs(e[1]) <= 0 {
			return false
		}
		a = b
	}
	return true
}
