package authoring

import (
	"fmt"

	light2d "kaijuengine.com/engine_entity_data/engine_entity_data_light2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// AttachLights2D gives production renders and portable diagnostics the same
// binding defaults and ordering as live Stage and exported games.
func (d *Document) AttachLights2D(s *rendering.Lights2D, e *entity, world *matrix.Transform) error {
	light, err := optionalComponent[light2d.Light2DEntityData](d, e, "light2d")
	if err != nil {
		return err
	}
	caster, err := optionalComponent[light2d.Occluder2DEntityData](d, e, "occluder2d")
	if err != nil {
		return err
	}
	if light == nil && caster == nil {
		return nil
	}
	region, err := optionalComponent[shape.ShapeEntityData](d, e, "shape2d")
	if err != nil {
		return err
	}
	if light != nil {
		src, err := light.Source(region)
		if err != nil {
			return err
		}
		s.Attach(e.Id, false, func() (rendering.Light2D, bool) { return src.Read(world.WorldMatrix()), true })
	}
	if caster != nil {
		src, err := caster.Source(region)
		if err != nil {
			return err
		}
		s.Attach(e.Id, true, func() (rendering.Light2D, bool) { return src.Read(world.WorldMatrix()), true })
	}
	return nil
}

func (d *Document) LightContributions(point matrix.Vec2, layer int32, normal matrix.Vec3) ([]rendering.Light2DContribution, error) {
	var lights rendering.Lights2D
	var failure error
	visit(&d.Stage.Entities, nil, func(l *location) bool {
		if err := d.AttachLights2D(&lights, l.get(), l.transform()); err != nil {
			failure = fmt.Errorf("2D lighting on %q: %w", l.id(), err)
		}
		return failure == nil
	})
	if failure != nil {
		return nil, failure
	}
	return lights.Contributions(point, layer, normal), nil
}
