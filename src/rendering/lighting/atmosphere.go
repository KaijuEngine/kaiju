package lighting

import (
	"fmt"

	"kaijuengine.com/matrix"
)

// FogVolume is a soft sphere. Density is extinction per metre at the centre,
// falling quadratically to zero at Radius. Zero radius disables the slot.
type FogVolume struct {
	Center  matrix.Vec3  `json:"center"`
	Radius  matrix.Float `json:"radius"`
	Color   matrix.Vec3  `json:"color"`
	Density matrix.Float `json:"density"`
}

// Atmosphere is a value so edits never race the previous frame. FogColor and
// volume colors tint the ambient in-scattering in linear space.
type Atmosphere struct {
	Enabled    bool         `json:"enabled"`
	StageSun   bool         `json:"stageSun"`
	WorldSky   bool         `json:"worldSky"`
	FogSquared bool         `json:"fogSquared"`
	Clock      bool         `json:"clock"`
	Hour       matrix.Float `json:"hour"`
	DaySeconds matrix.Float `json:"daySeconds"`
	Air        matrix.Float `json:"air"`
	Haze       matrix.Float `json:"haze"`
	Strength   matrix.Float `json:"strength"`
	FogDensity matrix.Float `json:"fogDensity"`
	FogHeight  matrix.Float `json:"fogHeight"`
	FogFalloff matrix.Float `json:"fogFalloff"`
	FogStart   matrix.Float `json:"fogStart"`
	FogColor   matrix.Vec3  `json:"fogColor"`
	Shafts     matrix.Float `json:"shafts"`
	Samples    int          `json:"samples"`
	Volumes    [4]FogVolume `json:"volumes"`
}

func AtmospherePreset(name string) Atmosphere {
	a := Atmosphere{Enabled: name != "off", Hour: 12, Air: 1, Haze: 1, Strength: 1,
		FogDensity: .0006, FogFalloff: .03, FogStart: 5,
		FogColor: matrix.Vec3{.34, .43, .54}, Samples: 8}
	switch name {
	case "2d":
		a.Enabled, a.FogDensity = false, 0
	case "ultra":
		a.Shafts, a.Samples = .65, 16
	case "performance":
		a.FogDensity, a.Samples = 0, 4
	}
	for i := range a.Volumes {
		a.Volumes[i].Color = a.FogColor
	}
	return a
}

func (a Atmosphere) ShaftsActive() bool {
	return a.Enabled && a.Shafts > 0 && a.Samples > 0
}

// Sun returns the incident beam direction. At noon it matches Profile.Sun.
// The two orthogonal axes keep motion continuous across sunrise, zenith
// and sunset. A zero day length holds the authored hour for repeatable shots.
func (a Atmosphere) Sun(azimuth, elevation, seconds matrix.Float) matrix.Vec3 {
	noon := Profile{Azimuth: azimuth, Elevation: elevation}.Sun()
	if !a.Clock {
		return noon
	}
	phase := (a.Hour - 12) / 24
	if a.DaySeconds > 0 {
		phase += seconds / a.DaySeconds
	}
	angle := matrix.Deg2Rad(360 * (phase - matrix.Floor(phase)))
	az := matrix.Deg2Rad(azimuth)
	evening := matrix.Vec3{matrix.Cos(az), 0, matrix.Sin(az)}
	return noon.Scale(matrix.Cos(angle)).Add(evening.Scale(matrix.Sin(angle)))
}

func (a Atmosphere) Validate() error {
	for _, x := range [...]struct {
		key           string
		value, lo, hi matrix.Float
	}{
		{"hour", a.Hour, 0, 24}, {"daySeconds", a.DaySeconds, 0, 1e7},
		{"air", a.Air, 0, 10}, {"haze", a.Haze, 0, 50}, {"strength", a.Strength, 0, 100},
		{"fogDensity", a.FogDensity, 0, 10}, {"fogHeight", a.FogHeight, -1e6, 1e6},
		{"fogFalloff", a.FogFalloff, 0, 10}, {"fogStart", a.FogStart, 0, 1e6},
		{"shafts", a.Shafts, 0, 10},
	} {
		if !(x.value >= x.lo && x.value <= x.hi) {
			return fmt.Errorf("atmosphere.%s must be %g to %g", x.key, x.lo, x.hi)
		}
	}
	if a.DaySeconds > 0 && a.DaySeconds < 1 {
		return fmt.Errorf("atmosphere.daySeconds must be zero or at least one")
	}
	if a.Samples != 0 && (a.Samples < 4 || a.Samples > 64) {
		return fmt.Errorf("atmosphere.samples must be zero or 4 to 64")
	}
	validColor := func(c matrix.Vec3) bool {
		for _, v := range c {
			if !(v >= 0 && v <= 64) {
				return false
			}
		}
		return true
	}
	if !validColor(a.FogColor) {
		return fmt.Errorf("atmosphere.fogColor channels must be 0 to 64")
	}
	for i, v := range a.Volumes {
		if !validColor(v.Color) || !(v.Radius >= 0 && v.Radius <= 1e6 && v.Density >= 0 && v.Density <= 10) {
			return fmt.Errorf("invalid atmosphere volume %d color, radius or density", i)
		}
		for _, x := range v.Center {
			if !(x >= -1e7 && x <= 1e7) {
				return fmt.Errorf("invalid atmosphere volume %d center", i)
			}
		}
	}
	return nil
}
