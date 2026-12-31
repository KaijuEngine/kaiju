// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	db "kaijuengine.com/editor/project/project_database/content_database"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	light "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
)

// Attach to the original node, preserving parent transforms and allowing
// cameras, lights and geometry on the same entity. Placement never replaces
// the designer's main camera.
func attachSceneComponents(e *entity, n db.ModelNode) error {
	if c := n.Camera; c != nil {
		b, err := initialBinding(camera.CameraEntityData{})
		if err != nil {
			return err
		}
		f := b.Fields
		if c.Type == "orthographic" {
			o := c.Orthographic
			f["Type"] = camera.CameraTypeOrthographic
			f["Width"], f["Height"] = 2*o.XMag, 2*o.YMag
			f["NearPlane"], f["FarPlane"] = o.ZNear, o.ZFar
		} else {
			p := c.Perspective
			f["FOV"] = float32(matrix.Rad2Deg(matrix.Float(p.YFov)))
			far := p.ZFar
			if far == 0 {
				far = max(100000, p.ZNear*2)
			}
			f["NearPlane"], f["FarPlane"] = p.ZNear, far
			if p.AspectRatio > 0 {
				f["Width"], f["Height"] = p.AspectRatio, float32(1)
			}
		}
		e.DataBinding = append(e.DataBinding, b)
	}
	if l := n.Light; l != nil {
		b, err := initialBinding(light.LightEntityData{})
		if err != nil {
			return err
		}
		f := b.Fields
		f["Ambient"] = matrix.Vec3Zero()
		f["Diffuse"], f["Specular"] = l.Color, l.Color
		f["Intensity"], f["Range"] = l.Intensity, l.Range
		f["CastsShadows"] = false
		if l.Type != "directional" {
			f["Constant"], f["Linear"], f["Quadratic"] = float32(0), float32(0), float32(1)
			f["Type"] = light.LightTypePoint
		}
		if l.Type == "spot" {
			f["Type"] = light.LightTypeSpot
			f["Cutoff"] = float32(matrix.Cos(matrix.Float(l.Spot.InnerConeAngle)))
			f["OuterCutoff"] = float32(matrix.Cos(matrix.Float(l.Spot.OuterConeAngle)))
		}
		e.DataBinding = append(e.DataBinding, b)
	}
	return nil
}
