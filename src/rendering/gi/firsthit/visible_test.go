// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func visibleBatch(t *testing.T, emit bool, width, height, align int) (*Visible, []uint32) {
	t.Helper()
	if matrix.FloatBits != 32 {
		t.Skip("visible shaders require FP32")
	}
	f, m := emitterScene()
	if !emit {
		m[1], m[2] = m[0], m[0]
	}
	guards := []uint32{3, 0, 0, 0}
	v, prefix, err := PrepareVisible(f, m, guards, width, height, align)
	if err != nil {
		t.Fatal(err)
	}
	guards[0] = 0
	if prefix[v.Camera[0]] != 3 {
		t.Fatal("aliased caller's guard data")
	}
	return v, prefix
}

func TestVisibleLayout(t *testing.T) {
	for _, emit := range []bool{false, true} {
		for _, cfg := range [][3]int{{1, 1, 4}, {37, 29, 16}, {1280, 720, 256}, {3840, 2160, 4096}, {8192, 1, 128}} {
			w, h, align := cfg[0], cfg[1], cfg[2]
			v, data := visibleBatch(t, emit, w, h, align)
			guard := v.CameraOffset + cameraWords
			end := guard + 4
			if v.Width != w || v.Height != h || v.Display < end || (v.Display-end)*4 >= align || (v.Display*4)%align != 0 ||
				v.Owners != v.Display+4 || v.Queries != v.Owners+2*w*h || v.Results != v.Queries+4*MaxQueries ||
				v.Size != v.Results+4*MaxQueries || len(data) != v.Owners || cap(data) != len(data) {
				t.Fatalf("invalid visible ranges %v", cfg)
			}
			if !slices.Equal(v.Header[:], data[:headerWords]) || !slices.Equal(v.Camera[:], data[v.CameraOffset:guard]) ||
				!slices.Equal(data[guard:end], []uint32{3, 0, 0, 0}) ||
				!slices.Equal(v.Camera[:4], []uint32{uint32(guard), uint32(w), uint32(h), uint32(v.Owners)}) ||
				!slices.Equal(data[v.Display:], []uint32{1, uint32(w), VisibleTag, uint32(h)}) {
				t.Fatal("camera, display or guard ABI mismatch")
			}
			for _, x := range data[end:v.Display] {
				if x != 0 {
					t.Fatal("uninitialized padding")
				}
			}
			if data[0] != headerWords || data[1] != 5 || data[2] != headerWords+5*8 || data[3] != data[2]+3*12 ||
				data[5] != uint32(v.Queries) || data[6] != 0 || data[7] != uint32(v.Results) ||
				data[12] != uint32(v.CameraOffset) || data[14] != 0 || data[15] != MaxQueries {
				t.Fatal("query or result ABI mismatch")
			}
			if emit {
				table := int(data[11])
				if table <= int(data[3]) || table+8 != v.CameraOffset || data[table] != 8 || data[table+1] != 2 ||
					data[table+3] != 1 || data[table+5] != emissionTickets || data[table+6] != 2 || v.area != 8 {
					t.Fatal("emitter table overlaps camera or lost active face")
				}
			} else if data[11] != 0 || v.area != 0 {
				t.Fatal("unexpected emission table")
			}
		}
	}
}

func TestVisibleBadInputs(t *testing.T) {
	f, m := emitterScene()
	g := []uint32{3, 0, 0, 0}
	reject := func(f []incident.Triangle, m []MaterialFace, g []uint32, w, h, align int) {
		t.Helper()
		if v, p, err := PrepareVisible(f, m, g, w, h, align); err == nil || v != nil || p != nil {
			t.Fatal("accepted invalid visible input or returned a partial upload")
		}
	}
	for _, cfg := range [][3]int{
		{0, 1, 4}, {1, -1, 4}, {8193, 1, 4}, {1, 8193, 4}, {3841, 2160, 4}, {8192, 8192, 4},
		{math.MaxInt, math.MaxInt, 4}, {1, 1, 0}, {1, 1, 2}, {1, 1, 6}, {1, 1, 8192}, {1, 1, math.MaxInt},
	} {
		reject(f, m, g, cfg[0], cfg[1], cfg[2])
	}
	reject(nil, nil, []uint32{0}, 1, 1, 4)
	reject(f, m[:2], g, 1, 1, 4)
	reject(f, m, nil, 1, 1, 4)
	reject(f, m, []uint32{2, 0, 0, 0}, 1, 1, 4)
	reject(f, m, []uint32{3, 0, 0, 0, 0, 0, 0, 0, 0}, 1, 1, 4)
	reject(f, m, []uint32{3, 0, 0, math.MaxUint32}, 1, 1, 4)
	reject(f, m, []uint32{3, 0, 0, 4, 1 << 16}, 1, 1, 4)
	bad := slices.Clone(f)
	bad[0].P[0][1] = matrix.Float(math.NaN())
	reject(bad, m, g, 1, 1, 4)
	m[2].Material = nil
	reject(f, m, g, 1, 1, 4)
}

func visibleProjection() matrix.Mat4 {
	return matrix.Mat4{0: 2, 5: -3, 10: -1.1, 11: -1, 14: -.2}
}

func TestVisibleUpdate(t *testing.T) {
	// Rotate a translated camera around Y. Check the packed ray at
	// multiple pixel centers by independently projecting it back.
	view := matrix.Mat4{0: 0, 2: -1, 5: 1, 8: 1, 10: 0, 12: -4, 13: 2, 14: 3, 15: 1}
	proj := visibleProjection()
	lights := []incident.Source{{Position: matrix.Vec3{3, 2, 1}, Radiance: matrix.Vec3{8, 4, 2}, Constant: 1}}
	for _, emit := range []bool{false, true} {
		v, prefix := visibleBatch(t, emit, 24, 13, 256)
		initial := slices.Clone(prefix)
		limit := 64 - int(v.area)/2
		if err := v.Update(view, proj, lights, limit); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(initial, prefix) || v.Header[4] != 1 || v.Header[8] != uint32(limit) || v.Header[9] != MaxVisits ||
			v.Header[16] != math.Float32bits(3) || v.Header[20] != math.Float32bits(8) ||
			!slices.Equal(v.Header[11:16], prefix[11:16]) || !slices.Equal(v.Camera[:4], prefix[v.CameraOffset:v.CameraOffset+4]) {
			t.Fatal("update damaged static upload or missed light")
		}
		read := func(at int) (r matrix.Vec3) {
			for k := range r {
				r[k] = matrix.Float(math.Float32frombits(v.Camera[at+k]))
			}
			if v.Camera[at+3] != 0 {
				t.Fatal("nonzero camera padding")
			}
			return r
		}
		eye, first, dx, dy := read(4), read(8), read(12), read(16)
		if eye != (matrix.Vec3{3, -2, 4}) {
			t.Fatalf("incorrect eye: %v", eye)
		}
		for _, xy := range [][2]int{{0, 0}, {23, 12}, {12, 6}, {0, 12}} {
			ray := first.Add(dx.Scale(matrix.Float(xy[0]))).Add(dy.Scale(matrix.Float(xy[1])))
			x := float64(proj[0]*ray[2]/ray[0]+1) * float64(v.Width) / 2
			y := float64(proj[5]*ray[1]/ray[0]+1) * float64(v.Height) / 2
			if math.Abs(x-float64(xy[0])-.5) > 2e-5 || math.Abs(y-float64(xy[1])-.5) > 2e-5 {
				t.Fatalf("ray drift at %v to (%g,%g)", xy, x, y)
			}
		}
		previous := *v
		if err := v.Update(matrix.Mat4Identity(), proj, nil, 1); err != nil {
			t.Fatal(err)
		}
		if v.Header[4] != 0 || v.Camera == previous.Camera || v.Header[11] != previous.Header[11] {
			t.Fatal("stale light or lost emitter on blackout")
		}
		for _, x := range v.Header[16:] {
			if x != 0 {
				t.Fatal("stale light payload")
			}
		}
		if err := v.Update(view, proj, lights, limit); err != nil || *v != previous {
			t.Fatal("non-repeatable relight")
		}
	}
}

func TestVisibleUpdateFailures(t *testing.T) {
	p := visibleProjection()
	eye := matrix.Mat4Identity()
	if (*Visible)(nil).Update(eye, p, nil, 1) == nil || new(Visible).Update(eye, p, nil, 1) == nil {
		t.Fatal("accepted missing allocation")
	}
	v, _ := visibleBatch(t, true, 19, 11, 4)
	if err := v.Update(eye, p, nil, 12); err != nil {
		t.Fatal(err)
	}
	before := *v
	reject := func(view, proj matrix.Mat4, lights []incident.Source, samples int) {
		t.Helper()
		view[12] = 1
		if v.Update(view, proj, lights, samples) == nil || *v != before {
			t.Fatal("invalid update published partial state")
		}
	}
	reject(matrix.Mat4{}, p, nil, 1)
	singular := eye
	singular[5] = 0
	reject(singular, p, nil, 1)
	reject(eye, eye, nil, 1)
	for i, x := range map[int]matrix.Float{0: 0, 5: 1, 8: .125, 9: -.125, 10: matrix.Float(math.NaN()), 11: 1, 14: matrix.Float(math.Inf(1)), 15: 1} {
		bad := p
		bad[i] = x
		reject(eye, bad, nil, 1)
	}
	small := p
	small[0] = 1e-22
	reject(eye, small, nil, 1)
	reject(eye, p, nil, 0)
	reject(eye, p, nil, math.MaxInt)
	reject(eye, p, make([]incident.Source, 33), 1)
	reject(eye, p, []incident.Source{{Kind: incident.DirectionalSource}}, 1)
	reject(eye, p, []incident.Source{{Radiance: matrix.Vec3{-1, 1, 1}}}, 1)
	reject(eye, p, []incident.Source{{}}, 61)
}
