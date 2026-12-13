package rendering

import (
	"math/bits"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
)

const staticRangeIndices = 128 * 3

// A binary tree over the original triangle order. No remap or reference to
// the upload slices survives construction. Left children follow their parent.
type staticRanges struct {
	nodes []staticRangeNode
}

type staticRangeNode struct {
	center, extent    matrix.Vec3
	first, end, right uint32
}

func newStaticRanges(verts []Vertex, indices []uint32) *staticRanges {
	if len(indices) == 0 || len(indices)%3 != 0 || uint64(len(indices)) > 1<<32-1 {
		return nil
	}
	leaves := 1 + (len(indices)-1)/staticRangeIndices
	r := &staticRanges{nodes: make([]staticRangeNode, 2*leaves-1)}
	if _, _, ok := r.build(0, 0, leaves, verts, indices); !ok {
		return nil
	}
	return r
}

func (r *staticRanges) build(id, first, count int, verts []Vertex, indices []uint32) (lo, hi matrix.Vec3, ok bool) {
	n := &r.nodes[id]
	n.first = uint32(first * staticRangeIndices)
	n.end = uint32(min((first+count)*staticRangeIndices, len(indices)))
	if count == 1 {
		for i, index := range indices[n.first:n.end] {
			if uint64(index) >= uint64(len(verts)) {
				return lo, hi, false
			}
			p := verts[index].Position
			if p.IsNaN() || p.IsInf(0) {
				return lo, hi, false
			}
			if i == 0 {
				lo, hi = p, p
			} else {
				lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
			}
		}
	} else {
		left := count / 2
		n.right = uint32(id + 2*left)
		lo, hi, ok = r.build(id+1, first, left, verts, indices)
		if !ok {
			return lo, hi, false
		}
		a, b, valid := r.build(int(n.right), first+left, count-left, verts, indices)
		if !valid {
			return lo, hi, false
		}
		lo, hi = matrix.Vec3Min(lo, a), matrix.Vec3Max(hi, b)
	}
	n.center = lo.Scale(.5).Add(hi.Scale(.5))
	n.extent = matrix.Vec3Max(hi.Subtract(n.center), n.center.Subtract(lo))
	return lo, hi, true
}

// Alternating visible and hidden leaves produce the most disjoint commands.
func (r *staticRanges) maxCommands() int {
	leaves := (len(r.nodes) + 1) / 2
	return (leaves + 1) / 2
}

type staticRangePlane struct {
	normal, abs matrix.Vec3
	dot         matrix.Float
}

// appendVisible needs at least one spare command for this placement. If the
// caller budgets fewer than maxCommands(), coalesce across gaps once full.
// guard expands each frustum plane in world units, e.g. for projection jitter.
func (r *staticRanges) appendVisible(dst []vk.DrawIndexedIndirectCommand, model matrix.Mat4, frustum geometry.Frustum, firstInstance uint32, guard matrix.Float) []vk.DrawIndexedIndirectCommand {
	var planes [6]staticRangePlane
	root := &r.nodes[0]
	if model[3] != 0 || model[7] != 0 || model[11] != 0 || model[15] != 1 {
		// A projective model cannot use the affine plane transformation.
		dst = dst[:len(dst)+1]
		dst[len(dst)-1] = vk.DrawIndexedIndirectCommand{
			IndexCount: root.end, InstanceCount: 1, FirstInstance: firstInstance,
		}
		return dst
	}
	// Pull the world planes into mesh space once. The absolute products
	// bound roundoff even when translation cancels a large plane offset.
	limit := matrix.Vec3Abs(root.center).Add(root.extent)
	var magnitude matrix.Vec3
	for i := range 3 {
		magnitude[i] = matrix.Abs(model[i])*limit[0] + matrix.Abs(model[i+4])*limit[1] +
			matrix.Abs(model[i+8])*limit[2] + matrix.Abs(model[i+12])
	}
	for i, p := range frustum.Planes {
		q := &planes[i]
		for j := range 3 {
			q.normal[j] = model[4*j]*p.Normal[0] + model[4*j+1]*p.Normal[1] + model[4*j+2]*p.Normal[2]
		}
		q.abs = matrix.Vec3Abs(q.normal)
		roundoff := (matrix.Vec3Abs(p.Normal).Dot(magnitude) + matrix.Abs(p.Dot)) * (16.0 / (1 << 23))
		q.dot = model[12]*p.Normal[0] + model[13]*p.Normal[1] + model[14]*p.Normal[2] + p.Dot +
			max(guard, 0)*p.Normal.Length() + roundoff
	}
	out := r.visit(dst[len(dst):], 0, &planes, 0x3f, firstInstance)
	return dst[:len(dst)+len(out)]
}

func (r *staticRanges) visit(out []vk.DrawIndexedIndirectCommand, id uint32, planes *[6]staticRangePlane, mask uint8, firstInstance uint32) []vk.DrawIndexedIndirectCommand {
	n := &r.nodes[id]
	for bitsLeft := mask; bitsLeft != 0; bitsLeft &= bitsLeft - 1 {
		i := bits.TrailingZeros8(bitsLeft)
		p := &planes[i]
		d := p.normal.Dot(n.center) + p.dot
		radius := p.abs.Dot(n.extent)
		if d < -radius {
			return out
		}
		if d >= radius {
			mask &^= 1 << i
		}
	}
	if mask != 0 && n.right != 0 {
		out = r.visit(out, id+1, planes, mask, firstInstance)
		return r.visit(out, n.right, planes, mask, firstInstance)
	}
	if len(out) != 0 {
		last := &out[len(out)-1]
		if last.FirstIndex+last.IndexCount == n.first || len(out) == cap(out) {
			last.IndexCount = n.end - last.FirstIndex
			return out
		}
	}
	out = out[:len(out)+1]
	out[len(out)-1] = vk.DrawIndexedIndirectCommand{
		IndexCount: n.end - n.first, InstanceCount: 1, FirstIndex: n.first, FirstInstance: firstInstance,
	}
	return out
}
