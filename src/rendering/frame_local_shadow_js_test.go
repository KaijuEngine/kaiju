// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/lighting"
)

// Exercise real browser pipeline creation, buffer uploads, shadow rendering
// and sampling. Only the 512th lamp can illuminate the receiver's center.
func testWebGPULocalLights(t *testing.T, b *webGPU, device *GPUDevice) {
	t.Helper()
	// Exercise the largest material layout, including all six deformation
	// slots, plus the cinematic sprite variant in the real WGSL compiler.
	for _, tc := range []struct {
		vertex string
		n      int
	}{
		{"pbr_skinned.vert.spv", webMaxTextures},
		{"vfx_cinematic.vert.spv", 4},
	} {
		name := "pbr_skinned"
		if isVFXVertex(tc.vertex) {
			name = "vfx_cinematic_transparent"
		}
		sd := ShaderData{Name: name, InstanceLayout: stockInstanceLayout(name)}
		compiled := sd.Compile()
		compiled.Vertex = tc.vertex
		p, err := b.pipeline(webPipelineKey{shader: &Shader{data: compiled}, pass: "opaque", format: "rgba8unorm", textures: tc.n, storage: 63, topology: gpu_enums.PrimitiveTopologyTriangleList})
		if err != nil || !p.localLighting {
			t.Fatalf("%s lighting pipeline: %v", tc.vertex, err)
		}
	}
	t.Run("full interstage layout", func(t *testing.T) {
		// All seven mesh varyings and nine graph slots leave no free location.
		body := materials.MeshCode{
			Vertex: "    let vertexPosition=meshPosition; let vertexUV=meshUV;",
			Fragment: `    let tint=fin.objPos+fin.objNormal+fin.meshTint.rgb+vec3f(fin.uv0,1)+read3(base);
    return vec4f(shade(fin.vertexGI,fin.worldPos,fin.worldNormal,tint,0.,.5,1.,vec3f(0),0.),1.);`,
		}
		for i := 7; i < 16; i++ {
			body.Varyings += fmt.Sprintf("@location(%d) graph%d:f32,\n", i, i)
		}
		sd := ShaderData{Name: "pbr", InstanceLayout: stockInstanceLayout("pbr")}
		sd.WGSL = webLinkMesh(body, sd.InstanceLayout.Stride, 0, false, false, true, 24)
		p, err := b.pipeline(webPipelineKey{shader: &Shader{data: sd.Compile()}, pass: "opaque", format: "rgba8unorm", topology: gpu_enums.PrimitiveTopologyTriangleList})
		if err != nil || !p.probes {
			t.Fatalf("full probe pipeline: %v", err)
		}
		body.Fragment = `    let tint=fin.objPos+fin.meshTint.rgb+vec3f(fin.uv0,1)+read3(base);
    var n=fin.worldNormal;
    if (!front) {n=-n;}
    return vec4f(shade(fin.vertexGI,fin.worldPos,n,tint,0.,.5,1.,vec3f(0),0.),1.);`
		sd.WGSL = webLinkMesh(body, sd.InstanceLayout.Stride, 0, false, false, true, 24)
		if _, err := b.pipeline(webPipelineKey{shader: &Shader{data: sd.Compile()}, pass: "opaque", format: "rgba8unorm", topology: gpu_enums.PrimitiveTopologyTriangleList}); err != nil {
			t.Fatal(err)
		}
	})
	target := newRenderTarget(RenderTargetOptions{Name: "local lights", Width: 32, Height: 32, Depth: true}, nil)
	if err := device.PrepareRenderTarget(target); err != nil {
		t.Fatal(err)
	}
	defer target.releaseOutputsLocked(device)
	color, _ := target.Texture(RenderTargetOutputColor)
	depth, _ := target.Texture(RenderTargetOutputDepth)
	view := RenderViewFrame{View: &RenderView{}}
	cam := cameras.NewStandardCameraOrthographic(2, 2, 32, 32, matrix.Vec3{})
	cam.SetNearPlane(.1)
	cam.SetFarPlane(4)
	u := new(viewportShaderData)
	g := (*GlobalShaderData)(unsafe.Pointer(u))
	g.View = matrix.Mat4Identity()
	g.Projection = matrix.Mat4Identity()
	g.Projection[10] = -.25
	g.CameraPosition[3] = 1
	viewportUniformLayout.pack(unsafe.Pointer(&b.packed[0]), unsafe.Pointer(u))

	// A triangle at z=-2 fills the screen. A smaller copy at z=-1.75
	// blocks the middle of the light's cone, out of the camera draw list.
	group := func(name string, z, scale matrix.Float) DrawInstanceGroup {
		m := &Mesh{}
		v := []Vertex{{Position: matrix.Vec3{-1, -1, z}}, {Position: matrix.Vec3{3, -1, z}}, {Position: matrix.Vec3{-1, 3, z}}}
		for i := range v {
			v[i].Position[0] *= scale
			v[i].Position[1] *= scale
			v[i].Normal = matrix.Vec3{0, 0, 1}
			v[i].UV0 = matrix.Vec2{.5, .5}
			v[i].Color = matrix.ColorWhite()
		}
		if err := b.uploadMesh(m, v, []uint32{0, 1, 2}); err != nil {
			t.Fatal(err)
		}
		sd := ShaderData{Name: name, InstanceLayout: stockInstanceLayout(name)}
		mat := &Material{renderPass: &RenderPass{}, Shader: &Shader{data: sd.Compile()}}
		mat.pipelineInfo.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
		mat.pipelineInfo.DepthStencil.DepthTestEnable = true
		mat.pipelineInfo.DepthStencil.DepthWriteEnable = true
		mat.pipelineInfo.DepthStencil.DepthCompareOp = gpu_enums.CompareOpLess
		n := int(sd.InstanceLayout.Stride)
		record := make([]float32, n/4)
		for _, i := range []int{0, 5, 10, 15, 16, 17, 18, 19} {
			if i < len(record) {
				record[i] = 1
			}
		}
		st := new(DrawInstanceViewState)
		st.frameData.raw = webBytes(record)
		st.frameData.visibleCount = 1
		st.frameData.ready = true
		return DrawInstanceGroup{Mesh: m, MaterialInstance: mat, instanceSize: n, viewStates: map[*RenderView]*DrawInstanceViewState{view.Key(): st}}
	}
	receiver := group("pbr", -2, 1)
	receiver.MaterialInstance.ReceivesShadows = true
	defer receiver.Mesh.MeshId.native.Close()
	t.Run("baked GI", func(t *testing.T) {
		field, err := lighting.NewProbeField([]lighting.ProbeGrid{{Origin: matrix.Vec3{-3, -3, -5}, Spacing: 1, Size: [3]int{8, 8, 8}}})
		if err != nil {
			t.Fatal(err)
		}
		for i := range 8 * 8 * 8 {
			if err := field.SetProbe(i, [4]matrix.Vec3{{.25, .125, 0}, {}, {}, {.25, 0, 0}}, [6]matrix.Float{1, 1, 1, 1, 1, 1}); err != nil {
				t.Fatal(err)
			}
		}
		st := receiver.viewStates[view.Key()]
		v := view
		v.Options.probeField = field
		cfg := &v.Options.Lighting.BakedGI
		cfg.Enabled = true
		draw := func(mode, debug string, disabled bool) []byte {
			t.Helper()
			cfg.Sampling, cfg.Debug = mode, debug
			st.frameData.raw[24*4] = 0
			if disabled {
				st.frameData.raw[24*4] = 4
			}
			if err := b.Begin(32, 32, [4]float32{}, nil); err != nil {
				t.Fatal(err)
			}
			data := *u
			ubo := (*GlobalShaderData)(unsafe.Pointer(&data))
			b.sky.prepare(b, v, ubo)
			b.probes.prepare(b, device, v, ubo, LightsForRender{BakedCount: 1})
			viewportUniformLayout.pack(unsafe.Pointer(&b.packed[0]), unsafe.Pointer(&data))
			pass := b.beginPass(color.native.(*webTexture), depth.native.(*webTexture), b.upload(b.packed), -1, [4]float32{}, false)
			pass.vertexOnlyGI = webVertexOnlyGI(ubo)
			if pass.vertexOnlyGI != (mode != "pixel") {
				t.Fatalf("unexpected fragment specialization for %s", mode)
			}
			if err := pass.draw(&receiver, st, 0, 1); err != nil {
				t.Fatal(err)
			}
			pass.encoder.Call("end")
			if err := b.End(); err != nil {
				t.Fatal(err)
			}
			pixel, err := device.TextureReadRegion(color, matrix.Vec4i{16, 16, 1, 1})
			if err != nil {
				t.Fatal(err)
			}
			return pixel
		}
		for i, mode := range []string{"pixel", "vertex", "auto"} {
			p := draw(mode, "gi", false)
			stats := v.View.ProbeStats()
			if p[0] < 126 || p[0] > 129 || p[1] < 30 || p[1] > 34 || p[2] != 0 || stats.Regions != 1 || stats.VertexSampling != (mode != "pixel") || (stats.UploadedBytes > 0) != (i == 0) {
				t.Fatalf("%s irradiance %v stats %+v", mode, p, stats)
			}
			if p = draw(mode, "coverage", false); p[1] < 253 || p[0] > 2 {
				t.Fatalf("%s coverage %v", mode, p)
			}
			if p = draw(mode, "coverage", true); p[0] < 253 || p[1] > 2 {
				t.Fatalf("%s excluded receiver %v", mode, p)
			}
		}
		// A fine region fades half-way into the coarse field at z=-2.
		fine := lighting.ProbeGrid{Origin: matrix.Vec3{-2, -2, -2.25}, Spacing: .5, Size: [3]int{9, 9, 4}}
		coarse := lighting.ProbeGrid{Origin: matrix.Vec3{-3, -3, -5}, Spacing: 1, Size: [3]int{8, 8, 8}}
		mixed, err := lighting.NewProbeField([]lighting.ProbeGrid{fine, coarse})
		if err != nil {
			t.Fatal(err)
		}
		for i := range 9*9*4 + 8*8*8 {
			var sh [4]matrix.Vec3
			if i < 9*9*4 {
				sh[0][0] = 1
			} else {
				sh[0][2] = .5
			}
			if err := mixed.SetProbe(i, sh, [6]matrix.Float{1, 1, 1, 1, 1, 1}); err != nil {
				t.Fatal(err)
			}
		}
		v.Options.probeField = mixed
		cfg.Strength = .5
		expected, _ := mixed.Sample(matrix.Vec3{0, 0, -2}, matrix.Vec3{0, 0, 1})
		got := draw("pixel", "gi", false)
		for i, c := range expected {
			if matrix.Abs(matrix.Float(got[i])-c*cfg.Strength*255) > 1.5 {
				t.Fatalf("WebGPU mixed field %v, CPU %v at strength %g", got, expected, cfg.Strength)
			}
		}
		cfg.Enabled = false
		draw("auto", "off", false)
		draw("auto", "off", false)
		if len(b.probes.resident) != 0 || v.View.ProbeStats().Regions != 0 {
			t.Fatal("unloaded GI field retained")
		}
		viewportUniformLayout.pack(unsafe.Pointer(&b.packed[0]), unsafe.Pointer(u))
	})
	caster := group("light_depth", -1.75, .35)
	defer caster.Mesh.MeshId.native.Close()
	casters := &RenderPassGroup{renderPass: &RenderPass{}, draws: []ShaderDraw{{instanceGroups: []DrawInstanceGroup{caster}}}}
	blocker := caster.viewStates[view.Key()]
	lights := LightsForRender{Lights: make([]Light, 512)}
	base := NewLight(device, nil, nil, LightTypePoint)
	base.SetPosition(matrix.Vec3{-.8, -.8, -1.95})
	base.SetRange(.12)
	base.SetAmbient(matrix.Vec3{})
	for i := range lights.Lights {
		lights.Lights[i] = base
		lights.Lights[i].SetStableID(uint64(i + 1))
	}
	lamp := &lights.Lights[511]
	*lamp = NewLight(device, nil, nil, LightTypeSpot)
	lamp.SetPosition(matrix.Vec3{0, 0, -1.5})
	lamp.SetAmbient(matrix.Vec3{})
	lamp.SetDirection(matrix.Vec3{0, 0, -1})
	lamp.SetRange(1.5)
	lamp.SetStableID(512)
	state := &globalUniformBufferSet{localSources: lights}
	var preparePrimary func(webRange)
	render := func() byte {
		t.Helper()
		if err := b.Begin(32, 32, [4]float32{}, nil); err != nil {
			t.Fatal(err)
		}
		b.sky.prepare(b, view, g)
		state.localGrid.Build(g, cam, state.localSources)
		n := len(state.localSources.Lights)
		if state.localGrid.Words[0] != uint32(n) || (state.localGrid.Words[1] != 0) != (n > 4) {
			t.Fatalf("unexpected header for %d lights: %v", n, state.localGrid.Words[:9])
		}
		globals := b.upload(b.packed)
		if preparePrimary != nil {
			preparePrimary(globals)
		}
		atlas, err := b.locals.prepare(b, state, view, casters, g, globals)
		if err != nil {
			t.Fatal(err)
		}
		p := b.beginPass(color.native.(*webTexture), depth.native.(*webTexture), globals, -1, [4]float32{}, false)
		p.lightGrid = b.upload(webBytes(state.localGrid.Words))
		p.localDepth = atlas
		err = p.draw(&receiver, receiver.viewStates[view.Key()], 0, 1)
		p.encoder.Call("end")
		if err != nil {
			t.Fatal(err)
		}
		if err = b.End(); err != nil {
			t.Fatal(err)
		}
		pixel, err := device.TextureReadRegion(color, matrix.Vec4i{16, 16, 1, 1})
		if err != nil {
			t.Fatal(err)
		}
		return pixel[0]
	}
	open := render()
	lamp.SetCastsShadows(true)
	closed := render()
	if int(open)-int(closed) < 50 {
		t.Fatalf("spot shadow missing: %d -> %d", open, closed)
	}
	receiver.MaterialInstance.ReceivesShadows = false
	if got := render(); got != open || state.localShadows.stats.Draws != 0 {
		t.Fatalf("material shadow opt-out: %d, want %d, %+v", got, open, state.localShadows.stats)
	}
	receiver.MaterialInstance.ReceivesShadows = true
	if got := render(); got != closed || state.localShadows.stats.Cached != 1 {
		t.Fatalf("material did not reuse cached shadow: %d, want %d, %+v", got, closed, state.localShadows.stats)
	}
	lamp.SetIntensity(2)
	if got := render(); got != closed || state.localShadows.stats.Draws != 0 {
		t.Fatalf("flicker invalidated cached shadow: %d, %+v", got, state.localShadows.stats)
	}
	// A second camera sees the same spot without the blocker, using the
	// direct loop over one record. Its tile 0 must not alter the first view.
	original, primary := view, state
	preparePrimary = func(globals webRange) {
		primary.localGrid.Build(g, cam, primary.localSources)
		if _, err := b.locals.prepare(b, primary, original, casters, g, globals); err != nil {
			t.Fatal(err)
		}
	}
	view = RenderViewFrame{View: &RenderView{}}
	state = &globalUniformBufferSet{localSources: LightsForRender{Lights: lights.Lights[511:]}}
	receiver.viewStates[view.Key()] = receiver.viewStates[original.Key()]
	hidden := new(DrawInstanceViewState)
	hidden.frameData.ready = true
	caster.viewStates[view.Key()] = hidden
	if got := render(); got < open {
		t.Fatalf("secondary view inherited primary shadow: %d", got)
	}
	state, view = primary, original
	preparePrimary = nil
	if got := render(); got != closed || state.localShadows.stats.Draws != 0 {
		t.Fatalf("secondary view damaged primary cache: %d", got)
	}
	// A second light updates different tiles. Cached depth must survive.
	lights.Lights[0].SetCastsShadows(true)
	if got := render(); got != closed || state.localShadows.stats.Cached != 1 {
		t.Fatalf("neighbor clear lost cached depth: %d, %+v", got, state.localShadows.stats)
	}
	blocker.frameData.visibleCount = 0
	blocker.frameData.revision++
	if got := render(); got < open {
		t.Fatalf("stale depth after opening: %d", got)
	}
	*lamp = base
	lamp.SetStableID(513)
	lamp.SetPosition(matrix.Vec3{0, 0, -1.5})
	lamp.SetRange(1.5)
	lamp.SetCastsShadows(true)
	blocker.frameData.visibleCount = 1
	blocker.frameData.revision++
	if got := render(); got != closed {
		t.Fatalf("point light shadow missing on -Z face: %d, want %d", got, closed)
	}
	lamp.SetPosition(matrix.Vec3{.5, 0, -1.5})
	render()
	seam, err := device.TextureReadRegion(color, matrix.Vec4i{15, 16, 2, 1})
	if err != nil || seam[0] != closed || seam[4] != closed {
		t.Fatalf("leak at -X/-Z seam: %v, %v", seam, err)
	}
	*lamp = NewLight(device, nil, nil, LightTypeSpot)
	lamp.SetPosition(matrix.Vec3{0, 0, -1.5})
	lamp.SetDirection(matrix.Vec3{0, 0, -1})
	lamp.SetOuterCutoff(0)
	lamp.SetAmbient(matrix.Vec3{})
	lamp.SetRange(1.5)
	lamp.SetStableID(514)
	lamp.SetCastsShadows(true)
	if got := render(); got != closed {
		t.Fatalf("hemisphere spot chose incorrect face: %d", got)
	}
	// Force one face per frame with an empty caster stream. The receiver
	// faces -Z, last in the planner's tie order. Never leak light from a
	// missing face and restore it once all six faces have been rendered.
	lights.Lights[0].SetCastsShadows(false)
	blocker.frameData.visibleCount = 0
	blocker.frameData.revision++
	lamp.SetStableID(515)
	state.localShadows.budget = 1
	for remaining := 5; remaining >= 0; remaining-- {
		got := render()
		stats := state.localShadows.stats
		if stats.Draws != 1 || stats.Deferred != remaining ||
			(remaining > 0 && got != closed) || (remaining == 0 && int(got)-int(closed) < 50) {
			t.Fatalf("budgeted -Z face, %d pending: pixel %d, %+v", remaining, got, stats)
		}
	}
	t.Logf("%s: lamp 512 open %d, shadowed %d; point seam %v", b.AdapterName(), open, closed, seam)

	t.Run("grazing local shadows", func(t *testing.T) {
		// Render the receiver itself into the atlas. An oblique lamp
		// creates a steep depth gradient across each 2x2 PCF footprint.
		// With no other occluders it must match the unshadowed image.
		floor := group("light_depth", -2, 1)
		defer floor.Mesh.MeshId.native.Close()
		casters.draws[0].instanceGroups[0] = floor
		state.localShadows.budget = 12
		read := func(shadow bool) []byte {
			lamp.SetCastsShadows(shadow)
			render()
			img, err := device.TextureReadRegion(color, matrix.Vec4i{8, 8, 16, 16})
			if err != nil {
				t.Fatal(err)
			}
			return img
		}
		for i, kind := range []LightType{LightTypePoint, LightTypeSpot} {
			*lamp = NewLight(device, nil, nil, kind)
			lamp.SetStableID(uint64(516 + i))
			lamp.SetAmbient(matrix.Vec3{})
			lamp.SetPosition(matrix.Vec3{-1.1, -.3, -1.85})
			lamp.SetDirection(matrix.Vec3{1.1, .3, -.15}.Normal())
			lamp.SetIntensity(4)
			lamp.SetRange(6)
			open, self := read(false), read(true)
			lit := 0
			for j := 0; j < len(open); j += 4 {
				if open[j] > 32 {
					lit++
				}
				if int(open[j])-int(self[j]) > 2 {
					t.Fatalf("light %d self-shadowed pixel %d: %d -> %d", kind, j/4, open[j], self[j])
				}
			}
			if lit < 32 || state.localShadows.stats.Draws == 0 {
				t.Fatalf("light %d: insufficient coverage (%d lit), %+v", kind, lit, state.localShadows.stats)
			}
		}
	})

	t.Run("directional cache", func(t *testing.T) {
		moving := group("light_depth", .25, .07)
		defer moving.Mesh.MeshId.native.Close()
		fixed := group("light_depth", .25, .07)
		defer fixed.Mesh.MeshId.native.Close()
		testWebSunDepth(t, b, device, view, moving, fixed)
	})

	t.Run("particle ranking", func(t *testing.T) {
		// A billboard smaller than a tile straddles x=0. The strongest
		// light reaches pixel (15,16), but not the sprite's center cell.
		g.ScreenSize = matrix.Vec2{1920, 1080}
		viewportUniformLayout.pack(unsafe.Pointer(&b.packed[0]), unsafe.Pointer(u))
		sprite := group("vfx_cinematic_transparent", 0, .5)
		defer sprite.Mesh.MeshId.native.Close()
		mat := sprite.MaterialInstance
		mat.Shader.data.Vertex = "vfx_cinematic.vert.spv"
		black := &Texture{}
		black.native = b.texture(1, 1, 1, "rgba8unorm", 4)
		defer black.native.Close()
		mat.Textures = []*Texture{black, black, black, black}
		st := sprite.viewStates[view.Key()]
		st.frameData.raw = webBytes([]float32{.004, .03125, -2, 0, 1, 1, 1, 1, .08, .08, 0, 0, 0, 0, 0, 0})
		lamps := lights.Lights[:5]
		for i := range lamps {
			lamps[i] = base
			lamps[i].SetPosition(matrix.Vec3{-.03125, .03125, -1.984375})
			lamps[i].SetRange(.025)
			lamps[i].SetIntensity(0)
		}
		lamps[1].SetIntensity(.4)
		lamps[1].SetRange(1)
		lamps[4].SetIntensity(2)
		sample := func(model matrix.Float) byte {
			t.Helper()
			if err := b.Begin(32, 32, [4]float32{}, nil); err != nil {
				t.Fatal(err)
			}
			b.sky.prepare(b, view, g)
			state.localGrid.Build(g, cam, LightsForRender{Lights: lamps})
			pass := b.beginPass(color.native.(*webTexture), depth.native.(*webTexture), b.upload(b.packed), -1, [4]float32{}, false)
			pass.lightGrid = b.upload(webBytes(state.localGrid.Words))
			surface := VFXSurface{Optics: matrix.Vec4{model}}
			vfxSurfaceLayout.pack(unsafe.Pointer(&pass.push[0]), unsafe.Pointer(&surface))
			err := pass.draw(&sprite, st, 0, 1)
			pass.encoder.Call("end")
			if err != nil {
				t.Fatal(err)
			}
			if err := b.End(); err != nil {
				t.Fatal(err)
			}
			pixel, err := device.TextureReadRegion(color, matrix.Vec4i{15, 16, 1, 1})
			if err != nil {
				t.Fatal(err)
			}
			return pixel[0]
		}
		// 25% keeps one detailed light and adds the weaker light as fill.
		full, reduced := sample(1), sample(13)
		lamps[0], lamps[4] = lamps[4], lamps[0]
		if reordered := sample(13); reduced < 175 || reduced >= full || reduced != reordered {
			t.Fatalf("adaptive particle lighting: full=%d reduced=%d reordered=%d", full, reduced, reordered)
		}
		if dark := sample(14); dark > 11 {
			t.Fatalf("black six-way maps leaked diffuse fill: %d", dark)
		}
	})
}
