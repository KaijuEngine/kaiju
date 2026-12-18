package authoring

import (
	"errors"
	"image"
	"image/color"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/systems/shape2d"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

// TraceSpriteShape samples the renderer's visible layers in local coordinates,
// preserving crop, size, pivot, flips, and the first frame of an animated clip.
// Its output is a normal editable polygon with no live asset dependency.
func TraceSpriteShape(files *pfs.FileSystem, cache *db.Cache, d renderer.SpriteRendererEntityData, threshold uint8, tolerance matrix.Float) (shape2d.Trace, error) {
	doc, err := d.Source(func(id string) ([]byte, error) {
		cc, err := cache.Read(id)
		if err != nil {
			return nil, err
		}
		return files.ReadFile(cc.Path)
	})
	if err != nil {
		return shape2d.Trace{}, err
	}
	imgs := map[string]image.Image{}
	parts, err := d.Parts(doc, func(id string) (matrix.Vec2i, error) {
		raw, size, err := cache.SpriteTexture(files, id)
		if err == nil {
			imgs[id], err = decodeSpriteImage(raw)
		}
		return size, err
	})
	if err != nil {
		return shape2d.Trace{}, err
	}
	if len(parts) == 0 {
		return shape2d.Trace{}, errors.New("sprite has no visible parts")
	}
	lo, hi := parts[0].Quad.Center, parts[0].Quad.Center
	for _, p := range parts {
		q := p.Quad
		lo = matrix.Vec2Min(lo, q.Center.Subtract(q.Size.Scale(.5)))
		hi = matrix.Vec2Max(hi, q.Center.Add(q.Size.Scale(.5)))
	}
	span := hi.Subtract(lo)
	var size [2]int
	for i, n := range span {
		pixels := n * matrix.Abs(parts[0].PixelsPerUnit[i])
		if !(n > 0 && pixels > 0 && pixels <= 1<<24) {
			return shape2d.Trace{}, errors.New("invalid sprite dimensions for tracing")
		}
		size[i] = max(1, int(matrix.Round(pixels)))
	}
	w, h := size[0], size[1]
	if w > (1<<24)/h {
		return shape2d.Trace{}, errors.New("trace exceeds 16777216 pixels")
	}
	scale := matrix.Vec2{span[0] / matrix.Float(w), span[1] / matrix.Float(h)}
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			local := matrix.Vec2{matrix.Float(x) + .5, matrix.Float(h-y) - .5}.Multiply(scale).Add(lo)
			var alpha matrix.Float
			for i := range parts {
				p := &parts[i]
				uv, ok := p.Sample(local)
				if !ok {
					continue
				}
				img := imgs[p.Texture]
				b := img.Bounds()
				col := max(0, min(b.Dx()-1, int(uv[0]*matrix.Float(b.Dx()))))
				row := max(0, min(b.Dy()-1, int(uv[1]*matrix.Float(b.Dy()))))
				_, _, _, a := img.At(col+b.Min.X, row+b.Min.Y).RGBA()
				alpha += max(0, min(1, matrix.Float(a)/65535*p.Tint[3])) * (1 - alpha)
			}
			mask.SetAlpha(x, y, color.Alpha{A: uint8(matrix.Round(alpha * 255))})
		}
	}
	result, err := shape2d.TraceAlpha(mask, threshold, tolerance)
	if err != nil {
		return result, err
	}
	for i, p := range result.Shape.Points {
		result.Shape.Points[i] = lo.Add(p.Multiply(scale))
	}
	return result, result.Shape.Validate()
}
