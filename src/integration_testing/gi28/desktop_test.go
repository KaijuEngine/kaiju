package gi28

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
)

// Compare native Kaiju swapchain captures against the standalone Vulkan path
// at matching resolution. Ignore the game window's clear color on missed rays.
func TestDesktopReadback(t *testing.T) {
	dir := os.Getenv("KAIJU_GI28_READBACK")
	if dir == "" {
		t.Skip("set KAIJU_GI28_READBACK to the -Measure output folder")
	}
	load := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(load("combined"), load("return")) {
		t.Fatal("camera and light return mismatch")
	}
	decode := func(name string) image.Image {
		img, err := png.Decode(bytes.NewReader(load(name)))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	rect := decode("combined").Bounds()
	tris := Room()
	solver, err := gi.New(tris, Subdivisions, Directions)
	if err != nil {
		t.Fatal(err)
	}
	err = raster.Run(tris, Subdivisions, rect.Dx(), rect.Dy(), func(draw func(raster.Camera, []gi.Sample, int) ([]uint32, error)) error {
		for _, v := range []struct {
			name         string
			mode, orders int
			yaw, phase   scalar
		}{
			{"combined", 0, 3, 0, 0}, {"indirect", 2, 3, 0, 0}, {"direct", 1, 0, 0, 0}, {"cut", 0, 3, 34, 0}, {"move", 0, 3, 0, 2.2}, {"first", 0, 1, 0, 0},
		} {
			img := decode(v.name)
			if img.Bounds() != rect {
				t.Fatal("resized")
			}
			eye, target := Camera(v.yaw, 0)
			solver.Update(Lamp(v.phase), v.orders)
			solver.Update(Lamp(v.phase), v.orders)
			pixels, err := draw(raster.Camera{Eye: eye, Target: target, FovY: FovY}, solver.Filtered(), v.mode)
			if err != nil {
				return err
			}
			sum, count, outliers := 0, 0, 0
			for i, p := range pixels {
				if p == 0xff000000 {
					continue
				}
				r, g, b, _ := img.At(i%rect.Dx(), i/rect.Dx()).RGBA()
				for k, c := range [...]uint32{b, g, r} {
					diff := int(c>>8) - int(byte(p>>(8*k)))
					sum += max(diff, -diff)
					count++
					if max(diff, -diff) > 3 {
						outliers++
					}
				}
			}
			if count < rect.Dx()*rect.Dy()/2 || sum > count*2 {
				t.Fatalf("%s lost signal or diverged", v.name)
			}
			t.Logf("%s nonblack channels=%d display MAE=%.4f over3=%d", v.name, count, float64(sum)/float64(count), outliers)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
