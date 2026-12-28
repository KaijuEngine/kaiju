package mesh_terrain

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

func TestTextureRGBAImport(t *testing.T) {
	for _, format := range []string{"rgba8", "rgba16f", "rgba32f"} {
		pixels := []float32{1, 0, 0, 0, 0, 1, 0, 1}
		if format != "rgba8" {
			pixels = []float32{-1, .25, 3, 0, .5, 2, 0, 1}
		}
		data, err := textures.EncodeBaked(format, 2, 1, pixels)
		if err != nil {
			t.Fatal(err)
		}
		r, err := DecodeHeightmap(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Colors) != 2 || r.Colors[0] != matrix.Color(pixels[:4]) || r.Colors[1] != matrix.Color(pixels[4:]) {
			t.Fatal(format, r.Colors)
		}
		if format == "rgba8" && r.Values[0] != 0 || format != "rgba8" && r.Values[0] != -1 {
			t.Fatal("scalar changed", format, r.Values)
		}
		op := Operation{Raster: r, TextureComponent: "green", AlphaCoverage: true}
		if op.SampleTexture(.5, 0) != matrix.Float(pixels[1]+pixels[5])*.5 || op.TextureCoverage(.5, 0) != .5 {
			t.Fatal("bilinear color or alpha")
		}
	}
}

func TestTextureRGBAOutputs(t *testing.T) {
	base, err := Grid(2, 2, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("Colors", base)
	if err != nil {
		t.Fatal(err)
	}
	r := &Raster{Width: 1, Height: 1, Values: []matrix.Float{.125}, Colors: []matrix.Color{{.25, .5, .75, .5}}}
	op := Operation{Tool: "texture", Radius: 3, Strength: 2, Raster: r, TextureComponent: "blue", AlphaCoverage: true}
	for _, name := range []string{"sample", "coverage", "red", "green", "blue", "alpha", "height"} {
		op.Outputs = append(op.Outputs, ModifierOutput{Channel: name, Source: name})
	}
	if err := s.Apply(op); err != nil {
		t.Fatal(err)
	}
	if s.Mesh.Positions[0].Y() != .75 {
		t.Fatal(s.Mesh.Positions)
	}
	for key, want := range map[string]matrix.Float{"sample": .375, "red": .125, "green": .25, "blue": .375, "alpha": .25, "coverage": .5, "height": .0625} {
		if got := s.Mesh.Weights[key][0]; got != want {
			t.Fatalf("%s got %v want %v", key, got, want)
		}
	}
	r.Colors[0][2] = 1
	if err := s.Apply(op); err != nil {
		t.Fatal(err)
	}
	ops := s.Layer(0).Operations
	if ops[0].Raster == ops[1].Raster || ops[0].Raster.Colors[0][2] != .75 || s.Mesh.Positions[0].Y() != 1.75 {
		t.Fatal("dedup discarded color changes")
	}
	r.Colors = append(r.Colors, matrix.Color{})
	if s.Apply(op) == nil {
		t.Fatal("invalid colors accepted")
	}
	r.Colors = nil
	if op.SampleTexture(.5, .5) != .125 || op.TextureCoverage(.5, .5) != 1 {
		t.Fatal("scalar fallback changed")
	}
	op.TextureComponent = "invalid"
	if s.Apply(op) == nil {
		t.Fatal("invalid component accepted")
	}
	op.TextureComponent = ""
	op.Outputs[0].Source = "invalid"
	if s.Apply(op) == nil {
		t.Fatal("invalid source accepted")
	}
}
