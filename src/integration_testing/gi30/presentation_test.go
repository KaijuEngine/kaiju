package gi30

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Reconstruct the fitted linear presentation independently of the native
// draw. Compare RGB in display space, excluding the outside letterbox.
func TestPresentation(t *testing.T) {
	dir := os.Getenv("KAIJU_GI30_READBACK")
	if dir == "" {
		t.Skip("set KAIJU_GI30_READBACK to a -Small capture directory")
	}
	load := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !slices.Equal(load("inside"), load("return")) {
		t.Fatal("native cold return differs")
	}
	err := Run(qW, qH, os.Getenv("KAIJU_GI30_GALLERY"), func(draw Draw) error {
		for _, s := range []struct {
			name string
			pose Pose
		}{
			{"gallery", Pose{}}, {"room", Pose{Scene: 1}}, {"shadow", Pose{Scene: 1, Mode: 1}}, {"inside", Pose{Scene: 2}}, {"street", Pose{Scene: 2, Distance: 2.35}},
		} {
			f, err := os.Open(filepath.Join(dir, s.name+".png"))
			if err != nil {
				return err
			}
			img, err := png.Decode(f)
			f.Close()
			if err != nil {
				return err
			}
			var pixels []uint32
			for index := range 32 {
				s.pose.Reset = index == 0
				pixels, err = draw(s.pose)
				if err != nil {
					return err
				}
			}
			w, h := img.Bounds().Dx(), img.Bounds().Dy()
			scale := min(float64(w)/qW, float64(h)/qH)
			coord := func(x, n, m int) (int, float64) {
				v := (float64(x)+.5-float64(n)*.5)/scale + float64(m)*.5 - .5
				return int(math.Floor(v)), v - math.Floor(v)
			}
			var diff float64
			var channels, over3 int
			for y := range h {
				j, fy := coord(y, h, qH)
				if j < 0 || j+1 >= qH {
					continue
				}
				for x := range w {
					i, fx := coord(x, w, qW)
					if i < 0 || i+1 >= qW {
						continue
					}
					k := j*qW + i
					r, g, b, _ := img.At(x, y).RGBA()
					for ch, v := range [3]uint32{b, g, r} {
						at := func(n int) float64 { return float64(byte(pixels[n] >> (8 * ch))) }
						top := at(k)*(1-fx) + at(k+1)*fx
						bottom := at(k+qW)*(1-fx) + at(k+1+qW)*fx
						delta := math.Abs(float64(v>>8) - top*(1-fy) - bottom*fy)
						diff += delta
						channels++
						if delta > 3 {
							over3++
						}
					}
				}
			}
			t.Logf("%s channels=%d MAE=%.4f over3=%d", s.name, channels, diff/float64(channels), over3)
			if channels == 0 || diff > float64(channels) {
				t.Errorf("unexpected display discrepancy %s", s.name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
