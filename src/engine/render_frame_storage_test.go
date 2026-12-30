package engine

import (
	"errors"
	"testing"
	"time"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func TestRunAfterUpdate(t *testing.T) {
	h := NewHost("after update", nil, nil)
	h.Window = windowing.NewHeadless(320, 240)
	h.SetSimulationPaused(true)
	var order string
	h.OnFrameEnd.Add(func() { order += "end " })
	h.RunAfterUpdate(func() {
		order += "first "
		h.RunAfterUpdate(func() { order += "second " })
	})
	h.Update(0)
	if order != "end first " {
		t.Fatalf("first frame order = %q", order)
	}
	h.Update(0)
	if order != "end first end second " {
		t.Fatalf("second frame order = %q", order)
	}
}

func TestRenderCallbacksIndependentOfHostTimers(t *testing.T) {
	h := &Host{}
	// The next host update may be advancing timers while the render
	// thread drains both queues for the previous frame.
	h.runnerMutex.Lock()
	defer h.runnerMutex.Unlock()
	done := make(chan int, 1)
	go func() {
		calls := 0
		h.RunBeforeRender(func() {
			calls++
			h.RunAfterRender(func(*rendering.GPUDevice, RenderFrame) { calls++ })
		})
		h.runBeforeRenderCallbacks()
		h.runAfterRenderCallbacks(nil, RenderFrame{})
		done <- calls
	}()
	select {
	case n := <-done:
		if n != 2 {
			t.Fatalf("render callbacks executed %d times", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("render callbacks stalled on host timers")
	}
}

func TestHostLightCacheKeepsPublicSlots(t *testing.T) {
	h := NewHost("lights", nil, nil)
	lights := &h.Lighting().Lights
	if len(lights.Cache) != rendering.MaxLocalLights {
		t.Fatalf("initial public light slots = %d", len(lights.Cache))
	}
	if cache := lights.UpdateCache(matrix.Vec3{}); len(cache) != rendering.MaxLocalLights || cache[0].IsValid() {
		t.Fatal("empty cache lost its compatibility slots")
	}
	if frame := lights.Capture(nil); len(frame.Lights) != 0 {
		t.Fatal("public cache padding leaked into render snapshot")
	}
}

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

func TestRenderFrameAllLights(t *testing.T) {
	h := NewHost("lights", nil, nil)
	h.Window = &windowing.Window{}
	other := cameras.NewStandardCamera(320, 240, 320, 240, matrix.Vec3{})
	other.SetPositionAndLookAt(matrix.Vec3{-50, 0, 0}, matrix.Vec3{-60, 0, 0})
	if _, err := h.RenderViews.Create(rendering.RenderViewOptions{Name: "opposite", Camera: other}); err != nil {
		t.Fatal(err)
	}
	h.PrimaryCamera().SetPositionAndLookAt(matrix.Vec3{50, 0, 0}, matrix.Vec3{60, 0, 0})
	const n = 512
	point := rendering.NewLight(new(rendering.GPUDevice), nil, nil, rendering.LightTypePoint)
	point.SetRange(2)
	var side [n + 1]matrix.Float
	for i := range n {
		x := matrix.Float(60)
		if i%2 == 0 {
			x = -x
		}
		point.SetPosition(matrix.Vec3{x, 0, 0})
		entry := h.lighting.Lights.Add(nil, point)
		side[entry.StableID()] = x
	}
	old := h.CaptureRenderFrame()
	if len(old.Lights.Lights) != n || len(old.Views) != 2 {
		t.Fatalf("captured %d lights for %d views", len(old.Lights.Lights), len(old.Views))
	}
	for _, v := range old.Views {
		camera := v.Camera().(cameras.Camera)
		ubo := rendering.GlobalShaderData{View: camera.View(), Projection: camera.Projection()}
		var grid rendering.LocalLightGrid
		grid.Build(&ubo, camera, old.Lights)
		if len(grid.Sources) != n/2 {
			t.Fatalf("%s view selected %d of %d visible lights", v.Name(), len(grid.Sources), n/2)
		}
		for _, src := range grid.Sources {
			if side[old.Lights.Lights[src].StableID()]*camera.Position()[0] <= 0 {
				t.Fatalf("%s view selected opposite room light %d", v.Name(), src)
			}
		}
	}
	slot := &renderFrameStorage{}
	h.PrimaryCamera().SetPositionAndLookAt(other.Position(), matrix.Vec3{-60, 0, 0})
	h.captureRenderFrame(slot)
	if len(slot.frame.Lights.Lights) != n || slot.frame.Lights.HasChanges {
		t.Fatal("camera motion changed the frame light set")
	}
	for i := range old.Lights.Lights {
		if old.Lights.Lights[i].StableID() != slot.frame.Lights.Lights[i].StableID() {
			t.Fatalf("camera motion changed light %d", i)
		}
	}
	h.lighting.Lights.Clear()
	h.captureRenderFrame(slot)
	if len(slot.frame.Lights.Lights) != 0 || !slot.frame.Lights.HasChanges || !old.Lights.Lights[0].IsValid() {
		t.Fatal("clearing the scene must leave a retained frame intact")
	}
}

func TestRenderThreadRejectsRequestsDuringTeardown(t *testing.T) {
	r := NewRenderThread(nil)
	h := Host{renderThread: r}
	done := make(chan error, 1)
	go func() { done <- r.Stop() }()
	stop := <-r.requests
	if !stop.stop {
		t.Fatal("missing stop request")
	}
	// The last request is being processed, but stopped is still open.
	if err := r.Submit(RenderFrame{}); err == nil {
		t.Error("queued frame after the stop request")
	}
	if err := r.enqueueExternal(renderThreadRequest{done: make(chan error, 1)}); err == nil {
		t.Error("queued synchronous request during teardown")
	}
	if err := h.WaitForRenderThread(); err == nil {
		t.Error("queued a drain during teardown")
	}
	stop.done <- nil
	close(r.stopped)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestThreadedFramePreparationFailure(t *testing.T) {
	h := &Host{Window: &windowing.Window{GpuInstance: &rendering.GPUApplicationInstance{
		Devices: make([]rendering.GPUDevice, 1),
	}}}
	r := NewRenderThread(h)
	h.renderThread = r
	r.requestWait.initialize()
	r.preparedWait.initialize()
	want := errors.New("device lost")
	go func() {
		req, _ := renderReceive(&r.requestWait, r.requests)
		// Inject a failure on the render thread without a Vulkan device.
		req.call = func(*rendering.GPUDevice) error { return want }
		r.processRequest(req)
	}()
	if err := h.RenderThreadNextFrame(); err != want {
		t.Fatalf("preparation error = %v, want %v", err, want)
	}
	if len(r.requests) != 0 {
		t.Fatal("queued a frame after a failed preparation")
	}
}

func TestThreadedFrameHandoff(t *testing.T) {
	h := NewHost("thread", nil, nil)
	if err := h.WaitForRenderThread(); err != nil {
		t.Fatal(err)
	}
	h.Window = &windowing.Window{}
	r := NewRenderThread(h)
	r.requestWait.initialize()
	r.preparedWait.initialize()
	r.drainWait.initialize()
	h.renderThread = r
	prep := FramePreparationTiming{Wait: -1, Capture: -1}
	h.TrackFramePreparation(&prep)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			req, ok := renderReceive(&r.requestWait, r.requests)
			if !ok {
				return
			}
			if err := r.processRequest(req); err != nil {
				t.Error(err)
			}
		}
	}()
	defer func() {
		close(r.requests)
		r.requestWait.notify()
		<-done
	}()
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
	if prep.Wait < 0 || prep.Capture < 0 {
		t.Fatalf("missing preparation measurements: %+v", prep)
	}
	h.TrackFramePreparation(nil)
	before := prep
	if err := h.RenderThreadNextFrame(); err != nil || prep != before {
		t.Fatalf("disabled preparation measurements changed: %+v, %v", prep, err)
	}
	if err := h.WaitForRenderThread(); err != nil {
		t.Fatal(err)
	}
	var delivered bool
	h.RunBeforeRender(func() { delivered = true })
	if err := h.RenderThreadNextFrame(); err != nil {
		t.Fatal(err)
	}
	if err := h.WaitForRenderThread(); err != nil || !delivered {
		t.Fatalf("barrier did not include last frame: delivered=%t err=%v", delivered, err)
	}
	if n := testing.AllocsPerRun(100, func() {
		if err := h.WaitForRenderThread(); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatalf("warmed render barrier allocated %g times", n)
	}
}
