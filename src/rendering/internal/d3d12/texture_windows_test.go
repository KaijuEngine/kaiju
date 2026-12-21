//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestWARPTextureRegions(t *testing.T) {
	d, _ := warpWindow(t, 97, 85)
	const w, h = 269, 7
	for _, format := range []uint32{R8UNorm, RG8UNorm, RGBA8UNorm, RGBA8SRGB, R16Float, RG16Float, RGBA16Float, RGBA32Float} {
		bpp := texelSize(format)
		pixels := make([]byte, w*h*bpp)
		tex, err := d.NewTexture2D(pixels, w, h, format, true, format == R8UNorm)
		if err != nil {
			t.Fatalf("format %d: %v", format, err)
		}
		defer tex.Close()
		updates := []Update{
			{X: 1, Y: 2, Width: 257, Height: 3, Pixels: bytes.Repeat([]byte{11}, 257*3*bpp)},
			{X: w - 1, Y: h - 1, Width: 1, Height: 1, Pixels: bytes.Repeat([]byte{81}, bpp)},
		}
		if err := d.WriteTexture(tex, updates); err != nil {
			t.Fatalf("format %d: %v", format, err)
		}
		for _, u := range updates {
			got, err := d.ReadTexture(tex, u.X, u.Y, u.Width, u.Height)
			if err != nil || !bytes.Equal(got, u.Pixels) {
				t.Fatalf("format %d: region mismatch at %d,%d: %v", format, u.X, u.Y, err)
			}
			for y := range u.Height {
				offset := ((u.Y+y)*w + u.X) * bpp
				copy(pixels[offset:], u.Pixels[y*u.Width*bpp:(y+1)*u.Width*bpp])
			}
		}
		got, err := d.ReadTexture(tex, 0, 0, w, h)
		if err != nil || !bytes.Equal(got, pixels) {
			t.Fatalf("format %d: full readback mismatch: %v", format, err)
		}
		if err := d.WriteTexture(tex, []Update{{X: w, Y: 0, Width: 1, Height: 1, Pixels: pixels}}); err == nil {
			t.Error("out-of-range write accepted")
		}
	}
}

func TestWARPTargetReadback(t *testing.T) {
	d, _ := warpWindow(t, 91, 66)
	color, err := d.NewTarget(37, 27, false)
	if err != nil {
		t.Fatal(err)
	}
	defer color.Close()
	depth, err := d.NewTarget(37, 27, true)
	if err != nil {
		t.Fatal(err)
	}
	defer depth.Close()
	if err = d.Begin(91, 66, [4]float32{}); err != nil {
		t.Fatal(err)
	}
	if err = d.BeginTarget(color, depth, [4]float32{1, 0, 1, 1}); err != nil {
		t.Fatal(err)
	}
	c, err := d.SceneInput(false)
	if err != nil {
		t.Fatal(err)
	}
	z, err := d.SceneInput(true)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.EndTarget(color, depth); err != nil {
		t.Fatal(err)
	}
	if err = d.End(); err != nil {
		t.Fatal(err)
	}
	for _, tex := range []*Texture{color.Sample(), c, depth.Sample(), z} {
		got, err := d.ReadTexture(tex, 16, 12, 2, 3)
		if err != nil {
			t.Fatal(err)
		}
		want := []byte{255, 0, 255, 255}
		if tex.depthSRV {
			binary.LittleEndian.PutUint32(want, math.Float32bits(1))
		}
		if !bytes.Equal(got, bytes.Repeat(want, 6)) {
			t.Errorf("unexpected region %v", got)
		}
	}
}

func TestWARPSameSizeSceneInputs(t *testing.T) {
	d, _ := warpWindow(t, 91, 66)
	if err := d.Begin(91, 66, [4]float32{1, 0, 0, 1}); err != nil {
		t.Fatal(err)
	}
	display, err := d.SceneInput(false)
	if err != nil {
		t.Fatal(err)
	}
	d.ResetSceneInputs()
	if err := d.BeginWorld(); err != nil {
		t.Fatal(err)
	}
	world, err := d.SceneInput(false)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.EndWorld(make([]byte, 16384)); err != nil {
		t.Fatal(err)
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
	for tex, expected := range map[*Texture][]byte{display: {255, 0, 0, 255}, world: make([]byte, 8)} {
		got, err := d.ReadTexture(tex, 0, 0, 1, 1)
		if err != nil || !bytes.Equal(got, expected) {
			t.Fatalf("expected %v, got %v (%v)", expected, got, err)
		}
	}
}

func TestWARPMipmapUpdate(t *testing.T) {
	d, _ := warpWindow(t, 83, 67)
	for _, format := range []uint32{RGBA8UNorm, RGBA8SRGB} {
		pixels := bytes.Repeat([]byte{0, 0, 0, 255, 255, 255, 255, 255}, 4)
		tex, err := d.NewTextureLevels(pixels, 4, 2, format, true, false, 3)
		if err != nil {
			t.Fatal(err)
		}
		defer tex.Close()
		last := *tex
		last.firstMip, last.width, last.height = 2, 1, 1
		check := func(want int) {
			t.Helper()
			got, err := d.ReadTexture(&last, 0, 0, 1, 1)
			if err != nil || len(got) != 4 || int(got[0]) < want-1 || int(got[0]) > want+1 || got[3] != 255 {
				t.Fatalf("format %d last level %v, want %d: %v", format, got, want, err)
			}
		}
		if format == RGBA8SRGB {
			check(188)
		} else {
			check(128)
		}
		if err := d.WriteTexture(tex, []Update{{Width: 4, Height: 2, Pixels: bytes.Repeat([]byte{255}, 32)}}); err != nil {
			t.Fatal(err)
		}
		check(255)
	}
}
