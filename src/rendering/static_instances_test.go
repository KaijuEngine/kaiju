package rendering

import (
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
)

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
		key := staticInstanceKey{frustum: f, indexCount: 2, direct: true}
		tail := []uint32{42, 43}
		if !frame.update(key, tail) || frame.update(key, tail) {
			t.Fatal("incorrect first slot reuse")
		}
		allocs := testing.AllocsPerRun(100, func() { frame.compactCPU(src, v.Cull(f), 0, 20) })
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
