package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestCaptureReusesAlignedInstanceUploads(t *testing.T) {
	mesh := NewMesh("capture", testVerts(), []uint32{0, 1})
	size := int(ShaderBaseDataSize)
	group := NewDrawInstanceGroup(mesh, size, nil)
	group.MaterialInstance = &Material{}
	a, b := newTestDrawInstance(), newTestDrawInstance()
	group.AddInstance(a)
	group.AddInstance(b)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	state := group.viewStateForView(view.Key())
	capture := func() { group.CaptureDataForView(LightsForRender{}, view) }
	capture()
	// Capture precedes first allocation, so choose a new aligned stride here.
	state.generatedSets = true
	state.instanceCapacity.Commit(2)
	state.instanceBuffer.size = uintptr(2 * size)
	var memory [maxFramesInFlight][4]gpuMat4
	for i := range memory {
		state.rawData.byteMapping[i] = unsafe.Pointer(&memory[i][0])
	}
	upload := func(i int) { group.UpdateDataForView(nil, i, LightsForRender{}, view.Key()) }
	for i := range memory {
		upload(i)
		if memory[i][0] != packMat4(a.Model()) || memory[i][2] != packMat4(b.Model()) || memory[i][1] != (gpuMat4{}) {
			t.Fatalf("first upload to slot %d ignored the GPU stride", i)
		}
		// A sentinel establishes that unchanged bytes aren't written again.
		memory[i][2] = gpuMat4{}
	}
	if n := testing.AllocsPerRun(500, func() {
		capture()
		for i := range memory {
			upload(i)
		}
	}); n != 0 {
		t.Fatalf("idle capture and submission allocated %g times", n)
	}
	for i := range memory {
		if memory[i][2] != (gpuMat4{}) {
			t.Fatalf("unchanged slot %d overwritten", i)
		}
	}
	b.ModelPtr().Translate(matrix.Vec3{3, 4, 5})
	for i := range memory {
		capture()
		upload(i)
		if memory[i][2] != packMat4(b.Model()) {
			t.Fatalf("slot %d did not get updated after direct model write", i)
		}
	}
	a.Deactivate()
	capture()
	upload(0)
	if state.visibleCount != 1 || memory[0][0] != packMat4(b.Model()) {
		t.Fatal("visibility compaction did not invalidate the upload")
	}
}

func TestCaptureBypassesCameraForShadowAndStaticGroups(t *testing.T) {
	for _, mode := range []string{"ordinary", "shadow", "static"} {
		t.Run(mode, func(t *testing.T) {
			mesh := NewMesh("caster", testVerts(), []uint32{0, 1})
			culler := &testViewCuller{inView: false, viewChanged: true}
			group := NewDrawInstanceGroup(mesh, int(ShaderBaseDataSize), culler)
			group.MaterialInstance = &Material{renderPass: &RenderPass{}}
			if mode == "shadow" {
				group.MaterialInstance.renderPass.construction.Name = "light_offscreen_csm1"
			} else if mode == "static" {
				group.static = &StaticInstances{}
			}
			group.AddInstance(newTestDrawInstance())
			view := newRenderView(RenderViewOptions{Camera: culler}, 0)
			state := group.viewStateForView(view)
			var mapped matrix.Mat4
			state.rawData.byteMapping[0] = unsafe.Pointer(&mapped[0])
			want := mode != "ordinary"
			group.UpdateDataForView(nil, 0, LightsForRender{}, view)
			if group.AnyVisibleForView(view) != want {
				t.Fatal("incorrect live culling")
			}
			group.CaptureDataForView(LightsForRender{}, newRenderViewFrame(view))
			if group.AnyVisibleForView(view) != want {
				t.Fatal("incorrect snapshot culling")
			}
		})
	}
}

type rejectWorldBounds struct{}

func (rejectWorldBounds) IsInView(geometry.AABB) bool { return false }
func (rejectWorldBounds) ViewChanged() bool           { return false }

func TestViewVisibilityAndWebScale(t *testing.T) {
	camera := cameras.NewStandardCamera(320, 240, 320, 240, matrix.Vec3Backward())
	v := newRenderView(RenderViewOptions{Camera: camera}, 0)
	if err := v.SetWebWorldScale(.25); err != nil {
		t.Fatal(err)
	}
	if err := v.SetWebWorldScale(.75); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []matrix.Float{-.2, .249, 1.1} {
		if v.SetWebWorldScale(bad) == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	var c renderViewCameraCuller
	box := geometry.AABBFromWidth(matrix.Vec3Zero(), .1)
	for i, filter := range []ViewCuller{nil, rejectWorldBounds{}, nil} {
		v.SetWorldVisibility(filter)
		frame := newRenderViewFrame(v)
		if frame.Options.webWorldScale != .75 {
			t.Fatal("lost scale")
		}
		test := c.forView(&frame.Options, nil)
		if !test.ViewChanged() || test.IsInView(box) != (filter == nil) {
			t.Fatalf("filter change %d", i)
		}
		if c.forView(&frame.Options, nil).ViewChanged() {
			t.Fatal("stationary filter invalidated bounds")
		}
	}
	if err := v.SetWebWorldScale(0); err != nil || v.Options().webWorldScale != 0 {
		t.Fatal("reset scale")
	}
}

func TestShadowCapturePreservesCameraCull(t *testing.T) {
	mesh := NewMesh("caster", testVerts(), []uint32{0, 1})
	caster := newTestDrawInstance()
	var transform matrix.Transform
	transform.SetupRawTransform()
	caster.setTransform(&transform)
	view := newRenderView(RenderViewOptions{}, 0)
	shadow := NewDrawInstanceGroup(mesh, int(ShaderBaseDataSize), nil)
	shadow.MaterialInstance = &Material{renderPass: &RenderPass{}}
	shadow.MaterialInstance.renderPass.construction.Name = "light_offscreen"
	camera := &testViewCuller{viewChanged: true}
	if caster.UpdateModelForView(view, camera, mesh.Bounds()) {
		t.Fatal("expected the camera to reject this caster")
	}
	transform.ResetDirty()
	camera.viewChanged = false
	if !shadow.visibleInView(caster, view, false, nil) {
		t.Fatal("shadow pass lost an off-camera caster")
	}
	if caster.IsInViewForView(view) || caster.UpdateModelForView(view, camera, mesh.Bounds()) {
		t.Fatal("shadow capture overwrote the stationary camera's culling decision")
	}

	// A transform change observed first by the light still invalidates
	// the old answer, even if the camera itself doesn't move.
	transform.SetPosition(matrix.Vec3{4, 0, 0})
	shadow.visibleInView(caster, view, false, nil)
	transform.ResetDirty()
	camera.inView = true
	if !caster.UpdateModelForView(view, camera, mesh.Bounds()) {
		t.Fatal("camera missed movement captured by a shadow pass")
	}
}

func TestViewCullerUsesCapturedPlanes(t *testing.T) {
	camera := cameras.NewStandardCamera(320, 240, 320, 240, matrix.Vec3Backward())
	snapshot := cameras.NewSnapshotCamera(camera)
	var c renderViewCameraCuller
	if !c.forCamera(snapshot, nil).ViewChanged() || c.forCamera(snapshot, nil).ViewChanged() {
		t.Fatal("stationary snapshot did not reuse culling")
	}
	camera.SetFOV(90)
	snapshot.Capture(camera)
	if !c.forCamera(snapshot, nil).ViewChanged() {
		t.Fatal("reused snapshot hid projection change")
	}
	var transform matrix.Transform
	transform.SetupRawTransform()
	base := NewShaderDataBase()
	base.setTransform(&transform)
	box := geometry.AABBFromWidth(matrix.Vec3Zero(), .1)
	left, right := newRenderView(RenderViewOptions{}, 0), newRenderView(RenderViewOptions{}, 1)
	if !base.UpdateModelForView(left, &c, box) {
		t.Fatal("origin should be visible")
	}
	transform.ResetDirty()
	transform.SetPosition(matrix.Vec3{100, 0, 0})
	base.UpdateModelForView(right, &c, box)
	transform.ResetDirty()
	if base.UpdateModelForView(left, c.forCamera(snapshot, nil), box) {
		t.Fatal("view missed movement while hidden")
	}
}
