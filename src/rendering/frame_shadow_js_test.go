// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Sample between D16 texel centers on a tilted plane. The top half
// contains only the receiver. A closer blocker covers the bottom half.
// A shared, angle-independent bias either stripes the plane or loses
// the blocker as the filter footprint changes.
func testWebSunReceiver(t *testing.T, b *webGPU) {
	const probe = `
var<private> g:array<vec4f,20>;
fn globalsMatrix(i:u32)->mat4x4f {
    return mat4x4f(vec4f(1,0,0,0),vec4f(0,1,0,0),
        vec4f(0,0,select(1.,-1.,i==0u),0),vec4f(0,0,0,1));
}
` + webSunVisibility + `
@fragment fn fs(in:Vertex)->@location(0) vec4f {
    g[18].z=bitcast<f32>(1u);
    g[19].x=1.;
    let x=(in.uv.x-.5)*.25;
    let p=vec3f(x,in.uv.y-.5,.5+2.*x);
    let v=shadowVisibility(p,0u,cross(dpdx(p),dpdy(p)));
    return vec4f(v,v,v,1.);
}`
	const n = 64
	depth := b.texture(n, n, 1, "depth16unorm", 2)
	defer depth.Close()
	target := b.texture(n, 2, 1, "rgba8unorm", 4)
	defer target.Close()
	pixels := make([]byte, n*n*2)
	for y := range n {
		for x := range n {
			z := .5 + 2*(2*(float64(x)+.5)/n-1)
			if y >= n/2 {
				z -= .16
			}
			binary.LittleEndian.PutUint16(pixels[(y*n+x)*2:], uint16(min(1, max(0, z))*65535))
		}
	}
	b.writePixels(depth, 0, 0, n, n, pixels)
	if err := b.Begin(32, 32, [4]float32{}, nil); err != nil {
		t.Fatal(err)
	}
	b.filter(b.encoder, target.view, target.format, "sun receiver", probe, []any{
		webEntry(19, depth.view), webEntry(20, depth.view), webEntry(21, depth.view), webEntry(22, b.comparison),
	})
	if err := b.End(); err != nil {
		t.Fatal(err)
	}
	data, err := b.readPixels(target, 0, 0, n, 2)
	if err != nil {
		t.Fatal(err)
	}
	for x := range n {
		if lit, blocked := data[4*x], data[4*(n+x)]; lit != 255 || blocked != 0 {
			t.Fatalf("sample %d: lit %d, blocked %d", x, lit, blocked)
		}
	}
}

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
