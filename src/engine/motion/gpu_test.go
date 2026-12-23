package motion

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestGPUPaintRuns(t *testing.T) {
	var image, atlas rendering.Texture
	tris := []triangle{
		{ink: ink{kind: iMesh}},
		{ink: ink{kind: iEllipse, gradient: 2}},
		{ink: ink{kind: iRect, blend: Additive}},
		{ink: ink{kind: iImage, tex: &image}},
		{ink: ink{kind: iText, tex: &atlas}},
		{ink: ink{kind: iText, tex: &atlas}},
		{ink: ink{kind: iImage, tex: &image}},
	}
	for i, want := range []int{2, 1, 1, 2, 1} {
		if n := batchLength(tris); n != want {
			t.Fatalf("paint run %d: got %d triangles, want %d", i, n, want)
		}
		tris = tris[want:]
	}
	if batchLength(make([]triangle, batchTriangles+1)) != batchTriangles {
		t.Fatal("oversized batch")
	}
}

func TestHideRetainsCanvas(t *testing.T) {
	c := New(64, 64)
	c.Circle(30, 30, 5).ID("dot")
	c.gpu.batches = []gpuBatch{{instance: &gpuInstance{}}, {instance: &gpuInstance{}}}
	c.Hide()
	if c.Find("dot") == nil || len(c.gpu.batches) != 2 || c.gpu.batches[0].instance.IsInView() || c.gpu.batches[1].instance.IsInView() {
		t.Fatal("hide should retain the shapes and deactivate all batches")
	}
}

func TestGPUReuse(t *testing.T) {
	b := gpuBatch{vertices: make([]rendering.Vertex, 6)}
	tris := []triangle{
		{ink: ink{kind: iEllipse, half: matrix.Vec2{12, 40}, stroke: 1, gradient: 2, blur: 3, blend: Multiply}},
		{ink: ink{kind: iMesh, a: matrix.ColorRed()}},
	}
	tris[0].v[0] = vertex{pos: matrix.Vec2{50, 20}, coverage: .4, grad: matrix.Vec2{.25, .5}}
	if !b.write(tris) || b.write(tris) {
		t.Fatal("identical frames should upload just once")
	}
	v := b.vertices[0]
	if v.Position != (matrix.Vec3{50, 20, .4}) || v.Normal != (matrix.Vec3{2, 2, 2}) ||
		v.JointWeights != (matrix.Vec4{12, 40, 0, 1}) || v.MorphTarget != (matrix.Vec3{.25, .5, 3}) {
		t.Fatal("motion.vert attributes", v)
	}
	tris[0].ink.radius++
	if !b.write(tris) || !b.write(tris[:1]) {
		t.Fatal("changed and shortened frames must both upload")
	}
	for _, v := range b.vertices[3:] {
		if v != (rendering.Vertex{}) {
			t.Fatal("shorter frame left stale geometry")
		}
	}
	if allocs := testing.AllocsPerRun(100, func() { b.write(tris) }); allocs != 0 {
		t.Fatalf("reused batch allocated %v times", allocs)
	}
}

// Exercise a full streaming batch without requiring a Vulkan device.
func BenchmarkGPUPack(b *testing.B) {
	batch := gpuBatch{vertices: make([]rendering.Vertex, 3*batchTriangles)}
	tris := make([]triangle, batchTriangles)
	for i := range tris {
		tris[i].ink = ink{kind: iRect, half: matrix.Vec2{5, 10}, radius: 3}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for frame := 0; frame < b.N; frame++ {
		for j := range tris {
			tris[j].ink.radius = matrix.Float(frame % 4)
		}
		batch.write(tris)
	}
}
