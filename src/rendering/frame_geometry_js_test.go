// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestWebRigidRootRanges(t *testing.T) {
	const n = skyClusterIndices + 3
	m := &Mesh{
		sky: &skySurface{indices: make([]uint32, n), clusters: []geometry.AABB{{Center: matrix.Vec3{4, 0, 0}}, {}}},
		virtual: &virtualMesh{rootsOnly: true, sourceTriangles: n / 3, pages: make([]geometryPage, 1),
			h: &vg.Hierarchy{Groups: []vg.Group{{Clusters: []vg.Cluster{{Count: n}}}}}},
	}
	m.MeshId.indexCount = n
	mat := &Material{renderPass: &RenderPass{}, Shader: &Shader{}}
	mat.renderPass.construction.Name = "opaque"
	mat.Shader.data.Vertex, mat.Shader.data.Fragment = "pbr.vert.spv", "pbr_opaque.frag.spv"
	group := DrawInstanceGroup{Mesh: m, MaterialInstance: mat, Layer: RenderLayerWorld}
	var device GPUDevice
	device.LogicalDevice.backend = new(webGPU)
	v := new(RenderView)
	v.geometry.projection.pixelScale = 1
	v.geometry.projection.frustum.ExtractPlanes(matrix.Mat4Identity())
	s := new(DrawInstanceViewState)
	s.visibleCount = 1
	s.geometry.models = []matrix.Mat4{matrix.Mat4Identity()}
	for range 2 {
		device.prepareGeometry(&group, s, RenderViewFrame{View: v}, LightsForRender{}, false)
		r := s.geometry.ranges
		if !s.geometry.usingRoots || len(s.geometry.indirect) != 0 || len(r) != 1 ||
			r[0].first != skyClusterIndices || r[0].count != 3 || r[0].page != &m.virtual.pages[0] {
			t.Fatalf("unexpected WebGPU root cut: %+v", r)
		}
	}
}

func TestWebStaticGeometryLayout(t *testing.T) {
	var b webGPU
	v := []Vertex{{
		Position: matrix.Vec3{4.3, -12.52, 37.02}, Normal: matrix.Vec3{.125, -.25, .75},
		Tangent: matrix.Vec4{1, 2, 3, 4}, UV0: matrix.Vec2{2.2, -1.4},
		Color: matrix.Color{.000001, -.3, .865, 2},
	}}
	full := webBytes(b.deform.packVertices(v))
	want := append(append([]byte{}, full[:24]...), full[40:64]...)
	if got := b.staticVertices(v, nil, 0); !bytes.Equal(got, want) {
		t.Fatalf("position, normal, UV or color lost precision: %x", got)
	}
	indices := []uint32{0, 0, 0}
	for offset := 0; offset < 8*geometryStride; offset += geometryStride {
		base := (offset + webStaticStride - 1) / webStaticStride
		packed := b.staticVertices(v, indices, base)
		start := base * webStaticStride
		if start < offset || start+len(packed) > offset+geometryPageSize(len(v), len(indices)) {
			t.Fatalf("page at %d escaped its allocation", offset)
		}
		for i := range indices {
			if binary.LittleEndian.Uint32(packed[webStaticStride+i*4:]) != uint32(base) {
				t.Fatal("incorrect page index rebase")
			}
		}
	}
}

func TestWebStaticShader(t *testing.T) {
	const varying = "struct Output { @location(2) uv: vec2f, }"
	code := webMeshBindings + varying
	packed, ok := webStaticShader(code)
	if !ok || !strings.Contains(packed, varying) || strings.Contains(packed, "@location(5)") ||
		!strings.Contains(packed, "@location(4) color: vec4f") {
		t.Fatal("unexpected packed shader layout")
	}
	for _, suffix := range []string{webSunVisibility, "// lighting.\r\n// mesh.weights", "let a = x / y; // mesh.tangent"} {
		if packed, ok := webStaticShader(code + suffix); !ok || !strings.HasSuffix(packed, suffix) {
			t.Fatal("lighting or comments forced the full mesh")
		}
	}
	for _, original := range []string{
		code + webSkin, code + "mesh. tangent", code + "mesh.morph.z", code + "m.weights",
		code + "// unused.\r\nmesh.weights", code + "mesh.// comment\ntangent",
		code + "mesh./* comment */weights", "struct Mesh {custom: vec4f}",
	} {
		if got, ok := webStaticShader(original); ok || got != original {
			t.Fatal("changed shader with incompatible vertex inputs")
		}
	}
}

// The root covers half a square. Only the detail page covers the lower left.
// Draw two placements with distinct tints and projected errors to exercise
// both instancing and nonzero firstInstance when their cuts differ.
func testWebGPUGeometry(t *testing.T, b *webGPU) {
	t.Helper()
	device := new(GPUDevice)
	device.LogicalDevice.backend = b
	a := selectionFixture(t).virtual
	verts := []Vertex{
		{Position: matrix.Vec3{-1, -1, 0}}, {Position: matrix.Vec3{1, -1, 0}},
		{Position: matrix.Vec3{1, 1, 0}}, {Position: matrix.Vec3{-1, 1, 0}},
	}
	for i := range verts {
		verts[i].Color = matrix.ColorWhite()
	}
	for i := range a.h.Groups {
		a.h.Groups[i].Radius = 2
	}
	db := testGeometryArchive{entries: make(map[string][]byte)}
	a.h.ArchiveEntries("square", 0, verts, func(k string, v []byte) { db.entries[k] = v })
	cache := NewMeshCache(device, db)
	device.Painter.caches = combinedTargetTestCaches{meshCache: &cache}
	defer cache.Destroy()
	settings := cache.GeometrySettings()
	settings.PixelError, settings.MemoryBudgetMiB = 6, 1
	cache.SetGeometrySettings(settings)
	reads := 0
	mesh, err := cache.ArchivedGeometry("square", func() ([]Vertex, []uint32, error) {
		reads++
		return verts, a.indices, nil
	})
	if err != nil || mesh == nil {
		t.Fatal("opening archived mesh", err)
	}
	cache.ProcessPending()
	cam := cameras.NewStandardCameraOrthographic(2, 2, 32, 32, matrix.Vec3{})
	v := newRenderView(RenderViewOptions{Camera: cam, LayerMask: RenderLayerWorld}, 0)
	globals, err := device.ensureGlobalUniformsForView(v)
	if err != nil {
		t.Fatal(err)
	}
	u := (*GlobalShaderData)(globals.mapped[0])
	u.View, u.Projection = matrix.Mat4Identity(), matrix.Mat4Identity()
	u.Projection[10] = -1
	sd := ShaderData{Name: "unlit", InstanceLayout: stockInstanceLayout("unlit")}
	mat := &Material{renderPass: &RenderPass{}, Shader: &Shader{data: sd.Compile()}}
	mat.renderPass.construction.Name = "opaque"
	mat.pipelineInfo.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	stride := int(sd.InstanceLayout.Stride)
	state := new(DrawInstanceViewState)
	f := &state.frameData
	f.visibleCount, f.ready = 2, true
	for i, scale := range []matrix.Float{.25, .5} {
		m := matrix.Mat4Identity()
		m.Scale(matrix.Vec3{scale, scale, scale})
		m[12], m[14] = matrix.Float(i)-.5, -.5
		f.models = append(f.models, m)
		record := make([]float32, stride/4)
		model := packMat4(m)
		copy(record, model[:])
		record[16+i], record[19] = 1, 1
		f.raw = append(f.raw, webBytes(record)...)
	}
	group := DrawInstanceGroup{Mesh: mesh, MaterialInstance: mat, instanceSize: stride,
		Layer: RenderLayerWorld, viewStates: map[*RenderView]*DrawInstanceViewState{v: state}}
	d := Drawings{renderPassGroups: []RenderPassGroup{{renderPass: mat.renderPass, layers: RenderLayerWorld,
		draws: []ShaderDraw{{material: mat, instanceGroups: []DrawInstanceGroup{group}}}}}}
	d.compilePasses()
	render := func(triangles int) []byte {
		t.Helper()
		if err := b.Begin(32, 32, [4]float32{}, nil); err != nil {
			t.Fatal(err)
		}
		if err := b.render(&d, device, []RenderViewFrame{newRenderViewFrame(v)}); err != nil {
			t.Fatal(err)
		}
		if err := b.End(); err != nil {
			t.Fatal(err)
		}
		pixels, _, _, err := b.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		if s := v.GeometryStats(); s.Triangles != triangles || s.SourceTriangles != 4 {
			t.Fatalf("want %d triangles, got %+v", triangles, s)
		}
		return pixels
	}
	const leftRoot, rightRoot, rightDetail = (13*32 + 10) * 4, (10*32 + 28) * 4, (20*32 + 18) * 4
	if raw := render(2); raw[leftRoot] != 255 || raw[rightRoot+1] != 255 || raw[rightDetail+1] != 0 || v.GeometryStats().PendingPages != 1 {
		t.Fatal("cold frame did not show both roots and request only the larger placement")
	}
	render(2) // Starts the archive read. The parent remains drawable.
	read := device.geometry.reads[&mesh.virtual.pages[0]]
	if read == nil {
		t.Fatal("missing detail read")
	}
	<-read.done
	if raw := render(3); raw[leftRoot] != 255 || raw[rightDetail+1] != 255 || reads != 0 {
		t.Fatal("expected detail on the second placement without reading the original mesh")
	}
	if s := device.GeometryStreamingStats(); s.UploadedPages != 1 || s.ResidentPages != 1 || s.PoolBytes != 1<<20 {
		t.Fatalf("unexpected detail pool %+v", s)
	}
	v.SetGeometryView(GeometryDetail)
	if raw := render(3); raw[rightDetail] != 255 || raw[rightDetail+1] > 35 {
		t.Fatal("detail overlay did not color the finest level red")
	}
	v.SetGeometryView(GeometryShaded)
	settings.PixelError = 10
	cache.SetGeometrySettings(settings)
	if raw := render(2); raw[rightDetail+1] != 0 {
		t.Fatal("relaxed error limit did not return to roots")
	}
	// The same geometry still needs full detail in the light projection.
	// Check the depth texture independently of the camera's coarse cut.
	sun := NewLight(device, nil, nil, LightTypeDirectional)
	sun.SetCastsShadows(true)
	sun.lightSpaceMatrix[0] = u.Projection
	globals.lights.values[0], globals.lights.count = sun, 1
	u.CascadeCount = 1
	u.VertLights[0], u.LightInfos[0] = sun.transformToGPULight(), sun.transformToGPULightInfo()
	u.LightInfos[0].ShadowIndex = 0
	depth := ShaderData{Name: "light_depth", InstanceLayout: stockInstanceLayout("light_depth")}
	caster := &Material{renderPass: &RenderPass{}, Shader: &Shader{data: depth.Compile()}}
	rp := &caster.renderPass.construction
	rp.Name, rp.Width, rp.Height = "light_offscreen", 32, 32
	caster.pipelineInfo.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	caster.pipelineInfo.DepthStencil.DepthTestEnable = true
	caster.pipelineInfo.DepthStencil.DepthWriteEnable = true
	caster.pipelineInfo.DepthStencil.DepthCompareOp = gpu_enums.CompareOpLess
	shadow := new(DrawInstanceViewState)
	shadow.frameData.visibleCount, shadow.frameData.ready = 1, true
	shadow.frameData.models = f.models[1:]
	shadow.frameData.raw = make([]byte, depth.InstanceLayout.Stride)
	model := packMat4(f.models[1])
	copy(shadow.frameData.raw, webBytes(model[:]))
	casters := DrawInstanceGroup{Mesh: mesh, MaterialInstance: caster, instanceSize: len(shadow.frameData.raw),
		Layer: RenderLayerWorld, viewStates: map[*RenderView]*DrawInstanceViewState{v: shadow}}
	d.renderPassGroups = append(d.renderPassGroups, RenderPassGroup{renderPass: caster.renderPass, layers: RenderLayerWorld,
		draws: []ShaderDraw{{material: caster, instanceGroups: []DrawInstanceGroup{casters}}}})
	d.compilePasses()
	render(2)
	if s := v.GeometryStats(); s.ShadowBatches != 1 || s.FullCascades != 1 {
		t.Fatalf("expected one refined directional shadow draw, got %+v", s)
	}
	z, err := b.readPixels(b.shadows[0], 0, 0, 32, 32)
	if err != nil || binary.LittleEndian.Uint16(z[rightDetail/2:]) >= 65535 {
		t.Fatalf("missing refined shadow: %v", err)
	}
	device.RequestGeometryFlush()
	render(2)
	if s := device.GeometryStreamingStats(); !s.Flushed || s.FlushedPages != 1 || s.ResidentPages != 0 {
		t.Fatalf("failed to flush detail %+v", s)
	}
	v.SetGeometryView(GeometryOriginal)
	if raw := render(4); raw[rightDetail+1] != 255 || reads != 1 {
		t.Fatal("original view did not draw the full mesh")
	}
}
