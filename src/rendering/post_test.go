package rendering

import (
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

func TestPostUniforms(t *testing.T) {
	var u GlobalShaderData
	if packedSize(u) > 16384 || packedOffset(u, unsafe.Offsetof(u.Post)) != 15296 || packedOffset(u.Post, unsafe.Offsetof(u.Post.Cube)) != 64 || packedSize(u.Post.Cube) != 54*16 {
		t.Fatalf("check std140 global layout: %d bytes, post offset %d", packedSize(u), packedOffset(u, unsafe.Offsetof(u.Post)))
	}
	var cache gradeCache
	p, _ := lighting.Preset("ultra")
	p.Post.Volumes[0] = lighting.PostVolume{Exposure: 3, Radius: 2, Saturation: 0, Tint: matrix.Vec3{1, 0, 0}}
	u.CameraPosition[0] = 1
	cache.apply(&u, p)
	if u.Post.Grade != (matrix.Vec4{2, .5, 1, 1}) || u.Post.Tint != (matrix.Vec4{1, .5, .5, 0}) {
		t.Fatal(u.Post.Grade, u.Post.Tint)
	}
	u.CameraPosition[0] = 3
	if alloc := testing.AllocsPerRun(100, func() { cache.apply(&u, p) }); alloc != 0 {
		t.Fatal("grade allocations", alloc)
	}
	if u.Post.Grade != (matrix.Vec4{1, 1, 1, 1}) {
		t.Fatal("grade leaked outside volume")
	}
	l := ShaderLayout{Binding: 9, Name: "postData", Source: "buffer", Type: "StorageBuffer"}
	if l.IsBuffer() {
		t.Fatal("postData must not allocate per-instance storage")
	}
}
