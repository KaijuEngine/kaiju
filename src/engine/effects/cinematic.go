package effects

import (
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func effectMaterial(c vfx.Cinematic, additive, distortion, overdraw bool) string {
	switch {
	case overdraw:
		return assets.MaterialDefinitionVFXCinematicAdditive
	case c != (vfx.Cinematic{}):
		if distortion {
			return assets.MaterialDefinitionVFXCinematicDistortion
		}
		if additive {
			return assets.MaterialDefinitionVFXCinematicAdditive
		}
		return assets.MaterialDefinitionVFXCinematic
	case distortion:
		return assets.MaterialDefinitionVFXDistortion
	case additive:
		return assets.MaterialDefinitionVFXAdditive
	default:
		return assets.MaterialDefinitionVFX
	}
}

// Keep in sync with the cinematic vertex and fragment push blocks.
func effectSurface(c vfx.Cinematic, overdraw bool) *rendering.VFXSurface {
	s := &rendering.VFXSurface{
		Optics:   matrix.Vec4{0, 0, c.Density, c.Scattering},
		Surface:  matrix.Vec4{c.Shadow, c.Erosion, c.Edge, c.Fresnel},
		Controls: matrix.Vec4{c.Flow[0], c.Flow[1]},
	}
	switch c.Lighting {
	case "lit":
		s.Optics[0] = 1
	case "sixWay":
		s.Optics[0] = 2
	}
	if c.Volume {
		s.Optics[1] = 1
	}
	if c.Pattern != "" {
		for i, name := range [...]string{"rings", "veins", "cells", "rays"} {
			if name == c.Pattern {
				s.Optics[1], s.Optics[2] = matrix.Float(i+2), c.Frequency
				break
			}
		}
	}
	if c.Normal != "" {
		s.Controls[2] = 1
	} else if c.Voxels > 0 {
		s.Controls[2] = -matrix.Float(c.Voxels)
	}
	if overdraw {
		s.Controls[3] = 1
	}
	return s
}
