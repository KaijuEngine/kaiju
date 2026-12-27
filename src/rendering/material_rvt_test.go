// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"image"
	"slices"
	"testing"
	"weak"

	"kaijuengine.com/engine/assets"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestRVTTextureWriterFingerprint(t *testing.T) {
	d := m.New("Moss", m.DomainSurface)
	d.Parameters = []m.Parameter{{ID: "charge", Type: m.Float}, {ID: "image", Type: m.Texture2D, Asset: "green"}, {ID: "filter", Type: m.Sampler, Asset: "nearest"}}
	for _, p := range d.Parameters {
		d.Nodes = append(d.Nodes, m.Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	d.Nodes = append(d.Nodes, m.Apply("uv", "uv"), m.Apply("base", "sample", "image", "filter", "uv"), m.Apply("tint", "rgb", "base"), m.Apply("color", "mul", "tint", "charge"))
	d.Outputs = map[string]string{"color": "tint", "rvt_color": "color"}
	p, err := m.Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := p.RendererLayout()
	if err != nil {
		t.Fatal(err)
	}
	w, err := p.RVTWriter(layout)
	if err != nil {
		t.Fatal(err)
	}
	sd := parameterShader(t)
	sd.modules = &materialModules{rvt: w}
	tex := &Texture{TexturePixelCache: []byte{255, 0, 0, 0, 0, 255, 0, 0}, Filter: int(textures.TextureFilterNearest)}
	tex.Width, tex.Height = 2, 1
	mat := &Material{Shader: NewShader(sd.Compile()), Textures: []*Texture{tex}}
	draw := mat.Shader.NewPropertyDrawInstance()
	fingerprint := func() [32]byte {
		digest, err := mat.RVTFingerprint(draw, nil)
		if err != nil {
			t.Fatal(err)
		}
		return digest
	}
	if err := draw.SetFloat("charge", .5); err != nil {
		t.Fatal(err)
	}
	first := fingerprint()
	if first == ([32]byte{}) {
		t.Fatal("empty digest")
	}
	if err := draw.SetFloat("frost", .3); err != nil {
		t.Fatal(err)
	}
	if fingerprint() != first {
		t.Fatal("unconnected property changed writer hash")
	}
	write, err := mat.RVTWriter(nil, draw)
	if err != nil {
		t.Fatal(err)
	}
	out := write(terrainvt.Sample{UV: matrix.Vec2{-.25, .4}})
	if out.Color[1] != .5 || out.Color[0] != 0 {
		t.Fatal("sampled transparent green", out)
	}
	dual, gpu, err := mat.RVTWriters(nil, draw)
	if err != nil || gpu == nil || gpu.Unsupported != "" || len(gpu.Words) < 2 {
		t.Fatal("GPU projection unavailable", gpu, err)
	}
	if got := dual(terrainvt.Sample{UV: matrix.Vec2{-.25, .4}}); got != out {
		t.Fatal("inconsistent CPU fallback", got)
	}
	if tail := gpu.Words[len(gpu.Words)-2:]; tail[0] != 255 || tail[1] != 255<<8 {
		t.Fatal("missing hidden RGB", tail)
	}
	if err := draw.SetFloat("charge", .3); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := mat.RVTWriters(nil, draw); err != nil || changed == nil || changed.Unsupported != "" || slices.Equal(gpu.Words, changed.Words) {
		t.Fatal("writer instance change did not update the compute program", err)
	}
	if fingerprint() == first {
		t.Fatal("connected parameter missing from digest")
	}
	if err := draw.SetFloat("charge", .5); err != nil {
		t.Fatal(err)
	}
	tex.TexturePixelCache[5] = 0
	if fingerprint() == first {
		t.Fatal("texture bytes missing from digest")
	}
	tex.TexturePixelCache[5] = 255
	if fingerprint() != first {
		t.Fatal("restoring the texture did not restore the digest")
	}
	tex.Filter = int(textures.TextureFilterLinear)
	if fingerprint() == first {
		t.Fatal("filter missing from digest")
	}
}

func TestRVTLinearMip(t *testing.T) {
	pixels := textures.TextureData{Width: 2, Height: 1, InternalFormat: textures.TextureInputTypeRgba8, Mem: []byte{255, 0, 0, 0, 0, 255, 0, 0}}
	sample, err := rvtSampler(pixels, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ x, lod, red matrix.Float }{{.25, 0, 1}, {0, 0, .5}, {.25, 1, .5}, {.25, .5, .75}, {.25, 200, .5}} {
		got := sample(matrix.Vec2{test.x, 0}, test.lod)
		if got[0] != test.red || got[1] != 1-test.red || got[3] != 0 {
			t.Fatal(test, got)
		}
	}
}

func TestRVTWriterReadsUDIMPages(t *testing.T) {
	tile := func(channel int) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, 512, 256))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i+channel], img.Pix[i+3] = 255, 255
		}
		return img
	}
	a := tile(0)
	a.Pix[0], a.Pix[1] = 0, 255 // fine detail absent at coarse mips
	data, err := vt.EncodeUDIM(map[int]*image.NRGBA{1001: a, 1002: tile(1), 1011: tile(2)}, vt.Linear)
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{vt.AssetKey("grid"): data})
	root := &Material{Textures: []*Texture{{Key: "#svt/grid/merged"}}, programConfig: &materialProgramConfig{
		textures: []MaterialTextureData{{Texture: "grid", Filter: "Nearest"}},
		virtual:  []VirtualTextureBinding{{Slot: 0, UDIMCols: 2, UDIMRows: 2}},
	}}
	for _, stream := range []*streamImages{nil, {key: "grid"}} {
		root.Textures[0].stream = stream
		src, err := root.rvtStream(db, 0)
		if err != nil || src.product == nil {
			t.Fatal("missing projection source", err)
		}
		sample, err := src.sampler()
		if err != nil {
			t.Fatal(err)
		}
		for _, test := range []struct {
			uv   matrix.Vec2
			want matrix.Vec4
		}{
			{matrix.Vec2{0, 0}, matrix.Vec4{0, 1, 0, 1}},
			{matrix.Vec2{.5, .5}, matrix.Vec4{1, 0, 0, 1}},
			{matrix.Vec2{1.5, .5}, matrix.Vec4{0, 1, 0, 1}},
			{matrix.Vec2{.5, -.5}, matrix.Vec4{0, 0, 1, 1}},
			{matrix.Vec2{1.5, -.5}, matrix.Vec4{}},
		} {
			if got := sample(test.uv, 0); got != test.want {
				t.Fatal(test.uv, got, test.want)
			}
		}
		if got := sample(matrix.Vec2{}, 1); got[0] < .7 || got[1] < .2 {
			t.Fatal("wrong explicit mip", got)
		}
	}
	plain := &Material{Textures: []*Texture{{Key: "replacement"}}}
	plain.Root = weak.Make(root)
	if src, err := plain.rvtStream(db, 0); err != nil || src.product != nil {
		t.Fatal("ordinary override retained the UDIM grid")
	}
}
