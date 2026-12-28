package mesh_terrain

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// A line includes both endpoints. A full revolution omits the duplicate
// endpoint. The same distance rules drive either axis of a grid.
type patternLine struct {
	count       int
	start, step matrix.Float
}

func layoutLine(spacing string, extent, step, packed matrix.Float, count int, centered, closed bool) (patternLine, error) {
	line := patternLine{}
	switch spacing {
	case "", "count":
		if count < 0 || count > MaxSections {
			return line, fmt.Errorf("invalid pattern count %d", count)
		}
		line.count = max(1, count)
		intervals := line.count - 1
		if closed {
			intervals++
		}
		if intervals > 0 {
			line.step = extent / matrix.Float(intervals)
		}
	case "packed", "step":
		if spacing == "packed" {
			step = packed
		}
		if step <= 0 || !validNumber(step) {
			return line, fmt.Errorf("pattern requires a positive step or packed dimension")
		}
		length := matrix.Abs(extent) / step
		if !validNumber(length) || length > MaxSections {
			return line, fmt.Errorf("pattern exceeds %d copies", MaxSections)
		}
		line.count = int(matrix.Floor(length)) + 1
		if closed {
			line.count = max(1, int(matrix.Ceil(length)))
		}
		line.step = step
		if extent < 0 {
			line.step = -step
		}
	default:
		return line, fmt.Errorf("unknown pattern spacing %q", spacing)
	}
	if centered {
		line.start = -matrix.Float(line.count-1) * line.step / 2
	}
	return line, nil
}

func patternAxes(op Operation) (int, int) {
	if op.Mode == "grid" || op.Mode == "radial" {
		switch op.PatternPlane {
		case "xy":
			return 0, 1
		case "yz":
			return 1, 2
		}
		return 0, 2
	}
	switch op.PatternAxis {
	case "y":
		return 1, 2
	case "z":
		return 2, 0
	}
	return 0, 1
}

func patternScale(v matrix.Vec3, uniform bool) matrix.Vec3 {
	if v == (matrix.Vec3{}) {
		return matrix.Vec3One()
	}
	if uniform {
		return matrix.NewVec3XYZ(v.X())
	}
	return v
}

type patternBox struct{ lo, hi matrix.Vec3 }

func patternBoxes(parts []Mesh, op Operation) []patternBox {
	boxes := make([]patternBox, 0, len(parts)+1)
	group := patternBox{matrix.Vec3Largest(), matrix.Vec3Largest().Negative()}
	rotation := matrix.QuaternionFromEuler(op.Rotation)
	scale := patternScale(op.Scale, op.PatternUniform)
	for _, part := range parts {
		lo, hi := matrix.Vec3Largest(), matrix.Vec3Largest().Negative()
		for _, p := range part.Positions {
			p = p.Subtract(part.Pivot)
			if !op.PatternIgnoreTransform {
				p = rotation.MultiplyVec3(p.Multiply(scale))
			}
			lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
		}
		boxes = append(boxes, patternBox{lo, hi})
		group.lo, group.hi = matrix.Vec3Min(group.lo, lo), matrix.Vec3Max(group.hi, hi)
	}
	pad := op.PatternPadding.Scale(.5)
	group.lo, group.hi = group.lo.Subtract(pad), group.hi.Add(pad)
	return append(boxes, group)
}

func patternLayout(op Operation, packed matrix.Vec3, u, v int) (patternLine, patternLine, error) {
	rows := patternLine{count: 1}
	if op.Mode == "radial" {
		if op.PatternRadius <= 0 || !validNumber(op.PatternRadius) {
			return patternLine{}, rows, fmt.Errorf("circular pattern needs a positive radius")
		}
		arc := op.PatternEnd - op.PatternStart
		if op.PatternStart == 0 && op.PatternEnd == 0 {
			arc = 360
		}
		// The circular tool measures the packed X width along the arc.
		angle := packed.X() / op.PatternRadius * (180 / math.Pi)
		line, err := layoutLine(op.PatternSpacing, arc, op.PatternStep, angle, op.Iterations, false, matrix.Abs(arc) == 360)
		line.start = op.PatternStart + op.PatternShift
		return line, rows, err
	}
	if op.Mode == "grid" {
		var err error
		rows, err = layoutLine(op.PatternRowSpacing, op.PatternRowExtent, op.PatternRowStep, packed[v], op.PatternRows, op.PatternRowsCentered, false)
		if err != nil {
			return patternLine{}, rows, err
		}
	}
	line, err := layoutLine(op.PatternSpacing, op.PatternExtent, op.PatternStep, packed[u], op.Iterations, op.PatternCentered, false)
	return line, rows, err
}

func validatePattern(op Operation) error {
	for _, v := range []matrix.Float{op.PatternExtent, op.PatternStep, op.PatternRowExtent, op.PatternRowStep, op.PatternStart, op.PatternEnd, op.PatternShift, op.PatternOffset} {
		if !validNumber(v) {
			return fmt.Errorf("non-finite pattern setting")
		}
	}
	for _, v := range []matrix.Vec3{op.PatternEndRotation, op.PatternEndDelta, op.PatternEndScale, op.PatternPadding, op.PatternJitterDelta, op.PatternJitterScale, op.PatternJitterRotation} {
		if !validVector(v) {
			return fmt.Errorf("non-finite pattern vector")
		}
	}
	for field, value := range map[string]string{
		"opPatternAxis": op.PatternAxis, "opPatternPlane": op.PatternPlane,
		"opPatternOutput": op.PatternOutput, "opPatternElements": op.PatternElements,
		"opPatternSpacing": op.PatternSpacing, "opPatternRowSpacing": op.PatternRowSpacing,
	} {
		if value != "" && !slices.Contains(ToolChoices(op.Tool, field), value) {
			return fmt.Errorf("invalid %s choice %q", field, value)
		}
	}
	return nil
}

// DrawPatternBounds visits the exact packed spacing envelopes used by
// the layout, including each section and the combined padded source.
func DrawPatternBounds(m *Mesh, op Operation, box func(matrix.Vec3, matrix.Vec3)) error {
	if box == nil || op.PatternSpacing == "" || op.PatternSpacing == "delta" || op.PatternSpacing != "packed" && (op.Mode != "grid" || op.PatternRowSpacing != "packed") {
		return nil
	}
	if op.Source != nil {
		if err := ValidateMesh(op.Source); err != nil {
			return err
		}
	}
	return walkPattern(m, op, box)
}

func placePattern(m *Mesh, op Operation) error {
	return walkPattern(m, op, nil)
}

// Source sections are the independently editable elements in a terrain
// snapshot. A single random section is selected per slot, or every section
// can be placed using either relative positions or individual pivots.
func walkPattern(m *Mesh, op Operation, box func(matrix.Vec3, matrix.Vec3)) error {
	if err := validatePattern(op); err != nil {
		return err
	}
	source := m
	if op.Source != nil {
		source = op.Source
	}
	if len(source.Indices) == 0 {
		return fmt.Errorf("empty pattern source")
	}
	parts := []Mesh{*source}
	if op.PatternElements == "each" || op.PatternElements == "random" {
		parts = Sections(source)
		if !op.PatternRelative {
			for i := range parts {
				lo, hi := shapeBounds(&parts[i])
				parts[i].Pivot = lo.Add(hi).Scale(.5)
			}
		}
	}
	u, v := patternAxes(op)
	var boxes []patternBox
	var packed matrix.Vec3
	if op.PatternSpacing == "packed" || op.Mode == "grid" && op.PatternRowSpacing == "packed" {
		boxes = patternBoxes(parts, op)
		group := boxes[len(boxes)-1]
		packed = group.hi.Subtract(group.lo)
	}
	line, rows, err := patternLayout(op, packed, u, v)
	if err != nil {
		return err
	}
	count := line.count * rows.count
	if count < 1 || count > MaxSections {
		return fmt.Errorf("pattern exceeds %d copies", MaxSections)
	}
	var tree *tinybvh.BVH
	if op.PatternProject && len(m.Indices) > 0 {
		tree, err = tinybvh.New(m.Positions, m.Indices, tinybvh.Options{})
		if err != nil {
			return err
		}
	}
	// Keep projection and candidate selection independent of copies added
	// earlier in this pass. No slot can project onto its own pattern.
	out := *m
	if op.PatternHide && op.Source == nil {
		out = Mesh{}
	} else if box == nil {
		// Joining channels replaces slice headers in the destination map.
		// Preserve the exact source lengths across every copy.
		out.Weights = maps.Clone(m.Weights)
	}
	base := nextSection(&out)
	pick := rand.New(rand.NewPCG(uint64(op.Seed), 0))
	rng := rand.New(rand.NewPCG(uint64(op.Seed), 1))
	jitter := func(amplitude matrix.Vec3) matrix.Vec3 {
		for i := range amplitude {
			amplitude[i] *= 2*matrix.Float(rng.Float64()) - 1
		}
		return amplitude
	}
	for slot := range count {
		t := matrix.Float(slot) / matrix.Float(max(1, count-1))
		pos := op.Center
		a := line.start + matrix.Float(slot%line.count)*line.step
		angle := matrix.Float(0)
		if op.Mode == "radial" {
			theta := a * (math.Pi / 180)
			pos[u] += op.PatternRadius * matrix.Cos(theta)
			pos[v] += op.PatternRadius * matrix.Sin(theta)
			if op.PatternOriented {
				angle = theta
			}
		} else {
			pos[u] += a
			pos[v] += rows.start + matrix.Float(slot/line.count)*rows.step
		}
		rotation, offset, scale := op.Rotation, op.Delta, patternScale(op.Scale, op.PatternUniform)
		if op.PatternMove {
			offset = matrix.Vec3Lerp(offset, op.PatternEndDelta, t)
		}
		if op.PatternRotate {
			rotation = matrix.Vec3Lerp(rotation, op.PatternEndRotation, t)
		}
		if op.PatternResize {
			scale = matrix.Vec3Lerp(scale, patternScale(op.PatternEndScale, op.PatternUniform), t)
		}
		rotation = rotation.Add(jitter(op.PatternJitterRotation))
		offset = offset.Add(jitter(op.PatternJitterDelta))
		scale = scale.Add(jitter(op.PatternJitterScale))
		if op.PatternUniform {
			scale = matrix.NewVec3XYZ(scale.X())
		}
		if scale[0] == 0 || scale[1] == 0 || scale[2] == 0 {
			return fmt.Errorf("pattern slot %d has zero scale", slot+1)
		}
		pos = pos.Add(offset)
		if tree != nil {
			hit, ok := tree.Intersect(tinybvh.Ray{Origin: pos, Direction: matrix.Vec3Down(), Limit: matrix.FloatMax})
			if ok {
				pos[1] += op.PatternOffset - hit.T
			}
		}
		if box != nil {
			// A very dense source can contain thousands of candidates.
			// Always show every slot, with a bounded number of inner boxes.
			group := boxes[len(boxes)-1]
			box(group.lo.Add(pos), group.hi.Add(pos))
			if len(parts)*count <= 2*MaxSections && (len(parts) > 1 || boxes[0] != group) {
				for _, b := range boxes[:len(parts)] {
					box(b.lo.Add(pos), b.hi.Add(pos))
				}
			}
			continue
		}
		id := base
		if op.PatternOutput != "combined" {
			id += slot
		}
		selected := parts
		if op.PatternElements == "random" {
			i := pick.IntN(len(parts))
			selected = parts[i : i+1]
		}
		for _, element := range selected {
			if len(element.Positions) > MaxVertices-len(out.Positions) || len(element.Indices) > 3*MaxTriangles-len(out.Indices) {
				return fmt.Errorf("pattern exceeds mesh limits")
			}
			part := element.Clone()
			if err := transformMesh(&part, Operation{Delta: pos.Subtract(part.Pivot), Rotation: rotation, Scale: scale}); err != nil {
				return err
			}
			if angle != 0 {
				c, s := matrix.Cos(angle), matrix.Sin(angle)
				for i, p := range part.Positions {
					x, y := p[u]-pos[u], p[v]-pos[v]
					part.Positions[i][u] = pos[u] + c*x - s*y
					part.Positions[i][v] = pos[v] + s*x + c*y
				}
			}
			if err := appendPart(&out, &part, id); err != nil {
				return err
			}
		}
	}
	if box == nil {
		*m = out
	}
	return nil
}
