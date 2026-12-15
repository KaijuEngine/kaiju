package lighting

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// RayTracing is a complete quality snapshot. The zero value leaves the device
// request to the game. An explicitly disabled snapshot overrides game defaults.
// Distances and local light radii are in meters, sun radius is in radians.
type RayTracing struct {
	Quality            string       `json:"quality"`
	Enabled            bool         `json:"enabled"`
	DirectionalShadows bool         `json:"directionalShadows"`
	LocalShadows       bool         `json:"localShadows"`
	Denoise            bool         `json:"denoise"`
	Animated           bool         `json:"animated"`
	Foliage            bool         `json:"foliage"`
	ContactShadows     bool         `json:"contactShadows"`
	AmbientOcclusion   bool         `json:"ambientOcclusion"`
	ShadowDistance     matrix.Float `json:"shadowDistance"`
	SunRadius          matrix.Float `json:"sunRadius"`
	LocalRadius        matrix.Float `json:"localRadius"`
	HistoryWeight      matrix.Float `json:"historyWeight"`
	ContactDistance    matrix.Float `json:"contactDistance"`
	AORadius           matrix.Float `json:"aoRadius"`
	AOStrength         matrix.Float `json:"aoStrength"`
	MaxDistance        matrix.Float `json:"maxDistance"`
	Samples            int          `json:"samples"`
	MaxLights          int          `json:"maxLights"`
}

// RayTracingPreset supplies an editable starting point. Changing an individual
// field does not reset the other settings or change the base quality name.
func RayTracingPreset(quality string) (RayTracing, error) {
	r := RayTracing{
		Enabled: true, Quality: quality,
		DirectionalShadows: true, LocalShadows: true, Denoise: true,
		Animated: true, Foliage: true, ContactShadows: true, AmbientOcclusion: true,
		ShadowDistance: 10, SunRadius: .008, LocalRadius: .06, HistoryWeight: .85,
		ContactDistance: .35, AORadius: 1, AOStrength: .75, MaxDistance: 24,
		Samples: 2, MaxLights: 4,
	}
	switch quality {
	case "off":
		r.Enabled = false
	case "low":
		r.LocalShadows, r.Animated, r.Foliage = false, false, false
		r.Samples, r.MaxLights, r.ShadowDistance, r.MaxDistance = 1, 1, 6, 16
	case "medium":
	case "high":
		r.Samples, r.MaxLights, r.ShadowDistance, r.MaxDistance = 4, 8, 20, 48
	default:
		return RayTracing{}, fmt.Errorf("unknown ray tracing quality %q", quality)
	}
	return r, nil
}

func (r RayTracing) Validate() error {
	if r == (RayTracing{}) {
		return nil
	}
	switch r.Quality {
	case "off":
		if r.Enabled {
			return fmt.Errorf("select low, medium or high quality to enable ray tracing")
		}
	case "low", "medium", "high":
	default:
		return fmt.Errorf("unknown ray tracing quality %q", r.Quality)
	}
	switch {
	case r.Samples < 1 || r.Samples > 8 || r.MaxLights < 1 || r.MaxLights > 8:
		return fmt.Errorf("ray tracing samples and maximum lights must each be 1 to 8")
	case !(r.HistoryWeight >= 0 && r.HistoryWeight <= .98):
		return fmt.Errorf("ray tracing history weight must be 0 to 0.98")
	case !(r.AOStrength > 0 && r.AOStrength <= 1):
		return fmt.Errorf("ray tracing AO strength must be above 0 and at most 1")
	case !(r.SunRadius >= 0 && r.SunRadius <= 1 && r.LocalRadius >= 0 && r.LocalRadius <= 100000):
		return fmt.Errorf("ray tracing sun radius must be 0 to 1 radian and local radius 0 to 100000 m")
	}
	for _, v := range [...]matrix.Float{r.ShadowDistance, r.ContactDistance, r.AORadius, r.MaxDistance} {
		if !(v >= .01 && v <= 100000) {
			return fmt.Errorf("ray tracing distances and AO radius must be 0.01 to 100000 m")
		}
	}
	return nil
}
