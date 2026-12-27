package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// Check new selections at authoring time, including edits to hidden layers.
// Formerly unrecognized modes used the default behavior. Keep those files
// replayable and allow editing other fields without rewriting their mode.
func checkGeometryMode(op, prior Operation) error {
	if IsBrush(op.Tool) {
		return nil
	}
	if op.Mode != "" && (prior.Tool != op.Tool || prior.Mode != op.Mode) &&
		!slices.Contains(ToolChoices(op.Tool, "opMode"), op.Mode) {
		return fmt.Errorf("invalid %s mode %q", op.Tool, op.Mode)
	}
	if op.Tool == "boolean" && op.Source == nil && op.Cutter != "" &&
		!slices.Contains(ToolChoices(op.Tool, "opCutter"), op.Cutter) {
		return fmt.Errorf("invalid Boolean cutter %q", op.Cutter)
	}
	return nil
}

// Grid constructs an indexed XZ rectangle with nx by nz cells. Alternating
// diagonals avoid biasing sculpt and erosion stencils along a single diagonal.
func Grid(width, depth matrix.Float, nx, nz int) (Mesh, error) {
	if !(width > 0 && depth > 0) || matrix.IsInf(width, 0) || matrix.IsInf(depth, 0) {
		return Mesh{}, fmt.Errorf("terrain width and depth must be finite and positive")
	}
	if nx < 1 || nz < 1 || nx >= MaxVertices || nz >= MaxVertices ||
		(nx+1) > MaxVertices/(nz+1) || nx > MaxTriangles/2/nz {
		return Mesh{}, fmt.Errorf("invalid terrain grid %d x %d", nx, nz)
	}
	count := (nx + 1) * (nz + 1)
	m := Mesh{
		Positions: make([]matrix.Vec3, count),
		Normals:   make([]matrix.Vec3, count),
		UVs:       make([]matrix.Vec2, count),
		Indices:   make([]uint32, 0, nx*nz*6),
	}
	// Center integer coordinates before scaling. Subtracting .5 from a
	// rounded UV loses precision on narrow cells near the origin.
	dx, dz := width/matrix.Float(2*nx), depth/matrix.Float(2*nz)
	for z := 0; z <= nz; z++ {
		for x := 0; x <= nx; x++ {
			u, v := matrix.Float(x)/matrix.Float(nx), matrix.Float(z)/matrix.Float(nz)
			a := uint32(z*(nx+1) + x)
			m.Positions[a] = matrix.Vec3{matrix.Float(2*x-nx) * dx, 0, matrix.Float(2*z-nz) * dz}
			m.Normals[a] = matrix.Vec3Up()
			m.UVs[a] = matrix.Vec2{u, v}
			if x == nx || z == nz {
				continue
			}
			b := a + uint32(nx+1)
			if (x+z)%2 == 0 {
				m.Indices = append(m.Indices, a, b, b+1, a, b+1, a+1)
			} else {
				m.Indices = append(m.Indices, a, b, a+1, a+1, b, b+1)
			}
		}
	}
	return m, nil
}

func applyGeometry(m *Mesh, op Operation) error {
	if op.Selection != nil {
		if IsSectionEdit(op.Tool) {
			return applySectionSelection(m, op)
		}
		return op.Selection.apply(m, op)
	}
	switch op.Tool {
	case "editAttributes":
		return resetHardNormals(m, op)
	case "convert", "merge", "stitch":
		if op.Source != nil {
			part := op.Source.Clone()
			if err := transformMesh(&part, op); err != nil {
				return err
			}
			if err := appendGeometry(m, &part, op); err != nil {
				return err
			}
		} else if op.Tool == "convert" {
			return fmt.Errorf("convert requires a source mesh")
		}
		switch op.Tool {
		case "stitch":
			switch op.Mode {
			case "weldSpan":
				return weldSpans(m, op)
			case "fill":
				return fillBoundary(m, op.Center)
			case "bridge", "span":
				return bridgeBoundaries(m, op)
			default:
				return weldBoundary(m, op.Value)
			}
		case "merge":
			if op.Mode == "pair" || op.Mode == "pairWeld" {
				if op.Section == op.OtherSection || !slices.Contains(m.Sections, op.Section) || !slices.Contains(m.Sections, op.OtherSection) {
					return fmt.Errorf("choose two different existing sections")
				}
				if op.Mode == "pairWeld" {
					if err := weldBorders(m, op.Value, op.OtherSection, op.Section); err != nil {
						return err
					}
				}
				for i, id := range m.Sections {
					if id == op.OtherSection {
						m.Sections[i] = op.Section
					}
				}
				return nil
			}
			m.Sections = nil
			if op.Mode == "weld" {
				return weldBoundary(m, op.Value)
			}
		}
	case "expand":
		return expandMesh(m, op)
	case "split", "resection":
		if op.Tool == "resection" && op.WeldEdges {
			if err := weldBoundary(m, op.Value); err != nil {
				return err
			}
		}
		return partitionMesh(m, op)
	case "pivot":
		return positionPivot(m, op)
	case "transform":
		return bakeSurface(m, op)
	case "drawSpline":
		_, _, err := DrawnPath(m, op)
		return err
	case "duplicate", "pattern":
		return patternMesh(m, op)
	default:
		part, err := shapeMesh(op)
		if err != nil {
			return err
		}
		if op.Tool == "rectangle" && op.SnapBoundary && len(m.Indices) > 0 {
			if err := snapRectangle(m, &part, op); err != nil {
				return err
			}
		}
		if op.Tool == "rectangle" && op.SectionQuads {
			op.SectionsX, op.SectionsY, op.SectionsZ, op.MaxTriangles = 0, 0, 0, 0
		}
		return appendGeometry(m, &part, op)
	}
	return nil
}

// Pattern accumulates local rotation and scale from copy to copy. Specify
// translation independently to keep grid rows and ring radii stable.
func patternMesh(m *Mesh, op Operation) error {
	count := 1
	if op.Tool == "pattern" {
		if op.PatternSpacing != "" && op.PatternSpacing != "delta" {
			return placePattern(m, op)
		}
		count = max(op.Iterations, 1)
	} else {
		op.Mode = "linear"
	}
	source := m
	if op.Source != nil {
		source = op.Source
	}
	if len(source.Positions) == 0 || len(source.Indices) == 0 || count > MaxSections ||
		count > (MaxVertices-len(m.Positions))/len(source.Positions) ||
		count > (MaxTriangles*3-len(m.Indices))/len(source.Indices) {
		return fmt.Errorf("empty or oversized pattern")
	}
	part := source.Clone()
	id := nextSection(m)
	origin := source.Pivot
	columns := op.Segments
	if columns <= 0 {
		columns = int(matrix.Ceil(matrix.Sqrt(matrix.Float(count + 1))))
	}
	for i := range count {
		step := op
		switch op.Mode {
		case "", "linear":
		case "grid":
			// Reserve the origin for a source that remains in place.
			slot := i
			if source == m {
				slot++
			}
			row, col := matrix.Float(slot/columns), matrix.Float(slot%columns)
			dx, dy, dz := op.Delta.XYZ()
			if dz == 0 {
				dz = dx
			}
			target := origin.Add(matrix.Vec3{col * dx, row * dy, row * dz})
			step.Delta = target.Subtract(part.Pivot)
		case "radial":
			yaw := 360 / matrix.Float(count)
			q := matrix.QuaternionFromEuler(matrix.Vec3{0, yaw * matrix.Float(i), 0})
			target := op.Center.Add(q.MultiplyVec3(op.Delta))
			step.Delta = target.Subtract(part.Pivot)
			if i > 0 {
				step.Rotation[1] += yaw
			}
		default:
			return fmt.Errorf("unknown pattern mode %q", op.Mode)
		}
		if err := transformMesh(&part, step); err != nil {
			return err
		}
		if err := appendPart(m, &part, id+i); err != nil {
			return err
		}
	}
	return nil
}

// Partition only the newly introduced geometry. Its IDs must not collide
// with earlier sections or require reordering already-authored faces.
func appendGeometry(m, part *Mesh, op Operation) error {
	id := nextSection(m)
	// A whole-mesh merge drops every section, including the imported ones.
	// Retained settings from pair mode must not block this operation.
	partition := op.Tool != "merge" || op.Mode == "pair" || op.Mode == "pairWeld"
	if partition && (op.SectionsX != 0 || op.SectionsY != 0 || op.SectionsZ != 0 || op.MaxTriangles != 0) {
		if err := partitionMesh(part, op); err != nil {
			return err
		}
	} else if !partition {
		part.Sections = nil
	} else if id != 0 && len(part.Sections) > 0 {
		// Section IDs on a converted mesh are authored values. Reassign
		// only collisions, never offset unrelated faces of the source.
		resolveSectionIDs(m, part, id)
		id = 0
	}
	if len(m.Indices) == 0 && len(m.Weights) == 0 {
		// Shapes and converted assets are private snapshots. Transfer the
		// first surface directly without copying its entire vertex buffer.
		if len(part.Sections) == 0 {
			part.Sections = make([]int, len(part.Indices)/3)
		}
		*m = *part
		return nil
	}
	if err := appendPart(m, part, id); err != nil {
		return err
	}
	start := len(m.Sections) - len(part.Sections)
	for i, section := range part.Sections {
		m.Sections[start+i] += section
	}
	return nil
}

// The imported mesh is a private copy. Reserve its free IDs before
// assigning replacements in face order so later faces keep their IDs.
func resolveSectionIDs(m, part *Mesh, next int) {
	ids := make(map[int]int)
	if len(m.Sections) == 0 {
		ids[0] = -1
	}
	for _, section := range m.Sections {
		ids[section] = -1
	}
	for _, section := range part.Sections {
		if _, reserved := ids[section]; !reserved {
			ids[section] = section
		}
	}
	for face, section := range part.Sections {
		if ids[section] < 0 {
			// Each validated input has at most MaxSections distinct
			// IDs, leaving plenty of space even for sparse IDs.
			next %= MaxTriangles + 1
			for {
				if _, reserved := ids[next]; !reserved {
					break
				}
				next = (next + 1) % (MaxTriangles + 1)
			}
			ids[section] = next
			next++
		}
		part.Sections[face] = ids[section]
	}
}

func transformMesh(m *Mesh, op Operation) error {
	scale := op.Scale
	if scale == (matrix.Vec3{}) {
		scale = matrix.Vec3One()
	}
	if scale[0] == 0 || scale[1] == 0 || scale[2] == 0 {
		return fmt.Errorf("scale must be nonzero on all axes")
	}
	q := matrix.QuaternionFromEuler(op.Rotation)
	pivot := m.Pivot.Add(op.Delta)
	for i, p := range m.Positions {
		m.Positions[i] = q.MultiplyVec3(p.Subtract(m.Pivot).Multiply(scale)).Add(pivot)
	}
	m.Pivot = pivot
	if scale[0]*scale[1]*scale[2] < 0 {
		for i := 0; i < len(m.Indices); i += 3 {
			m.Indices[i], m.Indices[i+2] = m.Indices[i+2], m.Indices[i]
		}
	}
	m.Normals = nil
	return nil
}

func nextSection(m *Mesh) int {
	if len(m.Indices) == 0 {
		return 0
	}
	if len(m.Sections) == 0 {
		return 1
	}
	return slices.Max(m.Sections) + 1
}

// A missing channel is promoted to dense storage only when one of the
// joined meshes uses it. Unpainted vertices are white with zero weights.
func joinChannel[T any](a, b []T, n, k int, fallback T) []T {
	if len(a)+len(b) == 0 {
		return nil
	}
	if len(a) == 0 {
		a = make([]T, n, n+k)
		for i := range a {
			a[i] = fallback
		}
	}
	if len(b) != 0 {
		return append(a, b...)
	}
	a = slices.Grow(a, k)
	for range k {
		a = append(a, fallback)
	}
	return a
}

func appendPart(m, part *Mesh, id int) error {
	n, k := len(m.Positions), len(part.Positions)
	if n+k > MaxVertices || len(m.Indices)+len(part.Indices) > MaxTriangles*3 {
		return fmt.Errorf("mesh exceeds terrain limits")
	}
	if id < 0 || id > MaxTriangles {
		return fmt.Errorf("no more section IDs available, resection before appending")
	}
	if n == 0 {
		m.Pivot = part.Pivot
	}
	if len(m.Sections) == 0 && len(m.Indices) > 0 {
		m.Sections = make([]int, len(m.Indices)/3)
	}
	m.Sections = slices.Grow(m.Sections, len(part.Indices)/3)
	for range len(part.Indices) / 3 {
		m.Sections = append(m.Sections, id)
	}
	m.Positions = append(m.Positions, part.Positions...)
	m.Normals = nil
	m.Colors = joinChannel(m.Colors, part.Colors, n, k, matrix.ColorWhite())
	m.NormalGroups = joinChannel(m.NormalGroups, part.NormalGroups, n, k, uint32(0))
	m.UVs = joinChannel(m.UVs, part.UVs, n, k, matrix.Vec2{})
	if len(part.Weights) > 0 && m.Weights == nil {
		m.Weights = make(map[string][]matrix.Float)
	}
	for name := range part.Weights {
		if _, ok := m.Weights[name]; !ok {
			m.Weights[name] = nil
		}
	}
	for name, weights := range m.Weights {
		m.Weights[name] = joinChannel(weights, part.Weights[name], n, k, matrix.Float(0))
	}
	m.Indices = slices.Grow(m.Indices, len(part.Indices))
	for _, i := range part.Indices {
		m.Indices = append(m.Indices, uint32(n)+i)
	}
	return nil
}
