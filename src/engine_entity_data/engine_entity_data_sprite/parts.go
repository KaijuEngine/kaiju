package engine_entity_data_sprite

import (
	"errors"
	"fmt"

	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
)

// Parts resolves the same local geometry for Stage, headless tools and Play.
// Texture sizes are read at most once per distinct visible texture.
func (d SpriteRendererEntityData) Parts(doc visual2d.SpriteDocument, dimensions func(string) (matrix.Vec2i, error)) ([]sprite.Part, error) {
	sample, err := d.RigSample(doc)
	if err != nil {
		return nil, err
	}
	return d.sampleParts(doc, sample, dimensions)
}

func (d SpriteRendererEntityData) sampleParts(doc visual2d.SpriteDocument, sample visual2d.RigSample, dimensions func(string) (matrix.Vec2i, error)) ([]sprite.Part, error) {
	size, err := dimensions(doc.Texture)
	if err != nil {
		return nil, err
	}
	l, err := d.layout(doc, size)
	if err != nil {
		return nil, err
	}
	base := sprite.Part{Texture: doc.Texture, Quad: l.quad, Tint: d.Tint, Pivot: l.region.Pivot, PixelsPerUnit: l.signedPPU(d, doc.PixelsPerUnit)}
	base.Tint[3] *= d.Opacity
	if d.DrawMode == DrawModeNineSlice {
		b := visual2d.Borders{Fill: true}
		if l.region.Borders != nil {
			b = *l.region.Borders
		} else if !d.OverrideBorders {
			return nil, errors.New("nine-slicing requires region borders or overridden insets")
		}
		if d.OverrideBorders {
			b.Insets = d.Borders
		}
		dest := matrix.Vec2{matrix.Float(l.region.Size[0]) * l.scale[0], matrix.Float(l.region.Size[1]) * l.scale[1]}
		patches, err := b.Patches(l.region.Frame, dest)
		if err != nil || len(patches) == 0 {
			return nil, err
		}
		base.Patches = make([]visual2d.Quad, len(patches))
		for i, p := range patches {
			base.Patches[i] = d.patch(p, size, l.region.Pivot.Multiply(l.scale), doc.PixelsPerUnit)
		}
	}
	if !l.layered {
		if err := d.bindRigMesh(doc, sample, &base, l.region.ID, l.region.Frame, size); err != nil {
			return nil, err
		}
		return []sprite.Part{base}, nil
	}
	layers, err := doc.ResolveLayers(d.Variation, d.Layer)
	if err != nil {
		return nil, err
	}
	sizes := map[string]matrix.Vec2i{doc.Texture: size}
	parts := make([]sprite.Part, 0, len(layers))
	for _, layer := range layers {
		part := base
		part.Layer = layer.ID
		if layer.Texture != "" {
			part.Texture = layer.Texture
		}
		img, ok := sizes[part.Texture]
		if !ok {
			img, err = dimensions(part.Texture)
			if err != nil {
				return nil, fmt.Errorf("layer %s: %w", layer.Name, err)
			}
			sizes[part.Texture] = img
		}
		f, err := doc.LayerFrame(layer, img)
		if err != nil {
			return nil, err
		}
		// Translate the layer's own pivot onto its canvas offset before
		// reflecting the entire composition around the authored pivot.
		f.Pivot = f.Pivot.Add(base.Pivot).Subtract(layer.Offset)
		part.Quad, err = f.Quad(img, doc.PixelsPerUnit, d.FlipX, d.FlipY)
		if err != nil {
			return nil, err
		}
		if err = l.resize(&part.Quad); err != nil {
			return nil, err
		}
		for i, tint := range layer.Tint {
			part.Tint[i] *= tint
		}
		part.Tint[3] *= layer.Opacity
		if err := d.bindRigMesh(doc, sample, &part, layer.Region, f, img); err != nil {
			return nil, err
		}
		parts = append(parts, part)
	}
	return parts, nil
}

func (l spriteLayout) signedPPU(d SpriteRendererEntityData, ppu matrix.Float) matrix.Vec2 {
	var result matrix.Vec2
	for i, flip := range [2]bool{d.FlipX, d.FlipY} {
		result[i] = ppu / l.scale[i]
		if flip != (i == 1) {
			result[i] *= -1
		}
	}
	return result
}

// Patch source rectangles use signed, top-left atlas pixels. The stock shader
// expects a bottom-left UV offset. Geometry stays positive even when mirrored.
func (d SpriteRendererEntityData) patch(p visual2d.BorderPatch, size matrix.Vec2i, pivot matrix.Vec2, ppu matrix.Float) visual2d.Quad {
	var q visual2d.Quad
	for i, flip := range [2]bool{d.FlipX, d.FlipY} {
		w := p.Destination[i+2]
		q.Size[i] = w / ppu
		q.Center[i] = (p.Destination[i] + w/2 - pivot[i]) / ppu
		origin, span := p.Source[i], p.Source[i+2]
		if i == 1 {
			origin = matrix.Float(size[i]) - origin - span
			q.Center[i] *= -1
		}
		if flip {
			origin += span
			span *= -1
			q.Center[i] *= -1
		}
		q.UVs[i], q.UVs[i+2] = origin/matrix.Float(size[i]), span/matrix.Float(size[i])
	}
	return q
}
