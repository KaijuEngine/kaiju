// Copyright (c) 2015-present Brent Farris. MIT License.

package trace

import (
	"os"
	"slices"
	"testing"

	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
)

func TestPolicyBounds(t *testing.T) {
	driver := func(Render) error { t.Fatal("entered invalid session"); return nil }
	if Execute(1, 1, 1, Policy{Sparse: true}, driver) == nil ||
		Execute(1, 1, 1, Policy{Resident: true}, nil) == nil ||
		Execute(2048, 1300, 65536, Policy{Split: true}, driver) == nil {
		t.Fatal("invalid policy accepted")
	}
}

func TestHardwareTransfers(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("Vulkan disabled")
	}
	for _, p := range []Policy{
		{Resident: true, RGBA: true},
		{Resident: true, Split: true, RGBA: true},
		{Split: true, Sparse: true, RGBA: true},
		{Resident: true, Split: true, Sparse: true, RGBA: true},
	} {
		var expired Render
		var last Cost
		count := 0
		p.Report = func(c Cost) { last = c; count++ }
		cam := raster.Camera{Eye: vec{0, 0, 1}, FovY: 50}
		tris := []gi.Triangle{{P: [3]vec{{-5, -5, 0}, {5, -5, 0}, {0, 5, 0}}, Albedo: vec{1, 1, 1}}}
		l := gi.Lighting{Sky: vec{1, 0, 0}}
		err := Execute(17, 13, 12, p, func(draw Render) error {
			expired = draw
			render := func() []uint32 {
				pixels, err := draw(cam, tris, l, 0, false, Options{})
				if err != nil {
					t.Fatal(err)
				}
				return pixels
			}
			first := slices.Clone(render())
			if last.Upload != 4*(header+8+stride) || last.Readback != 4*17*13 {
				t.Fatal(last)
			}
			for _, v := range first {
				if v != 0xff0000ba {
					t.Fatalf("RGBA sky %x", v)
				}
			}
			for range 64 {
				if !slices.Equal(first, render()) || last.Upload != 4*header {
					t.Fatal("history or transfer", last)
				}
			}
			if count != 64 {
				t.Fatal("expected capped history", count)
			}
			cam.Eye[0] = .125
			render()
			if count != 65 || last.Upload != 4*header {
				t.Fatal("camera edit", last)
			}
			cam.Eye[0] = 0
			if !slices.Equal(first, render()) || count != 66 {
				t.Fatal("return after cut")
			}
			l.Sky = vec{}
			for _, v := range render() {
				if v != 0xff000000 {
					t.Fatal("retained sky")
				}
			}
			tris[0].Albedo[0] = 2
			if _, err := draw(cam, tris, l, 0, false, Options{}); err == nil {
				t.Fatal("invalid albedo")
			}
			tris[0].Albedo[0] = 1
			l.Emission = []vec{{0, 0, 1}}
			for _, v := range render() {
				if v != 0xffba0000 {
					t.Fatal("changed emission")
				}
			}
			if last.Upload != 4*(header+8+stride) {
				t.Fatal("emitter omitted", last)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := expired(cam, tris, l, 0, false, Options{}); err == nil {
			t.Fatal("expired callback")
		}
	}
}
