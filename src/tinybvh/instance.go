package tinybvh

import (
	"errors"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh/internal/buildsimd"
)

// Instance places a shared bottom-level tree in world space. A zero mask
// matches all rays. Transform must be affine and invertible.
type Instance struct {
	BLAS      *BVH
	Transform matrix.Mat4
	Mask      uint64
}
type instanceData struct {
	Instance
	inverse matrix.Mat4
}

func prepareInstances(inst []Instance) ([]instanceData, []Bounds, error) {
	data := make([]instanceData, len(inst))
	bounds := make([]Bounds, len(inst))
	for i, v := range inst {
		var err error
		data[i], bounds[i], err = prepareInstance(v)
		if err != nil {
			return nil, nil, err
		}
	}
	return data, bounds, nil
}

func prepareInstance(v Instance) (instanceData, Bounds, error) {
	local, ok := v.BLAS.Bounds()
	if !ok || v.BLAS.kind == kindInstances {
		return instanceData{}, Bounds{}, errors.New("tinybvh: expected nonempty bottom-level tree")
	}
	m := v.Transform
	if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
		return instanceData{}, Bounds{}, errors.New("tinybvh: non-affine transform")
	}
	inv := m
	inv.Inverse()
	for _, x := range inv {
		if !(x >= -matrix.FloatMax && x <= matrix.FloatMax) {
			return instanceData{}, Bounds{}, errors.New("tinybvh: singular transform")
		}
	}
	var box Bounds
	for j := range 8 {
		p := local.Min
		for k := range 3 {
			if j&(1<<k) != 0 {
				p[k] = local.Max[k]
			}
		}
		q := m.TransformPoint(p)
		if j == 0 {
			box = Bounds{q, q}
		} else {
			box.Min = matrix.Vec3Min(box.Min, q)
			box.Max = matrix.Vec3Max(box.Max, q)
		}
	}
	if !box.valid() {
		return instanceData{}, Bounds{}, errors.New("tinybvh: invalid transformed bounds")
	}
	return instanceData{v, inv}, box, nil
}

// NewTLAS snapshots placements but shares the referenced trees. Update the
// placements after changing any BLAS bounds. Nested TLASes are unsupported.
func NewTLAS(inst []Instance, opts Options) (*BVH, error) {
	data, bounds, err := prepareInstances(inst)
	if err != nil {
		return nil, err
	}
	b := &BVH{kind: kindInstances, instances: data, boxes: bounds}
	if err := b.build(bounds, opts); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *BVH) InstanceAt(i uint32) Instance { return b.instances[i].Instance }

// UpdateInstances updates transforms, masks and BLAS references in input
// order. Rebuild with NewTLAS if the instance count changes.
func (b *BVH) UpdateInstances(inst []Instance) error {
	if b.kind != kindInstances || len(inst) != len(b.instances) || b.spatial {
		return errors.New("tinybvh: instance update requires a matching refittable TLAS")
	}
	data, bounds, err := prepareInstances(inst)
	if err != nil {
		return err
	}
	b.instances, b.boxes = data, bounds
	b.refitNodes()
	return nil
}

func (b *BVH) IsRefittable() bool { return !b.spatial }

// Refit updates triangle bounds after edits to borrowed positions or indices.
// A spatial split clips a reference to only part of its primitive, so these
// trees require rebuilding after geometry edits.
func (b *BVH) Refit() error {
	if b.kind != kindTriangles || b.spatial {
		return errors.New("tinybvh: triangle refit unavailable")
	}
	if err := b.checkGeometry(); err != nil {
		return err
	}
	b.refitNodes()
	return nil
}

// RefitBounds updates AABB or custom primitives in original input order.
func (b *BVH) RefitBounds(boxes []Bounds) error {
	if (b.kind != kindBoxes && b.kind != kindCustom) || len(boxes) != len(b.boxes) || b.spatial {
		return errors.New("tinybvh: incompatible bounds update")
	}
	for _, v := range boxes {
		if !v.valid() {
			return errors.New("tinybvh: invalid bounds")
		}
	}
	copy(b.boxes, boxes)
	b.refitNodes()
	return nil
}

// SIMD kernels treat the node as two vectors and preserve the fourth
// lane of each. On 32-bit targets float64 fields may lack alignment padding.
func mergeNodes(dst, left, right *Node) {
	if matrix.FloatBits == 32 {
		buildsimd.Union((*[8]float32)(unsafe.Pointer(dst)), (*[8]float32)(unsafe.Pointer(left)), (*[8]float32)(unsafe.Pointer(right)))
	} else if unsafe.Sizeof(Node{}) == 64 {
		buildsimd.Union64((*[8]float64)(unsafe.Pointer(dst)), (*[8]float64)(unsafe.Pointer(left)), (*[8]float64)(unsafe.Pointer(right)))
	} else {
		dst.Min = matrix.Vec3Min(left.Min, right.Min)
		dst.Max = matrix.Vec3Max(left.Max, right.Max)
	}
}

func (b *BVH) refitNodes() {
	for i := len(b.nodes) - 1; i >= 0; i-- {
		b.refitNode(i)
	}
	b.repack()
}

func (b *BVH) refitNode(i int) {
	n := &b.nodes[i]
	if n.Count == 0 {
		mergeNodes(n, &b.nodes[n.LeftFirst], &b.nodes[n.LeftFirst+1])
		return
	}
	refs := b.prim[n.LeftFirst : n.LeftFirst+n.Count]
	box := b.primitiveBounds(refs[0])
	for _, id := range refs[1:] {
		p := b.primitiveBounds(id)
		box.Min = matrix.Vec3Min(box.Min, p.Min)
		box.Max = matrix.Vec3Max(box.Max, p.Max)
	}
	n.Min, n.Max = box.Min, box.Max
}
