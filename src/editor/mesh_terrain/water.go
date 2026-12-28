package mesh_terrain

import (
	"fmt"
	"strings"
	"uuid"

	"kaijuengine.com/matrix"
)

// WaterSurface is a derived, independently renderable mesh. Never include
// water in the solid BVH, the foliage sampler or terrain collision.
type WaterSurface struct {
	ID, Name, Material string
	Mesh               Mesh
}

type waterBodies struct {
	ids      map[string]int
	surfaces []WaterSurface
}

// Copies must never inherit the Stage attachments of the original water.
func resetWaterIDs(l *Layer) {
	for i := range l.Operations {
		if l.Operations[i].Tool == "water" {
			l.Operations[i].WaterID = uuid.NewV4().String()
		}
	}
	for i := range l.Children {
		resetWaterIDs(&l.Children[i])
	}
}

func waterChannel(op Operation) string {
	if op.Channel == "" {
		return "Water"
	}
	return op.Channel
}

func checkWater(op Operation) error {
	if err := checkModifierSettings(&op); err != nil {
		return err
	}
	switch op.Mode {
	case "", "river", "lake", "ocean":
	default:
		return fmt.Errorf("choose river, lake or ocean")
	}
	if !validVector(op.WaterProfile()) || !validNumber(op.WaterBank) || min(op.WaterWidth, op.WaterDepth, op.WaterBank) < 0 {
		return fmt.Errorf("use finite water settings and nonnegative width, depth and bank")
	}
	if !validVector(matrix.Vec3{op.WaterRamp, op.WaterEdge, op.WaterShelf}) || !validNumber(op.WaterAngle) || min(op.WaterRamp, op.WaterEdge, op.WaterShelf, op.WaterAngle) < 0 || op.WaterAngle >= 90 {
		return fmt.Errorf("use nonnegative bank offsets and ramp with an angle below 90 degrees")
	}
	if len(op.WaterKnots) > 0 {
		if len(op.WaterKnots) != len(op.Points) || op.PathLabel != "" {
			return fmt.Errorf("supply one water profile per local point, or clear profiles to use a linked path")
		}
		for _, p := range op.WaterKnots {
			if !validVector(p) || p.X() <= 0 || p.Y() < 0 {
				return fmt.Errorf("water knots need a positive width, nonnegative depth and finite speed")
			}
		}
	}
	return nil
}

// WaterProfile returns the full width, depth and signed along-path velocity
// for knots that do not have individual settings.
func (op Operation) WaterProfile() matrix.Vec3 {
	return matrix.Vec3{op.WaterWidth, op.WaterDepth, op.WaterSpeed}
}

func (op Operation) waterKnot(i int) matrix.Vec3 {
	if len(op.WaterKnots) == 0 || op.Mode == "lake" || op.Mode == "ocean" {
		return op.WaterProfile()
	}
	steps := matrix.Float(max(1, min(64, op.Segments)))
	t := matrix.Float(i) / steps
	k := int(t)
	return matrix.Vec3Lerp(op.WaterKnots[k], op.WaterKnots[min(k+1, len(op.WaterKnots)-1)], t-matrix.Float(k))
}

func (b *waterBodies) apply(m *Mesh, op Operation) error {
	if op.Mode == "" {
		op.Mode = "river"
	}
	surface := Mesh{Weights: map[string][]matrix.Float{"Depth": nil, "FlowX": nil, "FlowZ": nil}}
	var err error
	if op.Mode == "ocean" {
		if min(op.Size.X(), op.Size.Z()) <= 0 {
			return fmt.Errorf("use positive ocean size X and Z")
		}
		x, z := op.Size.X()/2, op.Size.Z()/2
		points := []matrix.Vec3{{-x, 0, -z}, {-x, 0, z}, {x, 0, z}, {x, 0, -z}}
		for i := range points {
			points[i] = points[i].Add(op.Center)
		}
		err = op.flatWater(&surface, points)
	} else {
		path, e := newModifierPath(op)
		if e != nil {
			return e
		}
		if path.closed {
			err = op.flatWater(&surface, path.points)
		} else {
			err = op.riverWater(&surface, path.points)
		}
		if err == nil {
			err = op.carveWater(m, path)
		}
	}
	if err != nil {
		return err
	}
	surface.RecalculateNormals()
	if err := ValidateMesh(&surface); err != nil {
		return err
	}
	name := strings.TrimSpace(op.Label)
	if name == "" {
		name = strings.ToUpper(op.Mode[:1]) + op.Mode[1:]
	}
	// Imported documents and copied layers can contain repeated IDs.
	b.ids[op.WaterID]++
	id := fmt.Sprintf("%s/%d", op.WaterID, b.ids[op.WaterID])
	b.surfaces = append(b.surfaces, WaterSurface{ID: id, Name: name, Material: op.WaterMaterial, Mesh: surface})
	return nil
}

func (op Operation) waterVertex(m *Mesh, velocity matrix.Vec3, depth matrix.Float) {
	m.Weights["Depth"] = append(m.Weights["Depth"], depth)
	m.Weights["FlowX"] = append(m.Weights["FlowX"], velocity.X())
	m.Weights["FlowZ"] = append(m.Weights["FlowZ"], velocity.Z())
	m.Colors = append(m.Colors, op.waterColor(velocity, depth))
}

func (op Operation) waterColor(velocity matrix.Vec3, depth matrix.Float) matrix.Color {
	d := float32(matrix.Clamp(depth/16, 0, 1))
	if op.WaterMaterial == "" {
		return matrix.Color{.04, .29 - .15*d, .36 - .1*d, 1}
	}
	// A normalized color survives GLB export. A material graph can recover
	// horizontal velocity with (RG - .5) * 32 and depth with B * 16.
	return matrix.Color{
		float32(matrix.Clamp(.5+velocity.X()/32, 0, 1)),
		float32(matrix.Clamp(.5+velocity.Z()/32, 0, 1)),
		d, 1,
	}
}

func (op Operation) flatWater(m *Mesh, points []matrix.Vec3) error {
	if len(points) > 4096 {
		return fmt.Errorf("lake supports up to 4096 shoreline samples")
	}
	loop := make([]uint32, len(points))
	for i, p := range points {
		loop[i] = uint32(i)
		p[1] = points[0].Y()
		m.Positions = append(m.Positions, p)
		m.UVs = append(m.UVs, p.XZ())
		op.waterVertex(m, matrix.Vec3{}, op.WaterDepth)
	}
	if err := fillLoop(m, loop); err != nil {
		return fmt.Errorf("invalid shoreline: %w", err)
	}
	for i := 0; i < len(m.Indices); i += 3 {
		a, b, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
		if b.Subtract(a).Cross(c.Subtract(a)).Y() < 0 {
			m.Indices[i+1], m.Indices[i+2] = m.Indices[i+2], m.Indices[i+1]
		}
	}
	return nil
}

func (op Operation) riverWater(m *Mesh, points []matrix.Vec3) error {
	if len(points) > MaxVertices/2 {
		return fmt.Errorf("too many river samples")
	}
	length := matrix.Float(0)
	direction := func(a, b int) matrix.Vec3 {
		t := points[b].Subtract(points[a])
		t[1] = 0
		if t.LengthSquared() == 0 {
			return matrix.Vec3{}
		}
		return t.Normal()
	}
	for i, p := range points {
		settings := op.waterKnot(i)
		before, after := direction(max(i-1, 0), i), direction(i, min(i+1, len(points)-1))
		if (i > 0 && before.IsZero()) || before.Add(after).LengthSquared() < .0001 || settings.X() <= 0 {
			return fmt.Errorf("river point %d needs distinct XZ positions, positive width and no reversal", i+1)
		}
		tangent := before.Add(after).Normal()
		// A bounded miter keeps the width through a bend without an
		// unbounded spike on hairpin turns.
		side := tangent.Cross(matrix.Vec3Up()).Scale(.5 * settings.X() / max(.5, tangent.Dot(before), tangent.Dot(after)))
		if i > 0 {
			length += p.Distance(points[i-1])
		}
		m.Positions = append(m.Positions, p.Subtract(side), p.Add(side))
		m.UVs = append(m.UVs, matrix.Vec2{0, length}, matrix.Vec2{1, length})
		for range 2 {
			op.waterVertex(m, tangent.Scale(settings.Z()), settings.Y())
		}
		if i > 0 {
			a := uint32(2*i - 2)
			m.Indices = append(m.Indices, a, a+1, a+2, a+2, a+1, a+3)
		}
	}
	return nil
}

func shoreCoverage(distance, width, edge matrix.Float) matrix.Float {
	if distance <= edge {
		return 1
	}
	if distance >= width+edge {
		return 0
	}
	return brushWeight((distance-edge)/width, 1, "")
}

func (op Operation) carveWater(m *Mesh, path modifierPath) error {
	if m.Weights == nil {
		m.Weights = make(map[string][]matrix.Float)
	}
	ch := waterChannel(op)
	mask := m.Weights[op.Mask]
	weights := m.Weights[ch]
	if weights == nil {
		weights = make([]matrix.Float, len(m.Positions))
		m.Weights[ch] = weights
	}
	outputs, err := outputWriters(m, nil, &op)
	if err != nil {
		return err
	}
	rampWidth := op.WaterRamp
	if rampWidth == 0 {
		rampWidth = op.WaterBank
	}
	slope := matrix.Tan(matrix.Deg2Rad(op.WaterAngle))
	outer := op.WaterBank + op.WaterEdge
	for _, out := range outputs {
		outer = max(outer, out.WaterBank+out.WaterEdge)
	}
	for i, p := range m.Positions {
		dist, level, k, t, inside := path.closest(p)
		depth, ramp := op.WaterDepth, rampWidth
		if path.closed {
			level = path.points[0].Y()
			if inside {
				dist = -dist
			}
		} else {
			settings := matrix.Vec3Lerp(op.waterKnot(k), op.waterKnot(k+1), t)
			half := settings.X() * .5
			dist -= half
			depth, ramp = settings.Y(), min(max(0, half-op.WaterShelf), rampWidth)
		}
		bank := op.WaterBank
		if slope > 0 {
			bank = matrix.Abs(p.Y()-level) / slope
		}
		if dist > max(outer, bank+op.WaterEdge) || !op.inReach(p.Y()-level) {
			continue
		}
		maskWeight := matrix.Float(1)
		if mask != nil {
			maskWeight = op.maskFactor(mask[i])
		}
		if dist > 0 || op.WaterShelf > 0 && -dist <= op.WaterShelf {
			depth = 0
		} else if ramp > 0 {
			depth *= matrix.Clamp((-dist-op.WaterShelf)/ramp, 0, 1)
		}
		// Keep the deeper bed and strongest wetness where bodies overlap.
		m.Positions[i][1] = matrix.Lerp(p.Y(), min(p.Y(), level-depth), maskWeight*shoreCoverage(dist, bank, op.WaterEdge))
		coverage := maskWeight * shoreCoverage(dist, op.WaterBank, op.WaterEdge)
		weights[i] = max(weights[i], coverage)
		for j := range outputs {
			out := &outputs[j]
			factor := coverage
			if out.WaterBank != 0 || out.WaterEdge != 0 {
				factor = maskWeight * shoreCoverage(dist, out.WaterBank, out.WaterEdge)
			}
			if out.Source == "coverage" && (out.Blend == "" || out.Blend == "max") {
				// Maximize coverage itself. Repeating the same body must
				// not build up partial mask values on its banks.
				if out.Opacity != nil {
					factor *= *out.Opacity
				}
				coverageWriter := *out
				coverageWriter.Source, coverageWriter.Blend, coverageWriter.Opacity = "sample", "max", nil
				if factor > 0 {
					coverageWriter.write(m, i, factor, 1, [3]uint32{}, matrix.Vec3{})
				}
			} else if factor > 0 {
				out.write(m, i, depth, factor, [3]uint32{}, matrix.Vec3{})
			}
		}
	}
	m.RecalculateNormals()
	return ValidateMesh(m)
}
