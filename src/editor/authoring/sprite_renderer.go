package authoring

import (
	"errors"
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/rendering"
)

func (d *Document) SpriteSettings(b stages.EntityDataBinding) (renderer.SpriteRendererEntityData, error) {
	var zero renderer.SpriteRendererEntityData
	if b.RegistraionKey != renderer.BindingKey() {
		return zero, errors.New("expected sprite renderer binding")
	}
	schema, t, err := d.componentLayout("sprite")
	if err != nil {
		return zero, err
	}
	fields, err := schema.Migrate(b.Version, b.Fields)
	if err != nil {
		return zero, err
	}
	instance, err := go_binding.DefaultsFor(schema, t)
	if err != nil {
		return zero, err
	}
	for name, value := range fields {
		field := go_binding.FieldValue(instance, name)
		if err := engine.TrySetEntityDataValue(field, value); err != nil {
			return zero, fmt.Errorf("sprite.%s: %w", name, err)
		}
	}
	return instance.Interface().(renderer.SpriteRendererEntityData), nil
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
}

func (d *Document) SpriteSurface(b stages.EntityDataBinding) (SpriteSurface, error) {
	s, err := d.SpriteSettings(b)
	if err != nil {
		return SpriteSurface{}, err
	}
	if d.Cache == nil || d.Files == nil {
		return SpriteSurface{}, errors.New("sprite requires a project filesystem")
	}
	doc, err := s.Source(func(id string) ([]byte, error) {
		cc, err := d.asset(id, "Sprite")
		if err != nil {
			return nil, err
		}
		return readSprite(d.Files, cc.Path, cc.Id())
	})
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
	return SpriteSurface{vertices, indices, doc.Texture, string(s.Material)}, nil
}
