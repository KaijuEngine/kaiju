//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Exercise every published address. Replay the independent CPU implementation
// at fixed intervals and whenever quantization collapses any two children.
func TestPacketFootprintReference(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chart exports")
	}
	for _, name := range []string{"nocturne", "gallery", "textured"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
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
			faces, _ := visibleDonors(t, dir, name, parts)
			e := panelExchange{faces: faces}
			for _, id := range []int{-1, len(a.Taps)} {
				if _, err := a.packetSamples(geo, id); err == nil {
					t.Fatal("accepted invalid row", id)
				}
			}
			var matched, collapsed, anchors, zero int
			for id, q := range a.Queries {
				got, err := a.packetSamples(geo, id)
				if err != nil {
					t.Fatal(id, q, err)
				}
				point, _, _ := e.data(q)
				key := a.owner(q.Face, point, nil)
				repeat := false
				for i, x := range got {
					p, _, _ := e.data(x)
					if x.Face != q.Face || !(x.U >= 0 && x.V >= 0 && x.U+x.V <= 1) || a.owner(x.Face, p, nil) != key {
						t.Fatal("escaped piece", id, key, x)
					}
					for _, v := range got[:i] {
						repeat = repeat || x == v
					}
				}
				if repeat {
					collapsed++
				}
				if !repeat && id%37 != 0 && id != len(a.Taps)-1 {
					continue
				}
				if got == ([4]incident.SurfaceQuery{q, q, q, q}) {
					// The reference refuses a mathematically empty footprint.
					// Check that special case independently in world space.
					f, err := makeCacheFrame(a.Axes[q.Face], geo[q.Face])
					if err != nil {
						t.Fatal(err)
					}
					p := f.triangle
					a.owner(q.Face, point, &p)
					r := a.Rects[key]
					at := int(a.Taps[id])
					u, v := float32(at%a.Width-r.X+r.U), float32(at/a.Width-r.Y+r.V)
					if r.W*r.H > 1 {
						for _, d := range []float32{1, .5} {
							h := p.clip(cacheLine{1, 0, d - u}, false)
							h = h.clip(cacheLine{1, 0, -u - d}, true)
							h = h.clip(cacheLine{0, 1, d - v}, false)
							h = h.clip(cacheLine{0, 1, -v - d}, true)
							if d == 1 || h.n >= 3 {
								p = h
							}
						}
					}
					poly := make(exteriorPolygon, p.n)
					for i, uv := range p.points[:p.n] {
						poly[i] = f.o.Add(f.u.Scale(uv[0])).Add(f.v.Scale(uv[1]))
					}
					if _, area := panelCentroid(poly); area == 0 {
						zero++
						continue
					}
				}
				want, fallback := maskFootprint(t, &a, geo, &e, id)
				if got != want {
					t.Fatal("receiver stratum mismatch", id, got, want)
				}
				matched++
				anchors += fallback
			}
			t.Logf("rows=%d samples=%d exact reference matches=%d collapsed rows=%d zero-area rows=%d anchor fallbacks in replay=%d", len(a.Queries), 4*len(a.Queries), matched, collapsed, zero, anchors)
			if matched == 0 || anchors == 0 {
				t.Fatal("missing difficult samples")
			}
		})
	}
}
