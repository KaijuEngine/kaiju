package rendering

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func TestVFXCoveragePerView(t *testing.T) {
	l := vfx.Layer{Name: "Mist", Capacity: 128, Rate: 128, Lifetime: matrix.Vec2{1, 1},
		Appearance: vfx.Appearance{Shape: "smoke", Size: []matrix.Float{1}, Color: []string{"#808080"}}}
	plan, err := vfx.Compile(vfx.NewEffect("Fog", l))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := plan.NewGPUPool(1, 1).Acquire()
	for range 97 { // Wrap the history ring.
		h.Step(vfx.Tick, matrix.Vec3{})
	}
	d := &VFXDensity{TargetCoverage: .5, MinPercent: 25}
	b := &SpriteBatch{GPU: h.GPUStream(0), MaxDraw: 64, Density: d}
	g := NewDrawInstanceGroup(nil, b.Size(), nil)
	g.MaterialInstance = &Material{}
	g.AddInstance(b)
	// The capped population of 64 unit squares covers one 8x8 viewport.
	ortho := cameras.NewStandardCameraOrthographic(8, 8, 128, 128, matrix.Vec3{0, 0, 4})
	near := cameras.NewSnapshotCamera(cameras.NewStandardCamera(128, 128, 128, 128, matrix.Vec3{0, 0, 1}))
	far := cameras.NewSnapshotCamera(cameras.NewStandardCamera(128, 128, 128, 128, matrix.Vec3{0, 0, 100}))
	var views [3]RenderViewFrame
	for i, camera := range []any{ortho, near, far} {
		views[i] = newRenderViewFrame(newRenderView(RenderViewOptions{Camera: camera}, uint64(i+1)))
	}
	capture := func() {
		for _, view := range views {
			g.CaptureDataForView(LightsForRender{}, view)
		}
	}
	for _, tc := range []struct {
		priority string
		request  int
		want     [3]int
	}{
		{"normal", 0, [3]int{32, 16, 64}},
		{"background", 0, [3]int{16, 16, 64}},
		{"high", 0, [3]int{48, 16, 64}},
		{"critical", 0, [3]int{64, 64, 64}},
		{"normal", 40, [3]int{26, 16, 26}},
	} {
		d.Priority, b.DrawPercent = tc.priority, tc.request
		capture()
		for i, view := range views {
			s := g.viewStateForView(view.Key())
			if s.visibleCount != tc.want[i] || s.vfx.capacity != 64 || int(s.vfx.words[0]) != tc.want[i] {
				t.Fatalf("%s at %d%% in view %d: got %d, want %d", tc.priority, tc.request, i, s.visibleCount, tc.want[i])
			}
		}
		if b.DrawPercent != tc.request || b.GPU.Live != 128 {
			t.Fatal("capture modified the pool request or simulation")
		}
	}
	if n := testing.AllocsPerRun(100, capture); n != 0 {
		t.Fatalf("coverage allocated %g times", n)
	}
	d.TargetCoverage = 0
	b.DrawPercent = 0
	capture()
	for _, view := range views {
		if g.viewStateForView(view.Key()).visibleCount != 64 {
			t.Fatal("disabled coverage reduced density")
		}
	}
}

func TestVFXPoolCoverage(t *testing.T) {
	players, b := vfxTestPool(t, 80, false)
	camera := cameras.NewSnapshotCamera(cameras.NewStandardCamera(128, 128, 128, 128, matrix.Vec3{0, 0, 1}))
	d := &VFXDensity{MinPercent: 25}
	for i, h := range players {
		h.Step(vfx.Tick, matrix.Vec3{0, 0, -matrix.Float(i%2) * 99})
		b.Pooled[i].Density = d
	}
	var state DrawInstanceViewState
	full := b.capturePool(&state, camera)
	if full != 80*20 {
		t.Fatalf("full coverage count %d", full)
	}
	// Pick a target between the two depths. Only the near leases thin.
	key := b.GPU.Plan.Curve[128]
	m := camera.Projection()
	d.TargetCoverage = key.Width * key.Height * matrix.Abs(m[0]*m[5]) * .25
	if n := b.capturePool(&state, camera); n != 40*(5+20) {
		t.Fatalf("expected independent density for near/far leases, got %d", n)
	}
	if n := testing.AllocsPerRun(100, func() { b.capturePool(&state, camera) }); n != 0 {
		t.Fatalf("pooled coverage allocated %g times", n)
	}
	if n := b.capturePool(&state, nil); n != full {
		t.Fatalf("camera-less capture changed the live count to %d", n)
	}
}
