package authoring

import (
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/editor/composition"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/component_schema/go_binding"
	"kaijuengine.com/engine/stages"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func componentSettings[T engine.EntityData](d *Document, b stages.EntityDataBinding, kind string) (T, error) {
	var zero T
	if componentNames[b.RegistraionKey] != kind {
		return zero, fmt.Errorf("expected %s binding", kind)
	}
	schema, t, err := d.componentLayout(kind)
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
			return zero, fmt.Errorf("%s.%s: %w", kind, name, err)
		}
	}
	return instance.Interface().(T), nil
}

type layoutFrame struct {
	id        string
	bounds    composition.Box
	position  matrix.Vec3
	settings  camera.CameraEntityData
	spritePPU matrix.Float
}

// DrawOrder reports the authored back-to-front sprite order at the current
// pose. Resolve per-image density only when a pixel snap actually needs it.
func (d *Document) DrawOrder(id string, width, height int) ([]args, error) {
	var frame layoutFrame
	var err error
	if id != "" {
		frame, err = d.layoutCamera(id, width, height)
		if err != nil {
			return nil, err
		}
	} else if width != 0 || height != 0 {
		return nil, errors.New("viewport dimensions require a camera")
	}
	type draw struct {
		key  rendering.DrawOrder
		info args
	}
	draws := []draw{}
	density := map[string]matrix.Float{}
	visit(&d.Stage.Entities, nil, func(l *location) bool {
		for _, b := range l.get().DataBinding {
			if componentNames[b.RegistraionKey] != "sprite" {
				continue
			}
			s, sErr := d.SpriteSettings(b)
			if sErr != nil {
				err = sErr
				return false
			}
			world := l.transform().WorldMatrix()
			order := s.DrawOrder(world, l.id())
			info := args{"id": l.id(), "name": l.get().Name, "layer": order.Layer, "layerName": order.LayerName, "group": order.Group, "groupOrder": order.GroupOrder, "order": order.Order, "sortY": order.SortY, "y": order.Y, "locked": l.get().Locked, "worldPosition": world.ExtractPosition()}
			if id != "" {
				ppu := frame.spritePPU
				if s.PixelSnap && ppu <= 0 {
					key := string(s.Sprite)
					if ppu = density[key]; ppu == 0 {
						doc, sourceErr := s.Source(d.spriteBytes)
						if sourceErr != nil {
							err = sourceErr
							return false
						}
						ppu = doc.PixelsPerUnit
						density[key] = ppu
					}
				}
				info["displayPosition"] = s.DisplayPosition(world, frame.position, ppu)
			}
			draws = append(draws, draw{order, info})
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(draws, func(a, b draw) int { return rendering.CompareDrawOrder(&a.key, &b.key) })
	result := make([]args, len(draws))
	for i, draw := range draws {
		result[i] = draw.info
	}
	return result, nil
}

// Framing describes the authored camera at a requested output size.
func (d *Document) Framing(id string, width, height int) (args, error) {
	f, err := d.layoutCamera(id, width, height)
	if err != nil {
		return nil, err
	}
	frame := f.settings.Framing(float32(width), float32(height))
	r := frame.Viewport
	dx, dy := r[2]*matrix.Float(f.settings.SafeArea), r[3]*matrix.Float(f.settings.SafeArea)
	safe := matrix.Vec4{r[0] + dx, r[1] + dy, r[2] - 2*dx, r[3] - 2*dy}
	return args{"id": f.id, "position": f.position, "min": f.bounds.Min, "max": f.bounds.Max, "viewport": r, "safeArea": safe, "scale": frame.Scale, "spritePPU": f.spritePPU}, nil
}

func (d *Document) layoutCamera(id string, width, height int) (layoutFrame, error) {
	var out layoutFrame
	if width <= 0 || height <= 0 {
		return out, errors.New("provide positive viewport width and height")
	}
	l, err := d.find(id)
	if err != nil {
		return out, err
	}
	for _, b := range l.get().DataBinding {
		if b.RegistraionKey != camera.BindingKey() {
			continue
		}
		settings, err := componentSettings[camera.CameraEntityData](d, b, "camera")
		if err != nil {
			return out, err
		}
		if settings.Type != camera.CameraTypeOrthographic {
			return out, errors.New("expected an orthographic camera")
		}
		if err := settings.ValidateFraming(); err != nil {
			return out, err
		}
		cam := settings.NewCamera(l.transform(), float32(width), float32(height))
		if !cam.Forward().XY().Equals(matrix.Vec2Zero()) {
			return out, errors.New("2D layout requires a camera facing the XY plane")
		}
		center := cam.Position().XY()
		half := matrix.Vec2{matrix.Float(cam.Width()) / 2, matrix.Float(cam.Height()) / 2}
		return layoutFrame{id: l.id(), position: cam.Position(), spritePPU: cameras.SpritePixelsPerUnit(cam), settings: settings, bounds: composition.Box{Min: center.Subtract(half), Max: center.Add(half)}}, nil
	}
	return out, fmt.Errorf("%q has no camera", id)
}
