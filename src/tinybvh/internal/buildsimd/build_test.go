package buildsimd

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func fragments(n int) []Fragment {
	rng := rand.New(rand.NewPCG(1, 2))
	boxes := make([]Fragment, n)
	for i := range boxes {
		b := &boxes[i]
		for k := range 3 {
			v := matrix.Float(rng.Float32()*40 - 20)
			b.Min[k] = v
			b.Max[k] = v + matrix.Float(rng.Float32())
		}
		b.ID = uint32(i)
		b.Spare = rng.Uint32()
	}
	return boxes
}

func TestUnion(t *testing.T) {
	nan := math.Float32frombits(0x7fc03377)
	a := [8]float32{-1, -2, -3, nan, 7, 6, 5, 12}
	b := [8]float32{-5, 1, -7, 13, 2, 9, 4, nan}
	out := [8]float32{3: nan, 7: nan}
	for _, dst := range []*[8]float32{&out, &a, &b} {
		want := *dst
		unionGo(&want, &a, &b)
		Union(dst, &a, &b)
		for i := range dst {
			if math.Float32bits(dst[i]) != math.Float32bits(want[i]) {
				t.Fatalf("lane %d: %v, want %v", i, *dst, want)
			}
		}
	}
}

func TestUnion64(t *testing.T) {
	nan := math.Float64frombits(0x7ff8007788889999)
	a := [8]float64{-1, -2, -3, nan, 7, 6, 5, 12}
	b := [8]float64{-5, 1, -7, 13, 2, 9, 4, nan}
	out := [8]float64{3: nan, 7: nan}
	for _, dst := range []*[8]float64{&out, &a, &b} {
		want := *dst
		union64Go(&want, &a, &b)
		Union64(dst, &a, &b)
		for i := range dst {
			if math.Float64bits(dst[i]) != math.Float64bits(want[i]) {
				t.Fatalf("lane %d: %v, want %v", i, *dst, want)
			}
		}
	}
}

func TestBuildKernels(t *testing.T) {
	// Include every vector loop and tail, non-zero starting offsets,
	// and canaries after the final three-word store.
	input := fragments(131)
	for n := 0; n <= 128; n++ {
		src := input[1 : n+1]
		var expected Fragment
		if n != 0 {
			reduceGo(src, &expected)
			expected.ID, expected.Spare = 0, 0
		}
		if got := Bounds(src); got != expected {
			t.Fatalf("Bounds n=%d: %v want %v", n, got, expected)
		}
		for _, bins := range []int{1, 8, 31, 64} {
			base, scale := matrix.Vec3{-10, -9, -8}, matrix.Vec3{matrix.Float(bins) * 0.05, 0, matrix.Float(bins) * 0.08}
			got, want := make([][3]uint32, n+2), make([][3]uint32, n+2)
			got[0], got[n+1] = [3]uint32{1, 2, 3}, [3]uint32{4, 5, 6}
			copy(want, got)
			Classify(src, base, scale, bins, got[1:n+1])
			classifyGo(src, &base, &scale, matrix.Float(bins-1), want[1:n+1])
			if !slices.Equal(got, want) {
				t.Fatalf("Classify n=%d bins=%d: %v want %v", n, bins, got, want)
			}
			var hist, ref [3][64]Fragment
			Histogram(nil, base, scale, bins, nil, &ref)
			accumulateGo(src, want[1:n+1], &ref)
			Histogram(src, base, scale, bins, got[1:n+1], &hist)
			if hist != ref {
				t.Fatalf("Histogram n=%d bins=%d", n, bins)
			}
			for axis := range 3 {
				sorted, expected := slices.Clone(input), slices.Clone(input)
				work, workRef := slices.Clone(input), slices.Clone(input)
				split := uint32(bins / 2)
				m := Partition(sorted[1:n+1], got[1:n+1], axis, split, work[1:n+1])
				p := partitionGo(expected[1:n+1], want[1:n+1], axis, split, workRef[1:n+1])
				copy(expected[1+p:n+1], workRef[1+p:n+1])
				if m != p || !slices.Equal(sorted, expected) || !slices.Equal(work, workRef) {
					t.Fatalf("Partition n=%d bins=%d axis=%d: left %d, want %d", n, bins, axis, m, p)
				}
			}
		}
	}
}

func TestBoundaryBins(t *testing.T) {
	src := []Fragment{
		{Min: matrix.Vec3{-matrix.FloatMax, -matrix.FloatMax, matrix.FloatMax}, Max: matrix.Vec3{matrix.FloatMax, -matrix.FloatMax, matrix.FloatMax}},
		{Min: matrix.Vec3{1, 0.49999997, 0.5}, Max: matrix.Vec3{1, 0.49999997, 0.5}},
	}
	ids := make([][3]uint32, 2)
	Classify(src, matrix.Vec3{}, matrix.Vec3{8, 8, 8}, 8, ids)
	if ids[0] != [3]uint32{0, 0, 7} || ids[1] != [3]uint32{7, 3, 4} {
		t.Fatal(ids)
	}
	// Check that the partition cut is unsigned.
	ids[0][0] = ^uint32(0)
	if left := Partition(src, ids, 0, 0x80000000, make([]Fragment, 2)); left != 1 || src[0].Min[0] != 1 {
		t.Fatalf("unsigned partition left=%d", left)
	}
}

func BenchmarkBuildKernels(b *testing.B) {
	const n = 4096
	src := fragments(n)
	ids := make([][3]uint32, n)
	scratch := make([]Fragment, n)
	base, scale := matrix.Vec3{-20, -20, -20}, matrix.Vec3{0.2, 0.2, 0.2}
	Classify(src, base, scale, 8, ids)
	for _, variant := range []string{"Go", "Native"} {
		native := variant == "Native"
		b.Run("Bounds/"+variant, func(b *testing.B) {
			var out Fragment
			for b.Loop() {
				if native {
					out = Bounds(src)
				} else {
					reduceGo(src, &out)
				}
			}
		})
		b.Run("Classify/"+variant, func(b *testing.B) {
			for b.Loop() {
				if native {
					Classify(src, base, scale, 8, ids)
				} else {
					classifyGo(src, &base, &scale, 7, ids)
				}
			}
		})
		b.Run("Accumulate/"+variant, func(b *testing.B) {
			var bins [3][64]Fragment
			for b.Loop() {
				clear(bins[:])
				if native {
					accumulate(src, ids, &bins)
				} else {
					accumulateGo(src, ids, &bins)
				}
			}
		})
		b.Run("Partition/"+variant, func(b *testing.B) {
			for b.Loop() {
				if native {
					Partition(src, ids, 0, 3, scratch)
				} else {
					left := partitionGo(src, ids, 0, 3, scratch)
					copy(src[left:], scratch[left:])
				}
			}
		})
		b.Run("Union/"+variant, func(b *testing.B) {
			var out, left, right [8]float32
			for b.Loop() {
				if native {
					Union(&out, &left, &right)
				} else {
					unionGo(&out, &left, &right)
				}
			}
		})
		b.Run("Union64/"+variant, func(b *testing.B) {
			var out, left, right [8]float64
			for b.Loop() {
				if native {
					Union64(&out, &left, &right)
				} else {
					union64Go(&out, &left, &right)
				}
			}
		})
	}
}
