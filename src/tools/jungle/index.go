package jungle

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

type cell struct {
	first, end int
	bounds     geometry.AABB
}

type Index struct {
	cells   []cell
	objects []object
	first   []matrix.Mat4
}

type object struct {
	center, extent matrix.Vec3
	mesh           uint32
	placement      uint32
}

func (idx *Index) FirstTransform(mesh int) matrix.Mat4 { return idx.first[mesh] }

func model(b []byte) matrix.Mat4 {
	// Disk rows -> Kaiju column-major affine matrix.
	m := matrix.Mat4Identity()
	for i := range 3 {
		for j := range 4 {
			m[j*4+i] = number(b[(4*i+j)*4:])
		}
	}
	return m
}

func worldBounds(m matrix.Mat4, box geometry.AABB) (matrix.Vec3, matrix.Vec3) {
	var center, extent matrix.Vec3
	for i := range 3 {
		center[i] = m[12+i]
		for j := range 3 {
			x := m[4*j+i]
			center[i] += x * box.Center[j]
			extent[i] += matrix.Abs(x) * box.Extent[j]
		}
	}
	return center, extent
}

// Index consumes placements sequentially, retaining compact world bounds for
// the CPU reference benchmark. No gameplay entities or per-placement pointers.
func (s *Scene) Index() (*Index, error) {
	cells, err := os.ReadFile(filepath.Join(s.root, "cells.bin"))
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(s.root, "instances.bin"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	idx := &Index{cells: make([]cell, s.Totals.Cells), objects: make([]object, s.Totals.Instances), first: make([]matrix.Mat4, len(s.Meshes))}
	boxes := make([]geometry.AABB, len(s.Meshes))
	counts := make([]int, len(boxes))
	for i, m := range s.Meshes {
		boxes[i] = geometry.AABBFromMinMax(m.Low, m.High)
	}
	buf := make([]byte, 52*8192)
	at := 0
	for i := range idx.cells {
		b := cells[i*40:]
		n := int(binary.LittleEndian.Uint32(b[12:]))
		if n < 1 || n > len(idx.objects)-at {
			return nil, fmt.Errorf("bad cell %d", i)
		}
		lo, hi := vec(b[16:]), vec(b[28:])
		idx.cells[i] = cell{at, at + n, geometry.AABBFromMinMax(lo, hi)}
		at += n
	}
	if at != len(idx.objects) {
		return nil, fmt.Errorf("cell count mismatch")
	}
	for i := 0; i < at; {
		n := min(at-i, len(buf)/52)
		if _, err = f.ReadAt(buf[:n*52], int64(i)*52); err != nil {
			return nil, err
		}
		for j := range n {
			b := buf[j*52:]
			id := binary.LittleEndian.Uint32(b)
			if uint64(id) >= uint64(len(boxes)) {
				return nil, fmt.Errorf("invalid mesh at placement %d", i+j)
			}
			m := model(b[4:])
			if counts[id] == 0 {
				idx.first[id] = m
			}
			counts[id]++
			center, extent := worldBounds(m, boxes[id])
			idx.objects[i+j] = object{center, extent, id, uint32(i + j)}
		}
		i += n
	}
	for i, m := range s.Meshes {
		if counts[i] != m.Placements {
			return nil, fmt.Errorf("placement count mismatch for %s", m.Name)
		}
	}
	return idx, nil
}

type Visibility struct {
	Cells, Candidates, Visible int
	Triangles                  int64
}

// Cull counts conservative frustum survivors, before occlusion or refinement.
// Passing false skips the cell test for a brute-force reference.
func (idx *Index) Cull(scene *Scene, f geometry.Frustum, useCells bool) Visibility {
	var v Visibility
	for i := range idx.cells {
		cell := &idx.cells[i]
		if useCells && !cell.bounds.IntersectsFrustum(f) {
			continue
		}
		v.Cells++
		v.Candidates += cell.end - cell.first
		for _, o := range idx.objects[cell.first:cell.end] {
			box := geometry.NewAABB(o.center, o.extent)
			if box.IntersectsFrustum(f) && scene.Meshes[o.mesh].Triangles > 0 {
				v.Visible++
				v.Triangles += int64(scene.Meshes[o.mesh].Triangles)
			}
		}
	}
	return v
}
