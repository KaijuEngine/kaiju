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
		assets.TextureSquare:  read("textures/square.png"),
		assets.TextureCube:    read("textures/cube.png"),
		"rvt_raster.comp.spv": read("renderer/spv/rvt_raster.comp.spv"),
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
	empty := terrainvt.RenderPage{Lo: p.Lo, Hi: p.Hi, Tile: image.NewNRGBA(image.Rect(0, 0, 3, 5))}
	empty.Tile.Pix[1] = 77
	if err := g.RenderRVTPages([]terrainvt.RenderPage{p, q, empty}); err != nil {
		t.Fatal(err)
	}
	want := large()
	terrainvt.Rasterize([]terrainvt.Triangle{base, paint}, p.Lo, p.Hi, want)
	if !bytes.Equal(want.Pix, p.Tile.Pix) {
		for i, v := range want.Pix {
			if v != p.Tile.Pix[i] {
				t.Fatalf("raster mismatch at byte %d: CPU %d GPU %d", i, v, p.Tile.Pix[i])
			}
		}
	}
	if !bytes.Equal(q.Tile.Pix[:4], []byte{51, 102, 153, 255}) ||
		!bytes.Equal(q.Surface.Pix[:4], []byte{128, 128, 64, 191}) ||
		!bytes.Equal(q.Extended.Pix[:4], []byte{80, 0, 204, 32}) ||
		!bytes.Equal(empty.Tile.Pix, make([]byte, len(empty.Tile.Pix))) {
		t.Fatalf("bad output planes %v %v %v", q.Tile.Pix[:4], q.Surface.Pix[:4], q.Extended.Pix[:4])
	}
	// Exercise a larger second dispatch and its descriptor updates.
	q.Tile = image.NewNRGBA(image.Rect(0, 0, 128, 128))
	q.Surface, q.Extended = nil, nil
	q.Triangles = []*terrainvt.Triangle{&base}
	if err := g.RenderRVTPages([]terrainvt.RenderPage{q}); err != nil || q.Tile.Pix[3] != 128 {
		t.Fatal("RVT raster reuse failed", err, q.Tile.Pix[:4])
	}
}
