// Package shadowatlas tests a compute-managed sparse shadow cache. The GPU
// owns all residency state across submissions. Tests exercise scripted page
// masks and GPU-generated requests from a camera depth pass.
package shadowatlas

import (
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	vg "kaijuengine.com/rendering/virtual_geometry"
	"kaijuengine.com/tools/jungle"
)

const (
	side       = 16 // virtual pages per axis
	tile       = 8  // texels per page axis
	slots      = 24
	pages      = side * side
	texels     = tile * tile
	size       = side * tile
	frameWords = side + 5 + pages*texels
	header     = 1 + len(path)*frameWords + slots*2 + pages*2 + slots*texels
	payload    = header + pages + 1
)

type request struct {
	x, y, w, h                       int
	caster                           int
	hits, fills, evictions, overflow int
}

// Receiver window crosses both axes, then a caster moves within the
// window and again outside it. Oversubscribe the atlas and return to idle.
var path = [...]request{
	{5, 5, 4, 4, 7*side + 7, 0, 16, 0, 0},
	{6, 6, 4, 4, 7*side + 7, 9, 7, 0, 0},
	{6, 6, 4, 4, 8*side + 8, 14, 2, 0, 0},
	{6, 6, 4, 4, 8*side + 8, 16, 0, 0, 0},
	{0, 0, 3, 3, 9*side + 9, 0, 9, 6, 0},
	{6, 6, 4, 4, 9*side + 9, 14, 2, 2, 0},
	{4, 4, 6, 6, 9*side + 9, 16, 8, 8, 12},
	{6, 6, 4, 4, 9*side + 9, 16, 0, 0, 0},
}

type vertex struct{ x, y, z int }
type triangle [3]vertex

// Direct dense reference. Each triangle visits its framebuffer bounds
// independently of page requests, allocation or binning.
func stage(t *testing.T, tris []triangle) ([]uint32, []uint32) {
	t.Helper()
	// First three data words hold optional receiver metadata, sample and
	// filtered result offsets. All bin addresses are relative to data[].
	buf := make([]uint32, payload+3)
	for i, r := range path {
		frame := buf[1+i*frameWords:]
		for y := r.y; y < r.y+r.h; y++ {
			frame[y] = (1<<r.w - 1) << r.x
		}
		frame[side] = uint32(r.caster)
	}
	depth := make([]uint32, size*size)
	for i := range depth {
		depth[i] = 4095
	}
	var bins [pages][]uint32
	for _, tri := range tris {
		a, b, c := tri[0], tri[1], tri[2]
		area := (b.x-a.x)*(c.y-a.y) - (c.x-a.x)*(b.y-a.y)
		if area == 0 {
			continue
		}
		if area < 0 {
			b, c, area = c, b, -area
		}
		x0, y0 := min(a.x, b.x, c.x)/8, min(a.y, b.y, c.y)/8
		x1, y1 := min(size-1, max(a.x, b.x, c.x)/8), min(size-1, max(a.y, b.y, c.y)/8)
		start := uint32(len(buf) - payload)
		for _, v := range [3]vertex{a, b, c} {
			if v.x < 0 || v.x > size*8 || v.y < 0 || v.y > size*8 || v.z < 2 || v.z >= 4095 {
				t.Fatal("triangle outside fixed point bounds", v)
			}
			buf = append(buf, uint32(v.x), uint32(v.y), uint32(v.z))
		}
		for y := y0 / tile; y <= y1/tile; y++ {
			for x := x0 / tile; x <= x1/tile; x++ {
				p := y*side + x
				bins[p] = append(bins[p], start)
			}
		}
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				dx, dy := 8*x+4-a.x, 8*y+4-a.y
				v, w := dx*(c.y-a.y)-dy*(c.x-a.x), dy*(b.x-a.x)-dx*(b.y-a.y)
				u := area - v - w
				if min(u, v, w) >= 0 {
					z := uint32((int64(a.z)*int64(u) + int64(b.z)*int64(v) + int64(c.z)*int64(w)) / int64(area))
					depth[y*size+x] = min(depth[y*size+x], z)
				}
			}
		}
	}
	for i, bin := range bins {
		buf[header+i] = uint32(len(buf) - payload)
		buf = append(buf, bin...)
	}
	buf[header+pages] = uint32(len(buf) - payload)
	return buf, depth
}

func check(t *testing.T, tris []triangle) {
	t.Helper()
	buf, depth := stage(t, tris)
	runAtlas(t, buf, atlasPasses(t, "RESIDENT", "RASTER", "RESOLVE"))
	checkScripted(t, tris, buf, depth)
}

func atlasPasses(t *testing.T, modes ...string) []offscreen.Pass {
	t.Helper()
	var passes []offscreen.Pass
	for _, mode := range modes {
		cmd := exec.Command("glslc", "-O", "-D"+mode, "atlas.comp", "-o", "-")
		cmd.Stderr = os.Stderr
		code, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		n := uint32(side)
		if mode == "RESIDENT" {
			n = 1
		}
		passes = append(passes, offscreen.Pass{SPIRV: code, GroupsX: n, GroupsY: n})
	}
	return passes
}

func runAtlas(t *testing.T, buf []uint32, passes []offscreen.Pass) {
	t.Helper()
	err := offscreen.RunSequence(passes, buf, func(submit func() error) error {
		debug.FreeOSMemory()
		for range len(path) + 4 {
			if err := submit(); err != nil {
				return err
			}
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for range 32 {
			if err := submit(); err != nil {
				return err
			}
		}
		runtime.ReadMemStats(&after)
		if before.Mallocs != after.Mallocs || before.TotalAlloc != after.TotalAlloc {
			t.Errorf("32 settled submissions allocated %d objects / %d bytes", after.Mallocs-before.Mallocs, after.TotalAlloc-before.TotalAlloc)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkScripted(t *testing.T, tris []triangle, buf, depth []uint32) {
	t.Helper()
	checked, covered := 0, 0
	for i, r := range path {
		frame := buf[1+i*frameWords:]
		counts := frame[side+1 : side+5]
		want := [4]uint32{uint32(r.hits), uint32(r.fills), uint32(r.evictions), uint32(r.overflow)}
		if [4]uint32(counts) != want {
			t.Fatalf("frame %d hits/fills/evictions/overflow %v, want %v", i, counts, want)
		}
		// All 16 hits in the overloaded window are in the preceding
		// 4x4 region. Other requests fill free slots in row-major order.
		misses := 0
		for y := r.y; y < r.y+r.h; y++ {
			for x := r.x; x < r.x+r.w; x++ {
				p := y*side + x
				if x < 6 || y < 6 {
					misses++
				}
				fallback := r.overflow != 0 && (x < 6 || y < 6) && misses > r.fills
				var expected [texels]uint32
				nearest := uint32(4095)
				for j := range texels {
					tx, ty := j%tile, j/tile
					z := depth[(y*tile+ty)*size+x*tile+tx]
					if z != 4095 {
						covered++
					}
					if p == r.caster && min(tx, ty) >= 2 && max(tx, ty) < 6 {
						z = 1
					}
					expected[j] = z
					nearest = min(nearest, z)
				}
				for j, z := range expected {
					if fallback {
						z = nearest
					}
					if got := frame[side+5+p*texels+j]; got != z {
						t.Fatalf("frame %d page %d texel %d depth %d, want %d (coarse %t)", i, p, j, got, z, fallback)
					}
					checked++
				}
			}
		}
	}
	if covered == 0 {
		t.Fatal("no static shadow depths")
	}
	t.Logf("%d input triangles, %d exact depth samples (%d covered), %d/%d physical pages, 32 settled submissions", len(tris), checked, covered, slots, pages)
}

func TestSparseDepth(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	check(t, []triangle{
		{{0, 0, 500}, {1024, 0, 2500}, {0, 1024, 3900}},
		{{1024, 1024, 3700}, {1024, 0, 3000}, {0, 1024, 1700}},
		{{210, 510, 100}, {710, 600, 200}, {560, 130, 310}},
	})
}

func TestJunglePyramid(t *testing.T) {
	vertices, indices, sun := pyramid(t)
	check(t, fit(vertices, sun).triangles(vertices, indices))
}

func pyramid(t *testing.T) ([]vg.Vertex, []uint32, matrix.Vec3) {
	t.Helper()
	root := os.Getenv("KAIJU_JUNGLE")
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" || root == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 and KAIJU_JUNGLE")
	}
	s, err := jungle.OpenBenchmark(root)
	if err != nil {
		t.Fatal(err)
	}
	sun, err := s.SunDirection()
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
		return vertices, indices, sun
	}
	t.Fatal("missing pyramid")
	return nil, nil, matrix.Vec3{}
}

type projection struct {
	view      matrix.Mat4
	low, span matrix.Vec3
}

// Fit the pyramid in an orthographic projection along the given direction.
func fit(vertices []vg.Vertex, direction matrix.Vec3) projection {
	view := matrix.Mat4LookAt(matrix.Vec3Zero(), direction, matrix.Vec3Up())
	bounds := matrix.NewVec3MinMax()
	for _, v := range vertices {
		p := view.TransformPoint(v.Position)
		bounds.Min = matrix.Vec3Min(bounds.Min, p)
		bounds.Max = matrix.Vec3Max(bounds.Max, p)
	}
	return projection{view, bounds.Min, bounds.Max.Subtract(bounds.Min)}
}

func (proj projection) triangles(vertices []vg.Vertex, indices []uint32) []triangle {
	projected := make([]vertex, len(vertices))
	for i, v := range vertices {
		p := proj.view.TransformPoint(v.Position).Subtract(proj.low)
		projected[i] = vertex{int(matrix.Round(1024 * p[0] / proj.span[0])), int(matrix.Round(1024 * p[1] / proj.span[1])), 4094 - int(matrix.Round(4092*p[2]/proj.span[2]))}
	}
	tris := make([]triangle, len(indices)/3)
	for i, j := range indices {
		tris[i/3][i%3] = projected[j]
	}
	return tris
}
