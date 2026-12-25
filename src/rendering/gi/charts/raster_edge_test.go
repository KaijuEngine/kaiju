// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
)

func TestRasterEdges(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("FP32 only")
	}
	tri := func(a, b, c matrix.Vec3) Placement {
		return Placement{Positions: []matrix.Vec3{a, b, c}, Indices: []uint32{0, 1, 2}}
	}
	f := tri(matrix.Vec3{0, 0, 0}, matrix.Vec3{0, 0, 1}, matrix.Vec3{1, 0, 0})
	wall := func(x, y matrix.Float) Placement {
		return tri(matrix.Vec3{x, y, -1}, matrix.Vec3{x, y, 2}, matrix.Vec3{x, y + 1, .5})
	}
	test := func(expect bool, parts ...Placement) RasterEdge {
		t.Helper()
		data := append([]Placement{f}, parts...)
		l, err := BuildCompact(data, 512, 256, 4)
		if err != nil {
			t.Fatal(err)
		}
		edges, err := RasterEdges(data, l)
		if err != nil {
			t.Fatal(err)
		}
		r := edges[0][0]
		if (r.Step != 0) != expect {
			t.Fatalf("edge %+v for %v", r, parts)
		}
		return r
	}
	r := test(true, wall(0, -.5))
	if r.Step != .00025 || r.Axis != 0 || r.Along != 2 || r.Bound != 0 || r.Low <= 0 || r.High >= .9995 || r.Low >= .5 || r.High <= .5 {
		t.Fatal(r)
	}
	test(false, wall(.000005, -.5))
	test(false, wall(.00045, .000009))
	test(false, wall(.000001, .000010))
	test(true, wall(.00045, .00003))
	test(true, tri(matrix.Vec3{0, 0, -1}, matrix.Vec3{0, 0, 2}, matrix.Vec3{-1, 0, 0}))
	test(false, tri(matrix.Vec3{0, 0, -1}, matrix.Vec3{0, 0, 2}, matrix.Vec3{.000005, 0, 0}))
	r = test(true, tri(matrix.Vec3{.0001, -.1, .48}, matrix.Vec3{.0001, -.1, .51}, matrix.Vec3{.0001, .1, .50}))
	if r.Low < .51 && r.High > .48 {
		t.Fatal("crosses trimmed contact", r)
	}
	// At 20 m the adaptive lift exceeds the fixed 10 micrometres.
	for i := range f.Positions {
		f.Positions[i][1] = 20
		f.Positions[i][0] += 4
	}
	test(false, wall(4.00025, 20.00002))
	test(false, wall(matrix.Float(math.Nextafter32(4, 5)), 19.5))
	test(true, wall(4, 19.5))
	f.Positions[2][1] += 1e-5
	test(false)
	if _, err := RasterEdges(nil, Layout{FaceChart: make([]uint32, 65536)}); err == nil {
		t.Fatal("unbounded output")
	}
}

// Use the primitive reported by the hardware probe even when the pixel
// centre would intersect a different face first. Reconstruct its plane
// intersection with the public camera and verify guarded lookup inside.
func TestRasterEdgesProjected(t *testing.T) {
	path := os.Getenv("KAIJU_GI_INTERVAL_PLACEMENTS")
	if path == "" || os.Getenv("KAIJU_GI_FLUX") != "6" || matrix.FloatBits != 32 {
		t.Skip("requires textured ring placements")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parts []Placement
	if err = json.Unmarshal(data, &parts); err != nil {
		t.Fatal(err)
	}
	l, err := BuildCompact(parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	edges, err := RasterEdges(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildSeparatedPieceAtlas(parts, l)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, row := range edges {
		for _, r := range row {
			if r.Step != 0 {
				n++
			}
		}
	}
	t.Logf("faces=%d supportedEdges=%d", len(geo), n)
	for _, p := range [][4]int{{241, 471, 682, 6}, {241, 630, 661, 6}, {214, 800, 59, 29}} {
		v := visibleTourView("textured", p[0])
		ray := v.ray(p[1], p[2])
		f := p[3]
		g := exteriorFace(geo[f])
		normal := g[1].Subtract(g[0]).Cross(g[2].Subtract(g[0]))
		pos := v.origin.Add(ray.Scale(g[0].Subtract(v.origin).Dot(normal) / ray.Dot(normal)))
		q := bandVec(pos)
		start := a.owner(uint32(f), q, nil)
		exact, rounded := 0, 0
		t.Logf("probe=%v projected=%.10g unshifted=%08x edges=%+v", p, pos, start, edges[f])
		for _, r := range edges[f] {
			if r.Step == 0 || q[r.Along] <= r.Low || q[r.Along] >= r.High {
				continue
			}
			if math.Abs(pos[r.Axis]-float64(r.Bound)) <= 32e-6 {
				exact++
			}
			if matrix.Abs(q[r.Axis]-r.Bound) > 32e-6 {
				continue
			}
			rounded++
			inner := q
			inner[r.Axis] = r.Bound + r.Step
			key := a.owner(uint32(f), inner, nil)
			t.Logf("delta=%.5f um rounded=%.5f um shifted=%.9g key=%08x", 1e6*(pos[r.Axis]-float64(r.Bound)), 1e6*(q[r.Axis]-r.Bound), inner, key)
			if key == cacheUnknown || a.Rects[key].W == 0 || a.Regions.Faces[key] != uint32(f) {
				t.Errorf("unguarded interior at %v", p)
			}
		}
		// Tick 214 is already addressed at the CPU centre. Its true
		// separation is 32.16 um but the rounded distance is 31.95 um.
		// Keep the raw comparison separate from the FP32 shader gate.
		if rounded != 1 || p[0] == 241 && (start != cacheUnknown || exact != 1) || p[0] == 214 && (start == cacheUnknown || exact != 0) {
			t.Errorf("probe %v start=%08x exact=%d rounded=%d", p, start, exact, rounded)
		}
	}
}
