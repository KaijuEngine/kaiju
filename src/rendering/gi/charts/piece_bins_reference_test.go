//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"kaijuengine.com/matrix"
	"math"
	"os"
	"testing"
)

func TestPieceBinParity(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public chart exports")
	}
	for _, scene := range []string{"nocturne", "gallery", "textured"} {
		parts := visibleParts(t, dir, scene)
		l, err := BuildCompact(parts, 512, 256, 4)
		if err != nil {
			t.Fatal(err)
		}
		a, err := BuildExposedPieceAtlas(parts, l)
		if err != nil {
			t.Fatal(err)
		}
		const limit = 3 << 20
		n, err := a.PackBins(nil, limit)
		if err != nil {
			t.Fatal(err)
		}
		words := make([]uint32, n)
		if count, err := a.PackBins(words, limit); err != nil || count != n {
			t.Fatal(count, n, err)
		}
		if _, err := a.PackBins(words[:n-1], limit); err == nil {
			t.Fatal("accepted short buffer")
		}
		var checked, clear, cuts, unknown int
		r := newVisibleRaster(t, parts, l)
		for _, tick := range visibleTourSparse {
			r.project(t, visibleTourView(scene, tick))
			for at, h := range r.owner {
				if h == 0 {
					continue
				}
				x := r.view.origin.Add(r.view.ray(at%visibleWidth, at/visibleWidth).Scale(r.depth[at]))
				p := matrix.NewVec3(x[0], x[1], x[2])
				face := int(h - 1)
				axis := a.Axes[face]
				d := p.Subtract(axis.Origin)
				u, v := d.Dot(axis.U), d.Dot(axis.V)
				i := 12 * face
				bins := i + int(words[i+7]&^cacheBranch)
				base := i + int(words[i+11])
				w, height := int(words[bins]&65535), int(words[bins]>>16)
				k := words[bins+1+min(w-1, max(0, int(u*2)))+w*min(height-1, max(0, int(v*2)))]
				if k&cacheBranch == 0 || k == cacheUnknown {
					clear++
				}
				for j := 0; k != cacheUnknown && k&cacheBranch != 0; j++ {
					if j >= 16 {
						t.Fatal("depth")
					}
					cuts++
					b := words[base+int(k&^cacheBranch):]
					if u*matrix.Float(math.Float32frombits(b[0]))+v*matrix.Float(math.Float32frombits(b[1]))+matrix.Float(math.Float32frombits(b[2])) < 0 {
						k = b[3]
					} else {
						k = b[4]
					}
				}
				var got, want PieceRect
				if k == cacheUnknown {
					unknown++
				} else if k&binPoint != 0 {
					got = PieceRect{X: int(k & 65535), Y: int((k >> 16) & 16383), W: 1, H: 1}
				} else {
					b := words[base+int(k)*3:]
					got = PieceRect{int(b[0] & 65535), int(b[0] >> 16), int(b[1] & 65535), int(b[1] >> 16), int(int16(b[2])), int(int16(b[2] >> 16))}
				}
				key := a.owner(uint32(face), p, nil)
				if key != cacheUnknown {
					want = a.Rects[key]
					if want.W == 1 && want.H == 1 {
						want.U = 0
						want.V = 0
					}
				}
				if got != want {
					t.Fatal(scene, tick, at, face, got, want)
				}
				checked++
			}
		}
		t.Logf("%s bytes=%d pixels=%d direct=%d cuts=%d unknown=%d", scene, 4*n, checked, clear, cuts, unknown)
	}
}
