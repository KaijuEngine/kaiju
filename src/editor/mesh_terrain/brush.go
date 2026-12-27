package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// BrushOptions extends the common operation controls. Omitted options select
// a spherical footprint, smooth falloff, and a horizontal height reference.
type BrushOptions struct {
	Connected      bool          `json:"connected,omitempty"` // limit to the island at the hit
	HitFace        int           `json:"hitFace,omitempty"`   // one-based picked face, 0 to use nearest vertex
	Profile        string        `json:"profile,omitempty"`   // smooth, linear, sphere or tip
	InvertMask     bool          `json:"invertMask,omitempty"`
	PlaneOrigin    *matrix.Vec3  `json:"planeOrigin,omitempty"`  // lock across a stroke
	SphereCenter   *matrix.Vec3  `json:"sphereCenter,omitempty"` // radial height
	Snap           matrix.Float  `json:"snap,omitempty"`         // quantize the height target
	Side           string        `json:"side,omitempty"`         // both, raise or lower
	Slope          *matrix.Float `json:"slope,omitempty"`        // degrees, defaults to 30
	ErosionBias    matrix.Float  `json:"erosionBias,omitempty"`  // -1 deposits, +1 removes
	SmoothingBlend matrix.Float  `json:"smoothingBlend,omitempty"`
	Channels       string        `json:"channels,omitempty"` // vertex color components (rgba)
	Action         string        `json:"action,omitempty"`   // attribute editor command
	Name           string        `json:"name,omitempty"`     // destination of copy or rename
}

func BrushTools() []string {
	var ids []string
	for _, t := range palette {
		if t.Group == "Sculpt" || t.Group == "Paint" {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

func IsBrush(tool string) bool {
	group := toolGroup(tool)
	return group == "Sculpt" || group == "Paint"
}

// Falloff is the fraction of the radius occupied by the transition band.
// A zero-width band is a hard stamp. Distance is normalized by radius.
func brushWeight(distance, falloff matrix.Float, profile string) matrix.Float {
	if distance > 1 {
		return 0
	}
	if falloff == 0 || distance <= 1-falloff {
		return 1
	}
	x := (1 - distance) / falloff
	switch profile {
	case "linear":
		return x
	case "tip":
		return x * x
	case "sphere":
		return matrix.Sqrt(x * (2 - x))
	default:
		return x * x * (3 - 2*x)
	}
}

type brushVertex struct {
	id        int
	weight    matrix.Float
	normal    matrix.Vec3
	neighbors []int
}

func brushMask(mask []matrix.Float, id int, invert bool) matrix.Float {
	if len(mask) == 0 {
		return 1
	}
	w := matrix.Clamp(mask[id], 0, 1)
	if invert {
		return 1 - w
	}
	return w
}

// A previous topology edit can reassign a face. Trust a saved hit only
// while its bounding box contains the brush center.
func pickedFace(m *Mesh, op Operation) []uint32 {
	if op.Brush.HitFace <= 0 || op.Brush.HitFace > len(m.Indices)/3 {
		return nil
	}
	start := 3 * (op.Brush.HitFace - 1)
	tri := m.Indices[start : start+3]
	a, b, c := m.Positions[tri[0]], m.Positions[tri[1]], m.Positions[tri[2]]
	lo, hi := matrix.Vec3Min(a, b, c), matrix.Vec3Max(a, b, c)
	for i, v := range op.Center {
		if v < lo[i]-matrix.Tiny || v > hi[i]+matrix.Tiny {
			return nil
		}
	}
	return tri
}

// Only build one-rings for vertices under the brush. Include neighbors outside
// the footprint so a small smoothing stamp can sample the surrounding surface.
func brushRegion(m *Mesh, op Operation) []brushVertex {
	mask := m.Weights[op.Mask]
	var region []brushVertex
	nearest, closest := 0, matrix.Inf(1)
	radius2 := op.Radius * op.Radius
	for i, p := range m.Positions {
		if dx := p.X() - op.Center.X(); dx*dx > radius2 {
			continue
		}
		d := p.Subtract(op.Center)
		d2 := d.LengthSquared()
		if d2 > radius2 {
			continue
		}
		w := brushWeight(matrix.Sqrt(d2)/op.Radius, op.Falloff, op.Brush.Profile)
		w *= brushMask(mask, i, op.Brush.InvertMask)
		if op.Raster != nil {
			w *= matrix.Clamp(op.Raster.Sample(.5+.5*d.X()/op.Radius, .5+.5*d.Z()/op.Radius), 0, 1)
		}
		if d2 < closest {
			nearest, closest = len(region), d2
		}
		region = append(region, brushVertex{id: i, weight: w})
	}
	ring := op.Brush.Connected || (op.Tool == "vertexPaint" && op.Mode == "smooth")
	switch op.Tool {
	case "smooth", "smoothFill", "heightSmooth", "slopeErode", "paintSmooth":
		ring = true
	}
	normals := op.Tool == "inflate" || op.Tool == "smoothFill"
	if op.Normal == (matrix.Vec3{}) {
		switch op.Tool {
		case "offset", "flatten", "sculptMax", "pinch", "twist", "planeBrush":
			normals = true
		}
	}
	// The session recalculates normals after every geometry operation. A
	// multi-stamp operation can deform the mesh between its own samples.
	if normals && len(op.Points) <= 1 && len(m.Normals) == len(m.Positions) {
		for i, v := range region {
			region[i].normal = m.Normals[v.id]
		}
		normals = false
	}
	if len(region) == 0 || (!ring && !normals) {
		return region
	}
	// The selection is ordered by vertex ID. A one-based dense index over
	// its span keeps triangle traversal cheap even on high-resolution grids.
	first := region[0].id
	local := make([]uint32, region[len(region)-1].id-first+1)
	lookup := func(id int) int {
		offset := uint(id - first)
		if offset >= uint(len(local)) {
			return -1
		}
		return int(local[offset]) - 1
	}
	var neighbors []int
	if ring {
		// Eight slots cover both valences on a grid. Arbitrary input meshes
		// can still grow individual lists without touching their neighbors.
		neighbors = make([]int, 8*len(region))
	}
	for i, v := range region {
		local[v.id-first] = uint32(i + 1)
		if ring {
			region[i].neighbors = neighbors[i*8 : i*8 : i*8+8]
		}
	}
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		for j, id := range tri {
			k := lookup(int(id))
			if k < 0 {
				continue
			}
			v := &region[k]
			a, b := int(tri[(j+1)%3]), int(tri[(j+2)%3])
			if normals {
				p := m.Positions[id]
				v.normal.AddAssign(m.Positions[a].Subtract(p).Cross(m.Positions[b].Subtract(p)))
			}
			if ring {
				for _, n := range [2]int{a, b} {
					if n != v.id && !slices.Contains(v.neighbors, n) {
						v.neighbors = append(v.neighbors, n)
					}
				}
			}
		}
	}
	if op.Brush.Connected {
		// On stacked surfaces a vertex in a denser, lower sheet can be
		// closer to the cursor than any corner of the picked triangle.
		if tri := pickedFace(m, op); tri != nil {
			nearest = -1
			for _, id := range tri {
				if k := lookup(int(id)); k >= 0 {
					nearest = k
					break
				}
			}
			if nearest < 0 {
				return nil
			}
		}
		queue := []int{nearest}
		local[region[nearest].id-first] = 0
		for len(queue) != 0 {
			i := queue[0]
			queue = queue[1:]
			for _, n := range region[i].neighbors {
				if j := lookup(n); j >= 0 {
					local[n-first] = 0
					queue = append(queue, j)
				}
			}
		}
		region = slices.DeleteFunc(region, func(v brushVertex) bool {
			return lookup(v.id) >= 0
		})
	}
	return region
}

func applyBrush(m, base *Mesh, op Operation) error {
	if op.Tool == "attribute" {
		return editAttribute(m, op)
	}
	if op.Mask != "" && len(m.Weights[op.Mask]) != len(m.Positions) {
		return fmt.Errorf("missing brush mask %q", op.Mask)
	}
	if op.Brush.HitFace < 0 {
		return fmt.Errorf("negative brush hit face")
	}
	if op.Tool == "vertexPaint" || op.Tool == "paint" {
		switch op.Mode {
		case "", "brush":
		case "smooth":
			if op.Tool == "paint" {
				op.Tool = "paintSmooth"
			}
		case "fill", "triangle", "flood", "section", "lasso":
			region, err := paintSelection(m, op)
			if err != nil {
				return err
			}
			return paintBrush(m, base, op, region)
		default:
			return fmt.Errorf("unknown paint mode %q", op.Mode)
		}
	}
	if op.Radius <= 0 || op.Falloff < 0 || op.Falloff > 1 || op.Iterations < 0 || op.Iterations > 100 {
		return fmt.Errorf("brush requires positive radius, falloff in [0,1] and at most 100 iterations")
	}
	switch op.Brush.Profile {
	case "", "smooth", "linear", "tip", "sphere":
	default:
		return fmt.Errorf("unknown brush profile %q", op.Brush.Profile)
	}
	switch op.Brush.Side {
	case "", "both", "raise", "lower":
	default:
		return fmt.Errorf("unknown flatten side %q", op.Brush.Side)
	}
	if op.Brush.Slope != nil && (!validNumber(*op.Brush.Slope) || *op.Brush.Slope < 0 || *op.Brush.Slope > 89) {
		return fmt.Errorf("slope must be between 0 and 89 degrees")
	}
	for _, origin := range []*matrix.Vec3{op.Brush.PlaneOrigin, op.Brush.SphereCenter} {
		if origin != nil && !validVector(*origin) {
			return fmt.Errorf("invalid brush reference point")
		}
	}
	if op.Brush.Snap < 0 || matrix.Abs(op.Brush.ErosionBias) > 1 || op.Brush.SmoothingBlend < 0 || op.Brush.SmoothingBlend > 1 {
		return fmt.Errorf("invalid brush snap, erosion bias or smoothing blend")
	}
	points := op.Points
	if len(points) == 0 {
		points = []matrix.Vec3{op.Center}
	}
	for _, op.Center = range points {
		region := brushRegion(m, op)
		switch op.Tool {
		case "paint", "paintSmooth", "paintErase", "vertexPaint":
			if err := paintBrush(m, base, op, region); err != nil {
				return err
			}
		default:
			if err := sculptBrush(m, base, op, region); err != nil {
				return err
			}
		}
	}
	return nil
}
