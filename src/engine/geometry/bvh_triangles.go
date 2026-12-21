package geometry

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// triangleMesh is immutable. Clones and transformed instances share all
// triangle and acceleration storage. Mutable *DetailedTriangle entries
// stay in the ordinary refittable world tree.
type triangleMesh struct {
	tree   *tinybvh.BVH
	points []matrix.Vec3
	box    AABB
}

func triangleValues(entries []HitObject) []matrix.Vec3 {
	points := make([]matrix.Vec3, 0, 3*len(entries))
	for _, item := range entries {
		tri, ok := item.(DetailedTriangle)
		if !ok {
			return nil
		}
		points = append(points, tri.Points[:]...)
	}
	return points
}

func meshBVH(points []matrix.Vec3, transform *matrix.Transform, data any) *BVH {
	if len(points) == 0 {
		return nil
	}
	tree, err := tinybvh.New(points, nil, tinybvh.Options{Layout: tinybvh.Wide8})
	if err != nil {
		return nil
	}
	box, _ := tree.Bounds()
	mesh := &triangleMesh{tree: tree, points: points, box: AABBFromMinMax(box.Min, box.Max)}
	return newLeaf(mesh, transform, data)
}

func (m *triangleMesh) Bounds() AABB { return m.box }

func (m *triangleMesh) RayIntersectTest(ray Ray, length matrix.Float, transform *matrix.Transform) (matrix.Vec3, bool) {
	// DetailedTriangle is front-facing. Inverse-transform the direction
	// without renormalizing so t remains in the original ray's units.
	scale := ray.Direction.Length()
	if !(scale > 0) {
		return matrix.Vec3{}, false
	}
	q := tinybvh.Ray{Origin: ray.Origin, Direction: ray.Direction, Limit: InclusiveRayLimit(length / scale)}
	mirrored := false
	if transform != nil {
		world := transform.WorldMatrix()
		det := world.Mat3().Determinant()
		if det == 0 {
			// A flattened placement can still contain nondegenerate faces.
			var result matrix.Vec3
			found := false
			for i := 0; i < len(m.points); i += 3 {
				a, b, c := world.TransformPoint(m.points[i]), world.TransformPoint(m.points[i+1]), world.TransformPoint(m.points[i+2])
				if p, ok := ray.TriangleHit(length, a, b, c); ok {
					if distance := ray.Origin.Distance(p); distance <= length {
						result, length, found = p, distance, true
					}
				}
			}
			return result, found
		}
		mirrored = det < 0
		inv := transform.InverseWorldMatrix()
		q.Origin = inv.TransformPoint(ray.Origin)
		q.Direction = matrix.Mat4MultiplyVec4(inv, ray.Direction.AsVec4WithW(0)).AsVec3()
	}
	h, ok := m.tree.IntersectFront(q, mirrored)
	if !ok {
		return matrix.Vec3{}, false
	}
	return ray.Point(h.T), true
}

// NewIndexedTriangleArchive builds the legacy one-triangle-per-leaf
// representation directly from indexed geometry. No inputs are retained.
func NewIndexedTriangleArchive(points []matrix.Vec3, indices []uint32) *TriangleBVH {
	if len(indices) == 0 {
		return nil
	}
	tree, err := tinybvh.New(points, indices, tinybvh.Options{LeafSize: 1})
	if err != nil {
		return nil
	}
	return archiveTriangles(tree, points, indices)
}

func archiveTriangles(tree *tinybvh.BVH, points []matrix.Vec3, indices []uint32) *TriangleBVH {
	// The legacy archive always has one leaf per triangle. Allocate it in
	// one block even though the serialized representation uses pointers.
	nodes := make([]TriangleBVH, 2*tree.ReferenceCount()-1)
	next := func() *TriangleBVH {
		n := &nodes[0]
		nodes = nodes[1:]
		return n
	}
	return expandTree(tree, tree.NodeAt(0), func(id uint32) *TriangleBVH {
		var p [3]matrix.Vec3
		for i := range p {
			at := 3*id + uint32(i)
			if indices != nil {
				at = indices[at]
			}
			p[i] = points[at]
		}
		n := next()
		n.Triangle = DetailedTriangleFromPoints(p)
		n.Bounds = n.Triangle.Bounds()
		n.HasTriangle = true
		return n
	}, func(left, right *TriangleBVH) *TriangleBVH {
		n := next()
		n.Left, n.Right = left, right
		n.Bounds = AABBUnion(left.Bounds, right.Bounds)
		return n
	})
}

// expandTree restores one object per leaf for APIs that require child
// pointers. SAH can keep coincident centroids in a multi-reference leaf
// even with LeafSize 1, so split those ranges without rebuilding the tree.
func expandTree[T any](tree *tinybvh.BVH, node tinybvh.Node, leaf func(uint32) *T, pair func(*T, *T) *T) *T {
	if node.Count == 1 {
		return leaf(tree.PrimitiveAt(node.LeftFirst))
	}
	var a, b tinybvh.Node
	if node.Count == 0 {
		a, b = tree.NodeAt(node.LeftFirst), tree.NodeAt(node.LeftFirst+1)
	} else {
		a, b = node, node
		a.Count /= 2
		b.LeftFirst += a.Count
		b.Count -= a.Count
	}
	return pair(expandTree(tree, a, leaf, pair), expandTree(tree, b, leaf, pair))
}
