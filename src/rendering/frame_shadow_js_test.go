// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestWebSunCache(t *testing.T) {
	v := &RenderView{}
	v.SetStaticShadowCache(true)
	view := RenderViewFrame{View: v}
	mesh := &Mesh{MeshId: MeshId{native: new(webMesh)}}
	state := new(DrawInstanceViewState)
	state.frameData.ready = true
	group := DrawInstanceGroup{Mesh: mesh, MaterialInstance: &Material{}, viewStates: map[*RenderView]*DrawInstanceViewState{v: state}}
	pass := &RenderPassGroup{draws: []ShaderDraw{{instanceGroups: []DrawInstanceGroup{group}}}}
	m := matrix.Mat4Identity()
	var pool geometryPool
	var entry webSunEntry
	check := func(label string, hit, patch bool) {
		t.Helper()
		pool.frame++
		got, area := entry.plan(&pool, view, pass, m)
		if got != hit || (area.w > 0) != patch {
			t.Fatalf("%s: hit %t, region %+v", label, got, area)
		}
	}
	check("first draw", false, false)
	check("stationary map", true, false)
	state.frameData.revision++
	state.frameData.damage = shadowDamage{valid: true, bounds: geometry.AABBFromWidth(matrix.Vec3{}, .1)}
	check("moving caster", false, true)
	check("repaired", true, false)
	state.frameData.revision++
	state.frameData.damage = shadowDamage{}
	check("uncertain movement", false, false)
	m[12] = .25
	check("camera", false, false)
	pool.uploaded++
	check("streaming", false, false)
	pool.uploaded = 0
	check("first settled capture", false, false)
	check("settled", true, false)
	group.MaterialInstance.motionTime = true
	check("animated material", false, false)
	group.MaterialInstance.motionTime = false
	v.InvalidateStaticShadows()
	check("manual invalidation", false, false)
	v.SetStaticShadowCache(false)
	check("disabled", false, false)
}

func TestWebSunResolution(t *testing.T) {
	for detail, want := range map[matrix.Float]int{0: 4096, 1: 4096, .5: 2048, .25: 1024, .125: 1024} {
		if got := webShadowLimit(detail); got != want || shadowPageSize%(lightDepthMapWidth/got) != 0 {
			t.Errorf("detail %v width %d, want %d with aligned page edges", detail, got, want)
		}
	}
}

func TestWebSunCoverage(t *testing.T) {
	view := RenderViewFrame{}
	view.Options.shadowReceivers = true
	lights := viewLights{camera: cascadeCameraKey{
		paged: true, view: matrix.Mat4Identity(), count: 1, near: .1, far: 200, splits: [4]float32{10},
	}}
	lights.receiverProjection.Perspective(matrix.Deg2Rad(60), 1, .1, 10)
	lights.camera.projections[0] = lights.receiverProjection
	lights.receiverViewport = matrix.Vec4{0, 0, 1280, 720}
	var m matrix.Mat4
	m.Orthographic(-20, 20, -20, 20, .1, 100)
	screen := &webTexture{width: 800, height: 450}
	needed := webSunCoverage(view, &lights, 0, m, screen)
	if needed.w == 0 || needed.pages() == shadowPages {
		t.Fatalf("missing receiver crop %+v", needed)
	}
	var e webSunEntry
	if hit, _ := e.crop(needed, true, shadowUpdate{}); hit {
		t.Fatal("accepted a cache hit with missing coverage")
	}
	needed.x += shadowPageSize
	if hit, _ := e.crop(needed, false, shadowUpdate{w: shadowPageSize, h: shadowPageSize}); !hit {
		t.Fatal("replayed damage outside retained coverage")
	}
	if hit, r := e.crop(needed, false, needed); hit || r != needed {
		t.Fatalf("lost receiver damage %+v", r)
	}
	needed.x += shadowPageSize
	if hit, _ := e.crop(needed, true, shadowUpdate{}); hit {
		t.Fatal("reused depth past the receiver guard")
	}
	lights.receiverProjection[8] = .1
	full := webSunCoverage(view, &lights, 0, m, screen)
	if full.pages() != shadowPages {
		t.Fatal("cropped an off-axis camera")
	}
	if hit, _ := e.crop(full, true, shadowUpdate{}); hit {
		t.Fatal("reused a crop for a full view")
	}
}

// Sample the actual D16 attachment. A small repair must erase the old
// silhouette without erasing the stationary triangle outside its scissor.
func testWebSunDepth(t *testing.T, b *webGPU, device *GPUDevice, view RenderViewFrame, moving, fixed DrawInstanceGroup) {
	t.Helper()
	view.Key().SetStaticShadowCache(true)
	view.Options.Lighting.Detail = .25
	other := view
	other.View = &RenderView{}
	other.Key().SetStaticShadowCache(true)
	for _, g := range []*DrawInstanceGroup{&moving, &fixed} {
		g.viewStates[other.Key()] = g.viewStates[view.Key()]
	}
	pass := &RenderPassGroup{renderPass: &RenderPass{}, draws: []ShaderDraw{{instanceGroups: []DrawInstanceGroup{moving, fixed}}}}
	pass.renderPass.construction.Width, pass.renderPass.construction.Height = 4096, 4096
	light := NewLight(device, nil, nil, LightTypeDirectional)
	light.SetCastsShadows(true)
	move := func(group *DrawInstanceGroup, x matrix.Float) {
		m := matrix.Mat4Identity()
		m[12] = x
		packed := packMat4(m)
		copy(group.viewStates[view.Key()].frameData.raw, webBytes(packed[:]))
	}
	move(&fixed, .7)
	move(&moving, 0)
	m := matrix.Mat4Identity()
	render := func(v RenderViewFrame, projection matrix.Mat4, cached, repaired int) [3]bool {
		t.Helper()
		if err := b.Begin(32, 32, [4]float32{}, nil); err != nil {
			t.Fatal(err)
		}
		device.geometry.frame++
		device.passes.geometry = GeometryStats{}
		light.lightSpaceMatrix[0] = projection
		if err := b.drawSun(device, v, LightsForRender{Lights: []Light{light}}, nil, 0, b.upload(b.packed), pass); err != nil {
			t.Fatal(err)
		}
		if err := b.End(); err != nil {
			t.Fatal(err)
		}
		stats := device.passes.geometry
		if stats.CachedCascades != cached || stats.LocalCascades != repaired {
			t.Fatalf("cached %d, repaired %d, want %d/%d", stats.CachedCascades, stats.LocalCascades, cached, repaired)
		}
		depth := b.shadows[0]
		if depth.width != 1024 || depth.height != 1024 {
			t.Fatalf("unexpected shadow size %dx%d", depth.width, depth.height)
		}
		data, err := b.readPixels(depth, 0, 0, 1024, 1024)
		if err != nil {
			t.Fatal(err)
		}
		var covers [3]bool
		for i, x := range []int{512, 307, 870} {
			covers[i] = binary.LittleEndian.Uint16(data[2*(512*1024+x):]) < 32768
		}
		return covers
	}
	first := [3]bool{true, false, true}
	next := [3]bool{false, true, true}
	if got := render(view, m, 0, 0); got != first {
		t.Fatalf("initial shadows %v", got)
	}
	if got := render(view, m, 1, 0); got != first {
		t.Fatalf("cached shadows %v", got)
	}
	move(&moving, -.4)
	f := &moving.viewStates[view.Key()].frameData
	f.damage = shadowDamage{from: f.revision, valid: true, bounds: geometry.AABBFromWidth(matrix.Vec3{-.2, 0, .25}, .6)}
	f.revision++
	if got := render(view, m, 0, 1); got != next {
		t.Fatalf("patched shadows %v", got)
	}
	// Two equally sized views share the attachment. The second view's
	// projection must not leak into the first even with identical casters.
	shifted := m
	shifted[13] = .5
	if got := render(other, shifted, 0, 0); got != [3]bool{} {
		t.Fatalf("shifted shadows %v", got)
	}
	if got := render(view, m, 0, 0); got != next {
		t.Fatalf("restored shadows %v", got)
	}
}
