package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestGeometryDebugWorldPosition(t *testing.T) {
	const width, height = 1440, 900
	view := matrix.Mat4LookAt(matrix.Vec3{6, 5, 15}, matrix.Vec3{1, 3, 0}, matrix.Vec3Up())
	var perspective, ortho matrix.Mat4
	perspective.Perspective(matrix.Deg2Rad(60), width/matrix.Float(height), .01, 1000)
	ortho.Orthographic(-10, 10, -6, 6, .01, 1000)
	for _, projection := range []matrix.Mat4{perspective, ortho} {
		toWorld := geometryRasterToWorld(view, projection, width, height)
		for _, point := range []matrix.Vec3{{3, 4, -2}, {-1, -.5, 2}} {
			clip := matrix.Mat4MultiplyVec4(projection, matrix.Mat4MultiplyVec4(view, point.AsVec4()))
			// Reproduce gl_FragCoord.xyz / gl_FragCoord.w in the debug shader.
			w := 1 / clip[3]
			pixel := matrix.Vec3{(clip[0]*w + 1) * width / 2, (clip[1]*w + 1) * height / 2, clip[2] * w}
			if got := toWorld.TransformPoint(pixel.Scale(1 / w)); !matrix.Vec3ApproxTo(got, point, .0001) {
				t.Errorf("reconstructed %v, want %v", got, point)
			}
		}
	}
}

func TestGeometryProjectedError(t *testing.T) {
	p := geometryProjection{forward: matrix.Vec3{0, 0, -1}, near: .5, pixelScale: 100}
	g := vg.Group{Center: matrix.Vec3{20, 0, -12}, Radius: 2, Error: .5}
	m := matrix.Mat4Identity()
	if got := p.pixels(g, m, geometryScale(m)); got != 5 {
		t.Fatalf("off-axis depth = %v", got)
	}
	m.Scale(matrix.Vec3{3, 2, 1})
	if got := p.pixels(g, m, geometryScale(m)); got != 25 {
		t.Fatalf("nonuniform scale = %v", got)
	}
	p.ortho = true
	if got := p.pixels(g, m, geometryScale(m)); got != 150 {
		t.Fatalf("orthographic = %v", got)
	}
	p.ortho = false
	g.Center = matrix.Vec3{}
	if got := p.pixels(g, m, geometryScale(m)); got != 300 {
		t.Fatalf("near plane = %v", got)
	}
}

func selectionFixture(t *testing.T) *Mesh {
	t.Helper()
	verts := append(testVerts(), Vertex{Position: matrix.Vec3{0, 1, 0}}, Vertex{Position: matrix.Vec3{1, 0, 1}})
	indices := []uint32{0, 1, 2, 2, 3, 0}
	h := &vg.Hierarchy{Groups: []vg.Group{
		{Error: 1, Clusters: []vg.Cluster{{Refined: -1, Count: 3}, {Refined: -1, First: 3, Count: 3}}},
		{Error: 1, Depth: 1, Clusters: []vg.Cluster{{Refined: 0, First: 6, Count: 3}}},
	}, Indices: []uint32{0, 1, 2, 2, 3, 0, 0, 1, 2}}
	if err := h.Validate(len(verts)); err != nil {
		t.Fatal(err)
	}
	return prepareGeometryMesh("test", verts, indices, h)
}

func TestGeometryViewsPagesAndInstancing(t *testing.T) {
	m := selectionFixture(t)
	a := m.virtual
	if len(m.pendingIndexes) != 3 || len(m.pendingVerts) != 3 {
		t.Fatal("expected only pinned geometry")
	}
	pool := geometryPool{settings: vg.DefaultSettings(), frame: 1}
	model := matrix.Mat4Identity()
	model[14] = -3
	near := geometryProjection{pixelScale: 10, forward: matrix.Vec3{0, 0, -1}}
	state := geometryDrawState{models: []matrix.Mat4{model, model}}
	stats := state.selectRanges(&pool, a, near, GeometryShaded, false)
	if stats.Triangles != 2 || len(pool.queue) != 1 || len(state.ranges) != 1 || state.ranges[0].instances != 2 {
		t.Fatalf("cold cut: %+v ranges %v", stats, state.ranges)
	}
	// Use a real suballocator with CPU-backed test memory. No Vulkan calls.
	block := &geometryBlock{mapped: make([]byte, 1024), free: []geometrySpan{{0, 1024}}}
	pool.blocks = []*geometryBlock{block}
	pool.beginFrame(&GPUDevice{}, pool.settings)
	stats = state.selectRanges(&pool, a, near, GeometryClusters, false)
	if stats.Triangles != 4 || stats.ResidentPages != 2 || len(state.ranges) != 2 || state.ranges[0].color == state.ranges[1].color {
		t.Fatalf("cluster view: %+v %v", stats, state.ranges)
	}
	far := near
	far.eye[2] = 20
	other := geometryDrawState{models: []matrix.Mat4{model}}
	if got := other.selectRanges(&pool, a, far, GeometryDetail, false); got.Triangles != 1 || state.ranges[0].page != &a.pages[0] {
		t.Fatalf("independent views: %+v", got)
	}
	state.models[1][14] = -30
	stats = state.selectRanges(&pool, a, near, GeometryShaded, false)
	if stats.Triangles != 3 || len(state.ranges) != 2 || state.ranges[1].instance != 1 || state.ranges[1].page != &a.pages[1] {
		t.Fatalf("per-instance selection: %+v %v", stats, state.ranges)
	}
}

func TestGeometryCulledInstanceDoesNotStream(t *testing.T) {
	a := selectionFixture(t).virtual
	pool := geometryPool{settings: vg.DefaultSettings(), frame: 1}
	p := geometryProjection{pixelScale: 10, ortho: true}
	p.frustum.ExtractPlanes(matrix.Mat4Identity())
	outside := matrix.Mat4Identity()
	outside[12] = 10
	state := geometryDrawState{models: []matrix.Mat4{outside}}
	if got := state.selectRanges(&pool, a, p, GeometryShaded, false); !state.culled || got.Triangles != 0 || len(pool.queue) != 0 {
		t.Fatalf("offscreen draw: %+v", got)
	}
	state.models = append(state.models, matrix.Mat4Identity())
	if got := state.selectRanges(&pool, a, p, GeometryShaded, false); state.culled || got.Triangles != 1 || len(pool.queue) != 1 || state.ranges[0].instance != 1 {
		t.Fatalf("mixed visibility: %+v", got)
	}
}

func TestGeometryPressureProtectsInflightRanges(t *testing.T) {
	b := &geometryBlock{}
	recent := &geometryPage{block: b, offset: 0, size: 128, last: 2}
	old := &geometryPage{block: b, offset: 128, size: 128, last: 1}
	p := geometryPool{frame: maxFramesInFlight + 1, settings: vg.Settings{MemoryBudgetMiB: 1}, allocated: 1 << 20, blocks: []*geometryBlock{b}, resident: map[*geometryPage]struct{}{old: {}, recent: {}}}
	if got, offset := p.allocate(nil, 64); got != b || offset != 128 || old.block != nil {
		t.Fatal("expected oldest safe region")
	}
	if got, _ := p.allocate(nil, 128); got != nil || recent.block == nil {
		t.Fatal("overwrote in-flight range")
	}
	b.release(128, 64)
	b.release(0, 128)
	if !slices.Equal(b.free, []geometrySpan{{0, 256}}) {
		t.Fatalf("fragmented free list: %v", b.free)
	}
}

func TestGeometrySettingsAndMutableMeshFallback(t *testing.T) {
	s := vg.DefaultSettings()
	if s.Eligible("", 8191) || !s.Eligible("", 8192) || s.Eligible("Disabled", 9000) {
		t.Fatal("automatic eligibility")
	}
	s.Enabled = false
	if s.Eligible("", 8192) || !s.Eligible("Enabled", 1) {
		t.Fatal("override ignored")
	}
	m := selectionFixture(t)
	cache := NewMeshCache(nil, nil)
	cache.AddMesh(m)
	cache.UpdateMeshVertices(m.key, m.virtual.vertices)
	replacement := cache.refresh[m]
	if replacement == nil || replacement.virtual != nil || len(replacement.pendingIndexes) != 6 {
		t.Fatal("vertex update must switch back to source topology")
	}
}
