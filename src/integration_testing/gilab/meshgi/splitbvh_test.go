package meshgi

import (
	"math"
	"testing"

	"kaijuengine.com/tinybvh"
)

// splitBVH compiles a world-space snapshot for splitbvh.glsl. Expanding
// instances trades storage for a single coherent tree. Any geometry edit
// requires a new snapshot. The CPU solver retains its own TLAS and BLASes.
func splitBVH(w *Scene) []uint32 {
	verts := make([]vec, 0, 3*w.Triangles)
	for i := range w.Instances {
		for j := range w.tree.InstanceAt(uint32(i)).BLAS.PrimitiveCount() {
			a, b, c := w.Triangle(i, j)
			verts = append(verts, a, b, c)
		}
	}
	tree, err := tinybvh.New(verts, nil, tinybvh.Options{Bins: 16})
	if err != nil {
		panic(err)
	}
	out := make([]uint32, 0, tree.NodeCount()*8+9*tree.ReferenceCount())
	put := func(v vec) {
		for _, x := range v {
			out = append(out, math.Float32bits(float32(x)))
		}
	}
	// Depth first. The escape word counts the entire subtree including
	// the node itself. The shader can skip it without a per-lane stack.
	var emit func(uint32)
	emit = func(id uint32) {
		n := tree.NodeAt(id)
		// Keep slabs conservative at grazing incidence, including rays
		// parallel to and exactly on a box face. Triangle tests remain exact.
		for k := range 3 {
			pad := scalar(1e-6) * max(1, n.Max[k], -n.Min[k])
			n.Min[k] -= pad
			n.Max[k] += pad
		}
		start := len(out)
		put(n.Min)
		out = append(out, 0)
		put(n.Max)
		out = append(out, n.Count)
		if n.Count == 0 {
			emit(n.LeftFirst)
			emit(n.LeftFirst + 1)
		} else {
			for i := range n.Count {
				p := 3 * tree.PrimitiveAt(n.LeftFirst+i)
				put(verts[p])
				put(verts[p+1].Subtract(verts[p]))
				put(verts[p+2].Subtract(verts[p]))
			}
		}
		out[start+3] = uint32(len(out) - start)
	}
	emit(0)
	return out
}

func TestSplitBVHLayout(t *testing.T) {
	w, _ := adversaryScene(t, false)
	words := splitBVH(w)
	var check func(int) int
	triangles := 0
	check = func(start int) int {
		end := start + 8
		count := int(words[start+7])
		if count == 0 {
			end = check(check(end))
		} else {
			end += count * 9
			triangles += count
		}
		if start+int(words[start+3]) != end {
			t.Fatalf("invalid escape at word %d", start)
		}
		return end
	}
	if check(0) != len(words) || triangles != w.Triangles {
		t.Fatalf("invalid tree size %d words for %d triangles", len(words), triangles)
	}
}
