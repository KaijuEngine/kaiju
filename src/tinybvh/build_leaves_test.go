package tinybvh

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestBuilderLeafEdits(t *testing.T) {
	for _, tc := range builderCases {
		t.Run(tc.name, func(t *testing.T) {
			v := buildFixture(321)
			b, err := New(v, nil, Options{Builder: tc.builder, Layout: Wide8})
			if err != nil {
				t.Fatal(err)
			}
			if b.MergeLeafs(0) == nil || b.SplitLeafs(-1) == nil {
				t.Fatal("nonpositive limit accepted")
			}
			old := slices.Clone(b.prim)
			if err := b.SplitLeafs(1); err != nil {
				t.Fatal(err)
			}
			for _, node := range b.nodes {
				if node.Count > 1 {
					t.Fatalf("leaf size %d", node.Count)
				}
			}
			checkBuiltTree(t, b)
			if err := b.MergeLeafs(6); err != nil {
				t.Fatal(err)
			}
			checkBuiltTree(t, b)
			if !slices.Equal(old, b.prim) {
				t.Fatal("changed reference order")
			}
			for _, node := range b.nodes {
				if node.Count > 6 {
					t.Fatal("merge exceeded leaf budget")
				}
			}
			data, err := b.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Decode(data, nil); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < len(v); i += 9 {
				p := v[i].Add(v[i+1]).Add(v[i+2]).Scale(1.0 / 3)
				if _, ok := b.Intersect(Ray{Origin: matrix.Vec3{p[0], p[1], 20}, Direction: matrix.Vec3{0, 0, -1}, Limit: 25}); !ok {
					t.Fatalf("lost hit %v", p)
				}
			}
		})
	}
	boxes := make([]Bounds, 37)
	for i := range boxes {
		boxes[i].Max = matrix.Vec3{1, 1, 1}
	}
	b, err := NewAABB(boxes, Options{LeafSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.MergeLeafs(37); err != nil || len(b.nodes) != 1 {
		t.Fatalf("expected full merge: %d nodes, %v", len(b.nodes), err)
	}
	if err := b.SplitLeafs(6); err != nil || len(b.nodes) != 13 {
		t.Fatalf("expected 7 leaf groups: %d nodes, %v", len(b.nodes), err)
	}
}
