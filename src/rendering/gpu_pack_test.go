package rendering

import (
	"math"
	"reflect"
	"testing"
	"unsafe"

	"kaijuengine.com/matrix"
)

// Layout assertions must follow the wire record, including any implicit CPU
// padding that disappears when matrix.Float is narrowed.
func packedSize(v any) uintptr { return uintptr(newGPUPackPlan(reflect.TypeOf(v)).size) }

func packedOffset(v any, cpuOffset uintptr) uintptr {
	p := newGPUPackPlan(reflect.TypeOf(v))
	var words uintptr
	for _, r := range p.runs {
		stride := uintptr(4)
		if r.narrow {
			stride = 8
		}
		if cpuOffset >= r.offset && cpuOffset < r.offset+uintptr(r.count)*stride {
			return 4 * (words + (cpuOffset-r.offset)/stride)
		}
		words += uintptr(r.count)
	}
	panic("CPU offset outside GPU record")
}

func TestGlobalUniformPacking(t *testing.T) {
	var u viewportShaderData
	u.View[15] = 1.125
	u.CameraPosition[1] = 2.5
	u.Time = 66
	u.ShadowOrigins = 0xaffe8000
	u.LightInfos[2].Direction[1] = 6.25
	u.LightInfos[2].ShadowIndex = -1
	u.Post.Cube[215] = 0xaf800004
	u.PixelRect[2] = 0.75
	u.display.Background[3] = -1
	if globalUniformBytes != 16240 || viewportUniformBytes != 16304 {
		t.Fatalf("global/viewport sizes %d/%d", globalUniformBytes, viewportUniformBytes)
	}
	var dst [16304/4 + 1]uint32
	dst[16304/4] = 0xfeedbeef
	viewportUniformLayout.pack(unsafe.Pointer(&dst), unsafe.Pointer(&u))
	for i, w := range map[int]uint32{
		60: math.Float32bits(1.125), 260: math.Float32bits(2.5), 284: math.Float32bits(66),
		300: 0xaffe8000, 320 + 416*20 + 112*2 + 20: math.Float32bits(6.25), 320 + 416*20 + 112*2 + 96: 0xffffffff,
		16220: 0xaf800004, 16232: math.Float32bits(0.75), 16300: math.Float32bits(-1), 16304: 0xfeedbeef,
	} {
		if dst[i/4] != w {
			t.Errorf("byte %d: got %#x, want %#x", i, dst[i/4], w)
		}
	}
}

func TestVertexPacking(t *testing.T) {
	v := Vertex{Position: matrix.Vec3{1, 2, 3}, Normal: matrix.Vec3{-1, 0, 1}, Tangent: matrix.Vec4{4, 5, 6, 7}, UV0: matrix.Vec2{.5, .25}, Color: matrix.Color{.3, .4, .5, .6}, JointIds: matrix.Vec4i{-1, 200000001, 1, 2}, JointWeights: matrix.Vec4{.25, .5, .125, .125}, MorphTarget: matrix.Vec3{-3, -4, 1}}
	if geometryStride != 108 {
		t.Fatalf("vertex stride %d", geometryStride)
	}
	a := []Vertex{v, {}}
	p := new(deformUploadQueue).packVertices(a)
	got := cpuVertices(p)
	if got[0] != v || got[1] != (Vertex{}) {
		t.Fatalf("vertex readback %v", got)
	}
}

func BenchmarkGlobalUniformPacking(b *testing.B) {
	var data GlobalShaderData
	dst := make([]uint32, globalUniformBytes/4)
	b.SetBytes(int64(globalUniformBytes))
	b.ReportAllocs()
	for b.Loop() {
		globalUniformLayout.pack(unsafe.Pointer(&dst[0]), unsafe.Pointer(&data))
	}
}

func TestUniformMappingFlush(t *testing.T) {
	var u viewUniforms
	var packed [16304/4 + 1]uint32
	packed[16304/4] = 0xfeedbeef
	u.mapped[0] = unsafe.Pointer(&packed)
	u.stageUniforms(0)
	global := (*GlobalShaderData)(u.mapped[0])
	global.View[15] = 1.125
	global.ShadowOrigins = 0xaffe8000
	u.flushUniforms(0)
	if packed[60/4] != math.Float32bits(1.125) || packed[300/4] != 0xaffe8000 || packed[16304/4] != 0xfeedbeef {
		t.Fatalf("mapped uniform data %x, %x, sentinel %x", packed[60/4], packed[300/4], packed[16304/4])
	}
	global.ShadowOrigins = 2
	u.flushUniforms(0)
	if packed[300/4] != 2 {
		t.Fatal("late changes did not reach mapped memory")
	}
}

func BenchmarkVertexPacking(b *testing.B) {
	const count = 4096
	vertices := make([]Vertex, count)
	packed := make([]gpuVertex, count)
	b.SetBytes(int64(count * geometryStride))
	b.ReportAllocs()
	for b.Loop() {
		copyGPUVertices(packed, vertices)
	}
}
