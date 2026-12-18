package visual2d

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

const (
	MaxRigVertices = 65536
	MaxRigBones    = 512
	MaxBoneWeights = 4
)

func finitePoint(v matrix.Vec2) bool { return finite(v[0]) && finite(v[1]) }

// NewRigGrid tessellates the visible image into columns by rows cells.
// Vertices run from top left to bottom right in row-major order.
func NewRigGrid(id, layer, region string, size matrix.Vec2, columns, rows int) (RigMesh, error) {
	var m RigMesh
	if !ValidID(id) || (layer == "") == (region == "") || layer != "" && !ValidID(layer) || region != "" && !ValidID(region) {
		return m, errors.New("expected a mesh ID and exactly one layer or region ID")
	}
	if columns < 1 || rows < 1 || columns >= MaxRigVertices || rows >= MaxRigVertices || columns+1 > MaxRigVertices/(rows+1) {
		return m, fmt.Errorf("expected positive grid dimensions with at most %d vertices", MaxRigVertices)
	}
	if !finitePoint(size) || size[0] <= 0 || size[1] <= 0 {
		return m, errors.New("expected positive finite mesh size")
	}
	m = RigMesh{ID: id, Layer: layer, Region: region, Vertices: make([]matrix.Vec2, 0, (columns+1)*(rows+1)), Triangles: make([]uint32, 0, columns*rows*6)}
	for y := 0; y <= rows; y++ {
		for x := 0; x <= columns; x++ {
			m.Vertices = append(m.Vertices, matrix.Vec2{matrix.Float(x) / matrix.Float(columns) * size[0], matrix.Float(y) / matrix.Float(rows) * size[1]})
			if y < rows && x < columns {
				i := uint32(y*(columns+1) + x)
				j := i + uint32(columns+1)
				m.Triangles = append(m.Triangles, i, i+1, j, j, i+1, j+1)
			}
		}
	}
	return m, nil
}

func (m RigMesh) ValidateSize(size matrix.Vec2) error {
	if !finitePoint(size) || size[0] <= 0 || size[1] <= 0 {
		return errors.New("expected positive finite image size")
	}
	for i, v := range m.Vertices {
		if !(v[0] >= 0 && v[1] >= 0 && v[0] <= size[0] && v[1] <= size[1]) {
			return fmt.Errorf("mesh %q vertex %d outside visible image %v", m.ID, i, size)
		}
	}
	return nil
}

func (m RigMesh) checkTriangles(ids []uint32) error {
	if len(m.Vertices) < 3 || len(m.Vertices) > MaxRigVertices || len(ids) < 3 || len(ids)%3 != 0 || len(ids) > MaxRigVertices*6 {
		return errors.New("expected a triangle mesh with vertex indices in groups of three")
	}
	seen := make(map[[3]uint32]bool, len(ids)/3)
	for i := 0; i < len(ids); i += 3 {
		face := [3]uint32(ids[i : i+3])
		slices.Sort(face[:])
		if face[2] >= uint32(len(m.Vertices)) {
			return fmt.Errorf("triangle %d references missing vertex", i/3)
		}
		if seen[face] {
			return fmt.Errorf("duplicate triangle %d", i/3)
		}
		seen[face] = true
		a, b, c := m.Vertices[face[0]], m.Vertices[face[1]], m.Vertices[face[2]]
		ab, ac := b.Subtract(a), c.Subtract(a)
		area := ab[0]*ac[1] - ab[1]*ac[0]
		if !finite(area) || area == 0 {
			return fmt.Errorf("degenerate triangle %d", i/3)
		}
	}
	return nil
}

func (m *RigMesh) SetTriangles(ids []uint32) error {
	if err := m.checkTriangles(ids); err != nil {
		return err
	}
	m.Triangles = slices.Clone(ids)
	return nil
}

func (m *RigMesh) SetVertex(index int, pos matrix.Vec2) error {
	if index < 0 || index >= len(m.Vertices) || !finitePoint(pos) || pos[0] < 0 || pos[1] < 0 {
		return errors.New("invalid mesh vertex")
	}
	before := m.Vertices[index]
	m.Vertices[index] = pos
	if err := m.checkTriangles(m.Triangles); err != nil {
		m.Vertices[index] = before
		return err
	}
	return nil
}

// Reimport may move a layer or change its trim without changing its ID.
// Bone pivots stay in the shared canvas; update the mapping for each layer.
func (r *Rig) SyncOrigins(d SpriteDocument) {
	if r == nil {
		return
	}
	trims := make(map[string]matrix.Vec2, len(d.Regions))
	for _, reg := range d.Regions {
		trims[reg.ID] = matrix.Vec2FromArray(reg.Trim)
	}
	origins := make(map[string]matrix.Vec2, len(d.Layers))
	for _, l := range d.Layers {
		origins[l.ID] = l.Offset.Subtract(l.Pivot).Add(trims[l.Region])
	}
	for i, m := range r.Meshes {
		if o, ok := origins[m.Layer]; ok {
			r.Meshes[i].Origin = o
		}
	}
}

func normalized(row []BoneWeight) ([]BoneWeight, error) {
	out := make([]BoneWeight, 0, len(row))
	var sum matrix.Float
	for _, w := range row {
		if !ValidID(w.Bone) || !finite(w.Weight) || w.Weight < 0 {
			return nil, errors.New("invalid bone weight")
		}
		if w.Weight == 0 {
			continue
		}
		found := false
		for i, other := range out {
			if other.Bone == w.Bone {
				out[i].Weight += w.Weight
				found = true
				break
			}
		}
		if !found {
			if len(out) == MaxBoneWeights {
				return nil, fmt.Errorf("at most %d bones may influence a vertex", MaxBoneWeights)
			}
			out = append(out, w)
		}
		sum += w.Weight
	}
	if !finite(sum) {
		return nil, errors.New("weight sum overflow")
	}
	for i := range out {
		out[i].Weight /= sum
	}
	return out, nil
}

// Normalize merges repeated influences and drops erased strokes. Empty rows
// map directly to their bind vertices. An invalid edit leaves all rows intact.
func (m *RigMesh) Normalize() error {
	if len(m.Weights) == 0 {
		return nil
	}
	if len(m.Weights) != len(m.Vertices) {
		return errors.New("weight count must match vertex count")
	}
	weights := make([][]BoneWeight, len(m.Weights))
	for i, row := range m.Weights {
		n, err := normalized(row)
		if err != nil {
			return fmt.Errorf("vertex %d: %w", i, err)
		}
		weights[i] = n
	}
	m.Weights = weights
	return nil
}

// Paint sets an absolute influence, preserving the relative strengths of
// other bones. A fifth bone replaces the weakest previous influence.
func (m *RigMesh) Paint(vertex int, bone string, weight matrix.Float) error {
	if vertex < 0 || vertex >= len(m.Vertices) || !ValidID(bone) || !(weight >= 0 && weight <= 1) {
		return errors.New("expected vertex, bone and paint weight in [0,1]")
	}
	if len(m.Weights) == 0 {
		m.Weights = make([][]BoneWeight, len(m.Vertices))
	}
	if len(m.Weights) != len(m.Vertices) {
		return errors.New("weight count must match vertex count")
	}
	row, err := normalized(m.Weights[vertex])
	if err != nil {
		return err
	}
	row = slices.DeleteFunc(row, func(w BoneWeight) bool { return w.Bone == bone })
	if len(row) == MaxBoneWeights && weight > 0 {
		i := slices.Index(row, slices.MinFunc(row, func(a, b BoneWeight) int { return cmp.Compare(a.Weight, b.Weight) }))
		row = slices.Delete(row, i, i+1)
	}
	row, err = normalized(row)
	if err != nil {
		return err
	}
	if weight == 1 {
		row = nil
	}
	for i := range row {
		row[i].Weight *= 1 - weight
	}
	if weight > 0 {
		if len(row) == 0 {
			weight = 1
		}
		row = append(row, BoneWeight{bone, weight})
	}
	m.Weights[vertex] = row
	return nil
}

// AutoWeight uses inverse squared distance to each finite bone segment,
// keeping the four nearest. A joint lying on several bones shares them.
func (m *RigMesh) AutoWeight(bones []RigBone) error {
	if len(bones) == 0 || len(bones) > MaxRigBones {
		return errors.New("expected bones for automatic weighting")
	}
	seen := map[string]bool{}
	for _, b := range bones {
		if !ValidID(b.ID) || seen[b.ID] || !finitePoint(b.Pivot) || !finitePoint(b.End) || b.Pivot == b.End {
			return fmt.Errorf("invalid bone %q", b.ID)
		}
		seen[b.ID] = true
	}
	weights := make([][]BoneWeight, len(m.Vertices))
	for i, v := range m.Vertices {
		p := v.Add(m.Origin)
		row := make([]BoneWeight, 0, MaxBoneWeights)
		for _, b := range bones {
			axis := b.End.Subtract(b.Pivot)
			u := matrix.Clamp(matrix.Vec2Dot(p.Subtract(b.Pivot), axis)/matrix.Vec2Dot(axis, axis), 0, 1)
			delta := p.Subtract(b.Pivot.Add(axis.Scale(u)))
			distance := matrix.Vec2Dot(delta, delta)
			if !finite(distance) {
				return fmt.Errorf("invalid distance at vertex %d", i)
			}
			// Until normalized, Weight stores squared distance.
			w := BoneWeight{b.ID, distance}
			n, _ := slices.BinarySearchFunc(row, w, func(a, b BoneWeight) int {
				return cmp.Or(cmp.Compare(a.Weight, b.Weight), cmp.Compare(a.Bone, b.Bone))
			})
			if n == MaxBoneWeights {
				continue
			}
			if len(row) == MaxBoneWeights {
				row = row[:MaxBoneWeights-1]
			}
			row = slices.Insert(row, n, w)
		}
		nearest := row[0].Weight
		for j, w := range row {
			if w.Weight == 0 {
				row[j].Weight = 1
			} else {
				row[j].Weight = nearest / w.Weight
			}
		}
		weights[i], _ = normalized(row)
	}
	m.Weights = weights
	return nil
}
