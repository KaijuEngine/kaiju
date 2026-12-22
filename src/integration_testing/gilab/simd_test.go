package gilab

import "testing"

type testSegment struct {
	p, d  vec
	limit scalar
}

func testSegments(w *world, n int) []testSegment {
	r := rng(314159)
	v := make([]testSegment, n)
	for i := range v {
		f := &w.faces[i%len(w.faces)]
		p := f.offset(f.center(f.base + int(r.next()*scalar(f.cols*f.rows))))
		d := hemisphere(*f, r.next(), r.next())
		limit := scalar(100)
		if i%2 == 0 {
			limit = .99999
			d = w.light.sample(r.next(), r.next()).Subtract(p)
		}
		v[i] = testSegment{p, d, limit}
	}
	return v
}

func TestSIMDMask(t *testing.T) {
	if !packedSlabs {
		t.Skip("packed slab tests unavailable")
	}
	// One positive lane at a time, including the high bit of the last
	// packet. The near plane coincides with the end of the segment.
	p, inv := vec{}, vec{1, 1, 1}
	for i := range 64 {
		var packets [16]slab4
		for lane := range 64 {
			for axis := range 3 {
				q := &packets[lane/4]
				q.lo[axis][lane%4] = 2
				q.hi[axis][lane%4] = 3
				if lane == i {
					q.lo[axis][lane%4] = 1
				}
			}
		}
		if mask := intersectPackets(&packets[0], len(packets), &p, &inv, 1); mask != uint64(1)<<i {
			t.Fatalf("lane %d, got mask %#x", i, mask)
		}
	}
}

func TestSIMDTrace(t *testing.T) {
	for _, o := range []settings{{size: .2}, {size: .2, scene: 1}, {size: .2, scene: 5}, {size: .2, scene: 6, closed: true}, {size: .2, scene: 1, columns: 16}} {
		w := fixture(o)
		a, b := buildBVH(w), buildBVH(w)
		if b.enableSIMD() != packedSlabs {
			t.Fatal("inconsistent SIMD dispatch")
		}
		for i, r := range testSegments(w, 16384) {
			if i%3 == 0 {
				r.d[i%2] = 0
			}
			if i%5 == 0 {
				r.d[2] = 0
			}
			if i%7 == 0 {
				r.p = vec{4, 2, 2}
				r.d = vec{1, 0, 0}
				r.limit = 4
			}
			want := a.trace(w.faces, r.p, r.d, r.limit)
			got := b.trace(w.faces, r.p, r.d, r.limit)
			if got != want {
				t.Fatalf("case %+v ray %d %+v: got %+v want %+v", o, i, r, got, want)
			}
		}
	}
}

func BenchmarkSIMDTrace(b *testing.B) {
	for _, tc := range []struct {
		name string
		o    settings
	}{
		{"Rooms", settings{size: .2}}, {"Cornell", settings{scene: 1, size: .2}}, {"Columns", settings{scene: 1, size: .2, columns: 16}},
	} {
		w := fixture(tc.o)
		segments := testSegments(w, 4096)
		for _, mode := range []string{"Scalar", "Packed"} {
			tree := buildBVH(w)
			if mode == "Packed" && !tree.enableSIMD() {
				continue
			}
			b.Run(tc.name+"/"+mode, func(b *testing.B) {
				b.ReportAllocs()
				i := 0
				for b.Loop() {
					r := segments[i&4095]
					tree.trace(w.faces, r.p, r.d, r.limit)
					i++
				}
			})
		}
	}
}
