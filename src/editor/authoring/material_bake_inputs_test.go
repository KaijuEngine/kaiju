// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"math"
	"os"
	"slices"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func animationFixture() ms.State {
	d := m.New("Animation", m.DomainUnlit)
	d.Nodes = []m.Node{m.Apply("clock", "time"), m.Apply("uv", "uv"), m.Apply("u", "x", "uv"), m.Apply("v", "y", "uv"), m.Apply("out", "color", "u", "v", "clock")}
	d.Outputs["color"] = "out"
	return ms.State{Doc: d, Blend: "opaque"}
}

func TestBakeProjectTextureSampling(t *testing.T) {
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	cache := db.New()
	d := Document{Files: &fs, Cache: &cache}
	// Terrain channels are independent. A zero A weight must leave R intact
	// for both graph sampling and packing, matching the renderer's upload.
	want := []float32{1, 0, 0, 0, 0, 1, 0, 1}
	raw, err := textures.EncodeBaked("rgba8", 2, 1, want)
	if err != nil {
		t.Fatal(err)
	}
	if err = fs.WriteFile("test.png", raw, 0600); err != nil {
		t.Fatal(err)
	}
	cc := db.CachedContent{Path: "test.png", Config: db.ContentConfig{ID: "test", Type: "Texture", Filter: "Nearest"}}
	cache.IndexCachedContent(cc)
	for _, tc := range []struct {
		id      string
		sampled bool
		filter  string
	}{
		{"test", true, "nearest"},
		{"test", false, "nearest"},
		{textures.BakedData + "test", true, "linear"},
	} {
		deps := map[string]string{}
		pixels, err := d.bakeTexture(tc.id, deps, 2, tc.sampled)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(pixels.pixels, want) || pixels.sampling("linear") != tc.filter || !db.MatchesBakeDependency(&fs, &cache, "test", deps["test"]) {
			t.Fatal(tc, pixels, deps)
		}
	}
}

func TestBakeSVGTexture(t *testing.T) {
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fs.Close()
	cache := db.New()
	d := Document{Files: &fs, Cache: &cache}
	raw := []byte(`<svg viewBox="0 0 2 1"><rect width="1" height="1" fill="red"/></svg>`)
	if err := fs.WriteFile("source.svg", raw, 0600); err != nil {
		t.Fatal(err)
	}
	cache.IndexCachedContent(db.CachedContent{Path: "source.svg", Config: db.ContentConfig{ID: "test", Type: "SVG", Filter: "Nearest"}})
	if w, h, format, err := d.textureHeader("test"); err != nil || w != 2 || h != 1 || format != "rgba8" {
		t.Fatal(w, h, format, err)
	}
	deps := map[string]string{}
	if _, err := d.bakeTexture("test", deps, 1, true); err == nil {
		t.Fatal("ignored texel budget")
	}
	input, err := d.bakeTexture("test", deps, 2, true)
	if err != nil || !slices.Equal(input.pixels, []float32{1, 0, 0, 1, 0, 0, 0, 0}) ||
		input.sampling("linear") != "nearest" || !db.MatchesBakeDependency(&fs, &cache, "test", deps["test"]) {
		t.Fatal(input, deps, err)
	}
}

func TestBakeAtlasValidation(t *testing.T) {
	for _, r := range []ms.BakeRecipe{
		{Kind: "uv", Node: "out", Width: 2048, Height: 2048, Frames: 2},
		{Kind: "uv", Node: "out", Frames: 257},
		{Kind: "uv", Node: "out", Frames: 2, Columns: 3},
		{Kind: "uv", Node: "out", Frames: 2, FPS: matrix.NaN()},
		{Kind: "lut", Node: "out", Axis: "u", Frames: 2},
		{Kind: "uv", Node: "out", Time: new(matrix.Float(-1))},
		{Kind: "uv", Node: "out", Format: "r16f", Frames: 2},
		{Kind: "uv", Node: "out", Format: "rgb8"},
		{Kind: "uv", Node: "u", Frames: 2},
		{Kind: "uv", Node: "u", Mesh: "plane"},
		{Kind: "pack", Channels: []string{"r", "g", "b"}, Format: "rg8"},
	} {
		if _, _, err := ms.BakeCompute(animationFixture(), r); err == nil {
			t.Fatalf("accepted %+v", r)
		}
	}
	for _, r := range []ms.BakeRecipe{
		{Kind: "uv", Node: "clock", Time: new(matrix.Float(0)), Format: "r16f", Width: 2048},
		{Kind: "uv", Node: "uv", Format: "rg16f"},
		{Kind: "uv", Node: "out", Frames: 5, Width: 7, Height: 5},
	} {
		if _, _, err := ms.BakeCompute(animationFixture(), r); err != nil {
			t.Fatalf("%+v: %v", r, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (&Document{}).BakeStudio(ctx, animationFixture(), ms.BakeRecipe{Kind: "uv", Node: "u"}, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestBakeMeshCoverage(t *testing.T) {
	verts := []rendering.Vertex{
		{UV0: matrix.Vec2{0, 0}, Color: matrix.ColorRed()},
		{UV0: matrix.Vec2{1, 0}, Color: matrix.ColorRed()},
		{UV0: matrix.Vec2{0, 1}, Color: matrix.ColorRed()},
	}
	verts = append(verts, verts...)
	for i := 3; i < 6; i++ {
		verts[i].Color = matrix.ColorBlue()
	}
	fields := []m.Field{{Type: m.Vec4}}
	buf, mask, err := bakeGeometry(t.Context(), verts, []uint32{0, 1, 2, 3, 4, 5}, ms.BakeRecipe{Width: 8, Height: 8}, fields)
	if err != nil || mask[0] != 1 || mask[63] != 0 || buf[0][0] != 1 || buf[0][2] != 0 {
		t.Fatal("wrong surface ownership", err)
	}
	if _, _, err = bakeGeometry(t.Context(), verts, []uint32{99, 1, 0}, ms.BakeRecipe{Width: 8, Height: 8}, fields); err == nil {
		t.Fatal("accepted malformed triangle")
	}
	data := make([]float32, 8*16*4)
	for y := range 8 {
		for x := range 16 {
			if mask[y*8+x%8] == 1 {
				data[(y*16+x)*4] = float32(x/8 + 1)
			}
		}
	}
	if err := padUVIslands(t.Context(), data, mask, 8, 8, 16, 8, 2); err != nil {
		t.Fatal(err)
	}
	if data[(16+7)*4] != 1 || data[(16+15)*4] != 2 || data[(7*16+7)*4] != 0 {
		t.Fatal("gutter crossed atlas frames or was not limited to the island")
	}
}

func TestBakeMeshPadding(t *testing.T) {
	// Compare the distance transform to exhaustive nearest-neighbor lookup.
	// Texels have unique signed HDR values, including RGB under zero alpha.
	check := func(w, h int, mask []byte, radius int) {
		t.Helper()
		data := make([]float32, w*h*4)
		for i, covered := range mask {
			if covered == 0 {
				data[4*i] = float32(math.NaN())
				continue
			}
			n := float32(i + 1)
			copy(data[4*i:], []float32{n, -n, 2 * n, 0})
		}
		before := slices.Clone(mask)
		if err := padUVIslands(t.Context(), data, mask, w, h, w, h, radius); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(mask, before) {
			t.Fatal("coverage was modified")
		}
		for i := range mask {
			best, owner := radius*radius+1, -1
			for j, covered := range mask {
				dx, dy := i%w-j%w, i/w-j/w
				if d := dx*dx + dy*dy; covered != 0 && d < best {
					best, owner = d, j
				}
			}
			n := float32(owner + 1)
			if got := data[4*i : 4*i+4]; !slices.Equal(got, []float32{n, -n, 2 * n, 0}) {
				t.Fatalf("%dx%d mask %v radius %d at %d: got %v, want source %d", w, h, mask, radius, i, got, owner)
			}
		}
	}
	for bits := range 1 << 9 {
		mask := make([]byte, 9)
		for i := range mask {
			mask[i] = byte((bits >> i) & 1)
		}
		for radius := range 4 {
			check(3, 3, mask, radius)
		}
	}
	const w, h = 73, 13
	mask := make([]byte, w*h)
	mask[0], mask[w*h-1], mask[5*w+3] = 1, 1, 1
	check(w, h, mask, 32)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := padUVIslands(ctx, nil, mask, w, h, w, h, 32); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestBakeMeshPaddingFlipbookVulkan(t *testing.T) {
	d := m.New("Padded mesh", m.DomainUnlit)
	d.Nodes = []m.Node{
		m.Apply("p", "position"), m.Apply("x", "x", "p"), m.Apply("y", "y", "p"),
		m.Apply("clock", "time"), m.Apply("out", "color", "x", "y", "clock"),
	}
	d.Outputs["color"] = "out"
	// The reference plane covers only the left tile in each frame.
	for _, radius := range []*int{new(0), nil, new(3)} {
		r := ms.BakeRecipe{Kind: "uv", Mesh: "plane", Node: "out", Format: "rgba16f",
			Tiles: [2]int{2, 1}, Padding: radius, Width: 10, Height: 4, Frames: 3, FPS: 2,
			Columns: 2, Time: new(matrix.Float(4))}
		out, pixels, w, h := runBake(t, ms.State{Doc: d, Blend: "opaque"}, r)
		padding := 2
		if radius != nil {
			padding = *radius
		}
		if out.Quality.Recipe.MeshPadding() != padding || w != 20 || h != 8 {
			t.Fatal(out.Quality.Recipe, w, h)
		}
		for y := range h {
			for cell := range 2 {
				start := (y*w + 10*cell) * 4
				edge := pixels[start+16 : start+20]
				frame := min(2, (y/4)*2+cell)
				if edge[2] != 4+float32(frame)*.5 || edge[3] != 1 {
					t.Fatal("wrong mesh frame", frame, edge)
				}
				for distance := 1; distance <= 5; distance++ {
					want := edge
					if distance > padding {
						want = []float32{0, 0, 0, 0}
					}
					at := start + (4+distance)*4
					if got := pixels[at : at+4]; !slices.Equal(got, want) {
						t.Fatalf("frame %d row %d distance %d padding %d: got %v want %v", frame, y, distance, padding, got, want)
					}
				}
			}
		}
	}
}

func runBake(t *testing.T, s ms.State, r ms.BakeRecipe) (ms.State, []float32, int, int) {
	t.Helper()
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	out, err := (&Document{}).BakeStudio(t.Context(), s, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Compile(out.Doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Emit(m.RendererGLSL{}); err != nil {
		t.Fatal(err)
	}
	raw, err := textures.EmbeddedBaked(ms.Parameter(&out.Doc, "bake.texture").Asset)
	if err != nil {
		t.Fatal(err)
	}
	pixels, w, h, err := textures.DecodeBaked(raw)
	if err != nil {
		t.Fatal(err)
	}
	return out, pixels, w, h
}

func TestBakeFlipbookPlaybackVulkan(t *testing.T) {
	s := animationFixture()
	r := ms.BakeRecipe{Kind: "uv", Node: "out", Format: "rgba32f", Time: new(matrix.Float(3)), Frames: 5, FPS: 4, Width: 7, Height: 5}
	out, pixels, w, h := runBake(t, s, r)
	if w != 21 || h != 10 || out.Quality.Recipe.Columns != 3 {
		t.Fatal(w, h, out.Quality.Recipe)
	}
	// Test both the physical texture and the graph that plays it. Sample a
	// full cycle plus one frame at the center of each time interval.
	for n := range 6 {
		i := ((n/3*5)*w + n%3*7) * 4
		if x := pixels[i+2]; x != 3+float32(min(4, n))*.25 {
			t.Fatal("wrong frame time", n, x)
		}
		rec := ms.BakeRecipe{Kind: "uv", Node: "out", Width: 7, Height: 5, Time: new(matrix.Float(n)*.25 + .125)}
		p, _, err := ms.BakeCompute(out, rec)
		if err != nil {
			t.Fatal(err)
		}
		frame, err := (&Document{}).evaluateBake(t.Context(), p, rec, map[string]string{})
		if err != nil {
			t.Fatal(err)
		}
		for i := range 35 {
			got := frame[i*4 : i*4+3]
			near := func(x, y float32) bool { return matrix.Abs(x-y) < .00001 }
			if !near(got[0], (float32(i%7)+.5)/7) || !near(got[1], (float32(i/7)+.5)/5) || !near(got[2], 3+float32(n%5)*.25) {
				t.Fatalf("frame %d pixel %d: %v", n, i, got)
			}
		}
	}
	before := ms.QualityRevision(out)
	clone := out.Clone()
	*clone.Quality.Recipe.Time = 11
	if ms.QualityRevision(out) != before {
		t.Fatal("cloned clock aliases source")
	}
}

func TestBakePaintMask4KVulkan(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("requires Vulkan")
	}
	mask := image.NewGray(image.Rect(0, 0, 4096, 4096))
	for i := range mask.Pix {
		if i%2 == 0 {
			mask.Pix[i] = 255
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, mask); err != nil {
		t.Fatal(err)
	}
	d := m.New("Painted coverage", m.DomainUnlit)
	d.Parameters = []m.Parameter{{ID: "mask", Type: m.Texture2D, Asset: textures.EmbedBaked(raw.Bytes())}, {ID: "filter", Type: m.Sampler, Asset: "nearest"}}
	d.Nodes = []m.Node{
		{ID: "texture", Op: "param", Ref: "mask"}, {ID: "filter", Op: "param", Ref: "filter"},
		m.Apply("uv", "uv"), m.Constant("mip", m.Float, 1),
		m.Apply("read", "sample_level", "texture", "filter", "uv", "mip"), m.Apply("rgb", "rgb", "read"),
	}
	d.Outputs["color"] = "rgb"
	_, pixels, _, _ := runBake(t, ms.State{Doc: d, Blend: "opaque"}, ms.BakeRecipe{Kind: "uv", Node: "read", Width: 3, Height: 2, Format: "rgba16f"})
	for i := range 6 {
		if !slices.Equal(pixels[i*4:i*4+4], []float32{.5, .5, .5, 1}) {
			t.Fatal("wrong painted mask mip or swizzle", pixels)
		}
	}
}

func TestBakeTextureInputsVulkan(t *testing.T) {
	data := []float32{-2, .25, .5, 0, 4, 0, .5, 0, 0, 1, .5, 0, 2, .5, .5, 0}
	raw, err := textures.EncodeBaked("rgba16f", 2, 2, data)
	if err != nil {
		t.Fatal(err)
	}
	d := m.New("High dynamic range", m.DomainUnlit)
	d.Parameters = []m.Parameter{{ID: "tex", Type: m.Texture2D, Asset: textures.EmbedBaked(raw)}, {ID: "filter", Type: m.Sampler, Asset: "linear"}}
	d.Nodes = []m.Node{{ID: "texture", Op: "param", Ref: "tex"}, {ID: "filter", Op: "param", Ref: "filter"}, m.Apply("uv", "uv"), m.Apply("read", "sample", "texture", "filter", "uv"), m.Apply("rgb", "rgb", "read")}
	d.Outputs["color"] = "rgb"
	s := ms.State{Doc: d, Blend: "opaque"}
	r := ms.BakeRecipe{Kind: "uv", Node: "read", Width: 2, Height: 2, Format: "rgba16f"}
	_, pixels, _, _ := runBake(t, s, r)
	if !slices.Equal(data, pixels) {
		t.Fatal("HDR or independent alpha lost", pixels)
	}
	s.Doc.Nodes = append(s.Doc.Nodes, m.Constant("level", m.Float, 1))
	s.Doc.Nodes[3] = m.Apply("read", "sample_level", "texture", "filter", "uv", "level")
	_, pixels, _, _ = runBake(t, s, r)
	for i := range 4 {
		if !slices.Equal(pixels[4*i:4*i+4], []float32{1, .4375, .5, 0}) {
			t.Fatal("invalid explicit mip", pixels)
		}
	}
	s.Doc.Parameters[0].Type = m.ColorTexture
	s.Doc.Nodes = s.Doc.Nodes[:4]
	s.Doc.Nodes[3] = m.Apply("read", "sample", "texture", "filter", "uv")
	s.Doc.Outputs["color"] = "read"
	_, pixels, _, _ = runBake(t, s, r)
	if matrix.Abs(pixels[2]-.21404114) > .00015 {
		t.Fatal("missing sRGB decode", pixels)
	}
}

func TestBakeMeshInputsVulkan(t *testing.T) {
	for _, source := range []string{"position", "normal", "vertex_color"} {
		t.Run(source, func(t *testing.T) {
			d := m.New("Mesh", m.DomainUnlit)
			d.Nodes = []m.Node{m.Apply("p", source), m.Apply("v", "xyz", "p"), m.Apply("out", "rgb", "v")}
			d.Outputs["color"] = "out"
			s := ms.State{Doc: d, Blend: "opaque"}
			r := ms.BakeRecipe{Kind: "uv", Mesh: "plane", Node: "p", Width: 12, Height: 8, Format: "rgba16f"}
			_, pixels, w, h := runBake(t, s, r)
			if w != 12 || h != 8 {
				t.Fatal(w, h)
			}
			if source == "position" && matrix.Abs(pixels[0]-pixels[4*(w-1)]) < .5 {
				t.Fatal("no spatial variation", pixels[:4])
			}
			if source == "normal" && (pixels[0] != .5 || pixels[1] != .5 || pixels[2] != 1) {
				t.Fatal("bad normal", pixels[:4])
			}
		})
	}
}

func TestBakeTilesVulkan(t *testing.T) {
	s := animationFixture()
	r := ms.BakeRecipe{Kind: "uv", Node: "out", Origin: [2]int{-1, 1}, Tiles: [2]int{2, 2}, Frames: 3, Columns: 2, FPS: 2, Format: "rgba16f", Width: 8, Height: 8}
	out, pixels, w, h := runBake(t, s, r)
	if w != 16 || h != 16 {
		t.Fatal(w, h)
	}
	// Frame zero starts in the negative U tile. The second row contains
	// frame 2 followed by a repeat of that final frame.
	for y := range h {
		for x := range w {
			px := pixels[4*(w*y+x) : 4*(w*y+x)+3]
			expected := []float32{-1 + (float32(x%8)+.5)/4, 1 + (float32(y%8)+.5)/4, float32(min(2, (y/8)*2+x/8)) * .5}
			if !slices.Equal(px, expected) {
				t.Fatalf("at %d,%d got %v want %v", x, y, px, expected)
			}
		}
	}
	// Re-evaluate the generated graph across a wider region at frame two.
	// Everything outside the original tile selection must return zero.
	rec := ms.BakeRecipe{Kind: "uv", Node: "out", Origin: [2]int{-2, 0}, Tiles: [2]int{4, 4}, Width: 16, Height: 16, Time: new(matrix.Float(1))}
	p, _, err := ms.BakeCompute(out, rec)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := (&Document{}).evaluateBake(t.Context(), p, rec, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	for y := range 16 {
		for x := range 16 {
			px := frame[4*(16*y+x) : 4*(16*y+x)+3]
			expected := []float32{0, 0, 0}
			if x >= 4 && x < 12 && y >= 4 && y < 12 {
				expected = []float32{-2 + (float32(x)+.5)/4, (float32(y) + .5) / 4, 1}
			}
			if !slices.Equal(px, expected) {
				t.Fatalf("at %d,%d got %v want %v", x, y, px, expected)
			}
		}
	}
}

func TestBakeMeshAcrossTiles(t *testing.T) {
	verts := []rendering.Vertex{
		{UV0: matrix.Vec2{-2, 0}, Position: matrix.Vec3{-2, 0, 0}},
		{UV0: matrix.Vec2{2, 0}, Position: matrix.Vec3{2, 0, 0}},
		{UV0: matrix.Vec2{-2, 4}, Position: matrix.Vec3{-2, 4, 0}},
	}
	r := ms.BakeRecipe{Kind: "uv", Node: "p", Mesh: "tri", Width: 8, Height: 4, Origin: [2]int{-1, 0}, Tiles: [2]int{2, 1}}
	buf, mask, err := bakeGeometry(t.Context(), verts, []uint32{0, 1, 2}, r, []m.Field{{Type: m.ObjectPosition}})
	if err != nil {
		t.Fatal(err)
	}
	for x := range 8 {
		pos := buf[0][4*x]
		if mask[x] != 1 || pos != -1+(float32(x)+.5)/4 {
			t.Fatal(x, pos)
		}
	}
	for _, pair := range [][2]int{{0, 1}, {3, 1}, {33, 1}, {math.MaxInt, 1}} {
		r.Tiles = pair
		if r.Normalize() == nil {
			t.Fatalf("accepted illegal grid %v", pair)
		}
	}
}

func TestBakeVertexAndFragmentConsumer(t *testing.T) {
	s := animationFixture()
	s.Doc.Nodes = append(s.Doc.Nodes, m.Apply("p", "position"), m.Apply("offset", "vec3", "u", "u", "u"), m.Apply("deformed", "add", "p", "offset"))
	s.Doc.Outputs["position"] = "deformed"
	r := ms.BakeRecipe{Kind: "uv", Node: "u", Width: 16, Format: "r16f"}
	if err := ms.InsertBake(&s, r, "height", m.Float); err != nil {
		t.Fatal(err)
	}
	p, err := m.Compile(s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []m.Backend{m.RendererGLSL{}, m.GLSL{}, m.WGSL{}} {
		if _, err := p.Emit(target); err != nil {
			t.Fatal(err)
		}
	}
	for _, stage := range p.Modules {
		if !slices.ContainsFunc(stage.Instructions, func(i m.Instruction) bool { return i.Op == "sample_level" }) {
			t.Fatal("missing height lookup", stage.Stage)
		}
	}
}

func TestBakeAtlasFunctionRoundTrip(t *testing.T) {
	s := animationFixture()
	r := ms.BakeRecipe{Kind: "uv", Node: "out", Format: "rgba16f", Frames: 5, Columns: 2, Width: 32}
	if err := ms.InsertBake(&s, r, "animated", m.Color); err != nil {
		t.Fatal(err)
	}
	if len(s.Doc.Functions) != 1 || len(s.Doc.Functions[0].Inputs) != 4 || s.Doc.Functions[0].Inputs[3].ID != "time" {
		t.Fatal("editable playback controls missing")
	}
	code, err := m.Encode(s.Doc)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := m.Decode(code)
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []m.Backend{m.RendererGLSL{}, m.GLSL{}, m.WGSL{}} {
		if _, err := p.Emit(target); err != nil {
			t.Fatal(err)
		}
	}
}
