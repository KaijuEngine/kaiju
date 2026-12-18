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

// SpriteGeometry builds the same local quad as the live renderer, reading
// source assets without initializing Vulkan or populating import caches.
func (d *Document) SpriteGeometry(b stages.EntityDataBinding) ([]rendering.Vertex, []uint32, error) {
	surface, err := d.SpriteSurface(b)
	return surface.Vertices, surface.Indices, err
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

func (d *Document) SpriteSurface(b stages.EntityDataBinding) (SpriteSurface, error) {
	s, err := d.SpriteSettings(b)
	if err != nil {
		return SpriteSurface{}, err
	}
	if d.Cache == nil || d.Files == nil {
		return SpriteSurface{}, errors.New("sprite requires a project filesystem")
	}
	doc, err := s.Source(d.spriteBytes)
	if err != nil {
		return SpriteSurface{}, err
	}
	_, size, err := d.Cache.SpriteTexture(d.Files, doc.Texture)
	if err != nil {
		return SpriteSurface{}, err
	}
	q, err := s.Quad(doc, size)
	if err != nil {
		return SpriteSurface{}, err
	}
	color := s.Tint
	color[3] *= s.Opacity
	vertices, indices := sprite.QuadData(q, color)
	return SpriteSurface{vertices, indices, doc.Texture, string(s.Material), s, doc.PixelsPerUnit}, nil
}
