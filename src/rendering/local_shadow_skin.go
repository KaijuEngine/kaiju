// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"hash/maphash"
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// With nonnegative weights and affine world matrices, a projected skin
// vertex is inside the convex hull of the transformed bind-pose boxes.
// Keep only the input bounds and required palette size, not the vertices.
type shadowSkinBounds struct {
	box    geometry.AABB
	joints uint32
}

func newShadowSkinBounds(verts []Vertex) *shadowSkinBounds {
	if len(verts) == 0 || verts[0].JointWeights == (matrix.Vec4{}) {
		return nil
	}
	lo, hi := verts[0].Position, verts[0].Position
	var joints uint32
	for i := range verts {
		v := &verts[i]
		var sum matrix.Float
		for j, w := range v.JointWeights {
			if w == 0 {
				continue
			}
			if w < 0 || v.JointIds[j] < 0 {
				return nil
			}
			sum += w
			joints = max(joints, uint32(v.JointIds[j])+1)
		}
		if !(sum > 0 && sum <= matrix.FloatMax) {
			return nil
		}
		lo, hi = matrix.Vec3Min(lo, v.Position), matrix.Vec3Max(hi, v.Position)
	}
	return &shadowSkinBounds{geometry.AABBFromMinMax(lo, hi), joints}
}

type localShadowPose struct {
	hash   uint64
	bounds geometry.AABB
	valid  bool
}

// Use the immutable packed palette, including the per-instance offsets from
// packJointBuffer. Unknown transforms or incomplete rigs use full invalidation.
func (h *localShadowCasters) trackPoses(s *DrawInstanceViewState, skin *shadowSkinBounds) bool {
	data := s.frameData.bound[jointBinding]
	n := s.frameData.visibleCount
	if n > len(data)/jointHeaderSize {
		return false
	}
	old := len(s.localPoses)
	s.localPoses = slices.Grow(s.localPoses[:0], n)[:n]
	if old < n {
		clear(s.localPoses[old:])
	}
	for i := range n {
		header := data[i*jointHeaderSize:]
		first := uint64(binary.NativeEndian.Uint32(header)) * jointHeaderSize
		count := binary.NativeEndian.Uint32(header[4:])
		end := first + uint64(skin.joints)*uint64(mat4Size)
		if count < skin.joints || first < uint64(n)*jointHeaderSize || end > uint64(len(data)) {
			return false
		}
		palette := data[first:end]
		hash := maphash.Bytes(descriptorStringSeed, palette)
		p := &s.localPoses[i]
		if p.valid && p.hash == hash {
			continue
		}
		var volume shadowDamage
		for at := 0; at < len(palette); at += mat4Size {
			if !volume.include(skin.box, palette[at:]) {
				return false
			}
		}
		if p.valid {
			h.boxes = append(h.boxes, p.bounds, volume.bounds)
		} else {
			h.boxes = append(h.boxes, volume.bounds)
		}
		*p = localShadowPose{hash, volume.bounds, true}
	}
	return true
}
