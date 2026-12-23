// Copyright (c) 2015-present Brent Farris. MIT License.

package raster

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
)

func TestRasterLimits(t *testing.T) {
	if Bytes(0, 1, 16, 16) != 0 || Bytes(1, -1, 16, 16) != 0 || Bytes(65536, 512, 8192, 8192) != 0 {
		t.Fatal("invalid or excessive storage accepted")
	}
	// 1 tile mask, 1 plane triple, 3 RGB values, 256 ARGB pixels.
	if b := Bytes(1, 1, 16, 16); b != 8*(header+1+9+9+256) {
		t.Fatalf("wrong staging + mapped size %d", b)
	}
}

func TestReadback(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for synchronized readback")
	}
	// 33 faces force a second mask word. The last is nearest, with
	// variable depth. Others include a nearer, reversed triangle.
	const w, h, n = 65, 41, 2
	tris := make([]gi.Triangle, 33)
	tris[32].P = [3]matrix.Vec3{{-2, -2, -2}, {2, -2, -2}, {0, 2, -4}}
	for i, v := range tris[32].P {
		tris[0].P[i] = v.Scale(2)
		tris[31].P[2-i] = v.Scale(.5)
	}
	samples := make([]gi.Sample, gi.Stride(n)*len(tris))
	for i := 0; i <= n; i++ {
		for j := 0; j <= n-i; j++ {
			s := &samples[32*gi.Stride(n)+gi.Index(n, i, j)]
			s.Direct = matrix.Vec3{0.2 + matrix.Float(i)/n, matrix.Float(j) / n, 0}
			if i == 1 && j == 1 {
				s.Indirect[2] = 1
			}
		}
	}
	cam := Camera{Target: matrix.Vec3{0, 0, -1}, FovY: 90}
	var stale func(Camera, []gi.Sample, int) ([]uint32, error)
	var saved []uint32
	err := Run(tris, n, w, h, func(draw func(Camera, []gi.Sample, int) ([]uint32, error)) error {
		stale = draw
		if _, err := draw(cam, samples[:3], 0); err == nil {
			t.Fatal("short input accepted")
		}
		if _, err := draw(Camera{}, samples, 0); err == nil {
			t.Fatal("invalid camera accepted")
		}
		if _, err := draw(cam, samples, 3); err == nil {
			t.Fatal("unknown mode accepted")
		}
		samples[0].Indirect[1] = matrix.Float(math.NaN())
		if _, err := draw(cam, samples, 0); err == nil {
			t.Fatal("NaN accepted")
		}
		samples[0].Indirect[1] = 0
		for mode := 0; mode <= 2; mode++ {
			pixels, err := draw(cam, samples, mode)
			if err != nil {
				return err
			}
			if mode == 0 {
				saved = slices.Clone(pixels)
			}
			for k, pixel := range pixels {
				// Intersect z = -3 - y/2 analytically. No reuse of
				// the renderer's inverse matrix, bins or lattice lookup.
				ry := float64(h/2-k/w) / (float64(h) / 2)
				d := 3 / (1 - .5*ry)
				x := float64(k%w-w/2) * d / (float64(h) / 2)
				v := (ry*d + 2) / 4
				u := (x + 2 - 2*v) / 4
				var want [3]float64
				if u >= -1e-8 && v >= -1e-8 && u+v <= 1+1e-8 {
					if mode != 2 {
						want[0], want[1] = .2+u, v
					}
					// Piecewise linear basis of the single lit midpoint.
					if mode != 1 {
						want[2] = max(0, min(2*u, 2*v, 2*u+2*v-1))
					}
				}
				if pixel>>24 != 255 {
					t.Fatal("nonopaque pixel")
				}
				for c, r := range want {
					actual := float64((pixel >> (16 - 8*c)) & 255)
					expected := 255 * math.Pow(max(0, r)/(1+max(0, r)), 1/2.2)
					if math.Abs(actual-expected) > 1 {
						t.Fatalf("mode %d pixel %d,%d uv %f %f ARGB %08x channel %d wanted %.2f", mode, k%w, k/w, u, v, pixel, c, expected)
					}
				}
			}
		}
		away := Camera{Target: matrix.Vec3{0, 0, 1}, FovY: 90}
		blank, err := draw(away, samples, 0)
		if err != nil {
			return err
		}
		for _, v := range blank {
			if v != 0xff000000 {
				t.Fatal("stale geometry after cut")
			}
		}
		back, err := draw(cam, samples, 0)
		if err != nil {
			return err
		}
		if !slices.Equal(saved, back) {
			t.Fatal("return changed the image")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stale(cam, samples, 0); err == nil {
		t.Fatal("retained Vulkan mapping after Run")
	}
}

func TestDynamicReadback(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for synchronized readback")
	}
	const w, h, n = 65, 41, 1
	const center = h/2*w + w/2
	near := gi.Triangle{P: [3]matrix.Vec3{{-1, -1, -2}, {1, -1, -2}, {0, 1, -2}}}
	far := near
	for i, v := range near.P {
		far.P[i] = v.Scale(2)
	}
	tris := []gi.Triangle{near, far}
	samples := make([]gi.Sample, len(tris)*gi.Stride(n))
	for i := range samples {
		samples[i].Direct[i/gi.Stride(n)] = 1
	}
	cam := Camera{Target: matrix.Vec3{0, 0, -1}, FovY: 90}
	var retained func(Camera, []gi.Triangle, []gi.Sample, int) ([]uint32, error)
	err := RunDynamic(tris, n, w, h, func(draw func(Camera, []gi.Triangle, []gi.Sample, int) ([]uint32, error)) error {
		retained = draw
		frame := func() []uint32 {
			p, err := draw(cam, tris, samples, 1)
			if err != nil {
				t.Fatal(err)
			}
			return slices.Clone(p)
		}
		first := frame()
		if first[center]&0xff0000 == 0 || first[center]&0xff00 != 0 {
			t.Fatal("front face missing")
		}
		if _, err := draw(cam, tris[:1], samples, 1); err == nil {
			t.Fatal("wrong face count accepted")
		}
		tris[0].P[1][2] = matrix.Float(math.NaN())
		if _, err := draw(cam, tris, samples, 1); err == nil {
			t.Fatal("invalid geometry accepted")
		}
		tris[0] = near
		if !slices.Equal(first, frame()) {
			t.Fatal("rejected edit damaged previous geometry")
		}
		// The caller intentionally mutates the same slice without moving the camera.
		for i := range tris[0].P {
			tris[0].P[i][0] += 2
		}
		moved := frame()
		if moved[center]&0xff00 == 0 || moved[center]&0xff0000 != 0 || moved[center+20]&0xff0000 == 0 {
			t.Fatal("translation did not reveal background or update bins")
		}
		tris[0].P[2][0] -= 1
		if slices.Equal(moved, frame()) {
			t.Fatal("deformation was ignored")
		}
		tris[0] = gi.Triangle{}
		hidden := frame()
		if hidden[center]&0xff00 == 0 || hidden[center+20] != 0xff000000 {
			t.Fatal("stale face after removal")
		}
		tris[0] = near
		tris[0].P[1], tris[0].P[2] = tris[0].P[2], tris[0].P[1]
		if !slices.Equal(frame(), hidden) {
			t.Fatal("winding change did not hide backface")
		}
		tris[0] = near
		if !slices.Equal(first, frame()) {
			t.Fatal("reinsertion changed the image")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := retained(cam, tris, samples, 1); err == nil {
		t.Fatal("retained dynamic mapping")
	}
}
