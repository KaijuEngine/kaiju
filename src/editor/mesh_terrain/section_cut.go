// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// A triangle clipped by the six planes of a box has at most nine corners.
// Keep polygons intact until the final cell to avoid cutting new diagonals.
type sectionPolygon struct {
	ids [9]uint32
	n   int
}

func (p *sectionPolygon) add(id uint32) {
	// At the limits of position precision a rounded edge can lose convexity.
	// Track overflow so the caller can reject the cut without a partial mesh.
	if p.n < len(p.ids) {
		p.ids[p.n] = id
	}
	p.n++
}

type sectionCutter struct {
	mesh          *Mesh
	planes        [3][]matrix.Float
	stride        [3]int
	intersections [3]map[refinementEdge]uint32
	indices       []uint32
	sections      []int
}

// cutSectionGrid runs on a private copy of the imported surface. Cell IDs
// use the same X, Z, Y ordering as centroid partitioning. Faces lying on a
// plane belong to the positive cell. An empty axis stays in cell zero.
func cutSectionGrid(m *Mesh, lo, hi matrix.Vec3, counts [3]int) error {
	c := sectionCutter{
		mesh: m, stride: [3]int{1, counts[0] * counts[2], counts[0]},
		indices:  make([]uint32, 0, len(m.Indices)),
		sections: make([]int, 0, len(m.Indices)/3),
	}
	for axis, n := range counts {
		if n == 1 || lo[axis] == hi[axis] {
			continue
		}
		planes := make([]matrix.Float, n-1)
		last := lo[axis]
		for i := range planes {
			t := float64(i+1) / float64(n)
			planes[i] = matrix.Float((1-t)*float64(lo[axis]) + t*float64(hi[axis]))
			if planes[i] <= last || planes[i] >= hi[axis] {
				return fmt.Errorf("section cuts on %c exceed coordinate precision", 'X'+axis)
			}
			last = planes[i]
		}
		c.planes[axis] = planes
		c.intersections[axis] = make(map[refinementEdge]uint32)
	}
	for i := 0; i < len(m.Indices); i += 3 {
		p := sectionPolygon{n: 3}
		copy(p.ids[:], m.Indices[i:i+3])
		if err := c.cut(p, 0, 0); err != nil {
			return err
		}
	}
	m.Indices, m.Sections, m.Normals = c.indices, c.sections, nil
	return nil
}

func (c *sectionCutter) cut(p sectionPolygon, axis, section int) error {
	for axis < 3 && len(c.planes[axis]) == 0 {
		axis++
	}
	if axis == 3 {
		if len(c.sections)+p.n-2 > MaxTriangles {
			return fmt.Errorf("grid cut exceeds %d terrain triangles", MaxTriangles)
		}
		for i := 2; i < p.n; i++ {
			c.indices = append(c.indices, p.ids[0], p.ids[i-1], p.ids[i])
			c.sections = append(c.sections, section)
		}
		return nil
	}
	minimum := c.mesh.Positions[p.ids[0]][axis]
	maximum := minimum
	for _, id := range p.ids[1:p.n] {
		value := c.mesh.Positions[id][axis]
		minimum, maximum = min(minimum, value), max(maximum, value)
	}
	planes := c.planes[axis]
	cell, onPlane := slices.BinarySearch(planes, minimum)
	if onPlane {
		cell++
	}
	for cell < len(planes) && planes[cell] < maximum {
		plane := planes[cell]
		var low, high sectionPolygon
		prev := p.ids[p.n-1]
		for _, id := range p.ids[:p.n] {
			a, b := c.mesh.Positions[prev][axis], c.mesh.Positions[id][axis]
			if a < plane && b > plane || a > plane && b < plane {
				// Each edge is cut from low to high. Later planes intersect
				// the remaining sub-edge, with a different pair of indices.
				// Indexed seams retain separate UV, color and normal islands.
				key := refinementKey(prev, id)
				v, found := c.intersections[axis][key]
				if !found {
					if len(c.mesh.Positions) >= MaxVertices {
						return fmt.Errorf("grid cut exceeds %d terrain vertices", MaxVertices)
					}
					from, to := prev, id
					if a > b {
						from, to, a, b = to, from, b, a
					}
					t := (float64(plane) - float64(a)) / (float64(b) - float64(a))
					v = interpolateEdge(c.mesh, from, to, matrix.Float(t))
					c.mesh.Positions[v][axis] = plane
					c.intersections[axis][key] = v
				}
				low.add(v)
				high.add(v)
			}
			if c.mesh.Positions[id][axis] <= plane {
				low.add(id)
			}
			if c.mesh.Positions[id][axis] >= plane {
				high.add(id)
			}
			prev = id
		}
		if low.n < 3 || high.n < 3 || low.n > len(low.ids) || high.n > len(high.ids) {
			return fmt.Errorf("section cuts on %c exceed coordinate precision", 'X'+axis)
		}
		if err := c.cut(low, axis+1, section+cell*c.stride[axis]); err != nil {
			return err
		}
		p = high
		cell++
	}
	return c.cut(p, axis+1, section+cell*c.stride[axis])
}
