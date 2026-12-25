//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"crypto/sha256"
	"encoding/binary"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
)

func TestPieceAtlasReference(t *testing.T) {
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
			a, err := BuildPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			basis, err := BuildPieceDonors(parts, l, 65535)
			if err != nil {
				t.Fatal(err)
			}
			hash := sha256.New()
			for _, v := range []any{basis, a.Queries, a.Taps} {
				if err := binary.Write(hash, binary.LittleEndian, v); err != nil {
					t.Fatal(err)
				}
			}
			t.Logf("basis, receiver and tap SHA256 %x", hash.Sum(nil))
			geo, err := contactGeometry(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			if len(a.Regions.Roots) != len(geo) || len(a.Rects) != len(a.Regions.Faces) || len(a.Queries) != len(a.Taps) {
				t.Fatal("inconsistent atlas dimensions")
			}
			b := pieceField{a.Regions, a.Axes, geo, t}
			for i, f := range geo {
				fa := newPrimitiveAddress(f)
				if a.Axes[i] != (CacheAxes{fa.o, fa.u.Scale(4), fa.v.Scale(4), fa.cols, fa.rows}) {
					t.Fatal("basis", i)
				}
			}
			grid := make([]int, a.Width*a.Height)
			var area, taps int
			for k, r := range a.Rects {
				if r.X < 0 || r.Y < 0 || r.W < 1 || r.H < 1 || r.X+r.W > a.Width || r.Y+r.H > a.Height {
					t.Fatal("bounds", k, r)
				}
				area += r.W * r.H
				_, p, key := b.region(chartref.Query{Face: int(a.Regions.Faces[k]), Position: a.Regions.Anchors[k]})
				if key != uint32(k) {
					t.Fatal("leaf", k, key)
				}
				for y := range r.H {
					for x := range r.W {
						at := (r.Y+y)*a.Width + r.X + x
						if grid[at] != 0 {
							t.Fatal("overlap", at)
						}
						grid[at] = -1
						if r.W*r.H == 1 || pieceLatticeOverlap(&p, float64(r.U+x), float64(r.V+y)) {
							grid[at] = k + 1
							taps++
						}
					}
				}
			}
			t.Logf("%dx%d area=%d taps=%d donors=%d faces=%d nodes=%d leaves=%d fallback=%d unrepresented=%d depth=%d", a.Width, a.Height, area, len(a.Queries), len(basis), len(geo), len(a.Regions.Nodes)/5, len(a.Rects), a.Fallback, a.Unrepresented, a.DepthExhausted)
			if taps != len(a.Queries)+a.Unrepresented || len(basis) == 0 || len(basis) > 65535 {
				t.Fatal("capacity or lost taps", taps)
			}
			for i, q := range a.Queries {
				k := grid[a.Taps[i]] - 1
				if k < 0 || q.Face != a.Regions.Faces[k] || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
					t.Fatal("invalid tap", i, q)
				}
				grid[a.Taps[i]] = -1
				f := geo[q.Face].p
				pos := f[0].Add(f[1].Subtract(f[0]).Scale(q.U)).Add(f[2].Subtract(f[0]).Scale(q.V))
				if _, _, key := b.region(chartref.Query{Face: int(q.Face), Position: pos}); key != uint32(k) {
					t.Fatal("escaped piece", i, key, k)
				}
			}
		})
	}
}
