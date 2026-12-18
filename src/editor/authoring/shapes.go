package authoring

import (
	"fmt"

	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/shape2d"
	light2d "kaijuengine.com/engine_entity_data/engine_entity_data_light2d"
	body2d "kaijuengine.com/engine_entity_data/engine_entity_data_physics2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
)

func optionalComponent[T engine.EntityData](d *Document, e *entity, kind string) (*T, error) {
	b, err := entityComponent(e, kind)
	if err != nil || b == nil {
		return nil, err
	}
	settings, err := componentSettings[T](d, *b, kind)
	return &settings, err
}

func (d *Document) checkShapes(e *entity) error {
	region, err := optionalComponent[shape.ShapeEntityData](d, e, "shape2d")
	if err != nil {
		return err
	}
	body, err := optionalComponent[body2d.BodyEntityData](d, e, "body2d")
	if err != nil {
		return err
	}
	collider, err := entityComponent(e, "tileCollider")
	if err != nil {
		return err
	}
	light, err := optionalComponent[light2d.Light2DEntityData](d, e, "light2d")
	if err != nil {
		return err
	}
	caster, err := optionalComponent[light2d.Occluder2DEntityData](d, e, "occluder2d")
	if err != nil {
		return err
	}
	if err := light2d.Validate(light, caster, region); err != nil {
		return err
	}
	return project.ValidateShapes(region, body, collider != nil)
}

func (d *Document) ShapeInstances() ([]shape2d.Instance, error) {
	var result []shape2d.Instance
	var failure error
	visit(&d.Stage.Entities, nil, func(l *location) bool {
		region, err := optionalComponent[shape.ShapeEntityData](d, l.get(), "shape2d")
		if err == nil && region != nil {
			var item shape2d.Instance
			item, err = region.Instance(l.id(), l.transform().WorldMatrix())
			if err == nil {
				result = append(result, item)
			}
		}
		if err != nil {
			failure = fmt.Errorf("shape2d on %q: %w", l.id(), err)
		}
		return err == nil
	})
	return result, failure
}

func (d *Document) TraceShape(id string, threshold uint8, tolerance matrix.Float) (shape2d.Trace, error) {
	l, err := d.find(id)
	if err != nil {
		return shape2d.Trace{}, err
	}
	b, err := entityComponent(l.get(), "sprite")
	if err != nil {
		return shape2d.Trace{}, err
	}
	if b == nil || d.Files == nil || d.Cache == nil {
		return shape2d.Trace{}, fmt.Errorf("tracing requires a project sprite on %q", id)
	}
	sprite, err := d.SpriteSettings(*b)
	if err != nil {
		return shape2d.Trace{}, err
	}
	return TraceSpriteShape(d.Files, d.Cache, sprite, threshold, tolerance)
}
