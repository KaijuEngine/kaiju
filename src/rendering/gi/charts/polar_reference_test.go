//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
)

func TestPolarRecords(t *testing.T) {
	if os.Getenv("KAIJU_GI_TEXTURED_INTERVAL") == "" {
		t.Skip("requires textured fixture")
	}
	x := newTexturedIntervalFixture(t)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildProjectedPieceAtlas(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	before := make([]uint32, a.BandWords())
	if len(a.bands) == 0 || a.PackBands(before) != nil {
		t.Fatal("missing contact band control")
	}
	a.MatchRing()
	geo, err := contactGeometry(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	edges := polarEdges(geo)
	var counts [8]int
	for k, r := range a.Rects {
		if r.W < 2 || r.H < 2 {
			continue
		}
		id := a.Regions.Faces[k]
		f := geo[id]
		axis := a.Axes[id]
		n := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
		frame, _ := makeCacheFrame(axis, f)
		poly := frame.triangle
		if a.owner(id, a.Regions.Anchors[k], &poly) != uint32(k) || poly.n < 3 {
			continue
		}
		for _, edge := range edges {
			if n.Dot(edge.axis) <= 0 || n.Cross(edge.axis).LengthSquared() > 1e-12 {
				continue
			}
			d := edge.foot.Subtract(axis.Origin)
			if matrix.Abs(d.Dot(n)) > 1e-6 {
				continue
			}
			o := cacheUV{float64(d.Dot(axis.U)), float64(d.Dot(axis.V))}
			closest, _, ok := closestSupport(&poly, o)
			if !ok {
				continue
			}
			v := closest.Subtract(o)
			dist := math.Sqrt(matrix.Vec2Dot(v, v)) * .25
			for i, bound := range [...]float64{.00001, .00005, .00025, .0005, .002, .01, .03, .125} {
				if dist < bound {
					counts[i]++
				}
			}
			if id == 115 && dist < .15 {
				t.Logf("p=key%d edge=%v uv=%v closest=%v dist=%.7g", k, edge.foot, o, closest, dist)
			}
		}
	}
	t.Logf("p=edges=%d counts=%v", len(edges), counts)
	if err = a.PreparePolarFans(x.parts, l, 48000); err != nil {
		t.Fatalf("sites=%d words=%d %v", len(a.Taps), len(a.fans), err)
	}
	after := make([]uint32, a.BandWords())
	if err := a.PackBands(after); err != nil || !slices.Equal(before, after) {
		t.Fatal("polar sites displaced contact bands", err)
	}
	t.Logf("unchanged bands=%d words=%d", len(a.bands), len(before))
	entries, leaves := 0, 0
	var perFace = map[uint32]int{}
	for key, dir := range a.fans[:len(a.Rects)] {
		if dir == 0 {
			continue
		}
		if a.fans[dir-2] != polarTag {
			t.Fatal("lost tag")
		}
		off := a.fans[dir-1]
		if off == 0 {
			continue
		}
		leaves++
		count := int(a.fans[dir+off])
		entries += count
		perFace[a.Regions.Faces[key]] += count
	}
	t.Logf("sites=%d words=%d records=%d leaves=%d perFace=%v", len(a.Taps), len(a.fans), entries, leaves, perFace)
	r := newVisibleRaster(t, x.parts, l)
	for _, p := range [][3]int{{136, 402, 436}, {136, 403, 436}, {148, 635, 443}, {148, 636, 443}, {148, 637, 443}, {148, 651, 435}, {148, 652, 435}} {
		r.project(t, visibleTourView("textured", p[0]))
		idx := p[2]*visibleWidth + p[1]
		pos := r.view.origin.Add(r.view.ray(p[1], p[2]).Scale(r.depth[idx]))
		q := chartref.Query{Face: int(r.owner[idx] - 1), Position: matrix.NewVec3(pos[0], pos[1], pos[2])}
		key := a.owner(uint32(q.Face), q.Position, nil)
		axis := a.Axes[q.Face]
		d := q.Position.Subtract(axis.Origin)
		uv := matrix.Vec2{d.Dot(axis.U), d.Dot(axis.V)}
		dir := a.fans[key]
		t.Logf("p=%v key=%d pos=%v uv=%v", p, key, q.Position, uv)
		if dir == 0 || a.fans[dir-1] == 0 {
			t.Errorf("missing polar support for %v", p)
			continue
		}
		if polarTaps(&a, int(dir), uv, func(int, matrix.Float) {}) >= 1 {
			t.Errorf("missing sector %v", p)
		}
		at := dir + a.fans[dir-1]
		for j := range a.fans[at] {
			k := at + 1 + 66*j
			center := matrix.Vec2{matrix.Float(math.Float32frombits(a.fans[k])), matrix.Float(math.Float32frombits(a.fans[k+1]))}
			t.Logf("center=%v dist=%g", center, uv.Subtract(center).Length()*.25)
		}
	}
}
