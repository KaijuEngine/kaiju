// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"runtime"
	"slices"
	"testing"
	"unsafe"
	"weak"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestLocalAtlasRepair(t *testing.T) {
	projection := localShadowProjection{direction: matrix.Vec3{0, 0, -1}, cone: .7071, far: 20}
	job := localShadowDraw{X: 256, Y: 512, Size: 256, Matrix: projection.clip(0, 256)}
	full, _ := job.repair(false)
	job.damage = localShadowRect{active: true, rect: matrix.Vec4{.125, -.625, 1.3, -.241}}
	if first, _ := job.repair(true); first != full {
		t.Fatal("reallocated atlas retained uninitialized texels")
	}
	rect, f := job.repair(false)
	if rect.Offset.X != 400 || rect.Offset.Y != 560 || rect.Extent.Width != 112 || rect.Extent.Height != 50 {
		t.Fatalf("wrong rounded clear/scissor: %+v", rect)
	}
	for _, z := range []matrix.Float{1, 5, 18} {
		inside := geometry.AABBFromWidth(matrix.Vec3{z * .5, z * .4, -z}, .01)
		outside := geometry.AABBFromWidth(matrix.Vec3{-z * .5, z * .4, -z}, .01)
		if !inside.IntersectsFrustum(f) || outside.IntersectsFrustum(f) {
			t.Fatalf("incorrect perspective repair culling at z=%g", z)
		}
	}
}

func TestLocalAtlasVulkanFallbackUpload(t *testing.T) {
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	state := &globalUniformBufferSet{localSources: gridTestLights(1)}
	state.localSources.Lights[0].SetCastsShadows(true)
	cam := gridTestCamera(false)
	u := globalShaderDataForCamera(cam, nil, state.localSources, 0, matrix.Vec2{16, 8})
	state.mapped[0] = unsafe.Pointer(&u)
	state.localGrid.Build(&u, cam, state.localSources)
	expected := slices.Clone(state.localGrid.Words)
	upload := make([]uint32, len(expected))
	size := 4 * len(upload)
	state.localUploads[0] = &geometryBlock{capacity: size, mapped: unsafe.Slice((*byte)(unsafe.Pointer(&upload[0])), size)}
	device := &GPUDevice{globalUniforms: map[*RenderView]*globalUniformBufferSet{view.Key(): state}}
	limits := &device.PhysicalDevice.Properties.Limits
	limits.MaxImageDimension2D, limits.MaxFramebufferWidth, limits.MaxFramebufferHeight = 4096, 4096, 2048
	pass := &RenderPass{atlasLoad: vk.RenderPass(unsafe.Pointer(new(byte)))}
	pass.construction.AttachmentDescriptions = []RenderPassAttachmentDescriptionCompiled{{Format: gpu_types.FormatD16Unorm}}
	d := &Drawings{plan: []passStep{{shadow: true}}, renderPassGroups: []RenderPassGroup{{renderPass: pass, layers: RenderLayerWorld}}}
	if err := device.drawLocalShadows(d, view, state); err != nil {
		t.Fatal(err)
	}
	if state.localShadows.retryFrames == 0 || !slices.Equal(upload, expected) || device.localAtlasTexture(view.Key()) != nil {
		t.Fatal("unsupported depth target should upload intact lighting without an atlas")
	}
	limits.MaxStorageBufferRange = 16
	if err := device.drawLocalShadows(d, view, state); err == nil {
		t.Fatal("atlas fallback hid a required grid upload error")
	}
}

func TestLocalAtlasPassCompatibility(t *testing.T) {
	var pass RenderPass
	r := &pass.construction
	r.Width, r.Height = 1024, 1024
	r.SubpassDescriptions = []RenderPassSubpassDescriptionCompiled{{
		DepthStencilAttachment: []RenderPassAttachmentReferenceCompiled{{}},
	}}
	r.AttachmentDescriptions = []RenderPassAttachmentDescriptionCompiled{{
		Samples: gpu_types.SampleCount1Bit, LoadOp: gpu_types.AttachmentLoadOpClear, StoreOp: gpu_types.AttachmentStoreOpStore,
		InitialLayout: gpu_types.ImageLayoutShaderReadOnlyOptimal, FinalLayout: gpu_types.ImageLayoutShaderReadOnlyOptimal,
	}}
	a := &r.AttachmentDescriptions[0]
	for _, format := range []gpu_types.Format{gpu_types.FormatD16Unorm, gpu_types.FormatD32Sfloat} {
		a.Format = format
		if !pass.supportsLocalAtlas() {
			t.Fatalf("depth format %d must work independently of cascade dimensions", format)
		}
	}
	a.Samples = gpu_types.SampleCount4Bit
	if pass.supportsLocalAtlas() {
		t.Fatal("multisampled pipeline cannot render into a regular depth texture")
	}
}

func TestLocalShadowCasterCaptureWithoutSun(t *testing.T) {
	old := lightDepthMaterial
	defer func() { lightDepthMaterial = old }()
	clear(lightDepthMaterial[:])
	depth := &Material{renderPass: &RenderPass{construction: RenderPassDataCompiled{Name: "light_offscreen"}}}
	defer runtime.KeepAlive(depth)
	lightDepthMaterial[0] = weak.Make(depth)
	d := NewDrawings()
	mesh := NewMesh("caster", testVerts(), []uint32{0, 1})
	caster := &ShaderDataCombine{ShaderDataBase: NewShaderDataBase()}
	d.AddDrawing(Drawing{Material: &Material{renderPass: &RenderPass{}, CastsShadows: true},
		Mesh: mesh, Static: &StaticInstances{mesh: mesh}, ShaderData: caster})
	d.PreparePending(0)
	cam := cameras.NewStandardCamera(1280, 720, 1280, 720, matrix.Vec3Zero())
	cam.SetNumCSMCascades(0)
	key := newRenderView(RenderViewOptions{Camera: cam}, 0)
	views := []RenderViewFrame{newRenderViewFrame(key)}
	pass := d.localShadowCasters(views[0])
	if pass == nil || pass.renderPass != depth.renderPass {
		t.Fatal("missing local depth pass when cascades are disabled")
	}
	group := &pass.draws[0].instanceGroups[0]
	lights := LightsForRender{Lights: []Light{{device: &GPUDevice{}, lightType: LightTypeSpot}}}
	d.CaptureFrameData(lights, views)
	if group.viewStates[key] != nil {
		t.Fatal("unshadowed light captured depth")
	}
	// A light can start switched off and flicker back on the next frame.
	lights.Lights[0].SetCastsShadows(true)
	d.CaptureFrameData(lights, views)
	original := group.viewStates[key]
	if original == nil || original.frameData.visibleCount != 1 {
		t.Fatal("missing local shadow capture")
	}
	var atlas localAtlasDepth
	upload := func() {
		atlas.useLocalStream(group, key)
		local := group.viewStates[key]
		if local == original || local != original.localCaster || local.frameData.visibleCount != original.frameData.visibleCount {
			t.Fatal("local static caster should reuse capture with independent visibility buffers")
		}
		atlas.restoreStreams(key)
		if group.viewStates[key] != original {
			t.Fatal("directional stream was not restored")
		}
	}
	if n := testing.AllocsPerRun(100, upload); n != 0 {
		t.Fatalf("warmed local caster allocated %g times", n)
	}
	for _, options := range []RenderViewOptions{{UIIsolation: true}, {NativeUI: true}, {SkyLightOnly: true}} {
		view := views[0]
		view.Options = options
		if d.localShadowCasters(view) != nil {
			t.Fatal("isolated view received scene shadows")
		}
	}
}

func TestLocalShadowRetirement(t *testing.T) {
	var b bufferDestroyer
	const delay = maxFramesInFlight + 1
	releases := 0
	queue := func() { b.enqueue(delay).releaseGroup = func() { releases++ } }
	queue()
	for range delay - 1 {
		b.Cycle()
	}
	if releases != 0 {
		t.Fatal("atlas released before the last fence")
	}
	queue()
	b.Cycle()
	if releases != 1 {
		t.Fatal("wrong atlas retirement order")
	}
	b.Purge()
	if releases != 2 {
		t.Fatal("shutdown must release all remaining resources exactly once")
	}
}
