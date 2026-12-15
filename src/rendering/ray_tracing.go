package rendering

import (
	"os"
	"sync/atomic"

	"kaijuengine.com/matrix"
)

// RayTracingSettings opts the primary game view into hardware ray queries.
// Configure before starting the engine. A zero value keeps the raster path.
type RayTracingSettings struct {
	ContactShadows, AmbientOcclusion                   bool
	ContactDistance, AORadius, AOStrength, MaxDistance matrix.Float
}

// DefaultRayTracingSettings enables both short-range effects. Distances are
// world units. MaxDistance limits receivers, not the length of each ray.
func DefaultRayTracingSettings() RayTracingSettings {
	return RayTracingSettings{ContactShadows: true, AmbientOcclusion: true,
		ContactDistance: .35, AORadius: 1, AOStrength: .75, MaxDistance: 32}
}

var rayDefaults atomic.Pointer[RayTracingSettings]

// SetRayTracingDefaults applies to subsequently created devices. An explicit
// KAIJU_RAY_TRACING override takes precedence for diagnostics and benchmarks.
func SetRayTracingDefaults(settings RayTracingSettings) {
	rayDefaults.Store(&settings)
}

func rayTracingSettings() RayTracingSettings {
	s := DefaultRayTracingSettings()
	switch os.Getenv("KAIJU_RAY_TRACING") {
	case "1", "auto":
	case "contact":
		s.AmbientOcclusion = false
	case "ao":
		s.ContactShadows = false
	case "":
		configured := rayDefaults.Load()
		if configured == nil {
			return RayTracingSettings{}
		}
		s = *configured
	default:
		return RayTracingSettings{}
	}
	return s.normalized()
}

func (s RayTracingSettings) normalized() RayTracingSettings {
	defaults := DefaultRayTracingSettings()
	if !(s.ContactDistance >= .01 && s.ContactDistance <= matrix.FloatMax) {
		s.ContactDistance = defaults.ContactDistance
	}
	if !(s.AORadius >= .01 && s.AORadius <= matrix.FloatMax) {
		s.AORadius = defaults.AORadius
	}
	if !(s.AOStrength > 0 && s.AOStrength <= 1) {
		s.AOStrength = defaults.AOStrength
	}
	if !(s.MaxDistance > 0 && s.MaxDistance <= matrix.FloatMax) {
		s.MaxDistance = defaults.MaxDistance
	}
	return s
}

func rayTracingRequested() bool {
	s := rayTracingSettings()
	return s.ContactShadows || s.AmbientOcclusion
}

func (m *Mesh) rayRevision() uint64 { return uint64(m.geometryRevision) }

type rayInstance struct {
	mesh  *Mesh
	model matrix.Mat4
}
