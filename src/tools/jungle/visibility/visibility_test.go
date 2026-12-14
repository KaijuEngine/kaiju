// Package visibility exercises a two-pass opaque visibility buffer on an
// isolated static view. Projection and coarse binning are setup work. Only
// the GPU raster and resolve commands are replayed during idle measurements.
package visibility

import (
	"bytes"
	"math"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tools/jungle"
)

const (
	tileSize   = 8
	shift      = 20 // 12-bit instance, 20-bit local triangle
	background = ^uint32(0)
)

type vertex struct {
	x, y   int // signed 1/16-pixel coordinates
	invW   matrix.Float
	normal matrix.Vec3
	uv     matrix.Vec2
}

type instance struct {
	vertices []vertex
	indices  []uint32
}

type view struct {
	width, height int
	instances     []instance
}

func bits(v matrix.Float) uint32 { return math.Float32bits(float32(v)) }

// Stage one std430 buffer. The first five words are the shader header. All
// offsets are relative to data[] immediately after it. Position and attribute
// streams are separate so the visibility pass skips normals and UVs.
func (v view) stage(t *testing.T) []uint32 {
	t.Helper()
	nx, ny := (v.width+tileSize-1)/tileSize, (v.height+tileSize-1)/tileSize
	bins := make([][]uint32, nx*ny)
	if len(v.instances) >= 1<<(32-shift) || v.width > 1024 || v.height > 1024 {
		t.Fatal("view exceeds packed key or fixed-point raster bounds")
	}
	const header = 5
	buf := make([]uint32, header+3*len(v.instances))
	buf[0], buf[1] = uint32(v.width), uint32(v.height)
	offset := func() uint32 { return uint32(len(buf) - header) }
	for id, obj := range v.instances {
		if len(obj.indices)%3 != 0 || len(obj.indices)/3 > 1<<shift {
			t.Fatal("invalid triangle count")
		}
		base := header + id*3
		buf[base] = offset()
		buf = append(buf, obj.indices...)
		buf[base+1] = offset()
		for _, p := range obj.vertices {
			// Keep even a worst-case cross product in signed 32 bits.
			if p.x < -16383 || p.x > 16383 || p.y < -16383 || p.y > 16383 || !(p.invW > 0) {
				t.Fatalf("vertex outside unclipped fixture range: %+v", p)
			}
			buf = append(buf, uint32(p.x), uint32(p.y), bits(p.invW))
		}
		buf[base+2] = offset()
		for _, p := range obj.vertices {
			buf = append(buf, bits(p.normal[0]), bits(p.normal[1]), bits(p.normal[2]), bits(p.uv[0]), bits(p.uv[1]))
		}
		for i := 0; i < len(obj.indices); i += 3 {
			a, b, c := obj.vertices[obj.indices[i]], obj.vertices[obj.indices[i+1]], obj.vertices[obj.indices[i+2]]
			key := uint32(id<<shift | i/3)
			const side = tileSize * 16
			for y := max(0, min(a.y, b.y, c.y)/side); y <= min(ny-1, max(a.y, b.y, c.y)/side); y++ {
				for x := max(0, min(a.x, b.x, c.x)/side); x <= min(nx-1, max(a.x, b.x, c.x)/side); x++ {
					bins[y*nx+x] = append(bins[y*nx+x], key)
				}
			}
		}
	}
	buf[2] = offset()
	start := len(buf)
	buf = append(buf, make([]uint32, len(bins)+1)...)
	for i, bin := range bins {
		buf[start+i] = offset()
		buf = append(buf, bin...)
	}
	buf[start+len(bins)] = offset()
	buf[3] = offset()
	buf[4] = offset() + uint32(v.width*v.height*2)
	return append(buf, make([]uint32, v.width*v.height*3)...)
}

func (v view) checkGPU(t *testing.T) {
	t.Helper()
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for the visibility and resolve passes")
	}
	compile := func(mode string) offscreen.Pass {
		cmd := exec.Command("glslc", "-O", "-D"+mode, "visibility.comp", "-o", "-")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		code, err := cmd.Output()
		if err != nil {
			t.Fatalf("glslc: %v: %s", err, stderr.String())
		}
		return offscreen.Pass{SPIRV: code, GroupsX: uint32((v.width + 7) / 8), GroupsY: uint32((v.height + 7) / 8)}
	}
	passes := []offscreen.Pass{compile("VISIBILITY"), compile("RESOLVE")}
	buf := v.stage(t)
	const frames = 32
	err := offscreen.RunSequence(passes, buf, func(submit func() error) error {
		// Reclaim setup scratch synchronously before measuring. Leaving the
		// large mesh cook for the background scavenger can grow timer heaps.
		debug.FreeOSMemory()
		for range 12 {
			if err := submit(); err != nil {
				return err
			}
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for range frames {
			if err := submit(); err != nil {
				return err
			}
		}
		runtime.ReadMemStats(&after)
		t.Logf("%d idle submissions: %d Go allocations, %d bytes", frames, after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc)
		if before.Mallocs != after.Mallocs || before.TotalAlloc != after.TotalAlloc {
			t.Error("idle visibility submissions allocated")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reference, fragments := v.forward()
	data := buf[5:]
	vis, image := data[buf[3]:buf[4]], data[buf[4]:]
	covered, maxError := 0, 0
	for i, want := range reference {
		z := matrix.Float(math.Float32frombits(vis[2*i+1]))
		if vis[2*i] != want.key || !(matrix.Abs(z-want.depth) <= 1e-6) {
			t.Fatalf("(%d,%d) got key %#x depth %g, expected %#x %g", i%v.width, i/v.width, vis[2*i], z, want.key, want.depth)
		}
		if want.key != background {
			covered++
		}
		for shift := 0; shift < 32; shift += 8 {
			d := int(byte(image[i]>>shift)) - int(byte(want.color>>shift))
			maxError = max(maxError, d, -d)
			if maxError > 1 {
				t.Fatalf("(%d,%d) key %#x got RGBA %#x, expected %#x", i%v.width, i/v.width, want.key, image[i], want.color)
			}
		}
	}
	if covered == 0 || fragments <= covered {
		t.Fatal("fixture needs opaque overdraw")
	}
	t.Logf("%dx%d: %d covered fragments, %d visible samples, max RGBA8 error %d", v.width, v.height, fragments, covered, maxError)
}

func TestJunglePyramid(t *testing.T) {
	root := os.Getenv("KAIJU_JUNGLE")
	if root == "" || os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_JUNGLE and KAIJU_TEST_VULKAN=1 for the extracted pyramid")
	}
	s, err := jungle.OpenBenchmark(root)
	if err != nil {
		t.Fatal(err)
	}
	for id, m := range s.Meshes {
		if m.Name != "Pyramid_EmitterShell" || m.Triangles != 303580 {
			continue
		}
		vertices, indices, err := s.Geometry(id)
		if err != nil {
			t.Fatal(err)
		}
		// Match the isolated jungle-pyramid opening pose at half resolution.
		const width, height = 640, 360
		center := m.Low.Add(m.High).Scale(.5)
		a := matrix.Deg2Rad(matrix.Float(30))
		eye := center.Add(matrix.Vec3{matrix.Sin(a) * 64, 17, matrix.Cos(a) * 64})
		camera := matrix.Mat4LookAt(eye, center, matrix.Vec3Up())
		var projection matrix.Mat4
		projection.Perspective(matrix.Deg2Rad(matrix.Float(43)), matrix.Float(width)/height, .1, 180)
		obj := instance{vertices: make([]vertex, len(vertices)), indices: indices}
		for i, p := range vertices {
			clip := matrix.Mat4MultiplyVec4(projection, matrix.Mat4MultiplyVec4(camera, p.Position.AsVec4()))
			w := 1 / clip.W()
			obj.vertices[i] = vertex{
				x:    int(matrix.Round((clip.X()*w + 1) * width * 8)),
				y:    int(matrix.Round((clip.Y()*w + 1) * height * 8)),
				invW: w, normal: p.Normal, uv: p.UV0,
			}
		}
		view{width, height, []instance{obj}}.checkGPU(t)
		return
	}
	t.Fatal("missing Jungle Ruins pyramid")
}
