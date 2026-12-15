package authoring

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestStudioEnvironment(t *testing.T) {
	for i, name := range []string{"STUDIO", "daylight", "Night"} {
		sky, err := StudioEnvironment(name, 2, 1)
		if err != nil || sky.SunRadiance != studioRigs[i].SunRadiance || sky.Exposure != 2 || matrix.Abs(sky.SunDirection.Length()-1) > .0001 {
			t.Fatalf("%s sky: %+v, %v", name, sky, err)
		}
		if sky.SunDirection == studioRigs[i].SunDirection {
			t.Fatal("modified source lighting")
		}
	}
	for _, x := range []matrix.Float{0, 17, matrix.NaN()} {
		if _, err := StudioEnvironment("", x, 0); err == nil {
			t.Errorf("accepted exposure %v", x)
		}
	}
	if _, err := StudioEnvironment("stage", 1, 0); err == nil {
		t.Fatal("stage must resolve the project's profile")
	}
	if _, err := StudioEnvironment("", 1, matrix.Inf(1)); err == nil {
		t.Fatal("accepted infinite light angle")
	}
}
