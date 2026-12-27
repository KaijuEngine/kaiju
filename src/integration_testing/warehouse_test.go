//go:build (debug || rendererbench) && editor

package integration_testing

import (
	"testing"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func TestWarehouseManifest(t *testing.T) {
	for _, tc := range []struct {
		mode             string
		min, max, moving int
	}{
		{"facility", 4, 8, 4}, {"busy", 8, 16, 16}, {"stress", 32, 64, 64},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			c := warehousePreset(tc.mode)
			if c.count != 512 {
				t.Fatalf("got %d lights", c.count)
			}
			moving := map[rendering.LightType]int{}
			for i := range c.count {
				if c.moves(i) {
					moving[warehouseKind(i)]++
				}
			}
			if moving[rendering.LightTypeSpot] != tc.moving/2 || moving[rendering.LightTypePoint] != tc.moving/2 {
				t.Fatalf("wrong moving light mix: %v", moving)
			}
			for frame := 0; frame < warehouseRoute; frame += 25 {
				lo, hi := c.overlap(matrix.Float(frame) * (360 * matrix.DegToRadVal / warehouseRoute))
				if lo < tc.min || hi > tc.max {
					t.Fatalf("frame %d: overlap %d–%d outside %d–%d", frame, lo, hi, tc.min, tc.max)
				}
			}
		})
	}
}

func TestWarehouseLightsInFrame(t *testing.T) {
	c := warehousePreset("busy")
	cam := cameras.NewStandardCamera(1920, 1080, 1920, 1080, matrix.Vec3{0, 0, 8})
	cam.SetFOV(60)
	for frame := range warehouseRoute {
		phase := matrix.Float(frame) * (360 * matrix.DegToRadVal / warehouseRoute)
		warehouseCamera(cam, phase)
		for i := range c.count {
			for _, pos := range []matrix.Vec3{warehousePosition(i, c.moves(i), phase), warehousePatch(i)} {
				p, ok := matrix.Mat4ToScreenSpace(pos, cam.View(), cam.Projection(), cam.Viewport())
				if !ok || p[0] < 0 || p[0] >= 1920 || p[1] < 0 || p[1] >= 1080 {
					t.Fatalf("frame %d light %d: %v outside viewport at %v", frame, i, pos, p)
				}
			}
		}
	}
}
