package engine

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestRenderFrameStorage(t *testing.T) {
	h := NewHost("capture", nil, nil)
	h.Window = &windowing.Window{}
	cam := cameras.NewStandardCamera(320, 240, 320, 240, matrix.Vec3Backward())
	if _, err := h.RenderViews.Create(rendering.RenderViewOptions{Name: "secondary", Sort: -1, Camera: cam}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.RenderViews.Create(rendering.RenderViewOptions{Name: "fallback", Sort: -1}); err != nil {
		t.Fatal(err)
	}
	h.lighting.Lights.Add(nil, rendering.NewLight(nil, nil, nil, rendering.LightTypeDirectional))
	old := h.CaptureRenderFrame()
	if old.Views[0].Name() != "fallback" || old.Views[1].Name() != "secondary" ||
		old.Views[2].Name() != "default" || old.Views[0].Camera() != old.PrimaryCamera {
		t.Fatal("incorrect frame view ordering or fallback")
	}
	savedPosition := old.PrimaryCamera.Position()
	oldSecondary := old.Views[1].Camera().(cameras.Camera)
	savedProjection := oldSecondary.LightFrustumCSMProjections()[0]
	h.PrimaryCamera().SetPosition(matrix.Vec3{1, 2, 3})
	cam.SetFOV(80)
	slot := &renderFrameStorage{}
	h.captureRenderFrame(slot)
	if savedPosition == slot.frame.PrimaryCamera.Position() || savedPosition != old.PrimaryCamera.Position() ||
		savedProjection != oldSecondary.LightFrustumCSMProjections()[0] ||
		&old.Lights.Lights[0] == &slot.frame.Lights.Lights[0] {
		t.Fatal("public capture reused private storage or live camera")
	}
	if n := testing.AllocsPerRun(100, func() {
		h.PrimaryCamera().SetPosition(h.PrimaryCamera().Position().Add(matrix.Vec3{2, 0, 0}))
		h.captureRenderFrame(slot)
	}); n != 0 {
		t.Fatalf("warmed camera, view and light capture allocated %g times", n)
	}
	if err := h.RenderViews.Destroy("secondary"); err != nil {
		t.Fatal(err)
	}
	h.captureRenderFrame(slot)
	if len(slot.frame.Views) != 2 || len(old.Views) != 3 || old.Views[1].Name() != "secondary" {
		t.Fatal("view removal modified retained snapshot")
	}
	var retained RenderFrame
	h.RunAfterRender(func(_ *rendering.GPUDevice, f RenderFrame) { retained = f })
	if !h.runAfterRenderCallbacks(nil, slot.frame) || retained.PrimaryCamera != slot.frame.PrimaryCamera {
		t.Fatal("callback did not transfer snapshot ownership")
	}
	if h.runAfterRenderCallbacks(nil, slot.frame) {
		t.Fatal("callback was not single use")
	}
}

func TestTurntableFrameStorage(t *testing.T) {
	h := NewHost("turntable", nil, nil)
	h.Window = &windowing.Window{}
	primary := cameras.ToTurntable(cameras.NewStandardCamera(320, 240, 320, 240, matrix.Vec3Backward()))
	h.Cameras.Primary.Camera = primary
	secondary := cameras.ToTurntable(cameras.NewStandardCamera(320, 240, 320, 240, matrix.Vec3Backward()))
	if _, err := h.RenderViews.Create(rendering.RenderViewOptions{Name: "secondary", Sort: -1, Camera: secondary}); err != nil {
		t.Fatal(err)
	}
	slot := &renderFrameStorage{}
	frame := func() {
		primary.SetYawPitchZoom(10, 15, 2)
		h.prepareRenderFrame(slot)
	}
	frame()
	if slot.frame.Views[1].Camera() != slot.frame.PrimaryCamera || slot.frame.Views[0].Camera() == slot.frame.PrimaryCamera {
		t.Fatal("turntable views should reuse only their own snapshot")
	}
	if n := testing.AllocsPerRun(100, frame); n != 0 {
		t.Fatalf("turntable capture allocated %g times", n)
	}
}

func TestThreadedFrameHandoff(t *testing.T) {
	h := NewHost("thread", nil, nil)
	h.Window = &windowing.Window{}
	r := NewRenderThread(h)
	h.renderThread = r
	done := make(chan struct{})
	go func() {
		defer close(done)
		for req := range r.requests {
			if err := r.handleRequest(req); err != nil {
				t.Error(err)
			}
		}
	}()
	defer func() { close(r.requests); <-done }()
	for range 3 {
		if err := h.RenderThreadNextFrame(); err != nil {
			t.Fatal(err)
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		if err := h.RenderThreadNextFrame(); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatalf("warmed threaded frame handoff allocated %g times", n)
	}
}
