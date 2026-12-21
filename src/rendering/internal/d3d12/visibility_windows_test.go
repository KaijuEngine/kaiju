//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"math"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
)

func TestWARPVisibility(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	mesh, program, bindings := unlitTriangle(t, d)
	idx, err := scene_visibility.Build([]scene_visibility.Placement{{Extent: matrix.Vec3One()}})
	if err != nil {
		t.Fatal(err)
	}
	batches, err := idx.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry {
		return scene_visibility.DrawGeometry{IndexCount: 3, FirstIndex: 3}
	}, 25)
	if err != nil {
		t.Fatal(err)
	}
	var batch scene_visibility.CellBatch
	for batch = range batches {
		break
	}
	batch.PackSourceTail(9)
	one := math.Float32bits(1)
	for i := range 4 {
		batch.Records()[i*5] = one
	}
	tail := batch.SharedTail()
	tail[0], tail[3], tail[6], tail[7] = one, one, one, one
	v, err := d.NewVisibility(batch)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	// Cull the only placement, restore it with a new shared material, then
	// reuse the compacted stream and indirect command without a dispatch.
	for frame, want := range [][4]byte{{255, 0, 0, 255}, {0, 0, 255, 255}, {0, 255, 0, 255}, {0, 255, 0, 255}} {
		var f geometry.Frustum
		switch frame {
		case 1:
			f.Planes[0] = geometry.Plane{Normal: matrix.Vec3{1}, Dot: -10}
		case 2:
			tail[0], tail[1] = 0, one
		}
		batch.Prepare(0, f)
		if err := d.Begin(80, 64, [4]float32{0, 0, 1, 1}); err != nil {
			t.Fatal(err)
		}
		if err := d.DrawVisible(v, batch, &program, mesh, bindings, frame != 3); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		data, w, h, err := d.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		if got := [4]byte(data[4*(w*h/2+w/2):]); got != want {
			t.Errorf("frame %d, got %v, want %v", frame, got, want)
		}
		batch.Words = batch.Words[:batch.Words[1]]
	}
}
