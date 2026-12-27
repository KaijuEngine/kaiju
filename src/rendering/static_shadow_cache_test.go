package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

func TestPendingShadowReuseRequiresUnchangedFullCut(t *testing.T) {
	k := staticShadowKey{view: &RenderView{}, paged: true, refining: true, matrix: matrix.Mat4Identity()}
	e := staticShadowEntry{fullCut: true, key: k, frame: 10, stable: 1}
	shift := k
	shift.matrix[12] += 2.0 * shadowPageSize / lightDepthMapWidth
	if !e.canRefresh(k, 11, false) || e.canRefresh(shift, 11, false) {
		t.Fatal("only the unchanged projection can retain the complete raster")
	}
	want := shadowUpdate{dx: shadowPageSize, w: shadowPageSize, h: lightDepthMapHeight}
	if u := e.pendingStrip(shift, 11, false); u != want {
		t.Fatalf("pending scroll: got %+v want %+v", u, want)
	}
	miss := func(entry staticShadowEntry, key staticShadowKey, frame uint64, upload bool) {
		t.Helper()
		if entry.canRefresh(key, frame, upload) {
			t.Fatal("stale full map")
		}
		key.matrix[12] += 2.0 * shadowPageSize / lightDepthMapWidth
		if entry.pendingStrip(key, frame, upload).w != 0 {
			t.Fatal("stale overlap")
		}
	}
	miss(e, k, 12, false)
	miss(e, k, 11, true)
	partial := e
	partial.fullCut = false
	miss(partial, k, 11, false)
	for _, change := range []func(*staticShadowKey){
		func(k *staticShadowKey) { k.view = &RenderView{} },
		func(k *staticShadowKey) { k.evictions++ },
		func(k *staticShadowKey) { k.boundsRevision++ },
		func(k *staticShadowKey) { k.descriptors++ },
		func(k *staticShadowKey) { k.casters.AddInt(10) },
		func(k *staticShadowKey) { k.instances.AddInt(10) },
		func(k *staticShadowKey) { k.projection.eye[0]++ },
		func(k *staticShadowKey) { k.matrix[14]++ },
		func(k *staticShadowKey) { k.ring = true },
		func(k *staticShadowKey) { k.refining = false },
	} {
		changed := k
		change(&changed)
		miss(e, changed, 11, false)
	}
	k.refining, e.key.refining, shift.refining = false, false, false
	if e.canRefresh(k, 11, false) || e.pendingStrip(shift, 11, false) != want {
		t.Fatal("warmup should preserve stream initialization and allow integer translations")
	}
	e.stable = maxFramesInFlight
	if e.pendingStrip(shift, 11, false).w != 0 {
		t.Fatal("settled grid should use normal strip feedback")
	}
}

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
	// The pass sees even references that never become resident.
	mat.Textures[0] = &Texture{Key: "a.png", stream: &streamedImage{}}
	changed("immutable caster")
	mat.Textures[0].stream.raster = tex
	mat.Textures[0].stream.pinned = true
	if k, ok := key(); !ok || k != original {
		t.Fatal("raster upload changed immutable caster identity")
	}
	mat.Textures[0].Key = "b.png"
	changed("immutable asset")
	mat.Textures[0].Filter++
	changed("immutable filter")
	mat.Textures[0] = tex
	changed("ordinary caster")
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
	band, err := pageFixture(t, 96).NewPagedBand(0, 5)
	if err != nil {
		t.Fatal(err)
	}
	group.static = band
	linked, ok := key()
	v.geometry.projection.pixelScale += 100
	if next, ready := key(); !ok || !ready || next == linked {
		t.Fatal("camera-linked shadow bands retained stale detail after resize")
	}
	band.SetShadowDetailScale(8)
	band.IncludePages(0, 32, true)
	first, ok := key()
	if !ok {
		t.Fatal("paged caster rejected")
	}
	v.geometry.projection.pixelScale += 100
	if next, ok := key(); !ok || next != first {
		t.Fatal("camera resolution invalidated independent shadow bands")
	}
	band.IncludePages(32, 32, false)
	if next, ok := key(); !ok || next != first {
		t.Fatal("camera-only additions invalidated the shadow selection")
	}
	band.IncludePages(64, 32, true)
	if next, ok := key(); !ok || next == first {
		t.Fatal("adding shadow casters retained stale depth")
	}
	band.ResetPages()
	band.IncludePages(32, 32, true)
	if next, ok := key(); !ok || next == first {
		t.Fatal("equal-size replacement retained stale depth")
	}
	group.static = nil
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

func TestDirectShadowRequiresFreshRaster(t *testing.T) {
	key := staticShadowKey{view: &RenderView{}, direct: true, ring: true, paged: true, matrix: matrix.Mat4Identity()}
	full := staticShadowEntry{key: key, frame: 25, stable: 1, directRaster: true, fullCut: true}
	for _, test := range []struct {
		name string
		edit func(*staticShadowEntry, *staticShadowKey)
	}{
		{"partial raster with full selection", func(e *staticShadowEntry, _ *staticShadowKey) { e.directRaster = false }},
		{"skipped submission", func(e *staticShadowEntry, _ *staticShadowKey) { e.frame-- }},
		{"already warm", func(e *staticShadowEntry, _ *staticShadowKey) { e.stable = maxFramesInFlight }},
		{"non-direct", func(e *staticShadowEntry, k *staticShadowKey) { e.key.direct, k.direct = false, false }},
		{"no retention", func(e *staticShadowEntry, k *staticShadowKey) { e.key.ring, k.ring = false, false }},
		{"refining", func(e *staticShadowEntry, k *staticShadowKey) { e.key.refining, k.refining = true, true }},
		{"unpaged", func(e *staticShadowEntry, k *staticShadowKey) { e.key.paged, k.paged = false, false }},
		{"new view", func(_ *staticShadowEntry, k *staticShadowKey) { k.view = &RenderView{} }},
		{"sun", func(_ *staticShadowEntry, k *staticShadowKey) { k.matrix[0]++ }},
		{"camera grid", func(_ *staticShadowEntry, k *staticShadowKey) { k.matrix[12]++ }},
		{"instance", func(_ *staticShadowEntry, k *staticShadowKey) { k.instances.AddUint64(3) }},
		{"caster", func(_ *staticShadowEntry, k *staticShadowKey) { k.casters.AddUint64(3) }},
		{"damage", func(_ *staticShadowEntry, k *staticShadowKey) { k.boundsRevision++ }},
		{"descriptor", func(_ *staticShadowEntry, k *staticShadowKey) { k.descriptors++ }},
		{"invalidation", func(_ *staticShadowEntry, k *staticShadowKey) { k.revision++ }},
	} {
		t.Run(test.name, func(t *testing.T) {
			e, next := full, key
			test.edit(&e, &next)
			before := e
			if e.reuseDirect(next, 26) || e != before {
				t.Fatal("retained stale depth or mutated a miss")
			}
		})
	}
	for i := 1; i < maxFramesInFlight; i++ {
		if !full.reuseDirect(key, 25+uint64(i)) || full.stable != i+1 || full.frame != 25+uint64(i) {
			t.Fatal("unchanged direct draw failed to keep the normal warmup schedule")
		}
	}
	if full.reuseDirect(key, full.frame+1) || !full.reuse(key, full.frame+1) {
		t.Fatal("did not hand off to ordinary cache reuse")
	}
}
