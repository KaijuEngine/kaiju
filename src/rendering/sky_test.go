package rendering

import (
	"math"
	"testing"

	"kaijuengine.com/matrix"
)

func TestSkyDaylight(t *testing.T) {
	atmosphere := SkyAtmosphere{AirDensity: 1, AerosolDensity: 1, OzoneDensity: 1, GroundAlbedo: .3}
	// Jungle Ruins' low sun. The direct beam warms, while the thin
	// scattering path at the zenith remains blue.
	towardSun := matrix.Vec3{.9866, .1478, .0690}
	sky := atmosphere.Environment(towardSun, 1, 1)
	if sky.SunDirection.Distance(towardSun.Normal()) > 1e-6 || sky.Exposure != 1 {
		t.Fatalf("unexpected sky orientation or exposure %+v", sky)
	}
	if sky.SunRadiance.Distance(matrix.Vec3{6.77, 3.97, 1.84}) > .02 ||
		sky.Zenith.Z() <= sky.Zenith.X() || sky.Horizon.X() <= sky.Horizon.Z() {
		t.Fatalf("unexpected low sun %+v", sky)
	}
	noon := atmosphere.Environment(matrix.Vec3Up(), 1, 1)
	if noon.SunRadiance.Z() <= sky.SunRadiance.Z() || noon.SunRadiance.X() <= sky.SunRadiance.X() {
		t.Fatal("the shorter noon path should transmit more light")
	}
	// With the sun directly overhead, every scattering point along the
	// zenith ray has the same total path length as the direct beam.
	wantGreen := noon.SunRadiance.Y() * (1.5*.11 + .045) / (4 * math.Pi)
	if !(matrix.Abs(noon.Zenith.Y()-wantGreen) < 1e-6) {
		t.Fatalf("equal-path scattering = %v, want %v", noon.Zenith.Y(), wantGreen)
	}
	// Background strength scales radiance before display conversion.
	bright := atmosphere.Environment(towardSun, 2, 1)
	if bright.Zenith != sky.Zenith.Scale(2) || bright.Horizon != sky.Horizon.Scale(2) ||
		bright.Ground != sky.Ground.Scale(2) || bright.SunRadiance != sky.SunRadiance.Scale(2) ||
		bright.AerialDensity != sky.AerialDensity {
		t.Fatalf("non-linear lighting %+v", bright)
	}
	nodisc := atmosphere.Environment(towardSun, 1, 0)
	if nodisc.SunRadiance != matrix.Vec3Zero() || sky.Zenith != nodisc.Zenith || sky.Ground.X() <= nodisc.Ground.X() {
		t.Fatalf("disc and environment contributions were mixed %+v", nodisc)
	}
}

func TestSkyVacuumAndHorizon(t *testing.T) {
	a := SkyAtmosphere{GroundAlbedo: 1}
	sky := a.Environment(matrix.Vec3Up(), 1, 1)
	if sky.SunRadiance.X() <= 0 || sky.Zenith != matrix.Vec3Zero() || sky.Horizon != matrix.Vec3Zero() ||
		sky.Ground.Distance(sky.SunRadiance.Shrink(math.Pi)) > 1e-6 || sky.AerialDensity != 0 {
		t.Fatalf("unexpected scattering or non-Lambertian ground in vacuum %+v", sky)
	}
	a.AerosolDensity = 1
	horizon := a.Environment(matrix.Vec3Right(), 1, 1)
	if !(horizon.SunRadiance.X() > 0 && horizon.SunRadiance.X() < sky.SunRadiance.X()) ||
		!(horizon.Horizon.X() > 0 && horizon.Horizon.X() < sky.SunRadiance.X()) {
		t.Fatalf("invalid horizon %+v", horizon)
	}
	a.Altitude = 2000
	high := a.Environment(matrix.Vec3Right(), 1, 1)
	if high.AerialDensity >= horizon.AerialDensity || high.SunRadiance.X() <= horizon.SunRadiance.X() {
		t.Fatalf("unexpected altitude effect %+v", high)
	}
	if a.Environment(matrix.Vec3Down(), 1, 1).SunRadiance != matrix.Vec3Zero() {
		t.Fatal("direct sunlight from below the horizon")
	}
	if a.Environment(matrix.Vec3Zero(), 1, 1) != (SkyEnvironment{}) {
		t.Fatal("zero-length sun direction must disable the sky")
	}
}

func TestSkyEvaluationAllocations(t *testing.T) {
	a := SkyAtmosphere{AirDensity: 1, AerosolDensity: 1, OzoneDensity: 1, GroundAlbedo: .3}
	if allocs := testing.AllocsPerRun(100, func() {
		_ = a.Environment(matrix.Vec3Up(), 1, 1)
	}); allocs != 0 {
		t.Fatalf("updating the sky allocated %v objects", allocs)
	}
}
