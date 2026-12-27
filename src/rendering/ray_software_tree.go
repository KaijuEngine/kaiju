package rendering

import (
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
)

// Word zero points at the placement tree, or is zero in an empty scene.
// Each distinct mesh/pose occupies one movable block before the placement
// tree. Only the latter refers to absolute addresses, so moving an instance
// needs neither a mesh rebuild nor a transfer of the vertex/index streams.
type softwareRayTree struct {
	words                  []uint32
	sceneOffset            int
	revision, meshRevision uint64
	maxBytes               uint64
	meshes                 map[softwareMeshKey]*softwareMesh
	order                  []*softwareMesh
	placements             []softwarePlacement
	scratch                []softwareBound
}

type softwareMeshKey struct {
	data                *rayMeshData
	pose                *rayPose
	geometry, animation uint64
}

func (i *rayInstance) softwareKey() softwareMeshKey {
	key := softwareMeshKey{data: i.mesh.rayData, geometry: i.mesh.rayRevision(), pose: i.pose}
	if i.pose != nil {
		key.animation = i.pose.revision
	}
	return key
}

type softwareMesh struct {
	key                          softwareMeshKey
	vertices, indices, root, end int
	bounds                       softwareBound
	active                       bool
}

type softwarePlacement struct {
	mesh  *softwareMesh
	model matrix.Mat4
	mask  uint32
}

type softwareBound struct {
	lo, hi matrix.Vec3
	id     uint32
}

func (t *softwareRayTree) meshOffsets(item *rayInstance) (vertices, indices uint64) {
	m := t.meshes[item.softwareKey()]
	return uint64(m.vertices), uint64(m.indices)
}

func (t *softwareRayTree) build(instances []rayInstance) ([]uint32, error) {
	if err := t.update(instances); err != nil {
		// A partial write must never become the next frame's reusable prefix.
		*t = softwareRayTree{maxBytes: t.maxBytes, revision: t.revision, meshRevision: t.meshRevision}
		return nil, err
	}
	return t.words, nil
}

func (t *softwareRayTree) update(instances []rayInstance) error {
	if t.meshes == nil {
		t.meshes = make(map[softwareMeshKey]*softwareMesh)
	}
	changed := len(t.words) == 0
	n := 0
	for i := range instances {
		item := &instances[i]
		if item.mesh == nil || !item.mesh.MeshId.rayTriangles() {
			continue
		}
		k := item.softwareKey()
		m := t.meshes[k]
		if m == nil {
			id := &item.mesh.MeshId
			if k.data == nil || len(k.data.dynamic) != int(id.vertexCount) || len(k.data.softwareIndices) != int(id.indexCount) {
				return errors.New("software ray mesh has no matching vertex and index snapshot")
			}
			m = &softwareMesh{key: k}
			t.meshes[k] = m
			t.order = append(t.order, m)
		}
		m.active = true
		p := softwarePlacement{m, item.model, item.mask}
		if n == len(t.placements) {
			t.placements = append(t.placements, p)
			changed = true
		} else if p != t.placements[n] {
			t.placements[n] = p
			changed = true
		}
		n++
	}
	if !changed && n == len(t.placements) {
		for _, m := range t.order {
			m.active = false
		}
		return nil
	}
	clear(t.placements[n:])
	t.placements = t.placements[:n]
	if len(t.words) == 0 {
		t.words = append(t.words, 0)
	}
	t.words = t.words[:1]
	kept := 0
	meshesChanged := t.sceneOffset == 0
	// All new blocks were queued after the old blocks. The destination
	// therefore never overtakes an unread source during compaction.
	for _, m := range t.order {
		if !m.active {
			delete(t.meshes, m.key)
			meshesChanged = true
			continue
		}
		m.active = false
		t.order[kept] = m
		kept++
		if m.end == 0 {
			if err := t.packMesh(m); err != nil {
				return err
			}
			meshesChanged = true
		} else {
			shift := m.vertices - len(t.words)
			t.words = t.words[:m.end-shift]
			if shift != 0 {
				copy(t.words[m.vertices-shift:], t.words[m.vertices:m.end])
				m.vertices -= shift
				m.indices -= shift
				m.root -= shift
				m.end -= shift
			}
		}
	}
	clear(t.order[kept:])
	t.order = t.order[:kept]
	t.sceneOffset = len(t.words)
	t.words[0] = 0
	if n != 0 {
		// One 8-word branch per pair and 24 words per placement leaf.
		if !t.fits(uint64(n)*32 - 8) {
			return errSoftwareTreeSize
		}
		t.words[0] = uint32(t.sceneOffset)
		t.scratch = slices.Grow(t.scratch[:0], n)[:n]
		for i, p := range t.placements {
			box := p.mesh.bounds
			b := softwareBound{id: uint32(i)}
			for row := range 3 {
				b.lo[row], b.hi[row] = p.model[12+row], p.model[12+row]
				for col := range 3 {
					x := p.model[4*col+row]
					b.lo[row] += min(x*box.lo[col], x*box.hi[col])
					b.hi[row] += max(x*box.lo[col], x*box.hi[col])
				}
			}
			t.scratch[i] = b
		}
		if _, err := t.emit(t.scratch, true); err != nil {
			return err
		}
	}
	t.revision++
	if meshesChanged {
		t.meshRevision++
	}
	return nil
}

var errSoftwareTreeSize = errors.New("software ray tree exceeds storage buffer range")

func (t *softwareRayTree) fits(extra uint64) bool {
	limit := min(uint64(math.MaxUint32), uint64(math.MaxInt))
	if t.maxBytes != 0 {
		limit = min(limit, t.maxBytes)
	}
	return uint64(len(t.words))+extra <= limit/4
}

func softwareWord(x matrix.Float) uint32 { return math.Float32bits(float32(x)) }

func (t *softwareRayTree) appendVector(v matrix.Vec3) {
	t.words = append(t.words, softwareWord(v[0]), softwareWord(v[1]), softwareWord(v[2]))
}

// Bake the pose once. Both intersection and material interpolation read
// this stream, using the same joint fallback as the renderer's skin shader.
func softwareSkin(v *Vertex, pose *rayPose) (matrix.Vec3, matrix.Vec3) {
	var skin matrix.Mat4
	for i, w := range v.JointWeights {
		if w == 0 {
			continue
		}
		joint := matrix.Mat4Identity()
		if id := v.JointIds[i]; id >= 0 && int(id) < len(pose.world) {
			joint = pose.world[id]
		}
		for j, x := range joint {
			skin[j] += w * x
		}
	}
	p := matrix.Mat4MultiplyVec4(skin, matrix.Vec4{v.Position[0], v.Position[1], v.Position[2], 1})
	skin.Inverse()
	n := matrix.Vec4MultiplyMat4(matrix.Vec4{v.Normal[0], v.Normal[1], v.Normal[2], 0}, skin)
	normal := matrix.Vec3{n[0], n[1], n[2]}
	if l := normal.LengthSquared(); l > 1e-20 && l <= matrix.FloatMax {
		normal = normal.Normal()
	} else {
		normal = v.Normal
	}
	return matrix.Vec3{p[0], p[1], p[2]}, normal
}

const softwareVertexWords = 9

func (t *softwareRayTree) packMesh(m *softwareMesh) error {
	verts, indices := m.key.data.dynamic, m.key.data.softwareIndices
	count := len(indices) / 3
	// At least ceil(count/4) leaves and one fewer branch nodes.
	minWords := uint64(len(verts))*softwareVertexWords + uint64(len(indices)) + uint64(count) + 16*((uint64(count)+3)/4) - 8
	if !t.fits(minWords) {
		return errSoftwareTreeSize
	}
	t.words = slices.Grow(t.words, int(minWords))
	m.vertices = len(t.words)
	for i := range verts {
		v := &verts[i]
		p, n := v.Position, v.Normal
		if m.key.pose != nil {
			p, n = softwareSkin(v, m.key.pose)
		}
		t.appendVector(p)
		t.appendVector(n)
		var rgba uint32
		for j, c := range v.Color {
			rgba |= uint32(min(1, max(0, c))*255+0.5) << (8 * j)
		}
		t.words = append(t.words, softwareWord(v.UV0[0]), softwareWord(v.UV0[1]), rgba)
	}
	m.indices = len(t.words)
	t.words = append(t.words, indices...)
	m.root = len(t.words)
	t.scratch = slices.Grow(t.scratch[:0], count)[:count]
	for i := range count {
		var b softwareBound
		b.id = uint32(i)
		for j, id := range indices[3*i : 3*i+3] {
			if id >= uint32(len(verts)) {
				return errors.New("invalid software ray triangle index")
			}
			k := m.vertices + int(id)*softwareVertexWords
			var p matrix.Vec3
			for a := range 3 {
				p[a] = matrix.Float(math.Float32frombits(t.words[k+a]))
			}
			if j == 0 {
				b.lo, b.hi = p, p
			} else {
				b.lo = matrix.Vec3Min(b.lo, p)
				b.hi = matrix.Vec3Max(b.hi, p)
			}
		}
		t.scratch[i] = b
	}
	b, err := t.emit(t.scratch, false)
	m.end, m.bounds = len(t.words), b
	return err
}

// Preorder header: lo.xyz, subtree word count, hi.xyz, leaf tag.
// A missed node jumps over all descendants. No traversal stack is
// allocated per invocation. Mesh leaves keep original primitive IDs.
func (t *softwareRayTree) emit(items []softwareBound, scene bool) (softwareBound, error) {
	b := items[0]
	lo := b.lo.Add(b.hi)
	hi := lo
	for _, p := range items[1:] {
		b.lo = matrix.Vec3Min(b.lo, p.lo)
		b.hi = matrix.Vec3Max(b.hi, p.hi)
		c := p.lo.Add(p.hi)
		lo = matrix.Vec3Min(lo, c)
		hi = matrix.Vec3Max(hi, c)
	}
	start := len(t.words)
	if !t.fits(8) {
		return b, errSoftwareTreeSize
	}
	// Allow float32 rounding of the ray and transformed bounds, including
	// coplanar triangles whose exact box has zero thickness.
	var pad matrix.Vec3
	for a := range 3 {
		pad[a] = max(1, matrix.Abs(b.lo[a]), matrix.Abs(b.hi[a])) * (8.0 / (1 << 23))
		if !(pad[a] <= math.MaxFloat32) {
			return b, errors.New("invalid software ray bounds")
		}
	}
	t.appendVector(b.lo.Subtract(pad))
	t.words = append(t.words, 0)
	t.appendVector(b.hi.Add(pad))
	t.words = append(t.words, 0)
	if scene && len(items) == 1 {
		p := &t.placements[b.id]
		t.words[start+7] = b.id + 1
		t.words = append(t.words, uint32(p.mesh.root), uint32(p.mesh.vertices), uint32(p.mesh.indices), p.mask)
		inv := p.model
		inv.Inverse()
		for col := range 4 {
			for _, v := range inv[4*col : 4*col+3] {
				if !(matrix.Abs(v) <= math.MaxFloat32) {
					return b, errors.New("invalid software ray transform")
				}
				t.words = append(t.words, softwareWord(v))
			}
		}
	} else if !scene && len(items) <= 4 {
		if !t.fits(uint64(len(items))) {
			return b, errSoftwareTreeSize
		}
		t.words[start+7] = uint32(len(items))
		for _, p := range items {
			t.words = append(t.words, p.id)
		}
	} else {
		// Split the widest center interval. Bound depth even with coincident
		// centers or extreme outliers by requiring a minimum child size.
		span := hi.Subtract(lo)
		axis := 0
		if span[1] > span[axis] {
			axis = 1
		}
		if span[2] > span[axis] {
			axis = 2
		}
		pivot := lo[axis] + span[axis]*0.5
		cut := 0
		for j, p := range items {
			if p.lo[axis]+p.hi[axis] < pivot {
				items[cut], items[j] = items[j], items[cut]
				cut++
			}
		}
		if min(cut, len(items)-cut)*8 < len(items) {
			cut = len(items) / 2
		}
		if _, err := t.emit(items[:cut], scene); err != nil {
			return b, err
		}
		if _, err := t.emit(items[cut:], scene); err != nil {
			return b, err
		}
	}
	t.words[start+3] = uint32(len(t.words) - start)
	return b, nil
}
