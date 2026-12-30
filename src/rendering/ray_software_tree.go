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
	refits                 int
	revision, meshRevision uint64
	maxBytes               uint64
	compact                bool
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
	err := t.update(instances)
	if err == errSoftwareTreeSize && !t.compact {
		// A cached position stream is optional. Retry with indexed leaves
		// and keep that layout until the scene is released.
		*t = softwareRayTree{compact: true, maxBytes: t.maxBytes, revision: t.revision, meshRevision: t.meshRevision, words: t.words[:0]}
		err = t.update(instances)
	}
	if err != nil {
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
	reuse := !changed && t.refits < 31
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
			if k.data == nil || k.data.softwareVertexCount() != int(id.vertexCount) || len(k.data.softwareIndices) != int(id.indexCount) {
				return errors.New("software ray mesh has no matching vertex and index snapshot")
			}
			m = &softwareMesh{key: k}
			t.meshes[k] = m
			t.order = append(t.order, m)
		}
		m.active = true
		p := softwarePlacement{m, item.model, item.mask}
		if n == len(t.placements) {
			reuse = false
			t.placements = append(t.placements, p)
			changed = true
		} else if p != t.placements[n] {
			reuse = reuse && p.mesh == t.placements[n].mesh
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
	reuse = reuse && n == len(t.placements)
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
		// Every placement still addresses the same mesh. The packed tree
		// has exactly the same length, so its links and IDs are intact.
		// Periodically repartition to bound the cost of separating movers.
		if reuse && !meshesChanged {
			t.words = t.words[:t.sceneOffset+n*32-8]
			if _, err := t.refit(t.sceneOffset); err != nil {
				return err
			}
			t.refits++
		} else if _, err := t.emit(t.scratch, nil); err != nil {
			return err
		} else {
			t.refits = 0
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
const softwareTriangleWords = 3 * 3 // three xyz positions

func (t *softwareRayTree) packMesh(m *softwareMesh) error {
	data := m.key.data
	vertexCount, indices := data.softwareVertexCount(), data.softwareIndices
	count := len(indices) / 3
	// At least ceil(count/4) leaves and one fewer branch nodes.
	minWords := uint64(vertexCount)*softwareVertexWords + uint64(len(indices)) + uint64(count) + 16*((uint64(count)+3)/4) - 8
	if !t.compact {
		minWords += uint64(count) * softwareTriangleWords
	}
	if !t.fits(minWords) {
		return errSoftwareTreeSize
	}
	t.words = slices.Grow(t.words, int(minWords))
	m.vertices = len(t.words)
	for i := range vertexCount {
		var v *Vertex
		if data.rigid != nil {
			r := &data.rigid[i]
			v = &Vertex{Position: r.position, Normal: r.normal, UV0: r.uv, Color: r.color}
		} else {
			v = &data.dynamic[i]
		}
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
			if id >= uint32(vertexCount) {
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
	b, err := t.emit(t.scratch, m)
	m.end, m.bounds = len(t.words), b
	return err
}

// Preorder header: lo.xyz, subtree word count, hi.xyz, leaf tag.
// A missed node jumps over all descendants. No traversal stack is
// allocated per invocation. Mesh leaves keep original primitive IDs.
func (t *softwareRayTree) emit(items []softwareBound, mesh *softwareMesh) (softwareBound, error) {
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
	t.words = append(t.words, 0, 0, 0, 0, 0, 0, 0, 0)
	if err := t.writeBounds(start, b); err != nil {
		return b, err
	}
	if mesh == nil && len(items) == 1 {
		t.words = append(t.words, make([]uint32, 16)...)
		t.words[start+3] = 24
		return b, t.writePlacement(start, b.id)
	} else if mesh != nil && len(items) <= 4 {
		extra := len(items)
		if !t.compact {
			extra += len(items) * softwareTriangleWords
		}
		if !t.fits(uint64(extra)) {
			return b, errSoftwareTreeSize
		}
		t.words[start+7] = uint32(len(items))
		for _, p := range items {
			t.words = append(t.words, p.id)
		}
		// Preserve the original ID list and skip links for indexed readers.
		// Traversal can now fetch all positions without dependent index and
		// vertex loads. Copy the exact posed bits used by hit shading.
		if !t.compact {
			for _, p := range items {
				first := mesh.indices + 3*int(p.id)
				for _, id := range t.words[first : first+3] {
					v := mesh.vertices + softwareVertexWords*int(id)
					t.words = append(t.words, t.words[v:v+3]...)
				}
			}
		}
	} else {
		axis, pivot := softwareSplit(items, lo, hi)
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
		if _, err := t.emit(items[:cut], mesh); err != nil {
			return b, err
		}
		if _, err := t.emit(items[cut:], mesh); err != nil {
			return b, err
		}
	}
	t.words[start+3] = uint32(len(t.words) - start)
	return b, nil
}

func (t *softwareRayTree) writeBounds(start int, b softwareBound) error {
	// Allow float32 rounding of the ray and transformed bounds, including
	// coplanar triangles whose exact box has zero thickness.
	for a := range 3 {
		pad := max(1, matrix.Abs(b.lo[a]), matrix.Abs(b.hi[a])) * (8.0 / (1 << 23))
		if !(pad <= math.MaxFloat32) {
			return errors.New("invalid software ray bounds")
		}
		t.words[start+a] = softwareWord(b.lo[a] - pad)
		t.words[start+4+a] = softwareWord(b.hi[a] + pad)
	}
	return nil
}

func (t *softwareRayTree) writePlacement(start int, id uint32) error {
	p := &t.placements[id]
	t.words[start+7] = id + 1
	t.words[start+8] = uint32(p.mesh.root)
	t.words[start+9] = uint32(p.mesh.vertices)
	t.words[start+10] = uint32(p.mesh.indices)
	t.words[start+11] = p.mask
	inv := p.model
	inv.Inverse()
	for col := range 4 {
		for row, v := range inv[4*col : 4*col+3] {
			if !(matrix.Abs(v) <= math.MaxFloat32) {
				return errors.New("invalid software ray transform")
			}
			t.words[start+12+3*col+row] = softwareWord(v)
		}
	}
	return nil
}

// Merge unpadded boxes bottom-up. Reusing the stored, padded bounds would
// expand ancestors on every refit and reduce traversal efficiency.
func (t *softwareRayTree) refit(start int) (softwareBound, error) {
	var b softwareBound
	if tag := t.words[start+7]; tag != 0 {
		b = t.scratch[tag-1]
		if err := t.writePlacement(start, b.id); err != nil {
			return b, err
		}
	} else {
		left := start + 8
		l, err := t.refit(left)
		if err != nil {
			return b, err
		}
		r, err := t.refit(left + int(t.words[left+3]))
		if err != nil {
			return b, err
		}
		b.lo, b.hi = matrix.Vec3Min(l.lo, r.lo), matrix.Vec3Max(l.hi, r.hi)
	}
	return b, t.writeBounds(start, b)
}

// Use the surface area heuristic to separate large overlapping bounds from
// small, densely packed geometry. Keep the midpoint for small subtrees and
// limit skew so outliers cannot produce an arbitrarily deep tree.
func softwareSplit(items []softwareBound, lo, hi matrix.Vec3) (int, matrix.Float) {
	span := hi.Subtract(lo)
	axis := 0
	for a := 1; a < 3; a++ {
		if span[a] > span[axis] {
			axis = a
		}
	}
	pivot := lo[axis] + span[axis]*0.5
	const bins = 8
	if len(items) < bins {
		return axis, pivot
	}
	best := matrix.Float(matrix.FloatMax)
	for a, width := range span {
		if !(width > 0 && width <= matrix.FloatMax) {
			continue
		}
		var bucket [bins]softwareBin
		scale := bins / width
		if !(scale <= matrix.FloatMax) {
			continue
		}
		for _, p := range items {
			i := min(bins-1, max(0, int((p.lo[a]+p.hi[a]-lo[a])*scale)))
			bucket[i].add(p, 1)
		}
		var left, right softwareBin
		var suffix [bins]matrix.Float
		for i := bins - 1; i > 0; i-- {
			right.add(bucket[i].bounds, bucket[i].n)
			suffix[i] = right.cost()
		}
		for i := 1; i < bins; i++ {
			left.add(bucket[i-1].bounds, bucket[i-1].n)
			if min(left.n, len(items)-left.n)*8 < len(items) {
				continue
			}
			if cost := left.cost() + suffix[i]; cost < best {
				best = cost
				axis, pivot = a, lo[a]+width*(matrix.Float(i)/bins)
			}
		}
	}
	return axis, pivot
}

type softwareBin struct {
	bounds softwareBound
	n      int
}

func (b *softwareBin) add(p softwareBound, n int) {
	if n == 0 {
		return
	}
	if b.n == 0 {
		b.bounds = p
	} else {
		b.bounds.lo = matrix.Vec3Min(b.bounds.lo, p.lo)
		b.bounds.hi = matrix.Vec3Max(b.bounds.hi, p.hi)
	}
	b.n += n
}

func (b *softwareBin) cost() matrix.Float {
	d := b.bounds.hi.Subtract(b.bounds.lo)
	return (d[0]*d[1] + d[1]*d[2] + d[2]*d[0]) * matrix.Float(b.n)
}
