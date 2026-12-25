// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/incident"
)

func TestRequestsLayout(t *testing.T) {
	for _, emit := range []bool{false, true} {
		for _, align := range []int{4, 256, 4096} {
			const w, h = 1280, 720
			old, original := visibleBatch(t, emit, w, h, align)
			f, m := emitterScene()
			if !emit {
				m[1], m[2] = m[0], m[0]
			}
			g := []uint32{3, 0, 0, 0}
			r, p, err := PrepareRequests(f, m, g, w, h, align)
			if err != nil {
				t.Fatal(err)
			}
			table := int(old.Camera[0]) + len(g)
			ids := table + 12*len(f)
			end := ids + r.Bins
			if r.CameraOffset != old.CameraOffset || r.Display < end || 4*(r.Display-end) >= align || r.Display*4%align != 0 ||
				r.Owners != r.Display+4 || r.Queries != r.Owners+2*w*h || r.Results != r.Queries+4*MaxQueries ||
				r.Nearest != r.Results+4*MaxQueries || r.Size != r.Nearest+2*r.Bins || len(p) != r.Owners || cap(p) != len(p) {
				t.Fatalf("incorrect ranges %+v", *r.Visible)
			}
			// Only the addresses of owners, queries and results move.
			header, camera := old.Header, old.Camera
			header[5], header[7] = uint32(r.Queries), uint32(r.Results)
			camera[3], camera[7], camera[11] = uint32(r.Owners), uint32(table), uint32(ids)
			camera[15], camera[19] = uint32(r.Nearest), uint32(r.Bins)
			if header != r.Header || camera != r.Camera || !slices.Equal(p[:headerWords], header[:]) ||
				!slices.Equal(p[r.CameraOffset:r.Camera[0]], camera[:]) ||
				!slices.Equal(p[headerWords:r.CameraOffset], original[headerWords:old.CameraOffset]) ||
				!slices.Equal(p[r.Camera[0]:table], g) || !slices.Equal(p[r.Display:], original[old.Display:]) {
				t.Fatal("incompatible header, camera, geometry, materials, guards or display")
			}
			for _, x := range p[end:r.Display] {
				if x != 0 {
					t.Fatal("nonzero alignment padding")
				}
			}
			lights := []incident.Source{{Position: matrix.Vec3{3, 2, 1}, Radiance: matrix.Vec3{8, 4, 2}, Constant: 1}}
			view := matrix.Mat4Identity()
			for _, src := range [][]incident.Source{lights, nil, lights} {
				view[12]++
				if err := r.Update(view, visibleProjection(), src, 32); err != nil {
					t.Fatal(err)
				}
				if err := old.Update(view, visibleProjection(), src, 32); err != nil {
					t.Fatal(err)
				}
				want := old.Camera
				for _, i := range []int{3, 7, 11, 15, 19} {
					want[i] = camera[i]
				}
				if want != r.Camera || r.Header[5] != header[5] || r.Header[7] != header[7] {
					t.Fatal("camera or light update changed persistent request data")
				}
			}
		}
	}
}

func TestRequestsAxes(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("visible shaders require FP32")
	}
	a, b, c := matrix.Vec3{10, 20, 30}, matrix.Vec3{11, 20, 30}, matrix.Vec3{10.5, 20.5, 30}
	f := []incident.Triangle{{P: [3]matrix.Vec3{c, a, b}}, {P: [3]matrix.Vec3{a, c, b}}}
	m := ConstantFace(matrix.Vec3{}, matrix.Vec3{})
	r, p, err := PrepareRequests(f, []MaterialFace{m, m}, []uint32{2, 0, 0}, 1, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if r.Bins != 16 {
		t.Fatal(r.Bins)
	}
	for i := range f {
		row := p[int(r.Camera[7])+12*i:]
		bits := math.Float32bits
		expected := []uint32{bits(10 + float32(i)), bits(20), bits(30), uint32(r.Nearest + 8*i),
			bits(4 - 8*float32(i)), 0, 0, 4, 0, bits(4), 0, 2}
		for j, x := range expected {
			// Both signs of a floating-point zero are valid.
			if row[j] != x && !(x == 0 && math.Float32frombits(row[j]) == 0) {
				t.Fatalf("face %d word %d got %x want %x", i, j, row[j], x)
			}
		}
		for j := range 8 {
			if p[int(r.Camera[11])+i*8+j] != uint32(i) {
				t.Fatal("bin assigned to a different original face")
			}
		}
	}
}

func TestRequestsLimits(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("visible shaders require FP32")
	}
	tri := func(x, y matrix.Float) incident.Triangle {
		return incident.Triangle{P: [3]matrix.Vec3{{}, {x, 0, 0}, {x / 2, y, 0}}}
	}
	maxFace := tri(65536, .25)
	m := ConstantFace(matrix.Vec3{}, matrix.Vec3{})
	r, _, err := PrepareRequests([]incident.Triangle{maxFace}, []MaterialFace{m}, []uint32{1, 0}, 1024, 1024, 256)
	if err != nil || r.Bins != 262144 {
		t.Fatal("rejected exact bin or pixel limit", err)
	}
	reject := func(w, h, align int, f ...incident.Triangle) {
		t.Helper()
		g := make([]uint32, len(f)+1)
		g[0] = uint32(len(f))
		if r, p, err := PrepareRequests(f, slices.Repeat([]MaterialFace{m}, len(f)), g, w, h, align); err == nil || r != nil || p != nil {
			t.Fatal("invalid input produced a partial or complete upload")
		}
	}
	reject(1024, 1025, 256, maxFace)
	reject(math.MaxInt, 2, 256, maxFace)
	reject(1, 0, 256, maxFace)
	reject(1, 1, 12, maxFace)
	reject(1, 1, 4)
	reject(1, 1, 4, tri(0, 0))
	reject(1, 1, 4, tri(matrix.Float(math.NaN()), 1))
	reject(1, 1, 4, tri(65536.25, .25))
	reject(1, 1, 4, tri(50000, 40000))
	reject(1, 1, 4, maxFace, tri(.125, .0625))
}

func TestRequestsSaved(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("set KAIJU_GI_CHART_INPUT to chartcheck.py outputs")
	}
	// Compare to the independent visible primitive demand screen.
	for _, test := range []struct {
		name, file  string
		faces, bins int
	}{{"gallery", "textured", 276, 32996}, {"textured", "textured", 916, 33828}, {"nocturne", "nocturne", 36308, 173300}} {
		t.Run(test.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, test.file+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var scene struct {
				Objects []struct {
					charts.Placement
					Name        string
					Translation matrix.Vec3
				}
			}
			if err = json.Unmarshal(raw, &scene); err != nil {
				t.Fatal(err)
			}
			var objects []charts.Placement
			for _, o := range scene.Objects {
				if test.name == "gallery" && (o.Name == "Stock ceramic" || o.Name == "Studio ceramic") {
					continue
				}
				for j, p := range o.Positions {
					o.Positions[j] = p.Add(o.Translation)
				}
				objects = append(objects, o.Placement)
			}
			f, m, g := visibleGuardFixture(t, objects)
			r, p, err := PrepareRequests(f, m, g, 1280, 720, 256)
			if err != nil {
				t.Fatal(err)
			}
			if len(f) != test.faces || r.Bins != test.bins {
				t.Fatal(len(f), r.Bins)
			}
			next := 0
			for i := range f {
				row := p[int(r.Camera[7])+12*i:]
				n := int(row[7]) * int(row[11])
				if n < 1 || int(row[3]) != r.Nearest+next || next+n > r.Bins {
					t.Fatal("invalid range for face", i)
				}
				for j := range n {
					if p[int(r.Camera[11])+next+j] != uint32(i) {
						t.Fatal("incorrect inverse map", i, j)
					}
				}
				next += n
			}
			if next != r.Bins {
				t.Fatal("unassigned bins", r.Bins-next)
			}
			t.Logf("%d faces, %d bins, %d request bytes before padding, %d total bytes with constant material", len(f), r.Bins, 4*(12*len(f)+3*r.Bins), 4*r.Size)
		})
	}
}
