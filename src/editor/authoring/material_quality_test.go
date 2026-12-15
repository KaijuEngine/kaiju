// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func bakeFixture() ms.State {
	d := m.New("Gradient", m.DomainUnlit)
	d.Parameters = []m.Parameter{{ID: "scale", Type: m.Float, Default: []matrix.Float{1}}}
	d.Nodes = []m.Node{m.Apply("uv", "uv"), m.Apply("u", "x", "uv"), m.Apply("v", "y", "uv"), {ID: "amount", Op: "param", Ref: "scale"}, m.Apply("x", "mul", "u", "amount"), m.Apply("inverse", "one_minus", "x"), m.Apply("result", "color", "x", "v", "inverse"), m.Apply("shared", "color", "x", "x", "inverse")}
	d.Outputs["color"] = "result"
	return ms.State{Doc: d, Blend: "opaque"}
}
func TestBakeUVAndLUT(t *testing.T) {
	for _, kind := range []string{"uv", "lut"} {
		t.Run(kind, func(t *testing.T) {
			s := bakeFixture()
			r := ms.BakeRecipe{Kind: kind, Node: "result", Width: 17, Height: 5, Frozen: map[string][]matrix.Float{"scale": {1}}}
			if kind == "lut" {
				r.Node = "shared"
				r.Axis = "u"
				r.Height = 1
				s.Doc.Outputs["color"] = "shared"
			}
			p, typ, err := ms.BakeCompute(s, r)
			if err != nil || typ != m.Color {
				t.Fatal(typ, err)
			}
			for _, target := range []m.Backend{m.GLSL{}, m.WGSL{}} {
				if _, err := p.Emit(target); err != nil {
					t.Fatal(err)
				}
			}
			if len(p.Reflection.Fields)+len(p.Reflection.Resources) != 0 {
				t.Fatal("dynamic dependency escaped bake")
			}
			if os.Getenv("KAIJU_TEST_VULKAN") == "" {
				t.Skip("GPU readback requires KAIJU_TEST_VULKAN=1")
			}
			if _, err = exec.LookPath("glslc"); err != nil {
				t.Fatal(err)
			}
			img, err := BakeImage(t.Context(), p, r.Width, r.Height)
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < r.Height; y++ {
				for x := 0; x < r.Width; x++ {
					px := img.NRGBAAt(x, y)
					u, v := (float64(x)+.5)/float64(r.Width), (float64(y)+.5)/float64(r.Height)
					if kind == "lut" {
						u = float64(x) / float64(r.Width-1)
						v = u
					}
					// Half-texel ties can round either way after shader reciprocal lowering.
					near := func(got byte, want float64) bool {
						return float64(got) >= want*255-.501 && float64(got) <= want*255+.501
					}
					if !near(px.R, u) || !near(px.G, v) || !near(px.B, 1-u) || px.A != 255 {
						t.Fatalf("unexpected texel %d,%d: %v (%g,%g)", x, y, px, u, v)
					}
				}
			}
			out, err := (&Document{}).BakeStudio(t.Context(), s, r, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := m.Compile(out.Doc); err != nil {
				t.Fatal(err)
			}
			restored, err := out.SourceMaterial()
			if err != nil || ms.Revision(restored) != ms.Revision(s) {
				t.Fatal("source not retained", err)
			}
		})
	}
}

func TestBakeRejectsDynamicAndStaleChanges(t *testing.T) {
	s := bakeFixture()
	driver := s.Clone()
	driver.Responses = []ms.Response{{ID: "charge", Tracks: []ms.ResponseTrack{{Parameter: "scale", Keys: []ms.ResponseKey{{Position: 0, Value: []matrix.Float{0}}, {Position: 1, Mode: "linear", Value: []matrix.Float{1}}}}}}}
	if _, _, err := ms.BakeCompute(driver, ms.BakeRecipe{Kind: "uv", Node: "result", Frozen: map[string][]matrix.Float{"scale": {1}}}); err == nil || !strings.Contains(err.Error(), "gameplay") {
		t.Fatalf("froze a live response: %v", err)
	}
	paint := ms.BakeRecipe{Kind: "resize", Node: "layer.rim.paint.texture"}
	if paint.Normalize() == nil {
		t.Fatal("editable mask was changed")
	}
	r := ms.BakeRecipe{Kind: "uv", Node: "result"}
	if _, _, err := ms.BakeCompute(s, r); err == nil || !strings.Contains(err.Error(), "scale") {
		t.Fatal(err)
	}
	for _, op := range []string{"time", "ddx", "scene_depth"} {
		d := s.Clone()
		dynamic := m.Apply("dynamic", op)
		if op == "ddx" {
			dynamic.Args = []string{"u"}
		} else if op == "scene_depth" {
			dynamic.Args = []string{"uv"}
		}
		d.Doc.Nodes = append(d.Doc.Nodes, dynamic)
		r.Node = "dynamic"
		if _, _, err := ms.BakeCompute(d, r); err == nil {
			t.Fatalf("accepted %s", op)
		}
	}
	r = ms.BakeRecipe{Kind: "lut", Axis: "u", Node: "result", Frozen: map[string][]matrix.Float{"scale": {1}}}
	if _, _, err := ms.BakeCompute(s, r); err == nil {
		t.Fatal("accepted independent V input")
	}
	opt, err := ms.FromPreset("toon-glass")
	if err != nil {
		t.Fatal(err)
	}
	id := ms.Layers(opt.Doc)[0].ID
	d := &Document{}
	recipe := ms.BakeRecipe{Kind: "optional", Layers: []string{id}}
	low, err := d.BakeStudio(t.Context(), opt, recipe, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.BakeStudio(t.Context(), opt, recipe, []ms.Lock{{Kind: "layer", ID: id}}); err == nil {
		t.Fatal("modified locked layer")
	}
	before, _ := m.Compile(opt.Doc)
	after, _ := m.Compile(low.Doc)
	if !reflect.DeepEqual(before.Reflection.Fields, after.Reflection.Fields) {
		t.Fatal("lost runtime contract")
	}
	opt.Doc.Name = "Changed"
	if err = ms.CheckQuality(opt, low, nil); err == nil {
		t.Fatal("approved stale candidate")
	}
}

func TestPackingPreservesChannelsAndProfiles(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	copy(img.Pix, []byte{20, 30, 40, 0, 44, 54, 68, 128, 12, 16, 20, 0, 60, 100, 16, 240})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	key := ms.EmbeddedTexture(buf.Bytes())
	data, err := rendering.TexturePixelsFromAsset(nil, key)
	if err != nil || !bytes.Equal(data.Mem, img.Pix) {
		t.Fatal(data.Mem, err)
	}
	d := m.New("Packed", m.DomainUnlit)
	d.Parameters = []m.Parameter{{ID: "a", Type: m.Texture2D, Asset: key}, {ID: "b", Type: m.Texture2D, Asset: key}, {ID: "s", Type: m.Sampler}}
	d.Nodes = []m.Node{{ID: "texA", Op: "param", Ref: "a"}, {ID: "texB", Op: "param", Ref: "b"}, {ID: "filter", Op: "param", Ref: "s"}, m.Apply("uv", "uv"), m.Apply("sampleA", "sample", "texA", "filter", "uv"), m.Apply("sampleB", "sample", "texB", "filter", "uv"), m.Apply("r", "x", "sampleA"), m.Apply("g", "y", "sampleB"), m.Apply("b", "z", "sampleB"), m.Apply("a", "w", "sampleA"), m.Apply("color", "color", "r", "g", "b")}
	d.Outputs["color"] = "color"
	d.Outputs["opacity"] = "a"
	s := ms.State{Doc: d, Blend: "opaque"}
	doc := &Document{}
	r := ms.BakeRecipe{Kind: "pack", Channels: []string{"r", "g", "b", "a"}, Width: 2, Height: 2}
	cand, err := doc.BakeStudio(t.Context(), s, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Compile(cand.Doc)
	if err != nil {
		t.Fatal(err)
	}
	c, err := doc.MaterialProfile(cand, p, "Mobile", nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Samples != 1 || c.Slots != 1 || c.Instance != 64 || c.Bytes != 20 || c.Textures[0].Mips != 2 || len(c.Wires) != c.Instructions {
		t.Fatalf("bad cost %+v", c)
	}
	layout, _ := p.RendererLayout()
	data, err = rendering.TexturePixelsFromAsset(nil, layout.Samplers[0].Texture.Asset)
	if err != nil || !bytes.Equal(data.Mem, img.Pix) {
		t.Fatal(data.Mem, err)
	}
	r.Filter = "nearest"
	if _, err = doc.BakeStudio(t.Context(), s, r, nil); err == nil {
		t.Fatal("accepted filter mismatch")
	}
	r = ms.BakeRecipe{Kind: "resize", Node: "a", Width: 2, Height: 1}
	cand, err = doc.BakeStudio(t.Context(), s, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err = rendering.TexturePixelsFromAsset(nil, ms.Parameter(&cand.Doc, "a").Asset)
	if err != nil || !bytes.Equal(data.Mem, []byte{16, 23, 30, 0, 52, 77, 42, 184}) {
		t.Fatal(data.Mem, err)
	}
}
