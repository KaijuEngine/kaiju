/******************************************************************************/
/* bvh.go                                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package geometry

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/tinybvh"
)

type HitObject interface {
	Bounds() AABB
	RayIntersectTest(ray Ray, length matrix.Float, transform *matrix.Transform) (matrix.Vec3, bool)
}

type BVH struct {
	bounds AABB
	Left   *BVH
	Right  *BVH
	Parent *BVH
	Item   BVHItem
}

type BVHItem struct {
	Transform *matrix.Transform
	HitCheck  HitObject
	Data      any
}

type TriangleBVH struct {
	Bounds      AABB
	Left        *TriangleBVH
	Right       *TriangleBVH
	Triangle    DetailedTriangle
	HasTriangle bool
}

func (item BVHItem) IsValid() bool { return item.HitCheck != nil }

func (item BVHItem) Bounds() AABB {
	if item.HitCheck == nil {
		return AABB{}
	}
	bounds := item.HitCheck.Bounds()
	if item.Transform == nil {
		return bounds
	}
	if _, ok := item.HitCheck.(*BVH); ok {
		return bounds
	}
	return bounds.Transform(item.Transform.WorldMatrix())
}

func (item BVHItem) RayIntersect(ray Ray, length matrix.Float, transform *matrix.Transform) (matrix.Vec3, bool) {
	defer tracing.NewRegion("BVHItem.RayIntersect").End()
	return item.HitCheck.RayIntersectTest(ray, length, item.Transform)
}

// NewBVH snapshots homogeneous DetailedTriangle values into a shared local
// mesh. Other objects retain individually refittable world-space leaves.
func NewBVH(entries []HitObject, transform *matrix.Transform, data any) *BVH {
	defer tracing.NewRegion("collision.NewBVH").End()
	if len(entries) == 0 {
		return nil
	}
	if len(entries) == 1 {
		return newLeaf(entries[0], transform, data)
	}
	if _, ok := entries[0].(DetailedTriangle); ok {
		if mesh := triangleValues(entries); mesh != nil {
			return meshBVH(mesh, transform, data)
		}
	}
	// Keep stable handles for incremental insert/remove/refit, but let
	// TinyBVH choose the initial topology instead of recursively sorting.
	leaves := make([]*BVH, len(entries))
	for i, entry := range entries {
		leaves[i] = newLeaf(entry, transform, data)
	}
	return buildHierarchy(leaves, nil)
}

// BuildBVHFromLeaves assembles distinct, detached leaf handles without
// incremental insertion. Leaves must have current bounds. Invalid bounds
// or a non-leaf return nil without modifying any parent links.
func BuildBVHFromLeaves(leaves []*BVH) *BVH {
	seen := make(map[*BVH]struct{}, len(leaves))
	for _, leaf := range leaves {
		if leaf == nil || leaf.Parent != nil || !leaf.IsLeaf() {
			return nil
		}
		if _, duplicate := seen[leaf]; duplicate {
			return nil
		}
		seen[leaf] = struct{}{}
	}
	return buildHierarchy(leaves, nil)
}

// Rebuild refreshes the root's leaf bounds and chooses a new topology with
// TinyBVH. Use it after bulk edits or ordered insertions. Leaf handles remain
// valid for removal and RefitUpwards. Refit referenced subtrees first, just
// as for Refit. Do not rebuild a subtree linked into another tree.
func (b *BVH) Rebuild() *BVH {
	if b == nil || b.Parent != nil {
		return b
	}
	if b.IsLeaf() {
		b.refitNode()
		return b
	}
	// Walk in postorder using the existing parent links. A long chain of
	// incremental insertions should not require an equally deep call stack.
	var leaves, branches []*BVH
	for n, previous := b, (*BVH)(nil); n != nil; {
		switch {
		case n.IsLeaf():
			n.refitNode()
			leaves = append(leaves, n)
		case previous == n.Parent:
			previous, n = n, n.Left
			continue
		case previous == n.Left:
			previous, n = n, n.Right
			continue
		default:
			n.refitNode()
			branches = append(branches, n)
		}
		previous, n = n, n.Parent
	}
	if root := buildHierarchy(leaves, branches); root != nil {
		return root
	}
	// Invalid input bounds must not discard existing Stage membership.
	return b
}

func buildHierarchy(leaves, branches []*BVH) *BVH {
	if len(leaves) == 0 {
		return nil
	}
	boxes := make([]tinybvh.Bounds, len(leaves))
	for i, leaf := range leaves {
		boxes[i] = tinybvh.Bounds{Min: leaf.bounds.Min(), Max: leaf.bounds.Max()}
	}
	tree, err := tinybvh.NewAABB(boxes, tinybvh.Options{LeafSize: 1})
	if err != nil {
		return nil
	}
	return expandTree(tree, tree.NodeAt(0), func(id uint32) *BVH {
		return leaves[id]
	}, func(left, right *BVH) *BVH {
		var p *BVH
		if len(branches) > 0 {
			p, branches = branches[0], branches[1:]
		} else {
			p = new(BVH)
		}
		*p = BVH{Left: left, Right: right, bounds: AABBUnion(left.bounds, right.bounds)}
		left.Parent, right.Parent = p, p
		return p
	})
}

func newLeaf(hit HitObject, transform *matrix.Transform, data any) *BVH {
	item := BVHItem{transform, hit, data}
	return &BVH{Item: item, bounds: item.Bounds()}
}

func CloneBVH(bvh *BVH) *BVH {
	if bvh == nil {
		return nil
	}
	newItem := bvh.Item
	if sub, ok := bvh.Item.Data.(*BVH); ok {
		newItem.Data = CloneBVH(sub)
		if bvh.Item.HitCheck == sub {
			newItem.HitCheck = newItem.Data.(*BVH)
		}
	}
	clone := &BVH{
		bounds: bvh.bounds,
		Item:   newItem,
	}
	if bvh.Left != nil {
		clone.Left = CloneBVH(bvh.Left)
		if clone.Left != nil {
			clone.Left.Parent = clone
		}
	}
	if bvh.Right != nil {
		clone.Right = CloneBVH(bvh.Right)
		if clone.Right != nil {
			clone.Right.Parent = clone
		}
	}
	return clone
}

func NewTriangleBVH(bvh *BVH) *TriangleBVH {
	defer tracing.NewRegion("collision.NewTriangleBVH").End()
	if bvh == nil {
		return nil
	}
	if mesh, ok := bvh.Item.HitCheck.(*triangleMesh); ok {
		return archiveTriangles(mesh.tree, mesh.points, nil)
	}
	out := &TriangleBVH{
		Bounds: bvh.bounds,
	}
	if bvh.IsLeaf() && bvh.Item.IsValid() {
		if tri, ok := bvh.Item.HitCheck.(DetailedTriangle); ok {
			out.Triangle = tri
			out.HasTriangle = true
		}
		return out
	}
	out.Left = NewTriangleBVH(bvh.Left)
	out.Right = NewTriangleBVH(bvh.Right)
	return out
}

// ToBVH upgrades an archived hierarchy at the query boundary. The on-disk
// shape remains readable even when TinyBVH's internal layout changes.
func (b *TriangleBVH) ToBVH(transform *matrix.Transform, data any) *BVH {
	points := make([]matrix.Vec3, 0, 3*b.triangleCount())
	return meshBVH(b.appendPoints(points), transform, data)
}

func (b *TriangleBVH) triangleCount() int {
	if b == nil {
		return 0
	}
	if b.HasTriangle {
		return 1
	}
	return b.Left.triangleCount() + b.Right.triangleCount()
}

func (b *TriangleBVH) appendPoints(dst []matrix.Vec3) []matrix.Vec3 {
	if b == nil {
		return dst
	}
	if b.HasTriangle {
		return append(dst, b.Triangle.Points[:]...)
	}
	return b.Right.appendPoints(b.Left.appendPoints(dst))
}

func (b *BVH) RayIntersectTest(ray Ray, length matrix.Float, transform *matrix.Transform) (matrix.Vec3, bool) {
	defer tracing.NewRegion("BVH.RayIntersectTest").End()
	_, pt, ok := b.RayIntersect(ray, length)
	return pt, ok
}

func (b *BVH) RayIntersect(ray Ray, length matrix.Float) (any, matrix.Vec3, bool) {
	defer tracing.NewRegion("BVH.RayIntersect").End()
	// HitObject lengths are distances. RayCandidates uses the original ray
	// parameter, which is also a distance for a unit direction.
	scale := ray.Direction.Length()
	var target any
	var point matrix.Vec3
	found := false
	if scale > 0 {
		b.RayCandidates(ray, length/scale, func(item BVHItem, limit matrix.Float) matrix.Float {
			if p, ok := item.RayIntersect(ray, length, item.Transform); ok {
				if d := ray.Origin.Distance(p); d <= length {
					length, target, point, found = d, item.Data, p, true
					return d / scale
				}
			}
			return limit
		})
	}
	return target, point, found
}

// RayCandidates visits leaves whose bounds intersect Origin+t*Direction,
// 0 <= t <= limit. For each sibling pair the nearer box is processed first.
// Return a smaller limit to prune later candidates after an exact hit.
// Subtrees added with AddSubBVH expose the original items, not the proxy.
// The tree must remain unchanged while the callback runs.
func (b *BVH) RayCandidates(ray Ray, limit matrix.Float, visit func(BVHItem, matrix.Float) matrix.Float) {
	if b == nil || visit == nil || !(limit >= 0) || ray.Direction == (matrix.Vec3{}) {
		return
	}
	if _, ok := b.bounds.rayEntry(ray, limit); ok {
		q := tinybvh.Ray{Origin: ray.Origin, Direction: ray.Direction, Limit: limit}
		b.visitCandidates(&q, visit)
	}
}

func (b *BVH) visitCandidates(q *tinybvh.Ray, visit func(BVHItem, matrix.Float) matrix.Float) {
	for b != nil {
		if b.IsLeaf() {
			if sub, ok := b.Item.Data.(*BVH); ok {
				if _, proxy := b.Item.HitCheck.(*BVH); proxy {
					b = sub
					continue
				}
			}
			if b.Item.IsValid() {
				if t := visit(b.Item, q.Limit); t < q.Limit {
					q.Limit = t
				}
			}
			return
		}
		a, c := b.Left, b.Right
		if a == nil || c == nil {
			b = a
			if b == nil {
				b = c
			}
			continue
		}
		left := tinybvh.Bounds{Min: a.bounds.Min(), Max: a.bounds.Max()}
		right := tinybvh.Bounds{Min: c.bounds.Min(), Max: c.bounds.Max()}
		ta, hitA, tc, hitC := q.BoundsPair(left, right)
		if hitA && hitC {
			if ta > tc {
				a, c, tc = c, a, ta
			}
			a.visitCandidates(q, visit)
			if tc > q.Limit {
				return
			}
			b = c
		} else if hitA {
			b = a
		} else if hitC {
			b = c
		} else {
			return
		}
	}
}

func (b *BVH) Bounds() AABB {
	return b.bounds
}

func (b *BVH) IsLeaf() bool {
	return b.Left == nil && b.Right == nil
}

func (b *BVH) Refit() {
	defer tracing.NewRegion("BVH.Refit").End()
	if b == nil {
		return
	}
	b.refitChildren()
}

func (b *BVH) refitChildren() {
	if b.IsLeaf() {
		b.bounds = b.Item.Bounds()
	} else {
		b.Left.refitChildren()
		b.Right.refitChildren()
		b.bounds = AABBUnion(b.Left.bounds, b.Right.bounds)
	}
}

func (b *BVH) RefitUpwards() {
	defer tracing.NewRegion("BVH.RefitUpwards").End()
	for current := b; current != nil; current = current.Parent {
		current.refitNode()
	}
}

func (b *BVH) refitNode() {
	if b.IsLeaf() {
		if b.Item.IsValid() {
			b.bounds = b.Item.Bounds()
		}
	} else {
		b.bounds = AABBUnion(b.Left.bounds, b.Right.bounds)
	}
}

func AddSubBVH(world **BVH, sub *BVH, transform *matrix.Transform) *BVH {
	defer tracing.NewRegion("collision.AddSubBVH").End()
	if sub == nil {
		return nil
	}
	sub.Refit()
	return InsertBVH(world, sub, transform, sub)
}

func InsertBVH(root **BVH, hitCheck HitObject, transform *matrix.Transform, data any) *BVH {
	defer tracing.NewRegion("collision.InsertBVH").End()
	if root == nil || hitCheck == nil {
		return nil
	}
	newNode := newLeaf(hitCheck, transform, data)
	if *root == nil {
		*root = newNode
		return newNode
	}
	sibling := findBestSibling(*root, newNode.bounds)
	oldParent := sibling.Parent
	newParent := &BVH{
		bounds: AABBUnion(sibling.bounds, newNode.bounds),
		Left:   sibling,
		Right:  newNode,
		Parent: oldParent,
	}
	sibling.Parent = newParent
	newNode.Parent = newParent
	if oldParent != nil {
		if oldParent.Left == sibling {
			oldParent.Left = newParent
		} else {
			oldParent.Right = newParent
		}
		current := oldParent
		for current != nil {
			current.bounds = AABBUnion(current.Left.bounds, current.Right.bounds)
			current = current.Parent
		}
	} else {
		*root = newParent
	}
	return newNode
}

func RemoveSubBVH(world **BVH, sub *BVH) {
	defer tracing.NewRegion("collision.RemoveSubBVH").End()
	if *world == nil {
		return
	}
	leaf := findLeafWithData(*world, sub)
	if leaf == nil {
		return
	}
	removeLeaf(world, leaf)
}

func RemoveBVHNode(root **BVH, node *BVH) {
	defer tracing.NewRegion("collision.RemoveBVHNode").End()
	if root == nil || *root == nil || node == nil {
		return
	}
	if node.Parent == nil && *root != node {
		return
	}
	removeLeaf(root, node)
}

func RemoveAllLeavesMatchingTransform(world **BVH, transform *matrix.Transform) {
	defer tracing.NewRegion("collision.RemoveAllLeavesMatchingTransform").End()
	if world == nil || *world == nil {
		return
	}
	for {
		leaf := findLeafWithTransform(*world, transform)
		if leaf == nil {
			break
		}
		removeLeaf(world, leaf)
	}
}

func findLeafWithTransform(b *BVH, target *matrix.Transform) *BVH {
	defer tracing.NewRegion("collision.findLeafWithTransform").End()
	if b == nil {
		return nil
	}
	if b.IsLeaf() {
		if b.Item.Transform == target {
			return b
		}
		return nil
	}
	if left := findLeafWithTransform(b.Left, target); left != nil {
		return left
	}
	return findLeafWithTransform(b.Right, target)
}

func findBestSibling(tree *BVH, newBounds AABB) *BVH {
	defer tracing.NewRegion("collision.findBestSibling").End()
	current := tree
	for !current.IsLeaf() {
		leftIncrease := AABBUnion(current.Left.bounds, newBounds).SurfaceArea() - current.Left.bounds.SurfaceArea()
		rightIncrease := AABBUnion(current.Right.bounds, newBounds).SurfaceArea() - current.Right.bounds.SurfaceArea()
		if leftIncrease < rightIncrease {
			current = current.Left
		} else {
			current = current.Right
		}
	}
	return current
}

func findLeafWithData(b *BVH, target HitObject) *BVH {
	defer tracing.NewRegion("collision.findLeafWithData").End()
	if b == nil {
		return nil
	}
	if b.IsLeaf() {
		if b.Item.HitCheck == target || b == target {
			return b
		}
		return nil
	}
	if left := findLeafWithData(b.Left, target); left != nil {
		return left
	}
	return findLeafWithData(b.Right, target)
}

func removeLeaf(root **BVH, leaf *BVH) {
	defer tracing.NewRegion("collision.removeLeaf").End()
	if leaf.Parent == nil {
		*root = nil
		leaf.Parent = nil
		return
	}
	parent := leaf.Parent
	var sibling *BVH
	if parent.Left == leaf {
		sibling = parent.Right
	} else {
		sibling = parent.Left
	}
	grandParent := parent.Parent
	sibling.Parent = grandParent
	if grandParent != nil {
		if grandParent.Left == parent {
			grandParent.Left = sibling
		} else {
			grandParent.Right = sibling
		}
		current := grandParent
		for current != nil {
			current.bounds = AABBUnion(current.Left.bounds, current.Right.bounds)
			current = current.Parent
		}
	} else {
		*root = sibling
	}
	leaf.Parent = nil
	parent.Left = nil
	parent.Right = nil
}
