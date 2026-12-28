package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

func validateCreationSettings(op Operation) error {
	if !validVector(op.SpanTarget) {
		return fmt.Errorf("invalid span target")
	}
	if len(op.PathTangents) != 0 {
		if op.Tool != "drawSpline" || len(op.PathTangents) != len(op.Points) {
			return fmt.Errorf("provide one tangent per Draw Spline point")
		}
		for _, v := range op.PathTangents {
			if !validVector(v) {
				return fmt.Errorf("invalid path tangent")
			}
		}
	}
	for _, field := range []struct{ key, value string }{
		{"opDrawMode", op.DrawMode}, {"opPlacement", op.Placement},
		{"opPathTarget", op.PathTarget}, {"opOffsetAlong", op.OffsetAlong},
		{"opFrameUp", op.FrameUp},
	} {
		if field.value != "" && !slices.Contains(ToolChoices(op.Tool, field.key), field.value) {
			return fmt.Errorf("invalid %s option %q", field.key, field.value)
		}
	}
	for _, x := range []matrix.Float{op.PathSpacing, op.FitTolerance, op.FrameWidth, op.StepSize, op.SnapDistance, op.SnapAngle, op.CornerAngle} {
		if !validNumber(x) || x < 0 {
			return fmt.Errorf("spacing, tolerance, width, step and angle must be finite and nonnegative")
		}
	}
	if op.SnapAngle > 90 || op.CornerAngle > 180 || op.MinSpan < 0 || op.MaxFitPoints < 0 || op.MaxFitPoints > MaxVertices {
		return fmt.Errorf("invalid angle, span size or fitting budget")
	}
	return nil
}

func placeSurface(m *Mesh, op Operation) error {
	center := op.Center
	switch op.Placement {
	case "origin":
		center = matrix.Vec3{}
	case "ground":
		center[1] = 0
	case "", "scene":
		if op.AlignNormal {
			if op.Normal.LengthSquared() == 0 {
				return fmt.Errorf("select a surface normal for alignment")
			}
			orient := matrix.QuatAngleBetween(matrix.Vec3Up(), op.Normal.Normal())
			rotate := matrix.QuaternionFromEuler(op.Rotation)
			for i, p := range m.Positions {
				m.Positions[i] = orient.MultiplyVec3(rotate.MultiplyVec3(p)).Add(center)
			}
			m.Pivot = center
			m.Normals = nil
			return nil
		}
	default:
		return fmt.Errorf("unknown placement %q", op.Placement)
	}
	return transformMesh(m, Operation{Delta: center, Rotation: op.Rotation})
}

func positionPivot(m *Mesh, op Operation) error {
	switch op.Mode {
	case "origin":
		m.Pivot = matrix.Vec3{}
	case "center", "top", "bottom", "left", "right", "front", "back":
		if len(m.Positions) == 0 {
			return fmt.Errorf("a bounds pivot needs a mesh")
		}
		lo, hi := m.Positions[0], m.Positions[0]
		for _, p := range m.Positions[1:] {
			lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
		}
		m.Pivot = lo.Add(hi).Scale(.5)
		switch op.Mode {
		case "top":
			m.Pivot[1] = hi[1]
		case "bottom":
			m.Pivot[1] = lo[1]
		case "left":
			m.Pivot[0] = lo[0]
		case "right":
			m.Pivot[0] = hi[0]
		case "front":
			m.Pivot[2] = lo[2]
		case "back":
			m.Pivot[2] = hi[2]
		}
	default:
		m.Pivot = op.Center
	}
	return nil
}

func bakeSurface(m *Mesh, op Operation) error {
	if op.SkipRotation {
		op.Rotation = matrix.Vec3{}
	}
	switch op.Mode {
	case "none":
		op.Scale = matrix.Vec3One()
	case "nonuniform":
		// Keep the sign of reflections. Remove the median absolute scale,
		// which leaves the dominant uniform factor out of the vertex buffer.
		if op.Scale != (matrix.Vec3{}) {
			factors := op.Scale
			for i, x := range factors {
				factors[i] = matrix.Abs(x)
			}
			slices.Sort(factors[:])
			if factors[1] == 0 {
				return fmt.Errorf("scale must be nonzero on all axes")
			}
			op.Scale = op.Scale.Shrink(factors[1])
		}
	}
	if err := transformMesh(m, op); err != nil {
		return err
	}
	if op.RecenterPivot {
		return positionPivot(m, Operation{Mode: "center"})
	}
	return nil
}

// cornerSpans splits a closed boundary at local turns. Retain the winding
// so snapping cannot accidentally fold two overlapping tiles together.
func cornerSpans(m *Mesh, degrees matrix.Float, visit func([]uint32)) error {
	if degrees == 0 {
		degrees = 135
	}
	if degrees < 0 || degrees > 180 {
		return fmt.Errorf("corner angle must be in [0,180]")
	}
	threshold := matrix.Cos(matrix.Deg2Rad(degrees))
	edges := borderEdges(m)
	next := make(map[uint32]uint32, len(edges))
	for _, e := range edges {
		if _, ok := next[e.a]; ok {
			return fmt.Errorf("branching edge at vertex %d", e.a+1)
		}
		next[e.a] = e.b
	}
	for _, e := range edges {
		if _, ok := next[e.a]; !ok {
			continue
		}
		var loop []uint32
		for v := e.a; ; {
			u, ok := next[v]
			if !ok {
				return fmt.Errorf("incomplete border loop")
			}
			loop = append(loop, v)
			delete(next, v)
			if u == e.a {
				break
			}
			v = u
		}
		n := len(loop)
		var corners []int
		for i, v := range loop {
			p := m.Positions[v]
			a, b := m.Positions[loop[(i+n-1)%n]].Subtract(p), m.Positions[loop[(i+1)%n]].Subtract(p)
			if a.Dot(b) > threshold*a.Length()*b.Length() {
				corners = append(corners, i)
			}
		}
		if len(corners) < 2 {
			visit(append(loop, loop[0]))
			continue
		}
		for i, j := range corners {
			end := corners[(i+1)%len(corners)]
			if end > j {
				visit(loop[j : end+1])
			} else {
				visit(append(loop[j:n:n], loop[:end+1]...))
			}
		}
	}
	return nil
}

// SnapTargetLines returns the endpoint pairs tested by rectangle snapping.
// Rendering the endpoints rather than subdivided edges keeps straight
// borders lightweight on dense terrain.
func SnapTargetLines(m *Mesh, cornerAngle matrix.Float) ([][2]matrix.Vec3, error) {
	var lines [][2]matrix.Vec3
	err := cornerSpans(m, cornerAngle, func(span []uint32) {
		if span[0] != span[len(span)-1] {
			lines = append(lines, [2]matrix.Vec3{m.Positions[span[0]], m.Positions[span[len(span)-1]]})
		}
	})
	return lines, err
}

// RectangleOutline avoids generating all grid vertices while moving
// the placement gizmo. An empty preview tool may have incomplete extents.
func RectangleOutline(op Operation) [4]matrix.Vec3 {
	width, depth := op.Size[0], op.Size[2]
	if op.Size == (matrix.Vec3{}) {
		width, depth = 2, 2
	}
	m, err := Grid(width, depth, 1, 1)
	if err != nil || placeSurface(&m, op) != nil {
		return [4]matrix.Vec3{}
	}
	return [4]matrix.Vec3{m.Positions[0], m.Positions[1], m.Positions[3], m.Positions[2]}
}

// Align a new rectangle to the best matching border. Match reversed
// endpoints, then map each edge vertex to the corresponding distance along
// the old border. The two grids need not have the same sample count.
func snapRectangle(m, part *Mesh, op Operation) error {
	angle, limit := op.SnapAngle, op.SnapDistance
	if angle == 0 {
		angle = 5
	}
	if limit == 0 {
		limit = 1
	}
	if angle < 0 || angle > 90 || limit < 0 {
		return fmt.Errorf("invalid boundary snap tolerances")
	}
	cos := matrix.Cos(matrix.Deg2Rad(angle))
	var sides [][]uint32
	if err := cornerSpans(part, 135, func(span []uint32) { sides = append(sides, span) }); err != nil {
		return err
	}
	var src, dst []uint32
	best := matrix.Inf(1)
	err := cornerSpans(m, op.CornerAngle, func(span []uint32) {
		a, b := m.Positions[span[len(span)-1]], m.Positions[span[0]]
		ab := b.Subtract(a)
		if ab.LengthSquared() == 0 {
			return
		}
		for _, side := range sides {
			c, d := part.Positions[side[0]], part.Positions[side[len(side)-1]]
			cd := d.Subtract(c)
			if ab.Dot(cd) < cos*ab.Length()*cd.Length() {
				continue
			}
			dist := max(a.Distance(c), b.Distance(d))
			if dist <= limit && dist < best {
				src, dst, best = side, span, dist
			}
		}
	})
	if err != nil || src == nil {
		return err
	}
	lengths := make([]matrix.Float, len(dst))
	for i := 1; i < len(dst); i++ {
		lengths[i] = lengths[i-1] + m.Positions[dst[i]].Distance(m.Positions[dst[i-1]])
	}
	j := 1
	for i := range src {
		t := matrix.Float(i) / matrix.Float(len(src)-1) * lengths[len(dst)-1]
		for j+1 < len(dst) && lengths[j] < t {
			j++
		}
		a, b := m.Positions[dst[j-1]], m.Positions[dst[j]]
		p := a
		if lengths[j] > lengths[j-1] {
			p = matrix.Vec3Lerp(a, b, (t-lengths[j-1])/(lengths[j]-lengths[j-1]))
		}
		part.Positions[src[len(src)-1-i]] = p
	}
	return nil
}
