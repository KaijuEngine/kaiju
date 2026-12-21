package tinybvh

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"

	"kaijuengine.com/matrix"
)

// The snapshot format contains no native pointers, padding or function
// addresses. All numbers are little endian. Wide caches are derived on load.
var snapshotMagic = [8]byte{'K', 'T', 'B', 'V', 'H', 1, matrix.FloatBits, 0}
var errSnapshot = errors.New("tinybvh: invalid or incompatible snapshot")

type treeHeader struct {
	Kind, Builder, Layout, LeafSize, Bins                  uint8
	Workers                                                uint32
	TraversalCost, IntersectionCost                        matrix.Float
	Vertices, Indices, Boxes, Nodes, References, Instances uint32
}
type placement struct {
	Tree      uint32
	Transform matrix.Mat4
	Mask      uint64
}

func (h treeHeader) valid(index, count uint32) bool {
	if h.Nodes >= leafTag || h.Boxes > maxPrimitives {
		return false
	}
	if treeKind(h.Kind) == kindInstances {
		return index == count-1 && h.Instances == h.Boxes && h.Vertices == 0 && h.Indices == 0
	}
	if h.Instances != 0 || (index == count-1 && count > 1) {
		return false
	}
	switch treeKind(h.Kind) {
	case kindTriangles:
		return h.Boxes == 0
	case kindBoxes, kindCustom:
		return h.Indices == 0 && h.Vertices == 0
	default:
		return false
	}
}

// MarshalBinary saves all geometry and the exact binary tree. A TLAS
// includes each distinct referenced BLAS once. To restore custom geometry
// supply the callbacks to Decode. This is not TinyBVH's native file format.
func (b *BVH) MarshalBinary() ([]byte, error) {
	if b == nil {
		return nil, errSnapshot
	}
	ids := make(map[*BVH]uint32)
	trees := make([]*BVH, 0)
	for _, v := range b.instances {
		if v.BLAS == nil || v.BLAS.kind == kindInstances {
			return nil, errSnapshot
		}
		if _, ok := ids[v.BLAS]; !ok {
			ids[v.BLAS] = uint32(len(trees))
			trees = append(trees, v.BLAS)
		}
	}
	trees = append(trees, b)
	buf := bytes.NewBuffer(nil)
	buf.Write(snapshotMagic[:])
	write := func(v any) error { return binary.Write(buf, binary.LittleEndian, v) }
	if err := write(uint32(len(trees))); err != nil {
		return nil, err
	}
	for _, tree := range trees {
		o := tree.opts
		if uint64(len(tree.verts)) > 1<<32-1 {
			return nil, errSnapshot
		}
		h := treeHeader{uint8(tree.kind), uint8(o.Builder), uint8(o.Layout), uint8(o.LeafSize), uint8(o.Bins), uint32(o.Workers),
			o.TraversalCost, o.IntersectionCost, uint32(len(tree.verts)), uint32(len(tree.indices)), uint32(len(tree.boxes)),
			uint32(len(tree.nodes)), uint32(len(tree.prim)), uint32(len(tree.instances))}
		for _, v := range []any{h, tree.verts, tree.indices, tree.boxes, tree.nodes, tree.prim} {
			if err := write(v); err != nil {
				return nil, err
			}
		}
		for _, v := range tree.instances {
			if err := write(placement{ids[v.BLAS], v.Transform, v.Mask}); err != nil {
				return nil, err
			}
		}
	}
	if err := write(crc32.ChecksumIEEE(buf.Bytes())); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func readSlice[T any](r *bytes.Reader, count uint32) ([]T, error) {
	var zero T
	if uint64(count)*uint64(binary.Size(zero)) > uint64(r.Len()) {
		return nil, io.ErrUnexpectedEOF
	}
	if count == 0 {
		return nil, nil
	}
	out := make([]T, int(count))
	return out, binary.Read(r, binary.LittleEndian, out)
}

// UnmarshalBinary loads a self-contained tree, replacing the receiver on
// success. A custom geometry tree needs Decode with a callback resolver.
func (b *BVH) UnmarshalBinary(data []byte) error {
	next, err := Decode(data, nil)
	if err != nil {
		return err
	}
	*b = *next
	return nil
}

// Decode loads a snapshot. For each custom tree, resolve receives its
// zero-based index in order of first use by instances (zero for a single
// tree). Application data and callbacks are supplied by the caller.
func Decode(data []byte, resolve func(uint32) Custom) (*BVH, error) {
	if len(data) < 16 || !bytes.Equal(data[:8], snapshotMagic[:]) {
		return nil, errSnapshot
	}
	end := len(data) - 4
	if binary.LittleEndian.Uint32(data[end:]) != crc32.ChecksumIEEE(data[:end]) {
		return nil, errSnapshot
	}
	r := bytes.NewReader(data[12:end])
	count := binary.LittleEndian.Uint32(data[8:])
	if count == 0 || uint64(count)*uint64(binary.Size(treeHeader{})) > uint64(r.Len()) {
		return nil, errSnapshot
	}
	trees := make([]*BVH, 0, count)
	for i := range count {
		var h treeHeader
		if err := binary.Read(r, binary.LittleEndian, &h); err != nil {
			return nil, err
		}
		kind := treeKind(h.Kind)
		if !h.valid(i, count) {
			return nil, errSnapshot
		}
		o := Options{
			Builder: Builder(h.Builder), Layout: Layout(h.Layout),
			LeafSize: int(h.LeafSize), Bins: int(h.Bins), Workers: int(h.Workers),
			TraversalCost: h.TraversalCost, IntersectionCost: h.IntersectionCost,
		}
		opts, err := o.normalize()
		if err != nil {
			return nil, err
		}
		b := &BVH{kind: kind, opts: opts, spatial: opts.Builder.spatial()}
		if b.spatial && kind != kindTriangles {
			return nil, errSnapshot
		}
		if b.verts, err = readSlice[matrix.Vec3](r, h.Vertices); err != nil {
			return nil, err
		}
		if b.indices, err = readSlice[uint32](r, h.Indices); err != nil {
			return nil, err
		}
		if b.boxes, err = readSlice[Bounds](r, h.Boxes); err != nil {
			return nil, err
		}
		if b.nodes, err = readSlice[Node](r, h.Nodes); err != nil {
			return nil, err
		}
		if b.prim, err = readSlice[uint32](r, h.References); err != nil {
			return nil, err
		}
		if kind == kindCustom {
			if resolve == nil {
				return nil, errors.New("tinybvh: missing custom resolver")
			}
			b.custom = resolve(i)
			if b.custom.Intersect == nil {
				return nil, errSnapshot
			}
		}
		if kind == kindInstances {
			table, err := readSlice[placement](r, h.Instances)
			if err != nil {
				return nil, err
			}
			inst := make([]Instance, len(table))
			for j, v := range table {
				if v.Tree >= i {
					return nil, errSnapshot
				}
				inst[j] = Instance{trees[v.Tree], v.Transform, v.Mask}
			}
			b.instances, b.boxes, err = prepareInstances(inst)
			if err != nil {
				return nil, err
			}
		}
		if err := b.validateSnapshot(); err != nil {
			return nil, err
		}
		// Recompute transformed bounds with this platform's matrix arithmetic.
		if kind == kindInstances {
			b.refitNodes()
		} else {
			b.repack()
		}
		trees = append(trees, b)
	}
	if r.Len() != 0 {
		return nil, errSnapshot
	}
	return trees[count-1], nil
}

// Check all counts, sibling pairs, leaf ranges and primitive IDs before
// permitting any traversal. Parent-before-child ordering excludes cycles.
func (b *BVH) validateSnapshot() error {
	if len(b.indices)%3 != 0 || (len(b.indices) == 0 && len(b.verts)%3 != 0) {
		return errSnapshot
	}
	if err := b.checkGeometry(); err != nil {
		return err
	}
	for _, v := range b.boxes {
		if !v.valid() {
			return errSnapshot
		}
	}
	n := b.PrimitiveCount()
	if n == 0 && len(b.nodes) == 0 && len(b.prim) == 0 {
		return nil
	}
	if n == 0 || n > maxPrimitives || len(b.nodes) == 0 || len(b.prim) < n || (!b.spatial && len(b.prim) != n) || len(b.prim) > n+n/2 {
		return errSnapshot
	}
	seen := make([]bool, n)
	for _, id := range b.prim {
		if id >= uint32(n) {
			return errSnapshot
		}
		seen[id] = true
	}
	for _, ok := range seen {
		if !ok {
			return errSnapshot
		}
	}
	depth := make([]uint16, len(b.nodes))
	depth[0] = 1
	used := make([]bool, len(b.prim))
	for i, node := range b.nodes {
		if depth[i] == 0 || depth[i] > 512 || !node.Bounds().valid() {
			return errSnapshot
		}
		first := node.LeftFirst
		if node.Count == 0 {
			if first <= uint32(i) || first >= uint32(len(b.nodes)-1) || depth[first] != 0 || depth[first+1] != 0 {
				return errSnapshot
			}
			for _, child := range b.nodes[first : first+2] {
				if mergeBoxes(node.Bounds(), child.Bounds()) != node.Bounds() {
					return errSnapshot
				}
			}
			depth[first], depth[first+1] = depth[i]+1, depth[i]+1
			continue
		}
		if uint64(first)+uint64(node.Count) > uint64(len(used)) {
			return errSnapshot
		}
		for j := first; j < first+node.Count; j++ {
			if used[j] {
				return errSnapshot
			}
			if b.kind != kindInstances && !b.spatial && mergeBoxes(node.Bounds(), b.primitiveBounds(b.prim[j])) != node.Bounds() {
				return errSnapshot
			}
			used[j] = true
		}
	}
	for _, ok := range used {
		if !ok {
			return errSnapshot
		}
	}
	return nil
}
