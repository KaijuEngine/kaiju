/******************************************************************************/
/* light_test.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"runtime"
	"testing"
	"unsafe"
	"weak"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

func TestNewLightDoesNotTouchRendererResources(t *testing.T) {
	device := &GPUDevice{}
	light := NewLight(device, nil, nil, LightTypeDirectional)
	if !light.IsValid() || light.Type() != LightTypeDirectional {
		t.Fatalf("unexpected light: %+v", light)
	}
}

func TestAutomaticLightProperties(t *testing.T) {
	for kind, radius := range map[LightType]float32{LightTypePoint: 50, LightTypeSpot: 10} {
		l := NewLight(&GPUDevice{}, nil, nil, kind)
		if l.Range() != 0 || l.EffectiveRange() != radius || l.ShadowPriority() != 0 {
			t.Fatalf("unexpected defaults for %v", kind)
		}
		l.SetRange(7)
		l.SetShadowPriority(-1)
		l.SetIntensity(.01)
		if l.ShadowPriority() != -1 || l.Range() != 7 || l.transformToGPULightInfo().ClusterRange != 7 {
			t.Fatal("flicker changed the shadow settings or influence radius")
		}
		l.SetClusterRange(0)
		if l.EffectiveRange() != 0 {
			t.Fatal("legacy unbounded range became finite")
		}
		l.SetRange(0)
		l.SetShadowPriority(0)
		if l.EffectiveRange() != radius || l.ShadowPriority() != 0 {
			t.Fatal("could not restore automatic lighting")
		}
	}
}

func TestDirectionalShadowLightIndex(t *testing.T) {
	device := &GPUDevice{}
	point := Light{device: device, lightType: LightTypePoint, castsShadows: true}
	disabled := Light{device: device, lightType: LightTypeDirectional}
	selected := Light{device: device, lightType: LightTypeDirectional, castsShadows: true}
	later := Light{device: device, lightType: LightTypeDirectional, castsShadows: true}
	lights := LightsForRender{Lights: []Light{point, disabled, selected, later}}

	if got := lights.directionalShadowLightIndex(); got != 2 {
		t.Fatalf("directionalShadowLightIndex = %d, want 2", got)
	}
	shadowData := LightShadowShaderData{LightIndex: -1}
	shadowData.SelectLights(lights)
	if shadowData.LightIndex != 2 {
		t.Fatalf("shadow draw light index = %d, want 2", shadowData.LightIndex)
	}

	lights.Lights[2].castsShadows = false
	lights.Lights[3].castsShadows = false
	shadowData.SelectLights(lights)
	if shadowData.LightIndex != -1 {
		t.Fatalf("shadow draw light index = %d, want disabled sentinel", shadowData.LightIndex)
	}
}

func TestGPULightInfoStd140Layout(t *testing.T) {
	var info GPULightInfo
	if got := packedOffset(info, unsafe.Offsetof(info.Type)); got != 92 {
		t.Fatalf("Type offset = %d, want 92", got)
	}
	if got := packedOffset(info, unsafe.Offsetof(info.ShadowIndex)); got != 96 {
		t.Fatalf("ShadowIndex offset = %d, want 96", got)
	}
	if got := packedSize(info); got != 112 {
		t.Fatalf("GPULightInfo size = %d, want std140 array stride 112", got)
	}
}

func TestLightDirtySetters(t *testing.T) {
	light := Light{
		lightType:   LightTypePoint,
		position:    matrix.Vec3Zero(),
		direction:   matrix.Vec3Down(),
		intensity:   1,
		constant:    1,
		linear:      0.1,
		quadratic:   0.01,
		cutoff:      0.5,
		outerCutoff: 0.75,
		ambient:     matrix.Vec3{0.1, 0.1, 0.1},
		diffuse:     matrix.Vec3One(),
		specular:    matrix.Vec3One(),
	}
	light.SetPosition(matrix.Vec3Zero())
	if light.frameDirty || light.reset {
		t.Fatalf("setting same position should not dirty light")
	}
	light.SetPosition(matrix.Vec3{1, 2, 3})
	if !light.frameDirty || !light.reset {
		t.Fatalf("position change should dirty light")
	}
	light.frameDirty, light.reset = false, false
	light.SetDirection(matrix.Vec3Right())
	light.SetIntensity(2)
	light.SetConstant(3)
	light.SetLinear(4)
	light.SetQuadratic(5)
	light.SetCutoff(0.6)
	light.SetOuterCutoff(0.8)
	light.SetAmbient(matrix.Vec3{0.2, 0.3, 0.4})
	light.SetDiffuse(matrix.Vec3{0.5, 0.6, 0.7})
	light.SetSpecular(matrix.Vec3{0.8, 0.9, 1})
	light.SetCastsShadows(true)
	if !light.frameDirty || !light.reset {
		t.Fatalf("setters should dirty light")
	}
}

func TestLightDirectionalSetPositionIgnored(t *testing.T) {
	light := Light{lightType: LightTypeDirectional, position: matrix.Vec3Zero()}
	light.SetPosition(matrix.Vec3{1, 2, 3})
	if light.position != matrix.Vec3Zero() || light.frameDirty || light.reset {
		t.Fatalf("directional SetPosition should be ignored")
	}
}

func TestLightResetFrameDirty(t *testing.T) {
	light := Light{frameDirty: true}
	if !light.ResetFrameDirty() {
		t.Fatalf("ResetFrameDirty should return previous dirty state")
	}
	if light.frameDirty {
		t.Fatalf("ResetFrameDirty should clear dirty state")
	}
	if light.ResetFrameDirty() {
		t.Fatalf("second ResetFrameDirty should return false")
	}
	light.reset = true
	if !light.ResetFrameDirty() {
		t.Fatalf("ResetFrameDirty should report pending light-space recalculation")
	}
	if light.reset {
		t.Fatalf("ResetFrameDirty should clear pending light-space recalculation")
	}
}

func TestLightTransformToGPU(t *testing.T) {
	camera := cameras.NewStandardCamera(100, 100, 100, 100, matrix.Vec3Zero())
	camera.SetNearPlane(0.25)
	camera.SetFarPlane(50)
	light := Light{
		camera:      camera,
		position:    matrix.Vec3{1, 2, 3},
		direction:   matrix.Vec3Down(),
		intensity:   2,
		cutoff:      0.5,
		outerCutoff: 0.75,
		ambient:     matrix.Vec3{0.1, 0.2, 0.3},
		diffuse:     matrix.Vec3{0.4, 0.5, 0.6},
		specular:    matrix.Vec3{0.7, 0.8, 0.9},
		constant:    1,
		linear:      2,
		quadratic:   3,
		lightType:   LightTypeSpot,
	}
	light.lightSpaceMatrix[0] = matrix.Mat4Identity()
	light.lightSpaceMatrix[0].Translate(matrix.Vec3{9, 0, 0})
	gpu := light.transformToGPULight()
	if gpu.Position != light.position || gpu.Direction != light.direction || gpu.Matrix[0] != light.lightSpaceMatrix[0] {
		t.Fatalf("unexpected GPULight: %+v", gpu)
	}
	info := light.transformToGPULightInfo()
	if info.Position != light.position ||
		info.Direction != light.direction ||
		info.Intensity != light.intensity ||
		info.NearPlane != 0.25 ||
		info.FarPlane != 50 ||
		info.Type != int32(LightTypeSpot) {
		t.Fatalf("unexpected GPULightInfo: %+v", info)
	}
}

func TestLightMinMaxFromCorners(t *testing.T) {
	light := Light{}
	view := matrix.Mat4Identity()
	view.Translate(matrix.Vec3{10, 0, 0})
	corners := geometry.FrustumCorners{
		{-1, -2, -3, 1},
		{4, 5, 6, 1},
		{0, 0, 0, 1},
		{2, -4, 3, 1},
		{-5, 1, 2, 1},
		{3, 2, -1, 1},
		{1, 4, -2, 1},
		{-2, -3, 5, 1},
	}
	mm := light.minMaxFromCorners(view, corners)
	if mm.Min != (matrix.Vec3{5, -4, -3}) || mm.Max != (matrix.Vec3{14, 5, 6}) {
		t.Fatalf("min/max = %+v", mm)
	}
}

func TestDirectionalCascadesCoverSliceAndOrderDepth(t *testing.T) {
	c := cameras.NewStandardCamera(1920, 1080, 1920, 1080, matrix.Vec3{572, 1, -766})
	c.SetLookAt(matrix.Vec3{571, 1, -767})
	c.SetFarPlane(1000)
	c.SetShadowDistance(128)
	inv := c.View()
	inv.Inverse()
	splits := c.CSMCascadeDistances()
	for _, direction := range []matrix.Vec3{matrix.Vec3Down(), {-.9866, -.1478, -.0690}} {
		l := NewLight(&GPUDevice{}, nil, nil, LightTypeDirectional)
		l.SetDirection(direction)
		l.recalculate(c)
		near := c.NearPlane()
		for i, p := range c.LightFrustumCSMProjections() {
			m := l.lightSpaceMatrix[i]
			for _, depth := range []float32{near, splits[i]} {
				for _, x := range []float32{-1, 1} {
					for _, y := range []float32{-1, 1} {
						pos := inv.TransformPoint(matrix.Vec3{matrix.Float(x*depth) / p[0], matrix.Float(y*depth) / p[5], -matrix.Float(depth)})
						clip := m.TransformPoint(pos)
						if !(matrix.Abs(clip.X()) < 1 && matrix.Abs(clip.Y()) < 1 && clip.Z() >= 0 && clip.Z() <= 1) {
							t.Fatalf("cascade %d clipped slice corner %v at %v", i, pos, clip)
						}
						if m.TransformPoint(pos.Add(direction)).Z() <= clip.Z() {
							t.Fatalf("cascade %d depth must increase along sunlight", i)
						}
					}
				}
			}
			near = splits[i]
		}
	}
}

func TestShadowCascadesFollowEachCapturedView(t *testing.T) {
	old := lightDepthMaterial
	defer func() { lightDepthMaterial = old }()
	var depths [MaxCascades]Material
	defer runtime.KeepAlive(&depths)
	for i, name := range [...]string{"light_offscreen", "light_offscreen_csm1", "light_offscreen_csm2"} {
		depths[i].renderPass = &RenderPass{construction: RenderPassDataCompiled{Name: name}}
		lightDepthMaterial[i] = weak.Make(&depths[i])
	}
	lights := LightsForRender{Lights: []Light{{device: &GPUDevice{}, lightType: LightTypeDirectional, castsShadows: true}}}
	d := NewDrawings()
	caster := &ShaderDataCombine{ShaderDataBase: NewShaderDataBase()}
	mesh := NewMesh("caster", testVerts(), []uint32{0, 1})
	d.AddDrawing(Drawing{Material: &Material{renderPass: &RenderPass{}, CastsShadows: true},
		Mesh: mesh, Static: &StaticInstances{mesh: mesh}, ShaderData: caster})
	d.PreparePending(1)
	if len(caster.shadows) != 1 {
		t.Fatal("expected a shared depth record")
	}
	camera := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())
	camera.SetNumCSMCascades(1)
	a := newRenderView(RenderViewOptions{Camera: camera}, 0)
	b := newRenderView(RenderViewOptions{Camera: cameras.NewSnapshotCamera(
		cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())), Target: &RenderTarget{}}, 1)
	views := []RenderViewFrame{newRenderViewFrame(a), newRenderViewFrame(b)}
	capture := func() { d.CaptureFrameData(lights, views) }
	check := func(view *RenderView, want int) {
		t.Helper()
		got := 0
		for _, step := range d.plan {
			if step.shadow {
				g := &d.renderPassGroups[step.group].draws[0].instanceGroups[0]
				if state := g.viewStates[view]; state != nil {
					got += state.frameData.visibleCount
				}
			}
		}
		if got != want {
			t.Fatalf("view %d: %d captured casters, want %d", view.order, got, want)
		}
	}
	capture()
	check(a, 1)
	check(b, 3)
	camera.SetNumCSMCascades(3)
	d.PreparePending(3)
	capture()
	check(a, 3)
	caster.Deactivate()
	capture()
	check(a, 0)
	check(b, 0)
	camera.SetNumCSMCascades(1)
	caster.Activate()
	capture()
	check(a, 1)
	check(b, 3)
	if n := testing.AllocsPerRun(100, capture); n != 0 {
		t.Fatalf("warmed multi-view capture allocated %g times", n)
	}
	d.DestroyViewState(nil, a)
	capture()
	check(a, 1)
	check(b, 3)
	views = views[:1] // only the first split observes destruction during capture
	caster.Destroy()
	capture()
	check(a, 0)
	if len(d.retiredShadows) != 2 {
		t.Fatal("dormant split cleanup was not scheduled")
	}
	d.releaseRetiredShadows(lights.Lights[0].device)
	for _, step := range d.plan {
		if step.cascade > 0 {
			g := &d.renderPassGroups[step.group].draws[0].instanceGroups[0]
			if !g.IsEmpty() || g.static != nil || len(g.viewStates) != 0 {
				t.Fatalf("dormant split %d retained destroyed caster data", step.cascade)
			}
		}
	}
}

type testMaskedCaster struct{ ShaderDataCombine }

func (s *testMaskedCaster) ShadowOpacity() float32 { return s.Color[3] }

// A surface may defer sampling until its joint buffer is requested.
type deferredPose struct {
	jointTestInstance
	next matrix.Mat4
}

func (s *deferredPose) UpdateBoundData() bool {
	s.updates++
	return s.SetSkinPalette([]matrix.Mat4{s.next})
}

func TestShadowPacksCurrentPoseBeforeSurface(t *testing.T) {
	old := lightSkinnedDepthMaterial
	defer func() { lightSkinnedDepthMaterial = old }()
	material := &Material{}
	lightSkinnedDepthMaterial[0] = weak.Make(material)
	surface := &deferredPose{}
	surface.ShaderDataBase = NewShaderDataBase()
	surface.SetSkinPalette([]matrix.Mat4{{}})
	d := Drawing{ShaderData: surface, Material: &Material{}}
	caster := lightTransformDrawingToDepth(&d, 0, nil).ShaderData
	buf := make([]byte, jointHeaderSize+mat4Size)
	for frame := 1; frame <= 2; frame++ {
		surface.next[12] = matrix.Float(frame)
		if !packJointBuffer(buf, []DrawInstance{caster}) {
			t.Fatal("could not pack shadow joints")
		}
		got := appendMatrices(nil, unsafe.Slice((*gpuMat4)(unsafe.Pointer(&buf[jointHeaderSize])), 1))
		if surface.updates != frame || got[0] != surface.next {
			t.Fatalf("frame %d captured X=%v after %d surface updates", frame, got[0][12], surface.updates)
		}
	}
	runtime.KeepAlive(material)
}

func TestShadowPreparedAfterSurfaceDestruction(t *testing.T) {
	old := lightSkinnedDepthMaterial[0]
	defer func() { lightSkinnedDepthMaterial[0] = old }()
	skinned := &Material{}
	lightSkinnedDepthMaterial[0] = weak.Make(skinned)

	for _, surface := range []DrawInstance{
		newTestDrawInstance(),
		&jointTestInstance{ShaderDataBase: NewShaderDataBase()},
	} {
		d := Drawing{Material: &Material{}, ShaderData: surface}
		// A drawing can be removed after queuing it and before PreparePending.
		surface.Destroy()
		depth := lightTransformDrawingToDepth(&d, 0, nil)
		if !depth.ShaderData.IsDestroyed() {
			t.Errorf("%T left a live shadow", surface)
		}
	}
	runtime.KeepAlive(skinned)
}

func TestNativeSkinnedShadowFollowsSurfaceAcrossCascades(t *testing.T) {
	old := lightSkinnedDepthMaterial
	defer func() { lightSkinnedDepthMaterial = old }()
	surface := &jointTestInstance{ShaderDataBase: NewShaderDataBase()}
	d := Drawing{Material: &Material{}, ShaderData: surface}
	var variants [MaxCascades]Material
	var shared DrawInstance
	for i := range variants {
		lightSkinnedDepthMaterial[i] = weak.Make(&variants[i])
		depth := lightTransformDrawingToDepth(&d, uint8(i), shared)
		if depth.Material != &variants[i] || depth.ShaderData.SkinningHeader() != surface.SkinningHeader() ||
			(shared != nil && shared != depth.ShaderData) {
			t.Fatalf("cascade %d failed to follow the surface rig", i)
		}
		shared = depth.ShaderData
	}
	surface.SetSkinPalette(make([]matrix.Mat4, 200))
	if shared.InstanceBoundDataSize() != 200*mat4Size || shared.BoundDataPointer() != surface.BoundDataPointer() {
		t.Fatal("late-bound palette not visible to depth pass")
	}
	surface.Destroy()
	if !shared.IsDestroyed() {
		t.Fatal("orphaned skinned shadow pass")
	}
	runtime.KeepAlive(&variants)
}

func TestShadowCascadeWithoutMaskedMaterialUsesOpaqueLayout(t *testing.T) {
	old, oldMasked := lightDepthMaterial, lightMaskedDepthMaterial
	defer func() { lightDepthMaterial, lightMaskedDepthMaterial = old, oldMasked }()
	masked, opaque := &Material{}, &Material{}
	lightMaskedDepthMaterial[0] = weak.Make(masked)
	lightMaskedDepthMaterial[1] = weak.Pointer[Material]{}
	lightDepthMaterial[1] = weak.Make(opaque)
	d := Drawing{Material: &Material{shaderInfo: ShaderDataCompiled{Name: "pbr_masked"}, Textures: []*Texture{{}}},
		ShaderData: &testMaskedCaster{}}
	first := lightTransformDrawingToDepth(&d, 0, nil)
	second := lightTransformDrawingToDepth(&d, 1, first.ShaderData)
	if first.Material.Root.Value() != masked || second.Material != opaque {
		t.Fatal("wrong cascade material")
	}
	if _, ok := second.ShaderData.(*LightShadowShaderData); !ok {
		t.Fatal("opaque fallback retained the masked layout")
	}
}

func TestMaskedShadowRetainsPlacementAndTexture(t *testing.T) {
	old := lightMaskedDepthMaterial
	defer func() { lightMaskedDepthMaterial = old }()
	source := &testMaskedCaster{}
	world := matrix.Mat4Identity()
	world.Translate(matrix.Vec3{572, 1, -766})
	source.SetModel(world)
	drawing := Drawing{Material: &Material{shaderInfo: ShaderDataCompiled{Name: "pbr_masked"}},
		ShaderData: source, Static: &StaticInstances{}}
	textures := [2]*Texture{{Key: "leaf"}, {Key: "leaf"}}
	for i := range uint8(MaxCascades) {
		root := &Material{Instances: make(map[MaterialInstanceKey]*Material)}
		lightMaskedDepthMaterial[i] = weak.Make(root)
		for _, texture := range textures {
			drawing.Material.Textures = []*Texture{texture, textures[0]}
			depth := lightTransformDrawingToDepth(&drawing, i, nil)
			s := depth.ShaderData.(*maskedShadowShaderData)
			world.Translate(matrix.Vec3{1, 0, -1})
			source.SetModel(world)
			source.Color[3] = 0.65
			s.SelectLights(LightsForRender{})
			if len(depth.Material.Textures) != 1 || depth.Material.Textures[0] != texture ||
				s.Opacity != 0.65 || s.Model() != world || depth.Static != drawing.Static ||
				s.Size() != 72 || *(*float32)(unsafe.Add(new(instancePacker).pointer(s, s.Size()), 68)) != s.Opacity {
				t.Fatalf("incorrect masked depth data for cascade %d", i)
			}
		}
		if len(root.Instances) != 2 {
			t.Fatal("different leaf textures shared a depth material instance")
		}
	}
}
