// Package virtual_geometry builds and selects independent regions of a mesh.
// Hierarchies are immutable after construction or validation.
package virtual_geometry

import (
	"errors"
	"fmt"

	"kaijuengine.com/matrix"
)

// Vertex is shared with the renderer. Every cluster references the original
// vertex data, including the exact attribute variants at seams.
type Vertex struct {
	Position     matrix.Vec3
	Normal       matrix.Vec3
	Tangent      matrix.Vec4
	UV0          matrix.Vec2
	Color        matrix.Color
	JointIds     matrix.Vec4i
	JointWeights matrix.Vec4
	MorphTarget  matrix.Vec3
}

// UV1 reads the second texture coordinate on meshes with HasUV1. Location 7
// is shared with the legacy single-delta attribute. Modern morph targets
// have independent mesh-level buffers and never read this slot.
func (v Vertex) UV1() matrix.Vec2 { return v.MorphTarget.XY() }

// HasMorphTarget follows the mesh serializer's two representations of a
// static vertex. The glTF loader initializes the target to the base position
// when a primitive has no morph attributes. Other loaders leave it zero.
func (v *Vertex) HasMorphTarget() bool {
	return v.MorphTarget != (matrix.Vec3{}) && v.MorphTarget != v.Position
}

const (
	MaxClusterTriangles = 128
	MaxClusterVertices  = 128
	ClustersPerGroup    = 16
)

// A cluster belongs to a single group. Its replacement can be shared by
// clusters in several other groups. Refined is -1 for source triangles.
type Cluster struct {
	Refined      int
	First, Count uint32
}

// Group is the atomic unit of refinement. Its sphere bounds the entire
// represented surface, including descendants. Error bounds geometric
// deviation in model units if the next coarser representation is used.
// Split-normal collapses can increase this bound to retain shading detail.
type Group struct {
	Center        matrix.Vec3
	Radius, Error matrix.Float
	Depth         int
	Clusters      []Cluster
}

type Hierarchy struct {
	Groups  []Group // fine to coarse
	Indices []uint32
	parents [][]int
}

func finite(x matrix.Float) bool { return !matrix.IsNaN(x) && !matrix.IsInf(x, 0) }

// Validate checks all ranges and rebuilds the derived parent links. Call
// once after decoding and before sharing the hierarchy between views.
func (h *Hierarchy) Validate(vertexCount int) error {
	if vertexCount <= 0 || uint64(len(h.Indices)) > 1<<32-1 {
		return errors.New("invalid virtualized geometry size")
	}
	for i, v := range h.Indices {
		if uint64(v) >= uint64(vertexCount) {
			return fmt.Errorf("vertex index %d is out of range at offset %d", v, i)
		}
	}
	return h.validateGroups(uint32(len(h.Indices)))
}

// Packaged hierarchies carry the ranges, but the indices themselves are
// validated only when each group is read.
func (h *Hierarchy) validateGroups(indexCount uint32) error {
	if len(h.Groups) == 0 {
		return errors.New("invalid virtualized geometry size")
	}
	parents := make([][]int, len(h.Groups))
	first := uint64(0)
	for i, g := range h.Groups {
		if len(g.Clusters) == 0 || len(g.Clusters) > ClustersPerGroup || g.Depth < 0 ||
			!finite(g.Error) || g.Error < 0 || !finite(g.Radius) || g.Radius < 0 || g.Center.IsInf(0) || g.Center.IsNaN() {
			return fmt.Errorf("invalid virtualized geometry group %d", i)
		}
		for _, c := range g.Clusters {
			if uint64(c.First) != first || c.Count == 0 || c.Count%3 != 0 || c.Count > MaxClusterTriangles*3 {
				return fmt.Errorf("invalid cluster range in group %d", i)
			}
			first += uint64(c.Count)
			if c.Refined == -1 && g.Depth == 0 {
				continue
			}
			if c.Refined < 0 || c.Refined >= i || h.Groups[c.Refined].Depth != g.Depth-1 || h.Groups[c.Refined].Error > g.Error {
				return fmt.Errorf("invalid refinement in group %d", i)
			}
			p := parents[c.Refined]
			if len(p) == 0 || p[len(p)-1] != i {
				parents[c.Refined] = append(p, i)
			}
		}
	}
	if first != uint64(indexCount) {
		return errors.New("invalid virtualized geometry index count")
	}
	h.parents = parents
	return nil
}

func (h *Hierarchy) Root(i int) bool     { return len(h.parents[i]) == 0 }
func (h *Hierarchy) Parents(i int) []int { return h.parents[i] }

// Cut follows Adventure's two-pass selection. Only replace a coarse region
// when every parent can participate. Otherwise a missing page could leave
// overlapping triangles or a hole at a shared refinement. The caller owns
// expanded (one flag per group) and keeps root groups resident.
func (h *Hierarchy) Cut(expanded []bool, want, resident func(int) bool, request func(int), emit func(int, int)) {
	h.CutVisible(expanded, func(i int) bool { return h.Root(i) || want(i) }, resident, request, emit)
}

// CutVisible also evaluates want for roots, so a view can reject entire
// offscreen regions. Every visible root must be accepted regardless of error.
func (h *Hierarchy) CutVisible(expanded []bool, want, resident func(int) bool, request func(int), emit func(int, int)) {
	for i := len(h.Groups) - 1; i >= 0; i-- {
		ready := true
		for _, p := range h.parents[i] {
			if !expanded[p] {
				ready = false
				break
			}
		}
		ready = ready && want(i)
		if ready && !resident(i) {
			request(i)
			ready = false
		}
		expanded[i] = ready
	}
	for i, g := range h.Groups {
		if !expanded[i] {
			continue
		}
		for j, c := range g.Clusters {
			if c.Refined < 0 || !expanded[c.Refined] {
				emit(i, j)
			}
		}
	}
}
