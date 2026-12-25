// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/offscreen"
)

// Exercise the filter in isolation. The two receiver triangles are a
// diamond with a horizontal shared diagonal. A vertical triangle intersects
// exactly one side between the two camera hits. Real guard packing is
// required: manually giving both faces the same guard would mask a leak.
func filterFixture(t *testing.T, wallY, cameraY matrix.Float) (*firsthit.Requests, []uint32) {
	t.Helper()
	parts := []Placement{{
		Positions: []matrix.Vec3{{0, 0, 0}, {1, 0, 0}, {.5, .5, 0}, {.5, -.5, 0}},
		Indices:   []uint32{0, 1, 2, 1, 0, 3},
	}}
	if wallY != 0 {
		parts = append(parts, Placement{
			Positions: []matrix.Vec3{{.25, wallY, -.125}, {.5, wallY, -.125}, {.375, wallY, .125}},
			Indices:   []uint32{0, 1, 2},
		})
	}
	layout, err := BuildCompact(parts, 32, 32, 4)
	if err != nil {
		t.Fatal(err)
	}
	mates, err := PlanarMates(parts, layout)
	if err != nil || mates[0] != 2 || mates[1] != 1 {
		t.Fatal("missing test diagonal", mates, err)
	}
	guards, err := PackGuards(parts, layout)
	if err != nil {
		t.Fatal(err)
	}
	for i, cut := range []bool{wallY > 0, wallY < 0} {
		offset := guards[1+i]
		if (offset != 0) != cut || cut && guards[offset] != 1 {
			t.Fatalf("wrong cut on face %d, wall y=%g, guards %v", i, wallY, guards)
		}
	}
	var faces []incident.Triangle
	var materials []firsthit.MaterialFace
	mat := firsthit.ConstantFace(matrix.Vec3{.5, .5, .5}, matrix.Vec3{})
	for _, part := range parts {
		for j := 0; j < len(part.Indices); j += 3 {
			var f incident.Triangle
			for k := range 3 {
				f.P[k] = part.Positions[part.Indices[j+k]]
			}
			faces = append(faces, f)
			materials = append(materials, mat)
		}
	}
	v, prefix, err := firsthit.PrepareRequests(faces, materials, guards, 1, 2, 256)
	if err != nil {
		t.Fatal(err)
	}
	// One pixel column looking down -Z. Pixel centers on the plane are
	// (.375, cameraY +/- 1/16, 0), at the exact u centers of opposite
	// bins 1 and 2 (zero-based). Each triangle spans four by two bins.
	view := matrix.Mat4Identity()
	view[12], view[13], view[14] = -.375, -cameraY, -1
	var projection matrix.Mat4
	projection.Perspective(matrix.Deg2Rad(60), .5, .05, 40)
	projection[0], projection[5] = 16, -8
	if err := v.Update(view, projection, nil, 8); err != nil {
		t.Fatal(err)
	}
	data := make([]uint32, v.Size)
	copy(data, prefix)
	copy(data, v.Header[:])
	copy(data[v.CameraOffset:], v.Camera[:])
	for i, id := range mates {
		data[int(data[2])+12*i+7] = id
	}
	// Publish two known incident values directly. The expected colour
	// depends only on distance from the diagonal and real occlusion.
	data[6] = 2
	for i, bin := range []int{1, 8 + 2} {
		if data[int(v.Camera[11])+bin] != uint32(i) {
			t.Fatal("unexpected request grid", bin)
		}
		data[v.Owners+i] = uint32(bin + 1)
		data[v.Nearest+v.Bins+bin] = uint32(i + 1)
		q := data[v.Queries+4*i:]
		q[0] = math.Float32bits(.375)
		q[1] = math.Float32bits(float32(cameraY) + .0625 - .125*float32(i))
		q[3] = uint32(i)
		data[v.Results+4*i+i] = math.Float32bits(1)
	}
	return v, data
}

func TestFirstHitFilterGPU(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" || matrix.FloatBits != 32 {
		t.Skip("requires FP32 Vulkan")
	}
	pass := offscreen.Pass{SPIRV: siteShader(t, "firsthit_filter"), GroupsX: 1, GroupsY: 1}
	// Exact half floats, packed low R/high G, then low B/high zero.
	// The open arm is 75/25 and 25/75. Moving by -1/32 gives 62.5/37.5
	// and 12.5/87.5. Blocking either half restores pure red and green.
	open := [4]uint32{0x34003a00, 0x3a003400, 0, 0}
	moved := [4]uint32{0x36003900, 0x3b003000, 0, 0}
	separate := [4]uint32{0x00003c00, 0x3c000000, 0, 0}
	for _, c := range []struct {
		name           string
		wallY, cameraY matrix.Float
		want           [4]uint32
	}{
		{"open", 0, 0, open},
		{"moving", 0, -1.0 / 32, moved},
		{"cutOnFirst", 1.0 / 32, 0, separate},
		{"cutOnSecond", -1.0 / 32, 0, separate},
		{"oneWay", 0, 0, separate},
		{"outOfRange", 0, 0, separate},
		{"private", 0, 0, separate},
		{"skyAndMissingTap", 0, 0, [4]uint32{0x3c00, 0, 0, 0}},
		{"frameFailure", 0, 0, [4]uint32{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, input := filterFixture(t, c.wallY, c.cameraY)
			switch c.name {
			case "oneWay":
				input[input[2]+7] = 0
			case "outOfRange":
				input[input[2]+7] = 3
			case "private":
				input[v.Owners], input[v.Owners+1] = requestPrivate|1, requestPrivate|2
			case "skyAndMissingTap":
				input[v.Owners+1] = 0
				input[v.Nearest+v.Bins+10] = requestClear
			case "frameFailure":
				input[14] = 8
			}
			out := requestDispatch(t, pass, input)
			if !slices.Equal(out[:v.Owners], input[:v.Owners]) || !slices.Equal(out[v.Queries:], input[v.Queries:]) {
				t.Fatal("filter modified memory outside the two incident planes")
			}
			if got := out[v.Owners:v.Queries]; !slices.Equal(got, c.want[:]) {
				t.Fatalf("packed incident %08x, want %08x", got, c.want)
			}
		})
	}
}
