// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/offscreen"
)

func TestDeviceSpotlightCone(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("requires Vulkan")
	}
	source := incident.Source{Kind: incident.SpotSource, Position: matrix.Vec3{0, 2, 0},
		Direction: matrix.Vec3Down(), Radiance: matrix.Vec3One(), Constant: 1,
		Cutoff: .95, OuterCutoff: .9}
	lights, err := Lights([]incident.Source{source})
	if err != nil {
		t.Fatal(err)
	}
	grid, err := New(room()[:2], .25, 64, 1)
	if err != nil {
		t.Fatal(err)
	}
	w := grid.Words
	copy(w[LightOffset:], lights.Local[:])
	w[1] = 3
	// Aim three probes at the red floor just below them. The spots
	// sample the axis, the falloff interval, then outside the cone.
	for i, x := range []matrix.Float{0, .82, 1.65} {
		at := int(w[19]) + patchWords*i
		put(w[at:], matrix.Vec3{x, .002, .01})
		put(w[at+3:], matrix.Vec3Down())
	}
	pass := offscreen.Pass{SPIRV: Shader, GroupsX: 1, GroupsY: 1}
	if err := offscreen.RunBindingsPushedWords([]offscreen.Pass{pass}, [][]uint32{w}, lights.Sun[:]); err != nil {
		t.Fatal(err)
	}
	var red [3]float32
	for i := range red {
		red[i] = math.Float32frombits(w[int(w[19])+i*patchWords+6])
	}
	t.Log("axis, penumbra, outside", red)
	if !(red[0] > .24 && red[1] > .09 && red[1] < .16 && red[2] == 0) {
		t.Fatal(red)
	}
}
