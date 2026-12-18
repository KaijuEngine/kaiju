package engine_entity_data_sprite

import (
	"testing"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
)

func partsFixture() visual2d.SpriteDocument {
	return visual2d.SpriteDocument{
		Header:  visual2d.Header{ContentID: "sheet", Kind: "sprite", Version: 1},
		Texture: "atlas", PixelsPerUnit: 1,
		Regions: []visual2d.Region{{ID: "panel", Name: "Panel", Frame: visual2d.Frame{
			Size: matrix.Vec2i{12, 10}, Trim: matrix.Vec2i{2, 2}, Pivot: matrix.Vec2{6, 5}, Source: matrix.Vec4i{4, 3, 8, 6},
		}}},
	}
}

func TestSpriteNineSliceMatchesSharedSampler(t *testing.T) {
	doc := partsFixture()
	r := &doc.Regions[0]
	r.Borders = &visual2d.Borders{Insets: [4]matrix.Float{3, 4, 3, 4}, X: "mirror", Y: "repeat", Fill: true}
	dim := func(string) (matrix.Vec2i, error) { return matrix.Vec2i{16, 16}, nil }
	for _, packed := range []bool{false, true} {
		if packed {
			r.Source[0] = 1 // The visible pixels fit, the original untrimmed image does not.
			r.Packed = true
		}
		for _, size := range []matrix.Vec2{{3, 2}, {22, 17}} {
			for i := range 8 {
				d := SpriteRendererEntityData{Sprite: "sheet", DrawMode: DrawModeNineSlice, Size: size, FlipX: i&1 != 0, FlipY: i&2 != 0, OverrideBorders: i&4 != 0, Borders: matrix.Vec4{4, 3, 3, 5}}
				parts, err := d.Parts(doc, dim)
				if err != nil || len(parts) != 1 {
					t.Fatalf("parts %d: %v", len(parts), err)
				}
				b := *r.Borders
				if d.OverrideBorders {
					b.Insets = d.Borders
				}
				for y := range int(size[1]) {
					for x := range int(size[0]) {
						pt := matrix.Vec2{matrix.Float(x) + .37, matrix.Float(y) + .43}
						local := pt.Subtract(size.Scale(.5))
						if d.FlipX {
							local[0] *= -1
						}
						if !d.FlipY {
							local[1] *= -1
						}
						want, visible := b.Sample(r.Frame, size, pt)
						got, hit := parts[0].Sample(local)
						if visible != hit || hit && want.Subtract(got.Scale(16)).Length() > .0001 {
							t.Fatalf("packed=%v size=%v flags=%d point=%v: got %v,%v want %v,%v", packed, size, i, pt, got.Scale(16), hit, want, visible)
						}
					}
				}
			}
		}
	}
	if r.Borders.Insets[0] != 3 {
		t.Fatal("override mutated shared source")
	}
}

func TestSpriteNineSliceRawTexture(t *testing.T) {
	d := SpriteRendererEntityData{Texture: "image", DrawMode: DrawModeNineSlice}
	doc, err := d.Source(nil)
	if err != nil {
		t.Fatal(err)
	}
	dim := func(string) (matrix.Vec2i, error) { return matrix.Vec2i{16, 16}, nil }
	if _, err := d.Parts(doc, dim); err == nil {
		t.Fatal("accepted missing borders")
	}
	d.OverrideBorders = true
	d.Borders = matrix.Vec4{2, 2, 2, 2}
	parts, err := d.Parts(doc, dim)
	if err != nil || len(parts) != 1 || len(parts[0].Patches) != 9 {
		t.Fatal(parts, err)
	}
	d.Borders[0] = 16
	if _, err := d.Parts(doc, dim); err == nil {
		t.Fatal("accepted invalid override")
	}
}

func TestSpriteLayeredParts(t *testing.T) {
	doc := partsFixture()
	doc.Layers = []visual2d.SpriteLayer{
		{ID: "face", Name: "Face", Texture: "portrait", Order: 2, Offset: matrix.Vec2{9, 3}, Pivot: matrix.Vec2{2, 1}, Tint: matrix.Color{.25, .5, 1, 1}, Opacity: .25},
		{ID: "body", Name: "Body", Region: "panel", Visible: true, Offset: matrix.Vec2{6, 5}, Pivot: matrix.Vec2{6, 5}, Tint: matrix.ColorWhite(), Opacity: 1},
		{ID: "shadow", Name: "Shadow", Texture: "portrait", Order: 1, Opacity: 1, Tint: matrix.ColorWhite()},
	}
	doc.Variations = []visual2d.Variation{{ID: "all", Name: "All", Layers: []string{"face", "body", "shadow"}}, {ID: "off", Name: "Off"}}
	loads := 0
	dim := func(key string) (matrix.Vec2i, error) {
		if key == "portrait" {
			loads++
			return matrix.Vec2i{4, 4}, nil
		}
		return matrix.Vec2i{16, 16}, nil
	}
	d := SpriteRendererEntityData{Sprite: "sheet", Opacity: .5, Tint: matrix.Color{1, 1, .5, .5}, FlipX: true, Size: matrix.Vec2{24, 20}}
	parts, err := d.Parts(doc, dim)
	if err != nil || len(parts) != 1 || loads != 0 || parts[0].Texture != "atlas" {
		t.Fatal(parts, err)
	}
	d.Variation = "all"
	parts, err = d.Parts(doc, dim)
	if err != nil || len(parts) != 3 || loads != 1 || parts[0].Texture != "atlas" {
		t.Fatal(parts, err)
	}
	face := parts[2]
	if face.Quad.Center != (matrix.Vec2{-6, 2}) || face.Quad.Size != (matrix.Vec2{8, 8}) || face.Tint != (matrix.Color{.25, .5, .5, .0625}) {
		t.Fatal(face)
	}
	if v, idx := sprite.Geometry(parts); len(v) != 12 || len(idx) != 18 || idx[12] < 8 {
		t.Fatal("bad combined selection mesh")
	}
	d.Variation = "off"
	if parts, err = d.Parts(doc, dim); err != nil || len(parts) != 0 || loads != 1 {
		t.Fatal(parts, err)
	}
	d.Layer = "face"
	doc.Layers[0].Name = "Expression"
	if parts, err = d.Parts(doc, dim); err != nil || len(parts) != 1 || parts[0].Quad != face.Quad {
		t.Fatal(parts, err)
	}
	for _, invalid := range []SpriteRendererEntityData{
		{Sprite: "sheet", Variation: "missing", Layer: "face"},
		{Sprite: "sheet", Layer: "missing"},
		{Sprite: "sheet", Variation: "all", Region: "panel"},
		{Sprite: "sheet", DrawMode: DrawModeNineSlice},
		{Sprite: "sheet", RepeatX: true},
	} {
		if _, err := invalid.Parts(doc, dim); err == nil {
			t.Fatalf("accepted %+v", invalid)
		}
	}
}
