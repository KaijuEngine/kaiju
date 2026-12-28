//go:build windows && amd64

package rendering_test

import (
	"bytes"
	"image"
	"os"
	"runtime"
	"testing"

	"kaijuengine.com/engine/assets"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
)

type rvtTestCaches struct {
	rendering.RenderCaches
	db       assets.Database
	textures rendering.TextureCache
}

func (c *rvtTestCaches) AssetDatabase() assets.Database        { return c.db }
func (c *rvtTestCaches) TextureCache() *rendering.TextureCache { return &c.textures }

func TestRVTComputeDriver(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for the RVT compute driver")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.Setenv("KAIJU_RENDERER", rendering.BackendVulkan)
	const root = "../editor/editor_embedded_content/editor_content/"
	db, err := assets.NewFileDatabase(root + "renderer/passes")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	w, err := windowing.NewWithOptions("RVT raster", 128, 128, 0, 0, db, nil, windowing.Options{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	if err := w.InitializeGPU(db); err != nil {
		t.Fatal(err)
	}
	g := w.GpuInstance.PrimaryDevice()
	read := func(path string) []byte {
		t.Helper()
		p, err := os.ReadFile(root + path)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	stock := assets.NewMockDB(map[string][]byte{
		assets.TextureSquare:    read("textures/square.png"),
		assets.TextureCube:      read("textures/cube.png"),
		"rvt_raster.comp.spv":   read("renderer/spv/rvt_raster.comp.spv"),
		"rvt_compress.comp.spv": read("renderer/spv/rvt_compress.comp.spv"),
	})
	caches := &rvtTestCaches{db: stock, textures: rendering.NewTextureCache(g, stock)}
	defer caches.textures.Destroy()
	if err := w.GpuInstance.SetupCaches(caches, 128, 128); err != nil {
		t.Fatal(err)
	}
	if !g.SupportsRVTWriter() {
		t.Skip("graphics queue lacks compute support")
	}
	t.Log(g.PhysicalDevice.Properties.DeviceName)
	// Higher priority wins even though the graph puts this fragment below
	// the unmodified triangle. Both share the same projected coverage.
	program := m.RVTProgram{Module: m.Module{Stage: m.Fragment, Instructions: []m.Instruction{
		{Op: "const", Type: m.Color, Value: []matrix.Float{.2, .4, .6}},
		{Op: "const", Type: m.Float, Value: []matrix.Float{-.375}},
		{Op: "const", Type: m.Float, Value: []matrix.Float{.25}},
		{Op: "const", Type: m.Float, Value: []matrix.Float{.75}},
		{Op: "const", Type: m.Float, Value: []matrix.Float{.8}},
		{Op: "const", Type: m.Float, Value: []matrix.Float{.125}},
	}, Outputs: map[string]int{"rvt_color": 0, "rvt_height": 1, "rvt_roughness": 2, "rvt_specular": 3, "rvt_mask": 4, "rvt_displacement": 5}}}
	cpu, gpu, err := terrainvt.CompileWriters(&program, nil, nil, []terrainvt.GPUWriterTexture{})
	if err != nil {
		t.Fatal(err)
	}
	base := terrainvt.Triangle{P: [3]matrix.Vec3{{0, 0, 0}, {0, 0, 1}, {1, 0, 0}}}
	paint := base
	paint.Writer, paint.GPUWriter, paint.Priority = cpu, gpu, 1
	large := func() *image.NRGBA { return image.NewNRGBA(image.Rect(0, 0, 18, 18)) }
	p := terrainvt.RenderPage{Lo: matrix.Vec3{0, -1, 0}, Hi: matrix.Vec3{1, 1, 1}, Triangles: []*terrainvt.Triangle{&base, &paint}, Tile: large()}
	q := p
	q.Tile, q.Surface, q.Extended = large(), large(), large()
	q.AtlasOffset, q.LayerHeight = image.Pt(20, 0), 128
	empty := terrainvt.RenderPage{Lo: p.Lo, Hi: p.Hi, AtlasOffset: image.Pt(40, 0), Tile: image.NewNRGBA(image.Rect(0, 0, 3, 5))}
	empty.Tile.Pix[1] = 77
	backing := image.NewNRGBA(image.Rect(0, 0, 128, 384))
	backing.Pix[40*4] = 88
	newAtlas := func(key string, compressed bool) *rendering.Texture {
		t.Helper()
		a, err := caches.textures.InsertVirtualAtlas(key, backing, compressed)
		if err != nil {
			t.Fatal(err)
		}
		caches.textures.ProcessPending()
		return a
	}
	atlas := newAtlas("test-physical", false)
	if err := g.RenderRVTPages([]terrainvt.RenderPage{p, q, empty}, atlas); err != nil {
		t.Fatal(err)
	}
	// Explicitly inspect the destination in this driver test only. No job
	// output is mapped, waited for or copied into CPU tiles by the renderer.
	readAtlas := func() *image.NRGBA {
		t.Helper()
		pixels, err := g.TextureRead(atlas)
		if err != nil {
			t.Fatal(err)
		}
		return &image.NRGBA{Rect: backing.Rect, Stride: backing.Stride, Pix: pixels}
	}
	got := readAtlas()
	want := large()
	terrainvt.Rasterize([]terrainvt.Triangle{base, paint}, p.Lo, p.Hi, want)
	for i, v := range want.Pix {
		if pixel := got.Pix[(i/want.Stride)*got.Stride+i%want.Stride]; pixel != v {
			t.Fatalf("raster mismatch at byte %d: CPU %d GPU %d", i, v, pixel)
		}
	}
	pixel := func(x, y int) []byte { at := got.PixOffset(x, y); return got.Pix[at : at+4] }
	if !bytes.Equal(pixel(20, 0), []byte{51, 102, 153, 255}) ||
		!bytes.Equal(pixel(20, 128), []byte{128, 128, 64, 191}) ||
		!bytes.Equal(pixel(20, 256), []byte{80, 0, 204, 32}) ||
		!bytes.Equal(pixel(40, 0), make([]byte, 4)) || empty.Tile.Pix[1] != 77 || q.Tile.Pix[0] != 0 {
		t.Fatalf("bad output planes %v %v %v", pixel(20, 0), pixel(20, 128), pixel(20, 256))
	}
	// Exercise a larger second dispatch and its descriptor updates.
	q.Tile = image.NewNRGBA(image.Rect(0, 0, 128, 128))
	q.Surface, q.Extended = nil, nil
	q.Triangles = []*terrainvt.Triangle{&base}
	q.AtlasOffset = image.Point{}
	if err := g.RenderRVTPages([]terrainvt.RenderPage{q}, atlas); err != nil {
		t.Fatal(err)
	}
	got = readAtlas()
	if got.Pix[3] != 128 {
		t.Fatal("RVT raster reuse failed", got.Pix[:4])
	}
	// Reclaim a GPU slot for CPU data before submission. Its neighbor must
	// still receive the queued GPU dispatch.
	if err := g.RenderRVTPages([]terrainvt.RenderPage{p, empty}, atlas); err != nil {
		t.Fatal(err)
	}
	backing.Pix[0] = 121
	if err := atlas.WriteRegions(g, backing, []image.Rectangle{p.Tile.Rect}); err != nil {
		t.Fatal(err)
	}
	got = readAtlas()
	if got.Pix[0] != 121 || got.Pix[40*4] != 0 {
		t.Fatal("RVT stale copy won over CPU replacement")
	}
	if err := g.RenderRVTPages([]terrainvt.RenderPage{p}, atlas); err != nil {
		t.Fatal(err)
	}
	g.DiscardRVTPages(atlas)
	if got := readAtlas(); got.Pix[0] != 121 {
		t.Fatal("discarded dispatch reached the atlas")
	}
	compressed := newAtlas("test-packed", true)
	t.Log("compressed test format", compressed.PhysicalFormat())
	if err := g.RenderRVTPages([]terrainvt.RenderPage{q}, compressed); err != nil || !g.FlushQueuedCommands() {
		t.Fatal("RVT block compression failed", err)
	}
}
