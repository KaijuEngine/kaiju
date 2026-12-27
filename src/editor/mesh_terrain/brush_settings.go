package mesh_terrain

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"kaijuengine.com/matrix"
)

func IsHeightBrush(tool string) bool {
	switch tool {
	case "heightSculpt", "heightSmooth", "heightFlatten", "slopeErode":
		return true
	}
	return false
}

func (b BrushOptions) validateStroke() error {
	switch b.Stroke {
	case "", "spacing", "dots", "airbrush":
	default:
		return fmt.Errorf("unknown stroke type %q", b.Stroke)
	}
	switch b.Filter {
	case "", "none", "component", "section":
	default:
		return fmt.Errorf("unknown brush filter %q", b.Filter)
	}
	switch b.MoveAxis {
	case "", "xyz", "x", "y", "z", "xy", "xz", "yz":
	default:
		return fmt.Errorf("unknown movement axes %q", b.MoveAxis)
	}
	for _, x := range [...]matrix.Float{b.Spacing, b.RayDensity, b.Flow, b.Lazy, b.AdaptiveSize, b.AlphaAngle, b.AlphaRandom, b.ShiftStrength, b.ShiftFalloff, b.Depth} {
		if !validNumber(x) {
			return fmt.Errorf("invalid brush setting")
		}
	}
	if b.Spacing < 0 || b.Spacing > 1000 || b.RayDensity < 0 || b.RayDensity > 10 || b.Flow < 0 || b.Flow > 1 || b.Lazy < 0 || b.Lazy > 1 {
		return fmt.Errorf("stroke spacing must be 0–1000, ray density 0–10 and flow and lazy 0–1")
	}
	if b.AdaptiveSize < 0 || b.AdaptiveSize > 10 || b.Depth < -1 || b.Depth > 1 || b.AlphaRandom < 0 || b.AlphaRandom > 360 {
		return fmt.Errorf("relative size must be 0–10, depth -1 to 1 and angle variation 0–360")
	}
	if x := b.StampOpacity; x != nil && (!validNumber(*x) || *x < 0 || *x > 1) {
		return fmt.Errorf("cursor alpha must be 0–1")
	}
	if b.ShiftIterations < 0 || b.ShiftIterations > 100 || b.ShiftFalloff < 0 || b.ShiftFalloff > 1 || b.ShiftStrength < 0 || b.ShiftStrength > 1 {
		return fmt.Errorf("Shift smoothing requires at most 100 passes and strength and falloff in [0,1]")
	}
	return nil
}

// BrushRadius resolves adaptive sizing against the evaluated surface before a
// stroke. The viewport already maintains these bounds for its pick tree.
func (op Operation) BrushRadius(extent matrix.Vec3) matrix.Float {
	if op.Brush.AdaptiveSize > 0 {
		return op.Brush.AdaptiveSize * max(extent.X(), extent.Y(), extent.Z())
	}
	return op.Radius
}

// HeightReference gives a signed distance to the work plane or an absolute
// radius from the sphere center, plus the direction of increasing height.
func (op Operation) HeightReference(p matrix.Vec3) (matrix.Float, matrix.Vec3) {
	if center := op.Brush.SphereCenter; center != nil {
		d := p.Subtract(*center)
		return d.Length(), brushAxis(d)
	}
	n := brushAxis(op.Normal)
	if origin := op.Brush.PlaneOrigin; origin != nil {
		p = p.Subtract(*origin)
	}
	return p.Dot(n), n
}

// A height brush can project through a column. A radial column stops at
// the sphere center, leaving the opposite hemisphere untouched.
type stampFrame struct {
	x, z, axis  matrix.Vec3
	column, box bool
	radial      *matrix.Vec3
}

func frameForStamp(op Operation) stampFrame {
	f := stampFrame{axis: brushAxis(op.Normal), box: strings.HasPrefix(op.Brush.Profile, "box")}
	if IsHeightBrush(op.Tool) {
		_, f.axis = op.HeightReference(op.Center)
		f.column = op.Brush.Column
		if c := op.Brush.SphereCenter; c != nil && f.column {
			if op.Center == *c {
				f.column = false
			} else {
				f.radial = c
			}
		}
	}
	if op.Raster == nil && !f.box {
		return f
	}
	x := matrix.Vec3Right()
	if matrix.Abs(f.axis.X()) > .99 {
		x = matrix.Vec3Up()
	}
	f.x = x.Subtract(f.axis.Scale(f.axis.Dot(x))).Normal()
	f.z = f.x.Cross(f.axis)
	angle := op.Brush.AlphaAngle
	if op.Brush.AlphaRandom > 0 {
		// Use a private stream so replay is independent of other brushes.
		rng := rand.New(rand.NewPCG(uint64(op.Seed), 0))
		angle += (matrix.Float(rng.Float32())*2 - 1) * op.Brush.AlphaRandom
	}
	if angle != 0 {
		a := matrix.Deg2Rad(angle)
		c, s := matrix.Cos(a), matrix.Sin(a)
		f.x, f.z = f.x.Scale(c).Add(f.z.Scale(s)), f.z.Scale(c).Subtract(f.x.Scale(s))
	}
	return f
}

// StampAxes returns tangent directions for displaying a rotated square stamp.
func (op Operation) StampAxes() (matrix.Vec3, matrix.Vec3) {
	f := frameForStamp(op)
	return f.x, f.z
}

func (f stampFrame) distanceSquared(d matrix.Vec3) matrix.Float {
	if f.box {
		extent := max(matrix.Abs(d.Dot(f.x)), matrix.Abs(d.Dot(f.z)))
		if !f.column {
			extent = max(extent, matrix.Abs(d.Dot(f.axis)))
		}
		return extent * extent
	}
	if f.column {
		d = d.Subtract(f.axis.Scale(f.axis.Dot(d)))
	}
	return d.LengthSquared()
}

func (b BrushOptions) constrainMotion(d matrix.Vec3) matrix.Vec3 {
	if b.MoveAxis != "" {
		for i, axis := range "xyz" {
			if !strings.ContainsRune(b.MoveAxis, axis) {
				d[i] = 0
			}
		}
	}
	return d
}

// A component filter traverses the entire mesh. Connected-only additionally
// requires a path inside the stamp, which keeps a cave roof and floor apart.
func filterSurface(m *Mesh, op Operation) []bool {
	if op.Brush.Filter == "" || op.Brush.Filter == "none" || len(m.Indices) == 0 {
		return nil
	}
	face := faceForBrush(m, op)
	selected := make([]bool, len(m.Positions))
	if op.Brush.Filter == "component" {
		paintIsland(m, m.Indices[3*face], selected)
	} else {
		for i, id := range m.Indices {
			if len(m.Sections) == 0 || m.Sections[i/3] == m.Sections[face] {
				selected[id] = true
			}
		}
	}
	return selected
}

type stampEdge struct {
	count, section int
	seam           bool
}

func applyEdgeConstraints(region []brushVertex, edges map[refinementEdge]stampEdge, b BrushOptions) {
	for i := range region {
		v := &region[i]
		var seam []int
		for _, n := range v.neighbors {
			e := edges[refinementKey(uint32(v.id), uint32(n))]
			if b.LockBoundaries && e.count == 1 {
				v.weight = 0
				break
			}
			if b.FavorSections && e.seam {
				seam = append(seam, n)
			}
		}
		// A seam slides along its two incident edges. Protect corners at
		// endpoints and multi-section junctions from crossing a section.
		if b.SculptStamp && len(seam) > 0 {
			v.neighbors = seam
			v.corners = nil
		} else if len(seam) == 2 {
			v.neighbors = seam
		} else if len(seam) > 0 {
			v.weight = 0
		}
	}
}
