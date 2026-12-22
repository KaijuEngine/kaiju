// Package tinybvh builds and traverses CPU bounding volume hierarchies.
// See PORTING.md for source attribution and implementation details.
//
// Trees may be queried concurrently. Building, refitting, changing layout
// and modifying borrowed geometry require exclusive access.
package tinybvh

import (
	"errors"
	"runtime"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh/internal/simd"
)

// Builder selects a tree construction algorithm, independently of traversal.
type Builder uint8

const (
	SAH       Builder = iota // binned surface area heuristic
	FullSweep                // evaluate every centroid cut
	Spatial                  // SAH with clipped triangle references
	Bonsai                   // parallel mini trees and pruned top tree
	BonsaiHQ                 // Bonsai with spatial partitions
	HPLOC                    // hierarchical parallel locally ordered clustering
	Presplit                 // pre-split triangles on a dyadic grid before binning
	Quick                    // partition at the midpoint without evaluating SAH
	builderCount
)

func (b Builder) spatial() bool { return b == Spatial || b == BonsaiHQ || b == Presplit }

// Layout selects the single-ray representation. Wide layouts additionally
// retain the binary hierarchy for refit, editing and ray packets.
type Layout uint8

const (
	Binary Layout = iota
	Wide4
	Wide8
)

// Options selects construction and traversal independently. Zero values
// select binned SAH, binary traversal, 4 primitives, 8 bins, GOMAXPROCS
// workers and unit costs. LeafSize is a target, not a hard limit.
type Options struct {
	Builder                         Builder
	Layout                          Layout
	LeafSize, Bins, Workers         int
	TraversalCost, IntersectionCost matrix.Float
}

func (o Options) normalize() (Options, error) {
	if o.Workers == 0 {
		o.Workers = runtime.GOMAXPROCS(0)
	}
	if o.Bins == 0 {
		o.Bins = 8
	}
	if o.LeafSize == 0 {
		o.LeafSize = 4
	}
	if o.IntersectionCost == 0 {
		o.IntersectionCost = 1
	}
	if o.TraversalCost == 0 {
		o.TraversalCost = 1
	}
	if o.Layout > Wide8 || o.Builder >= builderCount || o.Workers < 1 || o.Workers > 1<<16 ||
		o.LeafSize < 1 || o.LeafSize > 64 || o.Bins < 2 || o.Bins > 64 ||
		!(o.TraversalCost > 0 && o.TraversalCost <= matrix.FloatMax && o.IntersectionCost > 0 && o.IntersectionCost <= matrix.FloatMax) {
		return o, errors.New("tinybvh: invalid build options")
	}
	return o, nil
}

// Bounds is an inclusive axis-aligned box in tree-local coordinates.
type Bounds struct{ Min, Max matrix.Vec3 }

func finitePoint(p matrix.Vec3) bool { return !p.IsNaN() && !p.IsInf(0) }
func (b Bounds) valid() bool {
	return finitePoint(b.Min) && finitePoint(b.Max) && b.Min[0] <= b.Max[0] && b.Min[1] <= b.Max[1] && b.Min[2] <= b.Max[2]
}

// Node holds either two adjacent child nodes (Count == 0) or a contiguous
// range of primitive references. LeftFirst indexes the corresponding slice.
type Node struct {
	Min       matrix.Vec3
	LeftFirst uint32
	Max       matrix.Vec3
	Count     uint32
}

func (n Node) Bounds() Bounds { return Bounds{n.Min, n.Max} }

type treeKind uint8

const (
	kindTriangles treeKind = iota
	kindBoxes
	kindCustom
	kindInstances
)

// BVH's zero value is an empty tree. Use pointers to share a tree.
type BVH struct {
	opts      Options
	kind      treeKind
	nodes     []Node
	prim      []uint32
	spatial   bool
	verts     []matrix.Vec3
	indices   []uint32
	boxes     []Bounds
	custom    Custom
	instances []instanceData
	paths     *instancePaths
	wide      []wideNode
	blocks    []simd.Tris
	ranges    []leafRange
}

// Custom supplies exact tests for primitives in a candidate leaf. Callbacks
// receive the original primitive index and a local ray with the current
// instance, mask and closest distance limit. Test the primitive even when
// the leaf holds just one item. Return hits only in [0, ray.Limit).
// IsOccluded is optional. Callbacks must be safe for concurrent queries.
type Custom struct {
	Intersect  func(uint32, Ray) (t, u, v matrix.Float, ok bool)
	IsOccluded func(uint32, Ray) bool
}

// New borrows vertices and indices. An empty index slice means triangle soup.
func New(verts []matrix.Vec3, indices []uint32, opts Options) (*BVH, error) {
	b := new(BVH)
	if err := b.Build(verts, indices, opts); err != nil {
		return nil, err
	}
	return b, nil
}

// Build replaces the tree on success. The caller retains the geometry.
func (b *BVH) Build(verts []matrix.Vec3, indices []uint32, opts Options) error {
	return (*BuildScratch)(nil).Build(b, verts, indices, opts)
}

// Build reuses the scratch buffers and destination tree's storage across
// builds. Do not share scratch between concurrent builds. A nil scratch
// has the same behavior as BVH.Build.
func (scratch *BuildScratch) Build(b *BVH, verts []matrix.Vec3, indices []uint32, opts Options) error {
	next := BVH{verts: verts, indices: indices}
	n := len(verts)
	if len(indices) > 0 {
		n = len(indices)
	}
	if n%3 != 0 || n/3 > maxPrimitives {
		return errors.New("tinybvh: invalid triangle count")
	}
	if err := next.checkGeometry(); err != nil {
		return err
	}
	var bounds []Bounds
	if scratch != nil {
		scratch.bounds = slices.Grow(scratch.bounds[:0], n/3)[:n/3]
		bounds = scratch.bounds
		next.nodes, next.prim = b.nodes[:0], b.prim[:0]
		next.wide, next.blocks, next.ranges = b.wide[:0], b.blocks[:0], b.ranges[:0]
	} else {
		bounds = make([]Bounds, n/3)
	}
	for i := range bounds {
		bounds[i] = next.primitiveBounds(uint32(i))
	}
	if err := next.buildWithScratch(bounds, opts, scratch); err != nil {
		return err
	}
	*b = next
	return nil
}

const maxPrimitives = 1 << 29

func (b *BVH) checkGeometry() error {
	for _, v := range b.verts {
		if !finitePoint(v) {
			return errors.New("tinybvh: non-finite vertex")
		}
	}
	for _, i := range b.indices {
		if uint64(i) >= uint64(len(b.verts)) {
			return errors.New("tinybvh: vertex index out of range")
		}
	}
	return nil
}

func (b *BVH) triangle(i uint32) (matrix.Vec3, matrix.Vec3, matrix.Vec3) {
	k := 3 * i
	if len(b.indices) > 0 {
		return b.verts[b.indices[k]], b.verts[b.indices[k+1]], b.verts[b.indices[k+2]]
	}
	return b.verts[k], b.verts[k+1], b.verts[k+2]
}

func (b *BVH) primitiveBounds(i uint32) Bounds {
	if b.kind != kindTriangles {
		return b.boxes[i]
	}
	a, c, d := b.triangle(i)
	return Bounds{matrix.Vec3Min(a, c, d), matrix.Vec3Max(a, c, d)}
}

func (b *BVH) build(bounds []Bounds, opts Options) error {
	return b.buildWithScratch(bounds, opts, nil)
}
func (b *BVH) buildWithScratch(bounds []Bounds, opts Options, scratch *BuildScratch) error {
	o, err := opts.normalize()
	if err != nil {
		return err
	}
	if len(bounds) > maxPrimitives {
		return errors.New("tinybvh: too many primitives")
	}
	for _, v := range bounds {
		if !v.valid() {
			return errors.New("tinybvh: invalid bounds")
		}
	}
	if o.Builder.spatial() && b.kind != kindTriangles {
		return errors.New("tinybvh: spatial splits need triangle geometry")
	}
	b.spatial = o.Builder.spatial()
	b.opts = o
	if len(bounds) > 0 {
		if err := buildTree(b, bounds, o, scratch); err != nil {
			return err
		}
		b.repack()
	}
	return nil
}

// NewAABB builds a tree of solid boxes. Starting inside a box is a hit at t=0.
func NewAABB(boxes []Bounds, opts Options) (*BVH, error) {
	b := &BVH{kind: kindBoxes, boxes: slices.Clone(boxes)}
	if err := b.build(b.boxes, opts); err != nil {
		return nil, err
	}
	return b, nil
}

// NewCustom copies primitive bounds and stores the application's callbacks.
func NewCustom(boxes []Bounds, custom Custom, opts Options) (*BVH, error) {
	if custom.Intersect == nil {
		return nil, errors.New("tinybvh: missing custom intersection")
	}
	b := &BVH{kind: kindCustom, boxes: slices.Clone(boxes), custom: custom}
	if err := b.build(b.boxes, opts); err != nil {
		return nil, err
	}
	return b, nil
}

func (b *BVH) Bounds() (Bounds, bool) {
	if b == nil || len(b.nodes) == 0 {
		return Bounds{}, false
	}
	return b.nodes[0].Bounds(), true
}
func (b *BVH) Options() Options { return b.opts }
func (b *BVH) NodeCount() int   { return len(b.nodes) }

// ReferenceCount includes additional references created by triangle splitting.
func (b *BVH) ReferenceCount() int { return len(b.prim) }
func (b *BVH) PrimitiveCount() int {
	if b.kind != kindTriangles {
		return len(b.boxes)
	}
	if len(b.indices) > 0 {
		return len(b.indices) / 3
	}
	return len(b.verts) / 3
}

// NodeAt returns a copy of a binary node. Index zero is the root.
func (b *BVH) NodeAt(i uint32) Node { return b.nodes[i] }

// PrimitiveAt maps a leaf reference to the original primitive index.
func (b *BVH) PrimitiveAt(i uint32) uint32 { return b.prim[i] }

// SetLayout regenerates the traversal layout without rebuilding the hierarchy.
func (b *BVH) SetLayout(layout Layout) error {
	if layout > Wide8 {
		return errors.New("tinybvh: unknown layout")
	}
	b.opts.Layout = layout
	b.repack()
	return nil
}

// Backend reports the selected floating point query kernels.
func Backend() string {
	return simd.Backend()
}
