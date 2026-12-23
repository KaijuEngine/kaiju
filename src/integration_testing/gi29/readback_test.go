// Copyright (c) 2015-present Brent Farris. MIT License.
package gi29

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
)

func shotCamera(p Pose) raster.Camera {
	eye, target := p.Camera()
	return raster.Camera{Eye: eye, Target: target, FovY: FovY}
}

// Use a white visibility pass to include black shaded pixels but exclude
// the window's clear color. The standalone renderer has a different clear.
func TestDesktopReadback(t *testing.T) {
	dir := os.Getenv("KAIJU_GI29_READBACK")
	if dir == "" {
		t.Skip("set KAIJU_GI29_READBACK to the native capture directory")
	}
	load := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(load("combined"), load("return")) {
		t.Fatal("camera, material and lighting return changed the image")
	}
	decode := func(name string) image.Image {
		img, err := png.Decode(bytes.NewReader(load(name)))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	rect := decode("combined").Bounds()
	w, err := NewWorld()
	if err != nil {
		t.Fatal(err)
	}
	white := make([]gi.Sample, len(w.Triangles)*gi.Stride(N))
	for i := range white {
		white[i].Direct = vec{1, 1, 1}
	}
	err = raster.RunDynamic(w.Triangles, N, rect.Dx(), rect.Dy(), func(draw func(raster.Camera, []gi.Triangle, []gi.Sample, int) ([]uint32, error)) error {
		for _, shot := range Shots() {
			img := decode(shot.Name)
			if img.Bounds() != rect {
				t.Fatal("capture resized")
			}
			p := shot.Pose
			if _, _, err := w.Step(p); err != nil {
				return err
			}
			samples, _, err := w.Step(p)
			if err != nil {
				return err
			}
			mask, err := draw(shotCamera(p), w.Triangles, white, 1)
			if err != nil {
				return err
			}
			mask = slices.Clone(mask)
			pixels, err := draw(shotCamera(p), w.Triangles, samples, p.Mode)
			if err != nil {
				return err
			}
			sum, count, outliers, lit := 0, 0, 0, 0
			for i, px := range pixels {
				if mask[i] == 0xff000000 {
					continue
				}
				if px != 0xff000000 {
					lit++
				}
				r, g, b, _ := img.At(i%rect.Dx(), i/rect.Dx()).RGBA()
				for k, c := range [...]uint32{b, g, r} {
					d := int(c>>8) - int(byte(px>>(8*k)))
					diff := max(d, -d)
					sum += diff
					count++
					if diff > 3 {
						outliers++
					}
				}
			}
			if count < len(pixels)/2 || sum > 2*count {
				t.Fatalf("%s lost coverage or diverged: error=%d channels=%d", shot.Name, sum, count)
			}
			if shot.Name == "black" {
				if lit != 0 {
					t.Fatalf("blackout left %d lit pixels", lit)
				}
			} else if lit < len(pixels)/20 {
				t.Fatalf("%s lost light", shot.Name)
			}
			t.Logf("%s lit=%d channels=%d display MAE=%.4f over3=%d", shot.Name, lit, count, float64(sum)/float64(count), outliers)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Isolate the moving reflector by blackening its albedo at a fixed pose.
// Its silhouette and direct shadow must remain intact. Removing it must
// then uncover both the background and some directly shadowed pixels.
func TestMovingReflectorReadback(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 for GI readback")
	}
	w, err := NewWorld()
	if err != nil {
		t.Fatal(err)
	}
	p := Pose{Flags: Gem | MoveGem, Phase: .6, Bounces: 3}
	w.Set(p)
	cam := shotCamera(p)
	err = raster.RunDynamic(w.Triangles, N, Width, Height, func(draw func(raster.Camera, []gi.Triangle, []gi.Sample, int) ([]uint32, error)) error {
		frame := func(s []gi.Sample, mode int) []uint32 {
			pixels, err := draw(cam, w.Triangles, s, mode)
			if err != nil {
				t.Fatal(err)
			}
			return slices.Clone(pixels)
		}
		type pair struct{ direct, indirect []uint32 }
		settle := func() pair {
			for range 2 {
				if _, _, err := w.Solver.Update(w.Triangles, w.Lights, p.Bounces); err != nil {
					t.Fatal(err)
				}
			}
			samples := w.Solver.Filtered()
			return pair{frame(samples, 1), frame(samples, 2)}
		}
		// Mask precisely the currently visible moving faces, even when unlit.
		mask := make([]gi.Sample, len(w.Triangles)*gi.Stride(N))
		for i := w.Fixed * gi.Stride(N); i < len(mask); i++ {
			mask[i].Direct = vec{1, 1, 1}
		}
		moving := frame(mask, 1)
		lit := settle()
		for i := w.Fixed; i < len(w.Triangles); i++ {
			w.Triangles[i].Albedo = vec{}
		}
		dark := settle()
		clear(w.Triangles[w.Fixed:])
		removed := settle()
		receive, spill, shadow := 0, 0, 0
		for i, m := range moving {
			if m != 0xff000000 {
				if lit.direct[i] != 0xff000000 && lit.indirect[i] != 0xff000000 {
					receive++
				}
				continue
			}
			if lit.direct[i] != dark.direct[i] {
				t.Fatalf("reflectance changed direct light outside moving face at pixel %d", i)
			}
			if int(byte(lit.indirect[i]>>16))-int(byte(dark.indirect[i]>>16)) >= 3 {
				spill++
			}
			if int(byte(removed.direct[i]>>16))-int(byte(dark.direct[i]>>16)) >= 5 {
				shadow++
			}
		}
		t.Logf("gem receiving both=%d, red bounce outside silhouette >=3 codes=%d, uncovered direct shadow >=5 codes=%d", receive, spill, shadow)
		if min(receive, spill, shadow) < 100 {
			t.Fatal("missing reception, reflection or occlusion")
		}
		w.Set(p)
		back := settle()
		if !slices.Equal(lit.direct, back.direct) || !slices.Equal(lit.indirect, back.indirect) {
			t.Fatal("reinserting reflector changed settled output")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
