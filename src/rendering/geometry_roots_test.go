// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

func TestRootPlanesShearAndReflection(t *testing.T) {
	var f geometry.Frustum
	f.ExtractPlanes(matrix.Mat4Identity())
	model := matrix.Mat4Identity()
	model[0], model[4], model[12] = -2, 3, 4
	var planes rootPlanes
	planes.set(&f, model)
	// The extreme corner maps exactly to x=1 at the right clip edge.
	b := geometry.AABB{Extent: matrix.Vec3{.75, .5, .25}}
	if !planes.visible(b) {
		t.Fatal("dropped a touching box")
	}
	b.Center[0] = -.01
	if planes.visible(b) {
		t.Fatal("outside reflected box survived")
	}
}

func TestRootCutAndReuse(t *testing.T) {
	const step = skyClusterIndices
	const count = 2*step + 3
	boxes := []geometry.AABB{{}, {Center: matrix.Vec3{4, 0, 0}}, {}}
	mesh := &Mesh{sky: &skySurface{clusters: boxes, indices: make([]uint32, count)},
		virtual: &virtualMesh{rootsOnly: true, sourceTriangles: count / 3, pages: make([]geometryPage, 1),
			h: &vg.Hierarchy{Groups: []vg.Group{{Clusters: []vg.Cluster{{Count: step}, {First: step, Count: step}, {First: 2 * step, Count: 3}}}}}}}
	var p geometryProjection
	p.frustum.ExtractPlanes(matrix.Mat4Identity())
	s := geometryDrawState{models: []matrix.Mat4{matrix.Mat4Identity()}}
	for i := range 2 {
		stats := s.cachedRootRanges(mesh, p)
		if len(s.ranges) != 2 || s.ranges[0].first != 0 || s.ranges[0].count != step || s.ranges[1].first != 2*step || s.ranges[1].count != 3 ||
			stats.Clusters != 2 || stats.Triangles != step/3+1 || s.culled {
			t.Fatalf("iteration %d: ranges %+v stats %+v", i, s.ranges, stats)
		}
		// A later selection may reuse and overwrite the frame scratch slice.
		s.ranges[0].first = 11
	}
	s.models[0][12] = 3
	if s.cachedRootRanges(mesh, p).Triangles != 0 || !s.culled {
		t.Fatal("stale model")
	}
	s.models[0][12] = 0
	p.twoStrips = true
	p.otherSides = [4]matrix.Float{-3, 5, 1, 1}
	s.models = append(s.models, matrix.Mat4Identity())
	stats := s.cachedRootRanges(mesh, p)
	if len(s.ranges) != 1 || s.ranges[0].instances != 2 || s.ranges[0].count != count || stats.Triangles != 2*count/3 {
		t.Fatalf("second strip or instance missing: %+v", s.ranges)
	}
	p.otherSides[1] = 3
	if s.cachedRootRanges(mesh, p).Triangles != 2*(step+3)/3 {
		t.Fatal("stale second strip")
	}
}

func TestRootFrustumPairs(t *testing.T) {
	// One visible half keeps the first pair. The middle pair is hidden,
	// and the final triangle must survive as an unpaired cluster.
	const step = skyClusterIndices
	ids := make([]uint32, 4*step+3)
	for i := range 4 * step {
		if i < step || i >= 2*step {
			ids[i] = 1
		}
	}
	m := &Mesh{virtual: &virtualMesh{rootsOnly: true, pages: make([]geometryPage, 1), h: &vg.Hierarchy{}}}
	m.setVisibilityGeometry([]Vertex{{}, {Position: matrix.Vec3{4, 0, 0}}}, ids)
	if len(m.sky.clusters) != 5 || len(m.sky.pairs) != 3 {
		t.Fatal("unexpected CPU or GPU cluster count")
	}
	var p geometryProjection
	p.frustum.ExtractPlanes(matrix.Mat4Identity())
	s := geometryDrawState{models: []matrix.Mat4{matrix.Mat4Identity()}}
	s.cachedRootRanges(m, p)
	if len(s.ranges) != 2 || s.ranges[0].first != 0 || s.ranges[0].count != 2*step ||
		s.ranges[1].first != 4*step || s.ranges[1].count != 3 {
		t.Fatalf("incorrect paired ranges %+v", s.ranges)
	}
}

func TestRootOccluderSpans(t *testing.T) {
	indices := make([]uint32, 2*skyClusterIndices+3)
	copy(indices, []uint32{0, 1, 2})
	copy(indices[2*skyClusterIndices:], []uint32{0, 2, 1})
	mesh := &Mesh{bounds: geometry.AABB{Extent: matrix.Vec3One()}, sky: &skySurface{
		points: []matrix.Vec3{{}, {1, 0, 0}, {0, 1, 0}}, indices: indices}}
	large, table := rootOccluders(mesh, indices)
	if !slices.Equal(large, []uint32{0, 1, 2, 0, 2, 1}) || !slices.Equal(table.offsets, []uint32{0, 3, 3, 6}) {
		t.Fatalf("occluder spans %v %+v", large, table)
	}
}

func TestOffscreenShadowBaseIsolation(t *testing.T) {
	var scroll gpuShadowScroll
	secondary := scroll.baseFor(0, true)
	if secondary == nil {
		t.Fatal("missing secondary view cache")
	}
	secondary.valid = true
	for split := range MaxCascades {
		if scroll.baseFor(split, false).valid {
			t.Fatalf("secondary view overwrote main cascade %d", split)
		}
		if split != 0 && scroll.baseFor(split, true) != nil {
			t.Fatal("offscreen cache should only retain the nearest split")
		}
	}
	if !scroll.baseFor(0, true).valid {
		t.Fatal("lost the secondary depth between main draws")
	}
}

func TestShadowBaseRevision(t *testing.T) {
	var c casterHistory
	if c.classify(0, true) || !c.classify(0, true) || c.classify(1, true) || c.classify(1, false) {
		t.Fatal("only repeated rigid placements qualify")
	}
}

func TestRootCutCoversJitter(t *testing.T) {
	var p geometryProjection
	p.frustum.ExtractPlanes(matrix.Mat4Identity())
	p.padRootFrustum(1280, 720)
	var planes rootPlanes
	planes.set(&p.frustum, matrix.Mat4Identity())
	if !planes.visible(geometry.AABB{Center: matrix.Vec3{1.001, -1.002, 0}}) ||
		planes.visible(geometry.AABB{Center: matrix.Vec3{1.01, 0, 0}}) {
		t.Fatal("expected a pixel of guard space around the unjittered frustum")
	}
}

func TestRootVertexStreams(t *testing.T) {
	v := []Vertex{{}, {Position: matrix.Vec3{3, 5, 7}, Normal: matrix.Vec3{1, 0, 0},
		UV0: matrix.Vec2{.25, .5}, Color: matrix.Color{.25, .5, .75, 1}, Tangent: matrix.Vec4{4, 3, 2, 1}}}
	layout := rigidLayout(len(v))
	data := make([]byte, layout.offset+layout.bytes)
	batch := meshUploadBatch{staging: &geometryBlock{mapped: data, capacity: len(data)}}
	batch.stage(nil, v, shadowStream{}, layout)
	full := unsafe.Slice((*gpuVertex)(unsafe.Pointer(&data[0])), len(v))
	packed := unsafe.Slice((*rigidVertex)(unsafe.Pointer(&data[layout.offset])), len(v))
	if batch.used != len(data) || full[1].Tangent[0] != 4 || unsafe.Sizeof(packed[0]) != 48 ||
		packed[1] != (rigidVertex{[3]float32{3, 5, 7}, [3]float32{1, 0, 0}, [2]float32{.25, .5}, v[1].Color}) {
		t.Fatalf("incorrect rigid stream %+v", packed)
	}
}
