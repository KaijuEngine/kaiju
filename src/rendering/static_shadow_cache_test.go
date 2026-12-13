package rendering

import (
	"testing"
	"unsafe"
)

func TestStaticShadowCacheWaitsForFeedbackAndTracksLastWriter(t *testing.T) {
	var entry staticShadowEntry
	key := staticShadowKey{view: &RenderView{}}
	frame := uint64(1)
	for range maxFramesInFlight {
		if entry.reuse(key, frame) {
			t.Fatal("reused shadow before all frame slots had reported")
		}
		frame++
	}
	if !entry.reuse(key, frame) || !entry.reuse(key, frame+1) {
		t.Fatal("stable shadow was not reused")
	}
	other := key
	other.view = &RenderView{}
	if entry.reuse(other, frame+1) || entry.reuse(key, frame+2) {
		t.Fatal("two views incorrectly shared the last shadow writer")
	}
	for range maxFramesInFlight {
		frame++
		entry.reuse(key, frame+2)
	}
	if entry.reuse(key, frame+4) {
		t.Fatal("reused contents after an interruption in frame submission")
	}
}

func TestShadowDescriptorsFollowViewLayers(t *testing.T) {
	g := &GPUDevice{}
	lights := LightsForRender{Lights: []Light{{lightType: LightTypeDirectional, castsShadows: true, device: g}}}
	pass := &RenderPass{textures: make([]Texture, 1)}
	pass.construction.Name = "light_offscreen"
	pass.Buffer.Handle = unsafe.Pointer(new(byte))
	pass.textures[0].Image.Handle = unsafe.Pointer(new(byte))
	d := NewDrawings()
	d.renderPassGroups = []RenderPassGroup{{renderPass: pass, layers: RenderLayerWorld}}
	d.compilePasses()

	// Seed an existing cache hit so the world view needs no GPU submission.
	world := newRenderView(RenderViewOptions{LayerMask: RenderLayerWorld}, 0)
	world.SetStaticShadowCache(true)
	view := newRenderViewFrame(world)
	g.passes.shadows[0] = pass.textures[0].TextureId
	key, ok := g.staticShadowKey(view, &d.renderPassGroups[0], lights, 0, 0, &shadowChanges{})
	if !ok {
		t.Fatal("failed to prepare cached cascade")
	}
	g.geometry.frame = maxFramesInFlight + 1
	g.passes.shadowCache[0] = staticShadowEntry{key: key, frame: g.geometry.frame - 1, stable: maxFramesInFlight}
	d.Render(g, lights, []RenderViewFrame{view})
	if !g.passes.shadows[0].IsValid() || g.passes.geometry.CachedCascades != 1 {
		t.Fatal("cache hit lost the world shadow descriptor")
	}
	// A receiver on another layer must fall back to unshadowed lighting.
	other := newRenderView(RenderViewOptions{LayerMask: RenderLayerEditor}, 1)
	d.Render(g, lights, []RenderViewFrame{newRenderViewFrame(other)})
	if g.passes.shadows[0].IsValid() {
		t.Fatal("view without a matching caster pass inherited world shadow depth")
	}
}

func TestStaticShadowCacheInputsAndAllocations(t *testing.T) {
	g := &GPUDevice{}
	v := newRenderView(RenderViewOptions{}, 0)
	view := newRenderViewFrame(v)
	lights := LightsForRender{Lights: []Light{{}}}
	tex := &Texture{}
	mat := &Material{Textures: []*Texture{tex}, Shader: &Shader{}}
	mesh := &Mesh{}
	handle := unsafe.Pointer(new(byte))
	tex.Image.Handle = handle
	mat.Shader.RenderId.graphicsPipeline.Handle = handle
	mesh.MeshId.vertexBuffer.Handle, mesh.MeshId.indexBuffer.Handle = handle, handle
	g.passes.shadows[0].Image.Handle = handle
	s := &maskedShadowShaderData{ShaderDataBase: NewShaderDataBase(), Opacity: 1}
	pass := RenderPassGroup{draws: []ShaderDraw{{instanceGroups: []DrawInstanceGroup{
		NewDrawInstanceGroup(mesh, s.Size(), nil),
	}}}}
	group := &pass.draws[0].instanceGroups[0]
	group.MaterialInstance = mat
	group.AddInstance(s)
	group.CaptureDataForView(lights, view)
	key := func() (staticShadowKey, bool) { return g.staticShadowKey(view, &pass, lights, 0, 0, &shadowChanges{}) }
	if _, ok := key(); ok {
		t.Fatal("static caching must be opt-in")
	}
	v.SetStaticShadowCache(true)
	original, ok := key()
	if !ok {
		t.Fatal("ready caster did not qualify")
	}
	if n := testing.AllocsPerRun(100, func() {
		group.CaptureDataForView(lights, view)
		if k, ok := key(); !ok || k != original {
			t.Fatal("idle key changed")
		}
	}); n != 0 {
		t.Fatalf("idle caster cache check allocated %g times", n)
	}
	changed := func(what string) {
		t.Helper()
		k, ok := key()
		if !ok || k == original {
			t.Fatalf("cache missed %s change", what)
		}
		original = k
	}
	s.Opacity = .25
	group.CaptureDataForView(lights, view)
	changed("alpha")
	lights.Lights[0].lightSpaceMatrix[0][0]++
	changed("light")
	v.geometry.projection.eye[1]++
	changed("camera")
	tex.View.Handle = handle
	changed("texture")
	g.geometry.evictions++
	changed("eviction")
	g.descriptorGeneration++
	changed("descriptor")
	v.InvalidateStaticShadows()
	changed("explicit invalidation")
	g.geometry.uploaded = 1
	if _, ok := key(); ok {
		t.Fatal("cached shadow while pages were changing")
	}
	g.passes.shadowEyeOverride = true
	paged, ok := key()
	if !ok || !paged.paged || paged.refining {
		t.Fatal("an unrelated camera upload invalidated the light grid")
	}
	geo := &group.viewStates[v].geometry
	geo.shadowPending = true
	if k, ok := key(); !ok || !k.refining {
		t.Fatal("synchronous shadow page request missed")
	}
	geo.shadowPending = false
	geo.indirect = []geometryIndirect{{}}
	geo.gpuStats.PendingPages = 1
	if k, ok := key(); !ok || k.refining {
		t.Fatal("CPU ranges packed as indirect draws inherited stale GPU page requests")
	}
	geo.indirectPages = 1
	if k, ok := key(); !ok || !k.refining {
		t.Fatal("fenced shadow page request missed")
	}
	geo.gpuStats.PendingPages = 0
	v.geometry.projection.eye[1]++
	if k, ok := key(); !ok || k != paged {
		t.Fatal("shadow LOD did not retain its own camera anchor")
	}
	geo.indirect = nil
	g.passes.shadowEyeOverride = false
	g.geometry.uploaded = 0
	v.SetGeometryView(GeometryOriginal)
	if _, ok := key(); ok {
		t.Fatal("source geometry must issue independent shadow draws")
	}
	v.SetGeometryView(GeometryShaded)
	s.Destroy()
	group.CaptureDataForView(lights, view)
	geo.shadowPending = true
	if k, ok := key(); !ok || k.refining || k.instances == original.instances {
		t.Fatal("empty group must invalidate old depth and allow the empty result to be cached")
	}
}
