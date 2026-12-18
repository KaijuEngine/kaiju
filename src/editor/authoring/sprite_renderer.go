package authoring

import (
	"errors"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func (d *Document) SpriteSettings(b stages.EntityDataBinding) (renderer.SpriteRendererEntityData, error) {
	return componentSettings[renderer.SpriteRendererEntityData](d, b, "sprite")
}

// SpriteGeometry combines all visible parts for Stage bounds.
func (d *Document) SpriteGeometry(b stages.EntityDataBinding) ([]rendering.Vertex, []uint32, error) {
	_, _, parts, err := d.spriteParts(b)
	if err != nil {
		return nil, nil, err
	}
	verts, ids := sprite.Geometry(parts)
	return verts, ids, nil
}

type SpriteSurface struct {
	Vertices          []rendering.Vertex
	Indices           []uint32
	Texture, Material string
	Settings          renderer.SpriteRendererEntityData
	SourcePPU         matrix.Float
}

func (d *Document) spriteBytes(id string) ([]byte, error) {
	cc, err := d.asset(id, "Sprite")
	if err != nil {
		return nil, err
	}
	return readSprite(d.Files, cc.Path, cc.Id())
}

func (d *Document) spriteParts(b stages.EntityDataBinding) (renderer.SpriteRendererEntityData, matrix.Float, []sprite.Part, error) {
	s, err := d.SpriteSettings(b)
	if err != nil {
		return s, 0, nil, err
	}
	if d.Cache == nil || d.Files == nil {
		return s, 0, nil, errors.New("sprite requires a project filesystem")
	}
	doc, err := s.Source(d.spriteBytes)
	if err != nil {
		return s, 0, nil, err
	}
	inputs, err := s.Overrides(doc)
	if err != nil {
		return s, 0, nil, err
	}
	if err := d.validateSpriteMaterial(string(s.Material), inputs); err != nil {
		return s, 0, nil, err
	}
	parts, err := s.Parts(doc, func(key string) (matrix.Vec2i, error) {
		_, size, err := d.Cache.SpriteTexture(d.Files, key)
		return size, err
	})
	return s, doc.PixelsPerUnit, parts, err
}

func (d *Document) validateSpriteMaterial(id string, inputs sprite.Overrides) error {
	if id == "" {
		return nil
	}
	cc, err := d.asset(id, "Material")
	if err != nil {
		return err
	}
	var m rendering.MaterialData
	if err := d.readAssetDocument(cc, &m); err != nil {
		return err
	}
	return inputs.ValidateMaterial(&m)
}

func (d *Document) SpriteSurfaces(b stages.EntityDataBinding) ([]SpriteSurface, error) {
	s, ppu, parts, err := d.spriteParts(b)
	if err != nil {
		return nil, err
	}
	surfaces := make([]SpriteSurface, 0, len(parts))
	for _, part := range parts {
		verts, ids := sprite.Geometry([]sprite.Part{part})
		surfaces = append(surfaces, SpriteSurface{verts, ids, part.Texture, string(s.Material), s, ppu})
	}
	return surfaces, nil
}
