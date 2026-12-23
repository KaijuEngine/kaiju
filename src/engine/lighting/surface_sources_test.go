// Copyright (c) 2015-present Brent Farris. MIT License.
package lighting

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/rendering"
	"testing"
)

func TestWorldSurfaceSources(t *testing.T) {
	var wg concurrent.WorkGroup
	wg.Init()
	device := &rendering.GPUDevice{}
	scene := NewLightingInformation(rendering.MaxLocalLights)
	add := func(x matrix.Float, power float32) *LightEntry {
		tr := new(matrix.Transform)
		tr.Initialize(&wg)
		pos := matrix.Vec3{x, 0, 0}
		tr.SetPosition(pos)
		light := rendering.NewLight(device, nil, nil, rendering.LightTypePoint)
		light.SetPosition(pos)
		light.SetIntensity(power)
		return scene.Lights.Add(tr, light)
	}
	for i := range rendering.MaxLocalLights {
		add(matrix.Float(i), 0)
	}
	lamp := add(200, 5)
	var want, frame rendering.SurfaceSources
	want.Add(&lamp.Light)
	for _, x := range []matrix.Float{0, 200, 0} {
		scene.Update(matrix.Vec3{x, 0, 0})
		scene.Lights.CaptureSurfaceSources(&frame)
		if frame != want || frame == (rendering.SurfaceSources{}) {
			t.Fatalf("lost remote lamp at camera %g", x)
		}
	}
	lamp.SetIntensity(0)
	if frame != want {
		t.Fatal("simulation edit mutated an in-flight frame")
	}
	scene.Lights.CaptureSurfaceSources(&frame)
	if frame != (rendering.SurfaceSources{}) {
		t.Fatal("blackout retained remote light")
	}
}
