// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// SurfaceSources is a frame-local snapshot of the world's active diffuse
// emitters. Unlike the direct light list it is never sorted by the camera.
// Overflow explicitly disables GI instead of silently dropping a donor.
type SurfaceSources struct {
	values     [MaxLocalLights]incident.Source
	count, sun int
	failure    string
}

func gatherSurfaceSources(lights LightsForRender, clustered bool, world *SurfaceSources, sun matrix.Vec3) SurfaceSources {
	var local SurfaceSources
	if world == nil {
		for i := range lights.Lights {
			local.Add(&lights.Lights[i])
		}
	} else {
		local = *world
		if local.sun > 0 && sun != (matrix.Vec3{}) {
			local.values[local.sun-1].Direction = sun
		}
	}
	if !clustered {
		for i := 0; i < local.count; i++ {
			local.values[i].ClusterRange = 0
		}
	}
	return local
}

// Add copies only data required to shade the field, never a live Light.
func (s *SurfaceSources) Add(l *Light) {
	if !l.IsValid() || s.failure != "" {
		return
	}
	primary := l.lightType == LightTypeDirectional && l.CastsShadows() && s.sun == 0
	if primary {
		s.sun = -1
	} // even a dark primary owns the sky override
	if l.intensity <= 0 || l.diffuse == (matrix.Vec3{}) {
		return
	}
	if s.count == len(s.values) {
		s.failure = "surface GI light capacity exceeded"
		return
	}
	p := incident.Source{Position: l.position, Radiance: l.diffuse.Scale(matrix.Float(l.intensity)), Constant: matrix.Float(l.constant), Linear: matrix.Float(l.linear), Quadratic: matrix.Float(l.quadratic), ClusterRange: max(0, matrix.Float(l.clusterRange))}
	switch l.lightType {
	case LightTypeDirectional:
		p = incident.Source{Kind: incident.DirectionalSource, Direction: l.direction, Radiance: p.Radiance}
		if primary {
			s.sun = s.count + 1
		}
	case LightTypeSpot:
		p.Kind, p.Direction = incident.SpotSource, l.direction
		p.Cutoff, p.OuterCutoff = matrix.Float(l.cutoff), matrix.Float(l.outerCutoff)
	case LightTypePoint:
	default:
		s.failure = "unsupported surface GI source"
		return
	}
	s.values[s.count] = p
	s.count++
}

// SetSurfaceSources binds a snapshot for the lifetime of this frame.
// Isolated sky views continue to use their own key light.
func (v *RenderViewFrame) SetSurfaceSources(world *SurfaceSources) bool {
	v.surfaceSources = nil
	if !v.IsEnabled() || v.Options.surfaceGI.Mode == SurfaceGIOff || v.Options.SkyLightOnly || v.Options.UIIsolation {
		return false
	}
	v.surfaceSources = world
	return true
}
