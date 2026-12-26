// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
)

func TestDeviceDonorMaps(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("requires Vulkan")
	}
	colors := &Tile{2, 1, []uint32{0xff0000ff, 0xffff0000}}
	black := &Tile{1, 1, []uint32{0xff000000}}
	for _, kind := range []string{"base", "emission", "metallic", "cutout", "shadow", "opacity"} {
		faces := room()[:2]
		// A near sheet between the probes and the floor tests secondary
		// hits. A higher sheet tests only the sun visibility query.
		if kind == "shadow" || kind == "cutout" || kind == "opacity" {
			sheet := room()[:2]
			h := matrix.Float(.005)
			if kind == "shadow" {
				h = .02
			}
			for i := range sheet {
				for j := range sheet[i].Points {
					sheet[i].Points[j][1] = h
				}
			}
			faces = append(faces, sheet...)
		}
		g, err := New(faces, .25, 64, 1)
		if err != nil {
			t.Fatal(err)
		}
		mapped := make([]MappedFace, len(faces))
		for i, f := range faces {
			for j, p := range f.Points {
				// Cross an integer seam and keep both receivers on distinct halves.
				mapped[i].UV[j] = matrix.Vec2{p[0]*.25 - .5, p[2] * .25}
			}
		}
		mat := Material{Base: colors, ORM: black, Tint: matrix.Vec3One()}
		sun := Sun(matrix.Vec3Up(), matrix.Vec3One())
		if kind == "emission" {
			mat.Emissive, mat.Strength = colors, 2
			sun = [8]uint32{}
		}
		if kind == "metallic" {
			mat.ORM, mat.Metal = &Tile{1, 1, []uint32{0xffff0000}}, 1
		}
		materials := []Material{mat}
		if len(faces) > 2 {
			mask := Material{Base: &Tile{2, 1, []uint32{0x00ffffff, 0xffffffff}}, ORM: black, Cutoff: .5, Opacity: 1}
			if kind == "opacity" {
				mask.Opacity = .25
			}
			materials = append(materials, mask)
			mapped[2].Material, mapped[3].Material = 1, 1
		}
		if err := g.MapMaterials(materials, mapped); err != nil {
			t.Fatal(err)
		}
		w := g.Words
		w[1] = 2
		// Two downward-facing probes directly above the textured floor.
		for i, x := range []matrix.Float{-1, 1} {
			at := int(w[19]) + patchWords*i
			put(w[at:], matrix.Vec3{x, .01, .04})
			put(w[at+3:], matrix.Vec3{0, -1, 0})
		}
		pass := offscreen.Pass{SPIRV: Shader, GroupsX: 1, GroupsY: 1}
		if err := offscreen.RunBindingsPushedWords([]offscreen.Pass{pass}, [][]uint32{w}, sun[:]); err != nil {
			t.Fatal(err)
		}
		for i := range 2 {
			at := int(w[19]) + patchWords*i + 6
			var rgb matrix.Vec3
			for j := range rgb {
				rgb[j] = matrix.Float(math.Float32frombits(w[at+j]))
			}
			t.Log(kind, i, rgb)
			if kind == "metallic" || (i == 1 && (kind == "cutout" || kind == "shadow")) {
				if rgb != matrix.Vec3Zero() {
					t.Fatal(kind, rgb)
				}
				continue
			}
			expected := matrix.Float(.30)
			if kind == "emission" {
				expected = 2
			}
			if !(rgb[i*2] > .85*expected && rgb[i*2] < 1.05*expected && rgb[2-i*2] < .02 && rgb[1] == 0) {
				t.Fatal(kind, i, rgb)
			}
		}
	}
}
