package authoring

import (
	"errors"
	"strings"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

var studioProfile = func() lighting.Profile {
	profile, _ := lighting.Preset("off")
	profile.Reflections = lighting.ReflectionPreset("balanced")
	return profile
}()

// StudioLighting returns an independent copy of the preview lighting profile.
func StudioLighting() lighting.Profile { return studioProfile }

var studioRigs = [...]rendering.SkyEnvironment{
	{Zenith: matrix.Vec3{.38, .40, .45}, Horizon: matrix.Vec3{.18, .19, .225}, Ground: matrix.Vec3{.062, .063, .070},
		SunDirection: matrix.Vec3{-.62, .5, .61}, SunRadiance: matrix.Vec3{3.5, 3.3, 3.05}},
	{Zenith: matrix.Vec3{.08, .26, .65}, Horizon: matrix.Vec3{.68, .81, 1}, Ground: matrix.Vec3{.18, .16, .12},
		SunDirection: matrix.Vec3{.61, .75, .29}, SunRadiance: matrix.Vec3{4.5, 4.1, 3.6}},
	{Zenith: matrix.Vec3{.009, .012, .05}, Horizon: matrix.Vec3{.038, .054, .11}, Ground: matrix.Vec3{.012, .014, .037},
		SunDirection: matrix.Vec3{-.74, .59, -.3}, SunRadiance: matrix.Vec3{.58, 1.06, 2.5}},
}

// StudioEnvironment builds the same isolated sky for headless and editor
// previews. The stage rig instead uses the open project's light sources.
func StudioEnvironment(rig string, exposure, angle matrix.Float) (rendering.SkyEnvironment, error) {
	var env rendering.SkyEnvironment
	if !(exposure >= .01 && exposure <= 16) {
		return env, errors.New("exposure must be in [0.01,16]")
	}
	if matrix.IsNaN(angle) || matrix.IsInf(angle, 0) {
		return env, errors.New("studio light angle must be finite")
	}
	switch {
	case rig == "" || strings.EqualFold(rig, "Studio"):
		env = studioRigs[0]
	case strings.EqualFold(rig, "Daylight"):
		env = studioRigs[1]
	case strings.EqualFold(rig, "Night"):
		env = studioRigs[2]
	default:
		return env, errors.New("choose studio, daylight or night lighting")
	}
	env.Exposure = exposure
	v := env.SunDirection
	c, s := matrix.Cos(angle), matrix.Sin(angle)
	env.SunDirection = matrix.Vec3{v[0]*c + v[2]*s, v[1], v[2]*c - v[0]*s}.Normal()
	return env, nil
}
