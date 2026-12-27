package mesh_terrain

import (
	"fmt"
	"kaijuengine.com/matrix"
	"math"
	"slices"
)

func validateShapeOptions(op Operation) error {
	if op.ShapeVersion > 1 {
		return fmt.Errorf("unsupported primitive generator version %d", op.ShapeVersion)
	}
	for _, n := range []int{op.SegmentsY, op.ShapeSlices} {
		if n < 0 || n > 1024 {
			return fmt.Errorf("height subdivisions and slices must be between 0 and 1024")
		}
	}
	if op.Tool == "box" && (op.SegmentsX < 0 || op.SegmentsZ < 0 || op.SegmentsX > 1024 || op.SegmentsZ > 1024) {
		return fmt.Errorf("box subdivisions must be between 0 and 1024")
	}
	for _, value := range []matrix.Float{op.ShapeRadius, op.ShapeMinorRadius, op.ShapeLength, op.ShapeHeadLength, op.ShapeStep[0], op.ShapeStep[1], op.ShapeStep[2]} {
		if !validNumber(value) || value < 0 {
			return fmt.Errorf("shape dimensions must be finite and nonnegative")
		}
	}
	if !validNumber(op.ShapeAngle) || !validNumber(op.ShapeUVScale) {
		return fmt.Errorf("invalid shape angle or UV scale")
	}
	if op.ShapePivot != "" && !slices.Contains(ToolChoices(op.Tool, "opShapePivot"), op.ShapePivot) {
		return fmt.Errorf("invalid shape pivot %q", op.ShapePivot)
	}
	if op.ShapeGroups != "" && !slices.Contains(ToolChoices(op.Tool, "opShapeGroups"), op.ShapeGroups) {
		return fmt.Errorf("invalid shape grouping %q", op.ShapeGroups)
	}
	return nil
}

func shapeBounds(m *Mesh) (matrix.Vec3, matrix.Vec3) {
	lo, hi := m.Positions[0], m.Positions[0]
	for _, p := range m.Positions[1:] {
		lo = matrix.Vec3Min(lo, p)
		hi = matrix.Vec3Max(hi, p)
	}
	return lo, hi
}

func finishPrimitive(m *Mesh, op Operation) error {
	if op.ShapeGroups == "quad" && len(m.Sections) == 0 {
		m.Sections = make([]int, len(m.Indices)/3)
		for i := range m.Sections {
			m.Sections[i] = i / 2
		}
	}
	if op.SectionsX == 0 && op.SectionsY == 0 && op.SectionsZ == 0 && op.MaxTriangles == 0 && len(m.Sections) > 0 && slices.Max(m.Sections) >= MaxSections {
		return fmt.Errorf("shape exceeds %d groups, reduce subdivisions or use shape grouping", MaxSections)
	}
	centerStairs := op.ShapeVersion == 1 && op.Tool == "stairs" && (op.Mode == "curved" || op.Mode == "spiral")
	if op.ShapePivot == "top" || op.ShapePivot == "base" || op.ShapeWorldUV || centerStairs {
		lo, hi := shapeBounds(m)
		var offset matrix.Vec3
		if centerStairs {
			offset = lo.Add(hi).Scale(.5)
		}
		if op.ShapePivot == "top" {
			offset[1] = hi.Y()
		} else if op.ShapePivot == "base" {
			offset[1] = lo.Y()
		}
		for i, p := range m.Positions {
			if op.ShapeWorldUV {
				m.UVs[i] = matrix.Vec2{p.X() - lo.X(), p.Z() - lo.Z()}
			}
			m.Positions[i] = p.Subtract(offset)
		}
	}
	if op.ShapeUVScale != 0 && op.ShapeUVScale != 1 {
		for i, uv := range m.UVs {
			m.UVs[i] = uv.Scale(op.ShapeUVScale)
		}
	}
	return nil
}

// Emit the six boundary grids of an integer lattice. Matching edge and
// corner coordinates reuse vertices, including on a normalized cube sphere.
func subdividedBox(d [3]int, op Operation) (Mesh, error) {
	quads := 2 * (d[0]*d[1] + d[1]*d[2] + d[2]*d[0])
	if quads+2 > MaxVertices || quads > MaxTriangles/2 {
		return Mesh{}, fmt.Errorf("box exceeds mesh limits")
	}
	var m Mesh
	ids := make(map[[3]int]uint32, quads+2)
	vertex := func(key [3]int) uint32 {
		if i, ok := ids[key]; ok {
			return i
		}
		p := matrix.Vec3{}
		for a, v := range key {
			p[a] = matrix.Float(v)/matrix.Float(d[a]) - .5
		}
		if op.Tool == "sphere" {
			if op.ShapeVersion == 1 {
				// Spherified cube mapping reduces the diagonal stretching of
				// a radial projection, while sharing points across face edges.
				squared := p.Multiply(p).Scale(4)
				for axis := range p {
					u, v := squared[(axis+1)%3], squared[(axis+2)%3]
					p[axis] *= matrix.Sqrt(1 - (u+v)/2 + u*v/3)
				}
			}
			p = p.Normal().Scale(.5)
		}
		idx := uint32(len(m.Positions))
		ids[key] = idx
		m.Positions = append(m.Positions, p)
		m.UVs = append(m.UVs, matrix.Vec2{p.X() + .5, p.Z() + .5})
		return idx
	}
	for axis := range 3 {
		u, v := (axis+1)%3, (axis+2)%3
		for side := range 2 {
			point := func(x, y int) uint32 {
				key := [3]int{}
				key[axis], key[u], key[v] = side*d[axis], x, y
				return vertex(key)
			}
			for y := range d[v] {
				for x := range d[u] {
					a, b, c, e := point(x, y), point(x+1, y), point(x+1, y+1), point(x, y+1)
					if side == 0 {
						b, e = e, b
					}
					m.Indices = append(m.Indices, a, b, c, a, c, e)
					if op.ShapeGroups == "face" {
						id := axis*2 + side
						m.Sections = append(m.Sections, id, id)
					}
				}
			}
		}
	}
	return m, nil
}

// A rounded rectangle retains the full grid in its middle, with one extra
// strip on each side and a shared fan around each inset corner.
func roundedPlane(op Operation, size matrix.Vec3, nx, nz int) (Mesh, error) {
	w, h := size.X(), size.Z()
	r := op.ShapeRadius
	if r == 0 {
		r = min(w, h) / 8
	}
	if !op.ShapeExpand {
		r = min(r, min(w, h)*.499)
		w -= 2 * r
		h -= 2 * r
	}
	slices := op.ShapeSlices
	if slices == 0 {
		slices = 8
	}
	if nx <= 0 || nz <= 0 || nx > MaxVertices || nz > MaxVertices || (nx+3) > (MaxVertices-4*slices)/(nz+3) {
		return Mesh{}, fmt.Errorf("rounded rectangle exceeds mesh limits")
	}
	m, err := Grid(w, h, nx, nz)
	if err != nil {
		return Mesh{}, err
	}
	m.Normals = nil
	add := func(p matrix.Vec3) uint32 {
		m.Positions = append(m.Positions, p)
		return uint32(len(m.Positions) - 1)
	}
	tri := func(a, b, c uint32) {
		if m.Positions[b].Subtract(m.Positions[a]).Cross(m.Positions[c].Subtract(m.Positions[a])).Y() < 0 {
			b, c = c, b
		}
		m.Indices = append(m.Indices, a, b, c)
	}
	type endpoints struct{ center, x, z uint32 }
	var corners [4]endpoints
	for side := range 2 {
		for _, horizontal := range []bool{true, false} {
			count := nz
			if horizontal {
				count = nx
			}
			var prev, pad uint32
			for i := 0; i <= count; i++ {
				idx, axis := uint32(i*(nx+1)+side*nx), 0
				if horizontal {
					idx, axis = uint32(side*nz*(nx+1)+i), 2
				}
				p := m.Positions[idx]
				p[axis] += matrix.Float(2*side-1) * r
				next := add(p)
				if i > 0 {
					tri(prev, idx, next)
					tri(prev, next, pad)
				}
				if i == 0 || i == count {
					end := i / count
					if horizontal {
						corners[2*side+end].z = next
					} else {
						c := &corners[2*end+side]
						c.center, c.x = idx, next
					}
				}
				prev, pad = idx, next
			}
		}
	}
	if op.ShapeGroups == "quad" {
		m.Sections = make([]int, len(m.Indices)/3)
		for i := range m.Sections {
			m.Sections[i] = i / 2
		}
	}
	group := len(m.Sections) / 2
	for i, c := range corners {
		dx, dz := r*matrix.Float(2*(i%2)-1), r*matrix.Float(2*(i/2)-1)
		prev := c.x
		for j := 1; j <= slices; j++ {
			next := c.z
			if j < slices {
				angle := matrix.Float(j) * math.Pi / (2 * matrix.Float(slices))
				next = add(m.Positions[c.center].Add(matrix.Vec3{dx * matrix.Cos(angle), 0, dz * matrix.Sin(angle)}))
			}
			tri(c.center, prev, next)
			if op.ShapeGroups == "quad" {
				m.Sections = append(m.Sections, group)
				group++
			}
			prev = next
		}
	}
	m.UVs = make([]matrix.Vec2, len(m.Positions))
	for i, p := range m.Positions {
		m.UVs[i] = matrix.Vec2{.5 + p.X()/(w+2*r), .5 + p.Z()/(h+2*r)}
	}
	return m, nil
}

func buildStairs(op Operation, size matrix.Vec3, n int) (Mesh, error) {
	for axis, s := range op.ShapeStep {
		if s > 0 {
			if axis != 0 {
				s *= matrix.Float(n)
			}
			size[axis] = s
		}
	}
	var m Mesh
	if op.Mode == "floating" || op.Mode == "spiral" {
		for i := range n {
			part := stairMesh(1)
			for j, p := range part.Positions {
				for _, axis := range []int{1, 2} {
					p[axis] = (p[axis]+.5+matrix.Float(i))/matrix.Float(n) - .5
				}
				part.Positions[j] = p
			}
			if err := appendPart(&m, &part, i); err != nil {
				return Mesh{}, err
			}
		}
		m.Sections = nil
	} else {
		m = stairMesh(n)
	}
	if op.ShapeGroups == "face" || op.ShapeGroups == "quad" {
		m.Sections = make([]int, len(m.Indices)/3)
		// Consecutive triangle pairs span the risers, treads and base.
		// Linear stairs interleave the two triangulated side walls.
		group := 0
		for i := 0; i < len(m.Sections); {
			count := 1
			if i+1 < len(m.Sections) {
				a, b := m.Indices[i*3:i*3+3], m.Indices[i*3+3:i*3+6]
				shared := 0
				for _, v := range a {
					if slices.Contains(b, v) {
						shared++
					}
				}
				if shared == 2 {
					count = 2
				}
			}
			for j := range count {
				m.Sections[i+j] = group
			}
			i += count
			group++
		}
	}
	curved := op.Mode == "curved" || op.Mode == "spiral"
	angle, inner := op.ShapeAngle, op.ShapeRadius
	if curved {
		if angle == 0 {
			angle = 90
			if op.Mode == "spiral" {
				angle = 360
			}
		}
		if inner == 0 {
			inner = size.X() / 2
		}
		if matrix.Abs(angle) >= 180*matrix.Float(n) || op.Mode == "curved" && matrix.Abs(angle) > 360 {
			return Mesh{}, fmt.Errorf("use less than 180 degrees per step and at most 360 for curved stairs")
		}
		if angle < 0 {
			for i := 0; i < len(m.Indices); i += 3 {
				m.Indices[i], m.Indices[i+2] = m.Indices[i+2], m.Indices[i]
			}
		}
	}
	for i, p := range m.Positions {
		if !curved {
			m.Positions[i] = p.Multiply(size)
			continue
		}
		radius := inner + (p.X()+.5)*size.X()
		a := (p.Z() + .5) * angle * (math.Pi / 180)
		m.Positions[i] = matrix.Vec3{radius * matrix.Cos(a), p.Y() * size.Y(), radius * matrix.Sin(a)}
	}
	return m, nil
}
