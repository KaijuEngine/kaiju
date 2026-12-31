package authoring

import (
	"context"
	"errors"
	"strings"

	"kaijuengine.com/engine/stages"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

// BakeSkylight uses the same hierarchy and source geometry in a live editor
// snapshot or a headless project. Bake only changes a private draft.
func (d *Document) BakeSkylight(ctx context.Context, c lighting.Config, platform string, center matrix.Vec3, remove bool) (lighting.Config, error) {
	id := d.Stage.Id
	if id == "" {
		return c, errors.New("save the stage before baking")
	}
	if !lighting.ValidPlatform(platform) || center.IsNaN() || center.IsInf(0) {
		return c, errors.New("invalid bake scope or center")
	}
	p := c.Resolve(id, platform)
	if remove {
		c = c.WithBake(id, platform, nil)
		if p.Skylight.Mode == "baked" {
			p.Skylight.Mode = "dynamic"
			c = c.With(id, platform, p, false)
		}
		return c, nil
	}
	s := p.Skylight
	if s.Resolution == 0 {
		s = lighting.SkyPreset("balanced")
	}
	if err := s.Validate(); err != nil {
		return c, err
	}

	type shape struct {
		src     *rendering.Mesh
		model   matrix.Mat4
		opacity uint32
	}
	meshes := map[string]*rendering.Mesh{}
	var shapes []shape
	var collect func([]stages.EntityDescription, matrix.Mat4) error
	collect = func(list []stages.EntityDescription, parent matrix.Mat4) error {
		for _, e := range list {
			if err := ctx.Err(); err != nil {
				return err
			}
			m := matrix.Mat4Identity()
			m.Scale(e.Scale)
			m.Rotate(e.Rotation)
			m.MultiplyAssign(parent)
			// Stage positions are offsets along world axes, as in Transform.SetPosition.
			m.SetTranslation(parent.ExtractPosition().Add(e.Position))
			if e.Mesh != "" {
				mesh, ok := meshes[e.Mesh]
				if !ok {
					vertices, ids, err := d.Geometry(e.Mesh)
					if err != nil && err != errNoTriangleSurface {
						return err
					}
					if err == nil {
						mesh = rendering.NewMesh(e.Mesh, vertices, ids)
					}
					meshes[e.Mesh] = mesh
				}
				if mesh != nil {
					thin := strings.Contains(e.Material, "masked") || strings.Contains(e.Material, "transparent")
					shapes = append(shapes, shape{mesh, m, lighting.Opacity(s, thin)})
				}
			}
			if err := collect(e.Children, m); err != nil {
				return err
			}
		}
		return nil
	}
	if err := collect(d.Stage.Entities, matrix.Mat4Identity()); err != nil {
		return c, err
	}
	b := lighting.BakeVisibility(s, center, func(v *lighting.Volume) {
		for _, obj := range shapes {
			if ctx.Err() != nil {
				return
			}
			obj.src.RasterSkylight(v, obj.model, obj.opacity)
		}
	})
	if err := ctx.Err(); err != nil {
		return c, err
	}
	s.Mode = "baked"
	p.Skylight = s
	return c.WithBake(id, platform, b).With(id, platform, p, false), nil
}
