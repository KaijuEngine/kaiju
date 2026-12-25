//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
)

// Use the same game geometry and original 1280x720 camera as the
// observed floor failure. No light values are used to choose an address.
func TestFluxTexturedCoverage(t *testing.T) {
	x := newTexturedIntervalFixture(t)
	l, err := BuildCompact(x.parts, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := contactGeometry(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildSweptPieceAtlas(x.parts, l)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("size=%dx%d sites=%d leaves=%d nodes=%d exhausted=%d fallback=%d", a.Width, a.Height, len(a.Taps), len(a.Rects), len(a.Regions.Nodes)/5, a.DepthExhausted, a.Fallback)
	if len(a.Taps) > 40000 {
		t.Error("excess receiver count")
	}
	for i := range a.Taps {
		if _, err := a.packetSamples(geo, i); err != nil {
			t.Fatal(i, err)
		}
	}
	l, err = BuildCompact(x.source, 512, 256, 4)
	if err != nil {
		t.Fatal(err)
	}
	r := newVisibleRaster(t, x.source, l)
	r.project(t, visibleTourView("textured", 12))
	for y := 640; y <= 652; y++ {
		k := y*visibleWidth + 267
		p := r.view.origin.Add(r.view.ray(267, y).Scale(r.depth[k]))
		if r.owner[k] != 7 {
			t.Fatal("changed control surface")
		}
		q := chartref.Query{Face: x.faceID[6], Position: matrix.NewVec3(p[0], p[1], p[2])}
		var sum matrix.Float
		pieceTransferTaps(&a, q, func(_ int, w matrix.Float) { sum += w })
		if matrix.Abs(sum-1) > 1e-5 {
			t.Errorf("y=%d position=%v support=%g", y, q.Position, sum)
		}
	}
}
