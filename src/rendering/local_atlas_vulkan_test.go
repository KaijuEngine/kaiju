// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"runtime"
	"testing"
	"weak"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
)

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
