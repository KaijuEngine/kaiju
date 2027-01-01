package vfx

import (
	"strings"

	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// Cinematic configures material features shared by a layer's particles.
// Flow is in UV cycles over a particle's lifetime. Normal, Positive and
// Negative are project texture IDs. Six-way maps store XYZ in RGB.
type Cinematic struct {
	Lighting   string       `json:"lighting,omitempty"`
	Volume     bool         `json:"volume,omitempty"`
	Density    matrix.Float `json:"density,omitempty"`
	Voxels     int          `json:"voxels,omitempty"` // side of the square atlas of density slices
	Pattern    string       `json:"pattern,omitempty"`
	Frequency  matrix.Float `json:"frequency,omitempty"`
	Scattering matrix.Float `json:"scattering,omitempty"`
	Shadow     matrix.Float `json:"shadow,omitempty"`
	Erosion    matrix.Float `json:"erosion,omitempty"`
	Edge       matrix.Float `json:"edge,omitempty"`
	Fresnel    matrix.Float `json:"fresnel,omitempty"`
	Flow       matrix.Vec2  `json:"flow,omitzero"`
	Normal     string       `json:"normal,omitempty"`
	Positive   string       `json:"positive,omitempty"`
	Negative   string       `json:"negative,omitempty"`
}

// Cinematic returns the resolved layer material. The zero value uses the
// standard VFX pipeline. Authoring defaults remain implicit in the source.
func (p *Plan) Cinematic(i int) Cinematic {
	if c := p.layers[i].cinematic; c != nil {
		return *c
	}
	return Cinematic{}
}

// SupportsCinematic is shared with the inspector when changing layer shape.
func (a Appearance) SupportsCinematic() bool {
	switch a.Shape {
	case "glow", "flame", "smoke", "spark", "sprite", "mesh", "distortion":
		return true
	}
	return false
}

func (p *layerPlan) compileCinematic(a Appearance) error {
	c := a.Cinematic
	if c.Lighting == "unlit" {
		c.Lighting = ""
	}
	if c == (Cinematic{}) {
		return nil
	}
	if !a.SupportsCinematic() {
		return localization.Errorf("settings do not support shape %q", a.Shape)
	}
	switch c.Lighting {
	case "", "lit":
		if c.Positive != "" || c.Negative != "" {
			return localization.Errorf("positive and negative require sixWay lighting")
		}
	case "sixWay":
		if c.Positive == "" || c.Negative == "" || c.Normal != "" || c.Volume || a.Shape == "mesh" {
			return localization.Errorf("lighting sixWay requires positive and negative maps on a billboard without a normal map")
		}
	default:
		return localization.Errorf("lighting must be unlit, lit or sixWay")
	}
	if c.Volume {
		if a.Shape != "smoke" || c.Normal != "" {
			return localization.Errorf("volume requires smoke without a normal map")
		}
		if c.Density == 0 {
			c.Density = 1
		}
	} else if c.Density != 0 {
		return localization.Errorf("density requires volume")
	}
	if c.Voxels != 0 {
		if _, builtin := BuiltinTexture(a.Texture); !c.Volume || a.Texture == "" || builtin || c.Voxels < 2 || c.Voxels > 16 {
			return localization.Errorf("voxels requires volume, a project texture and an atlas side of 2 to 16")
		}
	}
	switch c.Pattern {
	case "":
		if c.Frequency != 0 {
			return localization.Errorf("frequency requires a pattern")
		}
	case "rings", "veins", "cells", "rays":
		if c.Volume || a.Shape == "distortion" {
			return localization.Errorf("pattern cannot be used with volume or distortion")
		}
		if c.Frequency == 0 {
			c.Frequency = 4
		}
	default:
		return localization.Errorf("pattern must be rings, veins, cells or rays")
	}
	if a.Shape == "distortion" {
		if c.Lighting != "" || c.Fresnel != 0 || c.Edge != 0 {
			return localization.Errorf("settings for distortion support only flow, normal and erosion")
		}
	} else if c.Normal != "" && c.Lighting == "" && c.Fresnel == 0 {
		return localization.Errorf("normal requires lit shading, fresnel or distortion")
	}
	if c.Lighting == "" && (c.Scattering != 0 || c.Shadow != 0) {
		return localization.Errorf("scattering and shadow require lighting")
	}
	if c.Edge != 0 && c.Erosion == 0 {
		return localization.Errorf("edge requires erosion")
	}
	for _, m := range [...]struct{ field, id string }{
		{"normal", c.Normal}, {"positive", c.Positive}, {"negative", c.Negative},
	} {
		if strings.ContainsAny(m.id, "/\\:\x00") || m.id == "." || m.id == ".." || strings.TrimSpace(m.id) != m.id {
			return localization.Errorf("%s must be a project texture ID", m.field)
		}
	}
	for _, v := range [...]struct {
		name      string
		x, lo, hi matrix.Float
	}{
		{"density", c.Density, 0, 64}, {"scattering", c.Scattering, -.95, .95},
		{"shadow", c.Shadow, 0, 1}, {"erosion", c.Erosion, 0, 1},
		{"edge", c.Edge, 0, 16}, {"fresnel", c.Fresnel, 0, 16},
		{"frequency", c.Frequency, 0, 128},
		{"flow[0]", c.Flow[0], -128, 128}, {"flow[1]", c.Flow[1], -128, 128},
	} {
		if !(v.x >= v.lo && v.x <= v.hi) {
			return localization.Errorf("%s must be in [%g,%g]", v.name, v.lo, v.hi)
		}
	}
	p.cinematic = &c
	return nil
}
