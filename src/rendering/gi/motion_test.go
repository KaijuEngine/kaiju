// Copyright (c) 2015-present Brent Farris. MIT License.

package gi

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestMotionLegacy(t *testing.T) {
	faces := plates()
	const n, dirs = 8, 33
	legacy, err := New(faces, n, dirs)
	if err != nil {
		t.Fatal(err)
	}
	for _, full := range []bool{true, false} {
		m, err := NewMotion(faces, 2, n, dirs, full)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(m.s.donors, legacy.donors) || !slices.Equal(m.s.edges, legacy.edges) || !slices.Equal(m.s.origins, legacy.origins) {
			t.Fatal("failed agreement with legacy graph")
		}
	}
}

// The divider spans both parallel plates; slant deforms one upper corner.
func wall29(x, slant matrix.Float) [2]Triangle {
	type v = matrix.Vec3
	a, b, c, d := v{x, -1, 0}, v{x, 1, 0}, v{x + slant, 1, 1}, v{x, -1, 1}
	return [2]Triangle{{P: [3]v{a, b, c}, Albedo: v{.2, .5, .7}}, {P: [3]v{a, c, d}, Albedo: v{.4, .3, .5}}}
}

func TestMotionParity(t *testing.T) {
	const n, dirs = 7, 47
	faces := append(plates(), Triangle{}, Triangle{}, Triangle{})
	full, err := NewMotion(faces, 4, n, dirs, true)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMotion(faces, 4, n, dirs, false)
	if err != nil {
		t.Fatal(err)
	}
	base := slices.Clone(m.s.donors)
	bytes := m.Bytes()
	if bytes <= full.Bytes() {
		t.Fatal("repair path storage omitted")
	}
	l := Light{Position: matrix.Vec3{-.5, 0, .5}, Power: matrix.Vec3One()}
	var total, slow int
	for frame := range 52 {
		x := matrix.Float(frame)*.067 - 1.55
		deformation := max(matrix.Float(0), .14*matrix.Sin(x*9))
		divider := wall29(x, deformation)
		faces[4], faces[5] = divider[0], divider[1]
		if frame == 23 {
			// A separate surface crossing a previous guard while the main
			// divider moves. Check both simultaneous insertion and removal.
			faces[6] = wall29(.387, -.4)[0]
		} else {
			faces[6] = Triangle{}
		}
		if frame > 47 {
			faces[4], faces[5] = Triangle{}, Triangle{}
		}
		if frame == 49 {
			faces[0].Albedo = matrix.Vec3Half().Scale(.5)
		}
		if frame == 50 {
			faces[0].Albedo = matrix.Vec3Half()
		}
		for _, candidate := range []*Motion{m, full} {
			changed, err := candidate.SetGeometry(faces)
			if err != nil || changed != (frame != 51) {
				t.Fatalf("frame %d: changed=%t, %v", frame, changed, err)
			}
			if frame > 48 && candidate.Repaired() != 0 {
				t.Fatal("material/no-op retraced visibility")
			}
		}
		if !slices.Equal(m.s.donors, full.s.donors) || !slices.Equal(m.sky, full.sky) || !slices.Equal(m.s.edges, full.s.edges) {
			t.Fatalf("frame %d visibility mismatch, donors %v sky %v edges %v", frame, slices.Equal(m.s.donors, full.s.donors), slices.Equal(m.sky, full.sky), slices.Equal(m.s.edges, full.s.edges))
		}
		for range 2 {
			m.s.Update(l, 3)
			full.s.Update(l, 3)
			if !slices.Equal(m.s.Filtered(), full.s.Filtered()) {
				t.Fatalf("frame %d filtered mismatch", frame)
			}
		}
		if frame == 24 {
			// Divider spans both plates. The far side must not receive
			// bounced energy, even after temporal and spatial reconstruction.
			dark, lit := 0, 0
			for i, site := range m.s.Filtered()[:4*Stride(n)] {
				if m.s.origins[i][0] > x+deformation {
					if site != (Sample{}) {
						t.Fatalf("light leaked through inserted divider %+v", site)
					}
					dark++
				} else if site.Indirect[0] > 0 && site.Direct[0] > 0 {
					lit++
				}
			}
			if dark == 0 || lit == 0 {
				t.Fatal("missing divider controls")
			}
		}
		total += m.Repaired()
		slow += full.Repaired()
	}
	if !slices.Equal(m.s.donors, base) || m.Bytes() != bytes || total >= slow {
		t.Fatal("drift, growth, or no reuse")
	}
	t.Logf("repaired %d vs %d, retained %d vs %d bytes", total, slow, bytes, full.Bytes())
}

func TestMotionBroadEdit(t *testing.T) {
	faces := plates()
	const n, dirs = 6, 64
	m, err := NewMotion(faces, 0, n, dirs, false)
	if err != nil {
		t.Fatal(err)
	}
	initial := slices.Clone(m.s.donors)
	clear(faces)
	if _, err := m.SetGeometry(faces); err != nil {
		t.Fatal(err)
	}
	if m.Repaired() != 0 || len(m.s.edges) != 0 {
		t.Fatal("absent geometry retains links")
	}
	for k, v := range m.sky {
		if v != 0 || m.s.faces[k/Stride(n)] != (surface{}) {
			t.Fatal("inactive slot contributes energy")
		}
	}
	for i, v := range m.s.donors {
		if v != uint32(len(m.s.samples)) {
			t.Fatalf("inactive link %d", i)
		}
	}
	if _, err := m.SetGeometry(plates()); err != nil {
		t.Fatal(err)
	}
	if m.Repaired() != len(initial) || !slices.Equal(initial, m.s.donors) {
		t.Fatal("broad repair lost links")
	}
}

func TestMotionAtomic(t *testing.T) {
	src := plates()
	m, err := NewMotion(src, 2, 4, 9, false)
	if err != nil {
		t.Fatal(err)
	}
	original := slices.Clone(m.tris)
	for _, bad := range []int{0, 1, 2} {
		edit := slices.Clone(src)
		edit[2].P[0][2] = .8
		switch bad {
		case 0:
			edit = edit[:2]
		case 1:
			edit[0].P[1][0] += .2
		case 2:
			edit[3].Albedo = matrix.Vec3NaN()
		}
		if _, err := m.SetGeometry(edit); err == nil {
			t.Fatal("invalid edit accepted")
		}
		if !slices.Equal(original, m.tris) {
			t.Fatal("partial edit")
		}
	}
	src[2].P[0][2] = .9
	if !slices.Equal(original, m.tris) {
		t.Fatal("caller data retained")
	}
	if _, err := NewMotion(src, 0, 128, 4096, false); err == nil {
		t.Fatal("oversize accepted")
	}
}

func TestMotionEscape(t *testing.T) {
	// Catch a false sky connection when the nearest surface has its back
	// facing the receiver. Remove it afterward to verify half-ray recovery.
	faces := append(plates()[:1], Triangle{})
	m, err := NewMotion(faces, 1, 4, 16, false)
	if err != nil {
		t.Fatal(err)
	}
	n := Stride(4)
	for _, v := range m.sky[:n] {
		if v != 16 {
			t.Fatal("unexpected sky occluder")
		}
	}
	faces[1] = Triangle{P: [3]matrix.Vec3{{-100, -100, 1}, {100, -100, 1}, {0, 100, 1}}}
	if _, err := m.SetGeometry(faces); err != nil {
		t.Fatal(err)
	}
	for _, v := range m.sky[:n] {
		if v != 0 {
			t.Fatal("sky leaked through backface")
		}
	}
	faces[1] = Triangle{}
	if _, err := m.SetGeometry(faces); err != nil {
		t.Fatal(err)
	}
	for _, v := range m.sky[:n] {
		if v != 16 {
			t.Fatal("sky failed to recover")
		}
	}
}

func TestMotionMixedReactivation(t *testing.T) {
	type v = matrix.Vec3
	faces := append(plates(), Triangle{}, Triangle{})
	emission := make([]v, len(faces))
	l := Lighting{Points: []Light{{Position: v{-.3, 0, .2}, Power: v{.8, .4, .2}}}, Emission: emission, SunDirection: v{1, 0, .12}, Sun: v{.1, .2, .3}, Sky: v{.2, .2, .2}}
	const n, dirs = 4, 17
	live, err := NewDynamic(faces, 4, n, dirs, false)
	if err != nil {
		t.Fatal(err)
	}
	for frame := range 21 {
		wall := wall29(matrix.Float(frame%9)*.17-.67, .09)
		copy(faces[4:], wall[:])
		if frame%3 == 1 {
			clear(faces[4:])
		}
		// Keep the emitter switched on while absent. A stale contribution
		// would be visible on the next frame even after the geometry vanishes.
		emission[4] = v{.1, 2, .1}
		l.Points[0].Position[1] = matrix.Float(frame%7) * .1
		faces[0].Albedo[2] = matrix.Float(frame%7) * .13
		fresh, err := NewDynamic(faces, 4, n, dirs, true)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 3 {
			_, dirty, err := live.Update(faces, l, 3)
			if err != nil || dirty != (i < 2) {
				t.Fatalf("mixed edit frame %d step %d, dirty %v err %v", frame, i, dirty, err)
			}
			if i < 2 && live.motion.s.filterValid {
				t.Fatal("spatial history survived a new sample batch")
			}
			if _, _, err := fresh.Update(faces, l, 3); err != nil {
				t.Fatal(err)
			}
			got := live.Filtered()
			if !slices.Equal(got, fresh.Filtered()) || !slices.Equal(live.motion.s.donors, fresh.motion.s.donors) || !slices.Equal(live.motion.sky, fresh.motion.sky) {
				t.Fatalf("mixed edit diverged on frame %d, sample batch %d", frame, i)
			}
			if frame%3 == 1 {
				for _, site := range got[4*Stride(n):] {
					if site != (Sample{}) {
						t.Fatal("absent emitter retained lighting")
					}
				}
			}
		}
	}
}

// A sparse reservation crosses the path cache limit without requiring
// millions of active rays. Inserting one face must retrace even the fixed row.
func TestMotionFallback(t *testing.T) {
	const dirs = 4096
	faces := make([]Triangle, (1<<21)/(Stride(1)*dirs)+1)
	faces[0] = plates()[0]
	m, err := NewMotion(faces, 1, 1, dirs, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.paths) != 0 || len(m.filterOpen) != 0 {
		t.Fatal("oversized repair cache allocated")
	}
	faces[1] = wall29(0, 0)[0]
	if changed, err := m.SetGeometry(faces); err != nil || !changed || m.Repaired() != 2*Stride(1)*dirs {
		t.Fatalf("fallback changed=%t traced=%d err=%v", changed, m.Repaired(), err)
	}
}
