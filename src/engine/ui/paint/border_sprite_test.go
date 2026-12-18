package paint

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func TestPackedSpriteSourceAndElementOverrides(t *testing.T) {
	atlas := image.NewNRGBA(image.Rect(0, 0, 12, 9))
	for y := 0; y < 9; y++ {
		for x := 0; x < 12; x++ {
			atlas.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), 180, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, atlas); err != nil {
		t.Fatal(err)
	}
	region := visual2d.Region{
		ID: "piece", Name: "Frame", Packed: true,
		Frame:   visual2d.Frame{Size: matrix.Vec2i{8, 7}, Trim: matrix.Vec2i{1, 1}, Source: matrix.Vec4i{6, 0, 6, 5}},
		Borders: &visual2d.Borders{Insets: [4]matrix.Float{2, 2, 2, 2}, X: "mirror", Y: "repeat", Fill: true},
	}
	doc := visual2d.SpriteDocument{Header: visual2d.Header{ContentID: "sprite", Kind: "sprite", Version: 1}, Texture: "atlas", PixelsPerUnit: 100, Regions: []visual2d.Region{region}}
	data, err := doc.RuntimeBytes(matrix.Vec2i{12, 9})
	if err != nil {
		t.Fatal(err)
	}
	read := func(id string) ([]byte, error) {
		if id == "atlas" {
			return buf.Bytes(), nil
		}
		return data, nil
	}
	b := DefaultBorderImage()
	if err := b.LoadSource("sprite#missing", read); err == nil {
		t.Fatal("accepted missing region")
	}
	if err := b.LoadSource("sprite#piece", read); err != nil {
		t.Fatal(err)
	}
	if w, h := b.SourceSize(); w != 8 || h != 7 {
		t.Fatal("used atlas instead of logical size")
	}
	for _, dest := range []matrix.Vec2{{17, 11}, {3, 3}} {
		out, err := RasterBorderImage(b, dest[0], dest[1], matrix.Vec4{})
		if err != nil {
			t.Fatal(err)
		}
		for y := 0; y < out.Bounds().Dy(); y++ {
			for x := 0; x < out.Bounds().Dx(); x++ {
				var want color.NRGBA
				src, visible := region.Borders.Sample(region.Frame, dest, matrix.Vec2{matrix.Float(x) + .5, matrix.Float(y) + .5})
				if visible {
					want = atlas.NRGBAAt(int(src[0]), int(src[1]))
				}
				if got := out.NRGBAAt(x, y); got != want {
					t.Fatalf("pixel %d,%d got %v expected %v", x, y, got, want)
				}
			}
		}
	}
	override := b
	override.HasSlice = true
	override.Slice = [4]Metric{{25, "%"}, {25, "%"}, {25, "%"}, {25, "%"}}
	override.HasRepeat = true
	override.Repeat = [2]string{"round", "space"}
	override.HasWidth = true
	override.Width = [4]Metric{{2, "px"}, {2, "px"}, {2, "px"}, {2, "px"}}
	local, err := RasterBorderImage(override, 18, 12, matrix.Vec4{})
	if err != nil {
		t.Fatal(err)
	}
	inherited, err := RasterBorderImage(b, 18, 12, matrix.Vec4{})
	if err != nil {
		t.Fatal(err)
	}
	if local.NRGBAAt(9, 6).A != 0 || inherited.NRGBAAt(9, 6).A != 255 {
		t.Fatal("per-element override changed the shared default")
	}
}
