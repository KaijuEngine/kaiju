// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"slices"
	"testing"
)

func TestRemapSharedTopology(t *testing.T) {
	indices := []uint32{0, 1, 2, 2, 1, 3, 3, 1, 4, 4, 1, 5, 5, 1, 6, 6, 1, 0}
	original := slices.Clone(indices)
	// The fan center (1) needs four variants. The last two triangles
	// revisit two earlier combinations, and vertex 7 is never referenced.
	a := []uint32{100, 100, 10, 10, 100, 100}
	b := []uint32{20, 5, 20, 5, 5, 20}
	want := []uint32{0, 1, 2, 8, 9, 3, 10, 11, 4, 12, 13, 5, 14, 9, 6, 15, 1, 0}
	sources := []uint32{0, 1, 2, 3, 4, 5, 6, 7, 2, 1, 3, 1, 4, 1, 5, 6}
	for _, rows := range [][][]uint32{{a, b}, {b, a}, {b, b, a}} {
		got, err := Remap(indices, 8, rows)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.Indices, want) || !slices.Equal(got.Sources, sources) {
			t.Fatalf("unexpected remap %+v", got)
		}
		for i, idx := range got.Indices {
			if got.Sources[idx] != original[i] {
				t.Fatalf("corner %d changed source", i)
			}
		}
	}
	if !slices.Equal(indices, original) {
		t.Fatal("changed input topology")
	}
}

func TestRemapNoSeams(t *testing.T) {
	indices := []uint32{3, 0, 4, 0, 2, 4}
	got, err := Remap(indices, 6, [][]uint32{{0, 0}, {17, 17}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Indices, indices) || !slices.Equal(got.Sources, []uint32{0, 1, 2, 3, 4, 5}) {
		t.Fatalf("expected identity remap, got %+v", got)
	}
	got.Indices[0] = 0
	if indices[0] != 3 {
		t.Fatal("result aliases input")
	}
}

func TestRemapLimits(t *testing.T) {
	const faces = 65536
	indices := make([]uint32, 3*faces)
	labels := make([]uint32, faces)
	for i := range indices {
		indices[i] = uint32(i % 3)
		labels[i/3] = uint32(i / 3)
	}
	got, err := Remap(indices, 3, [][]uint32{labels})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sources) != len(indices) || len(got.Indices) != len(indices) {
		t.Fatal("expected one copy per corner")
	}
	for i, v := range got.Indices {
		if v != uint32(i) || got.Sources[v] != indices[i] {
			t.Fatalf("wrong split at corner %d", i)
		}
	}
	if _, err := Remap(indices[:3], 3*faces, [][]uint32{labels[:1]}); err != nil {
		t.Fatal(err)
	}
	if _, err := Remap(indices, 4, [][]uint32{labels}); err == nil {
		t.Fatal("allowed output over vertex budget")
	}
	if _, err := Remap(indices, 3, [][]uint32{labels, labels}); err == nil {
		t.Fatal("allowed total placed faces over budget")
	}
}

func TestRemapInvalidInputs(t *testing.T) {
	tri := []uint32{0, 1, 2}
	rows := [][]uint32{{0}}
	for _, tc := range []struct {
		indices []uint32
		count   int
		rows    [][]uint32
	}{
		{nil, 3, [][]uint32{nil}},
		{tri[:2], 3, rows},
		{tri, 0, rows},
		{tri, -1, rows},
		{tri, 3*65536 + 1, rows},
		{tri, 2, rows},
		{[]uint32{0, 1, ^uint32(0)}, 3, rows},
		{tri, 3, nil},
		{tri, 3, [][]uint32{{0}, nil}},
		{tri, 3, [][]uint32{{0, 1}}},
	} {
		if got, err := Remap(tc.indices, tc.count, tc.rows); err == nil || got.Sources != nil || got.Indices != nil {
			t.Fatalf("invalid request %+v yielded %+v, %v", tc, got, err)
		}
	}
}
