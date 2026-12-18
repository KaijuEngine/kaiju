package paint

import (
	"bytes"
	"fmt"
	"image"
	"strings"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// SpriteBorder is immutable source metadata. The CSS longhands on BorderImage
// are kept separately so cascade order and per-element overrides are independent.
type SpriteBorder struct {
	Texture string
	Frame   visual2d.Frame
	Default visual2d.Borders
}

func (b *BorderImage) LoadSource(id string, read func(string) ([]byte, error)) error {
	asset, region, hasRegion := strings.Cut(id, "#")
	if !visual2d.ValidID(asset) || hasRegion && !visual2d.ValidID(region) {
		return fmt.Errorf("invalid border source %q", id)
	}
	raw, err := read(asset)
	if err != nil {
		return err
	}
	b.Source = nil
	b.Sprite = SpriteBorder{}
	if !hasRegion && !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		b.Source, err = DecodeBorderTexture(raw)
		return err
	}
	doc, err := visual2d.DecodeSprite(raw, asset)
	if err != nil {
		return err
	}
	r, ok := doc.Region(region)
	if !hasRegion && len(doc.Regions) == 1 {
		r, ok = doc.Regions[0], true
	}
	if !ok {
		return fmt.Errorf("choose a valid region in sprite %q", asset)
	}
	raw, err = read(doc.Texture)
	if err != nil {
		return err
	}
	atlas, err := DecodeBorderTexture(raw)
	if err != nil {
		return err
	}
	if err = doc.Validate(matrix.Vec2i{int32(atlas.Bounds().Dx()), int32(atlas.Bounds().Dy())}); err != nil {
		return err
	}
	b.Source = atlas
	b.Sprite = SpriteBorder{Texture: doc.Texture, Frame: r.Frame, Default: visual2d.Borders{Fill: true}}
	if r.Borders != nil {
		b.Sprite.Default = *r.Borders
	}
	return nil
}

func (b BorderImage) SourceSize() (int, int) {
	if b.Sprite.Texture != "" {
		return int(b.Sprite.Frame.Size[0]), int(b.Sprite.Frame.Size[1])
	}
	if b.Source == nil {
		return 0, 0
	}
	return b.Source.Rect.Dx(), b.Source.Rect.Dy()
}

func (b BorderImage) resolved() BorderImage {
	if b.Sprite.Texture == "" {
		return b
	}
	d := b.Sprite.Default
	if !b.HasSlice {
		b.Fill = d.Fill
		for i, n := range d.Insets {
			b.Slice[i] = Metric{Value: n}
		}
	}
	if !b.HasRepeat {
		b.Repeat = [2]string{d.X, d.Y}
	}
	if !b.HasWidth {
		for i := range b.Width {
			b.Width[i] = Metric{Unit: "auto"}
		}
	}
	return b
}

// RasterSprite paints a source-region layout using nearest texel centers. The
// output can be a scaled preview. Destination always measures logical pixels.
func RasterSprite(atlas *image.NRGBA, layout visual2d.BorderLayout, bounds image.Rectangle, offset matrix.Vec2, scale matrix.Vec2) *image.NRGBA {
	out := image.NewNRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		py := (matrix.Float(y) + .5 + offset[1]) * scale[1]
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			p := matrix.Vec2{(matrix.Float(x) + .5 + offset[0]) * scale[0], py}
			src, ok := layout.Sample(p)
			if !ok {
				continue
			}
			col := atlas.NRGBAAt(int(src[0])+atlas.Rect.Min.X, int(src[1])+atlas.Rect.Min.Y)
			out.SetNRGBA(x, y, col)
		}
	}
	return out
}
