package rendering

import (
	"math"
	"os"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/rendering/scene_visibility"
	vk "kaijuengine.com/rendering/vulkan"
)

func TestStreamedSectionPlacement(t *testing.T) {
	mesh := NewMesh("first", testVerts(), []uint32{0, 1})
	other := NewMesh("second", testVerts(), slices.Repeat([]uint32{0, 1, 0}, 4096))
	section := PrepareStaticSection(other, true)
	other.pendingVerts, other.pendingIndexes = nil, nil
	models := make([]matrix.Mat4, 4097)
	for i := range models {
		models[i] = matrix.Mat4Identity()
		models[i][12] = matrix.Float(i)
	}
	field, err := NewSpatiallyOrderedLOD(mesh, models, mesh.Bounds(), 12, 40)
	if err != nil {
		t.Fatal(err)
	}
	s := section.Place(field)
	if s.mesh != other || s.index != field.index || !s.MatchesModels(models) || s.ranges != nil || len(s.packed) == 0 {
		t.Fatal("wrong dense placement set")
	}
	models[0][12] = -1
	if s.MatchesModels(models) || s.models[0][12] != 0 {
		t.Fatal("reused mutable caller storage")
	}
	g := &GPUDevice{}
	g.static.tried = true // exercise the CPU path without a Vulkan context
	for _, split := range []bool{false, true} {
		v := staticInstanceView{split: split}
		if err := v.init(g, s, 24); err != nil {
			t.Fatal(err)
		}
		stride := uint32(24)
		if split {
			stride = 16
		}
		start := 0
		for j, ch := range v.chunks {
			b := ch.template
			if b.Words[9] != stride || b.Words[10] != stride-16 || s.packed[j].Words[9] != 16 {
				t.Fatal("view stride leaked into shared source")
			}
			b.Words = append(slices.Clone(b.Words), ch.source...)
			for i, id := range b.PlacementIDs() {
				for k, x := range s.models[start+i] {
					if int(id) != start+i || b.Records()[16*i+k] != floatWord(x) {
						t.Fatalf("incorrect streamed placement at %d", start+i)
					}
				}
			}
			start += int(b.PlacementCount())
		}
		if start != len(models) {
			t.Fatalf("packed %d of %d models", start, len(models))
		}
	}
	sparse, err := NewSpatiallyOrderedLOD(mesh, models[:1], mesh.Bounds(), 0, 12)
	if err != nil {
		t.Fatal(err)
	}
	if got := section.Place(sparse); got.ranges == nil || got.ranges != section.ranges {
		t.Fatal("sparse placement lost range tree after mesh upload")
	}
}

func TestStaticStreamReuseAndDrawIsolation(t *testing.T) {
	mesh := NewMesh("static", testVerts(), []uint32{0, 1})
	models := make([]matrix.Mat4, 130)
	for i := range models {
		models[i] = matrix.Mat4Identity()
		models[i][12] = matrix.Float(i*10 - 650)
	}
	src, err := NewStaticInstances(mesh, models)
	if err != nil {
		t.Fatal(err)
	}
	models[0][12] = 1234
	if src.models[0][12] != -650 {
		t.Fatal("caller mutated static data")
	}
	rp := &RenderPass{}
	material := &Material{renderPass: rp}
	d := NewDrawings()
	for _, set := range []*StaticInstances{src, nil, src} {
		d.AddDrawing(Drawing{Mesh: mesh, Static: set, Material: material, ShaderData: &ShaderDataCombine{ShaderDataBase: NewShaderDataBase()}})
	}
	d.PreparePending(0)
	if got := len(d.renderPassGroups[0].draws[0].instanceGroups); got != 3 {
		t.Fatalf("templates merged into %d groups", got)
	}
	var f geometry.Frustum
	f.Planes[0].Normal[0] = 1
	batches, err := src.index.DrawBatches([]geometry.Frustum{f}, func(uint32) scene_visibility.DrawGeometry { return scene_visibility.DrawGeometry{IndexCount: 2} }, 20)
	if err != nil {
		t.Fatal(err)
	}
	v := src.index.NewView()
	for b := range batches {
		b.SetSharedTail(4)
		frame := staticInstanceFrame{batch: b}
		key := staticInstanceKey{casterFrusta: casterFrusta{frustum: f}, indexCount: 2, direct: true}
		tail := []uint32{42, 43}
		if !frame.update(key, tail) || frame.update(key, tail) {
			t.Fatal("incorrect first slot reuse")
		}
		allocs := testing.AllocsPerRun(100, func() { frame.compactCPU(src, v.Cull(f), scene_visibility.Result{}, 0, 20) })
		if allocs != 0 {
			t.Fatalf("CPU fallback allocated %g", allocs)
		}
		n := b.Words[b.CommandOffset(0)+1]
		if n == 0 || n >= uint32(len(models)) {
			t.Fatalf("unexpected visible count %d", n)
		}
		order := src.index.PlacementIDs()
		at := int(b.InstanceOffset(0))
		for _, span := range v.Cull(f).Ranges {
			for _, id := range order[span.First : span.First+span.Count] {
				if !slices.Equal(b.Words[at:at+16], unsafe.Slice((*uint32)(unsafe.Pointer(&src.models[id])), 16)) || !slices.Equal(b.Words[at+16:at+20], []uint32{42, 43, 0, 0}) {
					t.Fatal("bad packed record")
				}
				at += 20
			}
		}
		if at != int(b.InstanceOffset(0))+int(n)*20 {
			t.Fatal("incorrect command count")
		}
		tail[1]++
		if !frame.update(key, tail) || b.Words[b.CommandOffset(0)+1] != 0 {
			t.Fatal("material did not invalidate the draw")
		}
		key.frustum.Planes[0].Dot = 100
		if !frame.update(key, tail) {
			t.Fatal("camera did not invalidate the draw")
		}
		key.direct = false
		if !frame.update(key, tail) {
			t.Fatal("mode switch did not invalidate the draw")
		}
		history := depthFrame{key: depthKey{width: 1920, height: 1080, camera: matrix.Mat4Identity(), projection: matrix.Mat4Identity()}}
		key.depth = staticHistory(&history)
		if !frame.update(key, tail) || frame.update(key, tail) {
			t.Fatal("depth history must invalidate the draw only once")
		}
		// Identical view and LOD parameters do not imply identical depth.
		// Exercise both a host-only stream and a shared GPU-local stream.
		for _, resident := range []*geometryBlock{nil, {}} {
			frame.chunk = &staticInstanceChunk{resident: resident, latest: &frame}
			key.late = true
			for range 2 {
				b.Words[b.CommandOffset(0)+1] = 23
				b.Words[b.RejectionOffset(0)] = 7
				if !frame.update(key, tail) || b.Words[b.CommandOffset(0)+1] != 0 || b.Words[b.RejectionOffset(0)] != 0 {
					t.Fatal("current depth must reset both counters every frame")
				}
			}
			key.late = false
			if !frame.update(key, tail) || frame.update(key, tail) {
				t.Fatal("switch from current depth did not restore reuse")
			}
		}
		b.Words[b.RejectionOffset(0)] = 7
		key.depth = staticHistory(nil)
		if !frame.update(key, tail) || b.Words[b.RejectionOffset(0)] != 0 {
			t.Fatal("stale depth rejections after camera history expired")
		}
		if n := testing.AllocsPerRun(100, func() {
			key.depth = staticHistory(&history)
			frame.update(key, tail)
			key.depth = staticHistory(nil)
			frame.update(key, tail)
		}); n != 0 {
			t.Fatalf("static depth transitions allocated %g", n)
		}
	}
}

func TestMaskedDepthSelection(t *testing.T) {
	mesh := &Mesh{}
	marked := &StaticInstances{mesh: mesh}
	marked.SetMaskedDepthPrepass(true)
	draw := DrawInstanceGroup{Mesh: mesh, static: marked}
	groups := []DrawInstanceGroup{
		draw, draw, {}, {Mesh: mesh, static: &StaticInstances{mesh: mesh}}, draw,
		{Mesh: mesh, static: marked, shadowCaster: true},
		{Mesh: mesh, static: marked, Layer: RenderLayerUI},
		{Mesh: &Mesh{dynamic: true}, static: marked},
		draw,
	}
	if allocs := testing.AllocsPerRun(100, func() {
		for i := range groups {
			want := i == 0 || i == 1 || i == 4 || i == 8
			if groups[i].maskedDepthSelected() != want {
				t.Fatalf("wrong masked depth selection at group %d", i)
			}
		}
	}); allocs != 0 {
		t.Fatalf("masked replay selection allocated %g times", allocs)
	}
}

func TestMaskedDepthEligibility(t *testing.T) {
	s := NewShader(ShaderDataCompiled{Vertex: "pbr.vert.spv", Fragment: "pbr_masked.frag.spv"})
	s.pipelineInfo = &ShaderPipelineDataCompiled{
		InputAssembly: ShaderPipelineInputAssemblyCompiled{Topology: gpu_enums.PrimitiveTopologyTriangleList},
		DepthStencil:  ShaderPipelineDepthStencilCompiled{DepthTestEnable: true, DepthWriteEnable: true, DepthCompareOp: gpu_enums.CompareOpLess},
	}
	m := Material{Shader: s, renderPass: &RenderPass{construction: RenderPassDataCompiled{Name: "opaque"}}}
	v := RenderViewFrame{View: &RenderView{}}
	s.RenderId.staticPipeline.Handle = unsafe.Pointer(new(int))
	if m.maskedDepthEnabled(v) {
		t.Fatal("missing prepass pipeline enabled replay")
	}
	s.RenderId.maskedDepthPipeline.Handle = unsafe.Pointer(new(int))
	if !m.maskedDepthEnabled(v) {
		t.Fatal("valid masked PBR replay rejected")
	}
	v.Options.ViewMode = RenderViewModeWireframe
	if m.maskedDepthEnabled(v) {
		t.Fatal("wireframe must not replay")
	}
	v.Options.ViewMode = RenderViewModeNormal
	v.View.SetGeometryView(GeometryOriginal)
	if m.maskedDepthEnabled(v) {
		t.Fatal("reference view must not replay")
	}
	v.View.SetGeometryView(GeometryShaded)
	s.data.Fragment = "pbr_opaque.frag.spv"
	if m.maskedDepthEnabled(v) {
		t.Fatal("solid material must not replay")
	}
	s.data.Fragment = "pbr_masked.frag.spv"
	m.renderPass.construction.Name = "shadow"
	if m.maskedDepthEnabled(v) {
		t.Fatal("shadow material must not replay")
	}
}

func TestCurrentDepthCandidate(t *testing.T) {
	mesh := NewMesh("rigid", testVerts(), []uint32{0, 1, 0})
	models := make([]matrix.Mat4, minDepthPlacements)
	for i := range models {
		models[i] = matrix.Mat4Identity()
	}
	p := ShaderPipelineDataCompiled{
		InputAssembly:         ShaderPipelineInputAssemblyCompiled{Topology: gpu_enums.PrimitiveTopologyTriangleList},
		DepthStencil:          ShaderPipelineDepthStencilCompiled{DepthTestEnable: true, DepthWriteEnable: true, DepthCompareOp: gpu_enums.CompareOpLess},
		ColorBlendAttachments: []ShaderPipelineColorBlendAttachmentsCompiled{{}},
	}
	s := NewShader(ShaderDataCompiled{Vertex: "pbr.vert.spv", Fragment: "pbr_masked.frag.spv"})
	s.pipelineInfo = &p
	pass := &RenderPass{construction: RenderPassDataCompiled{Name: "opaque"}}
	src, err := NewStaticInstances(mesh, models)
	if err != nil {
		t.Fatal(err)
	}
	g := DrawInstanceGroup{Mesh: mesh, static: src, MaterialInstance: &Material{Shader: s, renderPass: pass}}
	if !g.currentDepthCandidate() {
		t.Fatal("rigid masked group must be eligible")
	}
	s.data.Fragment = "pbr.frag.spv"
	if !g.currentDepthCandidate() {
		t.Fatal("rigid opaque group must be eligible")
	}
	src.SetDepthOccluder(true)
	if g.currentDepthCandidate() {
		t.Fatal("explicit occluder selected for late depth culling")
	}
	src.SetDepthOccluder(false)
	reject := func(reason string) {
		t.Helper()
		if g.currentDepthCandidate() {
			t.Errorf("expected early pass fallback for %s", reason)
		}
	}
	p.ColorBlendAttachments[0].BlendEnable = true
	reject("blending")
	p.ColorBlendAttachments[0].BlendEnable = false
	p.Rasterization.DepthBiasEnable = true
	reject("depth bias")
	p.Rasterization.DepthBiasEnable = false
	p.DepthStencil.DepthCompareOp = gpu_enums.CompareOpGreater
	reject("reversed depth")
	p.DepthStencil.DepthCompareOp = gpu_enums.CompareOpLess
	g.shadowCaster = true
	reject("shadow caster")
	g.shadowCaster = false
	s.data.Vertex = "wind.vert.spv"
	reject("vertex displacement")
	s.data.Vertex = "pbr.vert.spv"
	s.data.Fragment = "custom.frag.spv"
	reject("custom fragment depth")
	s.data.Fragment = "pbr_masked.frag.spv"
	mesh.dynamic = true
	reject("dynamic mesh")
	mesh.dynamic = false
	src.models = models[:minDepthPlacements-1]
	reject("small group")
	src.models = models
	src.bounds.Center[0] += 1
	reject("undersized bounds")
	models[0][3] = 1
	g.static, err = NewStaticInstances(mesh, models)
	if err != nil || g.currentDepthCandidate() {
		t.Fatalf("projective model should disable occlusion, err=%v", err)
	}
}

func TestCurrentDepthRequiresAllGPUChunks(t *testing.T) {
	v := staticInstanceView{chunks: make([]staticInstanceChunk, 2)}
	v.chunks[0].sets[0].Handle = unsafe.Pointer(new(int))
	if v.canDefer(0) {
		t.Fatal("partial GPU path must not split a group")
	}
	v.chunks[1].sets[0].Handle = unsafe.Pointer(new(int))
	if !v.canDefer(0) || v.canDefer(1) {
		t.Fatal("expected all chunks ready only on the first slot")
	}
}

func TestOpaqueOrder(t *testing.T) {
	mesh := NewMesh("rigid", testVerts(), []uint32{0, 1, 0})
	s := NewShader(ShaderDataCompiled{Vertex: "pbr.vert.spv", Fragment: "pbr_opaque.frag.spv"})
	s.pipelineInfo = &ShaderPipelineDataCompiled{
		InputAssembly:         ShaderPipelineInputAssemblyCompiled{Topology: gpu_enums.PrimitiveTopologyTriangleList},
		DepthStencil:          ShaderPipelineDepthStencilCompiled{DepthTestEnable: true, DepthWriteEnable: true, DepthCompareOp: gpu_enums.CompareOpLess},
		ColorBlendAttachments: []ShaderPipelineColorBlendAttachmentsCompiled{{}},
	}
	pass := &RenderPass{construction: RenderPassDataCompiled{Name: "opaque", currentDepth: true}}
	mat := &Material{Shader: s, renderPass: pass}
	src := &StaticInstances{mesh: mesh, bounds: mesh.Bounds(), affine: true, models: make([]matrix.Mat4, minDepthPlacements)}
	early := DrawInstanceGroup{Mesh: mesh, MaterialInstance: mat}
	late := early
	late.static = src
	groups := []DrawInstanceGroup{late, early, late, early, late, early}
	for i := range groups {
		groups[i].instanceSize = i
	}
	// An explicit ordering and a different layer both constrain the move.
	groups[4].sort, groups[5].sort = -1, 1
	draw := NewShaderDraw(mat)
	draw.instanceGroups = make([]DrawInstanceGroup, 0, len(groups))
	check := func(want []int) {
		draw.instanceGroups = draw.instanceGroups[:0]
		for _, group := range groups {
			draw.AddInstanceGroup(group)
		}
		for i, id := range want {
			if got := draw.instanceGroups[i].instanceSize; got != id {
				t.Fatalf("at index %d got group %d, want %d", i, got, id)
			}
		}
	}
	if n := testing.AllocsPerRun(50, func() { check([]int{4, 1, 3, 0, 2, 5}) }); n != 0 {
		t.Fatalf("ordering into reserved capacity allocated %g times", n)
	}
	groups[2].Layer = RenderLayerEditor
	check([]int{4, 1, 0, 2, 3, 5})
	groups[2].Layer = RenderLayerWorld
	original := []int{4, 0, 1, 2, 3, 5}
	s.data.Fragment = "pbr_masked.frag.spv"
	draw = NewShaderDraw(mat)
	check(original)
	s.data.Fragment = "pbr_opaque.frag.spv"
	s.pipelineInfo.ColorBlendAttachments[0].BlendEnable = true
	draw = NewShaderDraw(mat)
	check(original)
	s.pipelineInfo.ColorBlendAttachments[0].BlendEnable = false
	pass.construction.currentDepth = false
	draw = NewShaderDraw(mat)
	check(original)
	pass.construction.currentDepth = true
	s.data.Fragment = "pbr.frag.spv"
	draw = NewShaderDraw(mat)
	check(original)
}

func TestStaticShadowSkipsEmptyRepair(t *testing.T) {
	// The point misses a left-edge repair but hits the second strip of
	// a diagonal scroll. A full cascade must also warm this stream.
	idx, err := scene_visibility.Build([]scene_visibility.Placement{{Center: matrix.Vec3{0, -.98, .5}}})
	if err != nil {
		t.Fatal(err)
	}
	batches, err := idx.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry {
		return scene_visibility.DrawGeometry{IndexCount: 3}
	}, 16)
	if err != nil {
		t.Fatal(err)
	}
	g := new(GPUDevice)
	lights := LightsForRender{Lights: []Light{{device: g, castsShadows: true}}}
	lights.Lights[0].lightSpaceMatrix[0] = matrix.Mat4Identity()
	rp := &RenderPass{construction: RenderPassDataCompiled{Name: "light_offscreen"}}
	group := DrawInstanceGroup{static: &StaticInstances{index: idx}, instanceSize: 64,
		Mesh: &Mesh{}, MaterialInstance: &Material{renderPass: rp}}
	state := DrawInstanceViewState{static: &staticInstanceView{stride: 16, chunks: make([]staticInstanceChunk, 1)}}
	state.instanceBuffer.size = 64
	state.rawData.byteMapping[0] = unsafe.Pointer(new(matrix.Mat4))
	for b := range batches {
		// Simulate an already allocated slot without issuing Vulkan calls.
		ch := &state.static.chunks[0]
		ch.template = b
		f := &ch.frames[0]
		f.chunk, f.batch = ch, b
		f.block = &geometryBlock{mapped: make([]byte, len(b.Words)*4)}
		f.set = vk.DescriptorSet(unsafe.Pointer(new(int)))
		partial := shadowUpdate{w: shadowPageSize, h: lightDepthMapHeight}
		diagonal := partial
		diagonal.dx, diagonal.dy = shadowPageSize, shadowPageSize
		for _, update := range []shadowUpdate{partial, diagonal, partial, {}} {
			g.passes.shadowUpdate = update
			before := g.passes.geometry.ShadowStaticDispatches
			if !g.prepareStatic(&group, &state, RenderViewFrame{}, lights, &Shader{}, nil, &staticPassInputs{}) {
				t.Fatal("failed to prepare caster")
			}
			want := before + 1
			if update == partial {
				want = before
			}
			if state.geometry.culled != (update == partial) || g.passes.geometry.ShadowStaticDispatches != want ||
				len(g.static.jobs) != want || len(g.static.shadows[0].dispatches) != want {
				t.Fatalf("stale draw, dispatch or feedback for repair %+v", update)
			}
		}
	}
}

func TestStaticShadowDiagonalUnion(t *testing.T) {
	// Tiny casters centered on each page plus one spanning both strips.
	// The last box covers the same area but fails the shared depth test.
	const side = lightDepthMapWidth / shadowPageSize
	const count = side*side + 2
	idx, err := scene_visibility.BuildFrom(count, func(i int) scene_visibility.Placement {
		if i >= side*side {
			return scene_visibility.Placement{Center: matrix.Vec3{0, 0, matrix.Float(i-side*side) * 4}, Extent: matrix.Vec3{1, 1, .1}}
		}
		return scene_visibility.Placement{Center: matrix.Vec3{matrix.Float(2*(i%side)+1)/side - 1, matrix.Float(2*(i/side)+1)/side - 1, .5}}
	})
	if err != nil {
		t.Fatal(err)
	}
	const stride = 20
	batches, err := idx.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry {
		return scene_visibility.DrawGeometry{IndexCount: 3}
	}, stride)
	if err != nil {
		t.Fatal(err)
	}
	var shader []byte
	if os.Getenv("KAIJU_TEST_VULKAN") == "1" {
		shader, err = os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/spv/scene_cells.comp.spv")
		if err != nil {
			t.Fatal(err)
		}
	}
	src := StaticInstances{models: make([]matrix.Mat4, count), index: idx}
	a, z := idx.NewView(), idx.NewView()
	for b := range batches {
		b.PackSourceTail(stride - 16)
		for i, id := range b.PlacementIDs() {
			src.models[id][0] = matrix.Float(id + 1)
			b.Records()[16*i] = floatWord(src.models[id][0])
		}
		f := staticInstanceFrame{batch: b}
		key := staticInstanceKey{indexCount: 3}
		tail := []uint32{42}
		base := staticShadowKey{matrix: matrix.Mat4Identity()}
		for _, delta := range [][2]int{{1, 2}, {1, -2}, {1, 0}, {-1, 2}, {-1, -2}} {
			next := base
			next.matrix[12], next.matrix[13] = matrix.Float(delta[0])*2/side, matrix.Float(delta[1])*2/side
			update := shadowStrip(base, next)
			key.shadowFrusta(base.matrix, update)
			if !f.update(key, tail) || f.update(key, tail) {
				t.Fatalf("incorrect strip cache reuse for %v", delta)
			}
			if shader != nil {
				if err := offscreen.Run(shader, b.Words, b.GroupsX, b.GroupsY); err != nil {
					t.Fatal(err)
				}
			} else {
				if n := testing.AllocsPerRun(50, func() {
					var other scene_visibility.Result
					if key.twoStrips {
						other = z.Cull(key.otherFrustum())
					}
					f.compactCPU(&src, a.Cull(key.frustum), other, 0, stride)
				}); n != 0 {
					t.Fatalf("strip union allocated %g", n)
				}
			}
			n := int(b.Words[b.CommandOffset(0)+1])
			if n != update.pages()+1 {
				t.Fatalf("scroll %v selected %d casters, want %d", delta, n, update.pages()+1)
			}
			var seen [count]bool
			dst := b.Words[b.InstanceOffset(0):]
			for i := range n {
				id := int(math.Float32frombits(dst[stride*i])) - 1
				if id < 0 || id >= count || seen[id] || dst[stride*i+16] != 42 {
					t.Fatalf("scroll %v duplicated or corrupted caster %d", delta, id)
				}
				seen[id] = true
			}
			for id, got := range seen {
				x, y := id%side, id/side
				want := id == side*side || (id < side*side && (x < delta[0] || x >= side+delta[0] || y < delta[1] || y >= side+delta[1]))
				if got != want {
					t.Fatalf("scroll %v caster %d visibility %t, want %t", delta, id, got, want)
				}
			}
		}
	}
}

func TestResidentStaticStreamTracksLastWriter(t *testing.T) {
	idx, err := scene_visibility.Build([]scene_visibility.Placement{{}})
	if err != nil {
		t.Fatal(err)
	}
	batches, err := idx.DrawBatches([]geometry.Frustum{{}}, func(uint32) scene_visibility.DrawGeometry { return scene_visibility.DrawGeometry{IndexCount: 3} }, 20)
	if err != nil {
		t.Fatal(err)
	}
	for b := range batches {
		b.PackSourceTail(4)
		ch := staticInstanceChunk{resident: &geometryBlock{}}
		a, z := &ch.frames[0], &ch.frames[1]
		for _, f := range []*staticInstanceFrame{a, z} {
			f.chunk = &ch
			f.batch = scene_visibility.CellBatch{Words: slices.Clone(b.Words), GroupsY: 1}
		}
		key := staticInstanceKey{indexCount: 3}
		tail := []uint32{12}
		a.update(key, tail)
		ch.latest = a
		if a.update(key, tail) {
			t.Fatal("unchanged resident stream dispatched again")
		}
		z.update(key, []uint32{13})
		ch.latest = z
		if !a.update(key, tail) {
			t.Fatal("reused stale material after another slot wrote the stream")
		}
		moved := key
		moved.detail.Eye[0] = 9
		z.update(moved, tail)
		if !a.update(key, tail) {
			t.Fatal("reused stale camera after another slot wrote the stream")
		}
	}
}
