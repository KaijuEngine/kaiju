// Copyright (c) 2015-present Brent Farris. MIT License.
package gi28

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
)

// The forward camera cannot see either colored wall (at the rear wall,
// even the widest visible x is below 3). Darken only the left reflector.
// The side camera is a positive control for the material intervention.
func TestRoomReadback(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for GI readback")
	}
	room := Room()
	dark := slices.Clone(room)
	for i, f := range dark {
		if f.P[0][0] == -3 && f.P[1][0] == -3 && f.P[2][0] == -3 {
			dark[i].Albedo = vec{}
		}
	}
	settle := func(tris []gi.Triangle) []gi.Sample {
		s, err := gi.New(tris, Subdivisions, Directions)
		if err != nil {
			t.Fatal(err)
		}
		s.Update(Lamp(0), 3)
		s.Update(Lamp(0), 3)
		return s.Filtered()
	}
	lit, masked := settle(room), settle(dark)
	front := raster.Camera{Eye: vec{0, 2, 2.4}, Target: vec{0, 2, 0}, FovY: FovY}
	side := front
	side.Target = vec{-3, 2, 0}
	err := raster.Run(room, Subdivisions, Width, Height, func(draw func(raster.Camera, []gi.Sample, int) ([]uint32, error)) error {
		image := func(cam raster.Camera, samples []gi.Sample, mode int) []uint32 {
			pixels, err := draw(cam, samples, mode)
			if err != nil {
				t.Fatal(err)
			}
			return slices.Clone(pixels)
		}
		direct := image(front, lit, 1)
		if !slices.Equal(direct, image(front, masked, 1)) {
			t.Fatal("hidden albedo changed direct image")
		}
		bounce, noRed := image(front, lit, 2), image(front, masked, 2)
		combined := image(front, lit, 0)
		revealed, blank := image(side, lit, 1), image(side, masked, 1)
		if !slices.Equal(combined, image(front, lit, 0)) {
			t.Fatal("camera return changed settled image")
		}
		var decode [255]float64
		for i := range decode {
			y := math.Pow(float64(i)/255, 2.2)
			decode[i] = y / (1 - y)
		}
		bleeding, visible := 0, 0
		for i, p := range combined {
			if revealed[i] != blank[i] {
				visible++
			}
			dr := int(byte(bounce[i]>>16)) - int(byte(noRed[i]>>16))
			db := int(byte(bounce[i])) - int(byte(noRed[i]))
			if dr >= 5 && dr > db+2 {
				bleeding++
			}
			for _, shift := range []int{0, 8, 16} {
				// Compare only after undoing the common display transform.
				d, b := byte(direct[i]>>shift), byte(bounce[i]>>shift)
				expected := 255.0
				if d != 255 && b != 255 {
					v := decode[d] + decode[b]
					expected *= math.Pow(v/(1+v), 1/2.2)
				}
				if math.Abs(float64(byte(p>>shift))-expected) > 2 {
					t.Fatalf("mode mismatch at pixel %d, shift %d", i, shift)
				}
			}
		}
		t.Logf("front direct identical, red spill >=5 codes in %d/%d pixels, side reveals donor at %d pixels", bleeding, len(combined), visible)
		if bleeding < len(combined)/50 || visible < len(combined)/20 {
			t.Fatal("insufficient hidden or visible donor signal")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
