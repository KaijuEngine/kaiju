package lighting

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestAtmosphereClock(t *testing.T) {
	a := AtmospherePreset("balanced")
	a.Clock, a.DaySeconds = true, 60
	for _, az := range []matrix.Float{-155, 0, 144} {
		want := Profile{Azimuth: az, Elevation: 60}.Sun()
		noon := a.Sun(az, 60, 0)
		if noon != want || noon.Subtract(a.Sun(az, 60, 60)).Length() > 1e-5 {
			t.Fatalf("day does not loop at authored noon %v", noon)
		}
		if matrix.Abs(a.Sun(az, 60, 15).Y()) > 1e-5 || a.Sun(az, 60, 30).Y() < .8 {
			t.Fatal("expected sunset and midnight a quarter and a half day later")
		}
		for i := range 241 {
			if matrix.Abs(a.Sun(az, 60, matrix.Float(i)/4).Length()-1) > 1e-5 {
				t.Fatalf("un-normalized shaft direction at sample %d", i)
			}
		}
	}
	a.DaySeconds = 0
	if a.Sun(45, 40, 0) != a.Sun(45, 40, 1024) {
		t.Fatal("frozen clock changed the sun")
	}
}

func TestAtmosphereControls(t *testing.T) {
	for _, name := range []string{"off", "performance", "balanced", "ultra"} {
		a := AtmospherePreset(name)
		if err := a.Validate(); err != nil || a.ShaftsActive() != (name == "ultra") {
			t.Fatalf("preset %s: %v", name, err)
		}
	}
	for _, edit := range []func(*Atmosphere){
		func(a *Atmosphere) { a.DaySeconds = .1 },
		func(a *Atmosphere) { a.Hour = 25 },
		func(a *Atmosphere) { a.Samples = 128 },
		func(a *Atmosphere) { a.FogDensity = -1 },
		func(a *Atmosphere) { a.FogColor[2] = matrix.Float(math.NaN()) },
		func(a *Atmosphere) { a.Volumes[1].Center[0] = matrix.Float(math.Inf(1)) },
		func(a *Atmosphere) { a.Volumes[3].Radius = -.5 },
	} {
		a := AtmospherePreset("balanced")
		edit(&a)
		if a.Validate() == nil {
			t.Fatalf("invalid atmosphere accepted: %+v", a)
		}
	}
}
