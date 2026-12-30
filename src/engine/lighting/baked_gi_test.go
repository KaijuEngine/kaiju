// Copyright (c) 2015-present Brent Farris. MIT License.
package lighting

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	profiles "kaijuengine.com/rendering/lighting"
)

func TestBakedFixturesStayOutsideFramePool(t *testing.T) {
	var views rendering.RenderViewManager
	profile, _ := profiles.Preset("performance")
	profile.BakedGI.Enabled = true
	view, err := views.ReplaceDefault(rendering.RenderViewOptions{Lighting: profile})
	if err != nil {
		t.Fatal(err)
	}
	field, err := profiles.NewProbeField([]profiles.ProbeGrid{{Size: [3]int{3, 3, 3}, Spacing: 1}})
	if err != nil {
		t.Fatal(err)
	}
	view.SetProbeField(field)
	scene := NewLightingInformation(20)
	lights := &scene.Lights
	dev := new(rendering.GPUDevice)
	point := rendering.NewLight(dev, nil, nil, rendering.LightTypePoint)
	spot := rendering.NewLight(dev, nil, nil, rendering.LightTypeSpot)
	spot.SetCastsShadows(true)
	live := lights.Add(nil, spot)
	for range 100 {
		lights.AddBaked(point)
	}
	sun := rendering.NewLight(dev, nil, nil, rendering.LightTypeDirectional)
	sun.SetDirection(matrix.Vec3Down())
	remove := lights.AddBaked(sun)
	frameViews := append(views.FrameViews(), rendering.RenderViewFrame{Enabled: false})
	var frame rendering.LightsForRender
	run := func() { frame = lights.CaptureViews(frame, frameViews) }
	run()
	if len(frame.Lights) != 1 || len(frame.Live) != 1 || frame.Lights[0].StableID() != live.StableID() || frame.BakedCount != 101 || frame.BakedSun.SunDirection != matrix.Vec3Up() {
		t.Fatalf("baked fixtures reached the frame: all=%d live=%d baked=%d sun=%v", len(frame.Lights), len(frame.Live), frame.BakedCount, frame.BakedSun)
	}
	if n := testing.AllocsPerRun(10, run); n != 0 {
		t.Fatalf("allocations: %f", n)
	}
	if frame.HasChanges || lights.pools.ElementCount() != 1 {
		t.Fatal("static fixtures entered the dynamic pool")
	}
	frameViews = append(frameViews, rendering.RenderViewFrame{Enabled: true})
	run()
	if len(frame.Lights) != 102 || len(frame.Live) != 1 || frame.Live[0].StableID() != live.StableID() || frame.Lights[0].Type() != rendering.LightTypeDirectional {
		t.Fatal("fallback view did not get its separate light list")
	}
	remove()
	run()
	if len(frame.Lights) != 101 || frame.BakedSun.SunDirection != (matrix.Vec3{}) {
		t.Fatal("removed sun still active")
	}
	frameViews = frameViews[:1]
	run()
	if len(frame.Lights) != 1 || frame.Live[0].StableID() != live.StableID() {
		t.Fatal("fallback affected subsequent frames")
	}
}

func TestBakedEditorFixtureChanges(t *testing.T) {
	var views rendering.RenderViewManager
	p, _ := profiles.Preset("performance")
	p.BakedGI.Enabled = true
	v, err := views.ReplaceDefault(rendering.RenderViewOptions{Lighting: p})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := profiles.NewProbeField([]profiles.ProbeGrid{{Size: [3]int{3, 3, 3}, Spacing: 1}})
	v.SetProbeField(f)
	c := NewLightingInformation(20)
	l := c.Lights.Add(nil, rendering.NewLight(new(rendering.GPUDevice), nil, nil, rendering.LightTypePoint))
	l.SetBakeMode("baked")
	frame := c.Lights.CaptureViews(rendering.LightsForRender{}, views.FrameViews())
	if len(frame.Lights) != 0 || frame.BakedCount != 1 {
		t.Fatal("baked editor light retained")
	}
	l.SetBakeMode("mixed")
	frame = c.Lights.CaptureViews(frame, views.FrameViews())
	if len(frame.Lights) != 1 || frame.BakedCount != 0 {
		t.Fatal("live editor light dropped")
	}
}
