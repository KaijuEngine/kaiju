package mesh_terrain

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// BrushOptions extends the common operation controls. Omitted options select
// a spherical footprint, smooth falloff, and a horizontal height reference.
type BrushOptions struct {
	// SculptStamp records the viewport's radius-relative sculpt behavior.
	// Older documents and direct numeric instructions use terrain units.
	SculptStamp      bool          `json:"sculptStamp,omitempty"`
	Stroke           string        `json:"stroke,omitempty"`
	Spacing          matrix.Float  `json:"spacing,omitempty"`
	RayDensity       matrix.Float  `json:"rayDensity,omitempty"`
	Flow             matrix.Float  `json:"flow,omitempty"`
	Lazy             matrix.Float  `json:"lazy,omitempty"`
	AdaptiveSize     matrix.Float  `json:"adaptiveSize,omitempty"`
	HitBackfaces     bool          `json:"hitBackfaces,omitempty"`
	StrengthPressure bool          `json:"strengthPressure,omitempty"`
	SizePressure     bool          `json:"sizePressure,omitempty"`
	StampOpacity     *matrix.Float `json:"stampOpacity,omitempty"`
	Filter           string        `json:"filter,omitempty"`
	LockBoundaries   bool          `json:"lockBoundaries,omitempty"`
	AlphaAngle       matrix.Float  `json:"alphaAngle,omitempty"`
	AlphaRandom      matrix.Float  `json:"alphaRandom,omitempty"`
	ShiftIterations  int           `json:"shiftIterations,omitempty"`
	ShiftStrength    matrix.Float  `json:"shiftStrength,omitempty"`
	ShiftFalloff     matrix.Float  `json:"shiftFalloff,omitempty"`
	ShiftUV          bool          `json:"shiftUV,omitempty"`
	ShiftSections    bool          `json:"shiftSections,omitempty"`
	MoveAxis         string        `json:"moveAxis,omitempty"`
	Depth            matrix.Float  `json:"depth,omitempty"`
	PerpDamping      bool          `json:"perpDamping,omitempty"`
	PreserveUV       bool          `json:"preserveUV,omitempty"`
	FavorSections    bool          `json:"favorSections,omitempty"`
	FreezeTarget     bool          `json:"freezeTarget,omitempty"`
	Column           bool          `json:"column,omitempty"`
	StrokeStart      bool          `json:"strokeStart,omitempty"`
	ShowReference    bool          `json:"showReference,omitempty"`
	Connected        bool          `json:"connected,omitempty"` // limit to the island at the hit
	HitFace          int           `json:"hitFace,omitempty"`   // one-based picked face, 0 to use nearest vertex
	Profile          string        `json:"profile,omitempty"`   // smooth, linear, sphere or tip
	InvertMask       bool          `json:"invertMask,omitempty"`
	PlaneOrigin      *matrix.Vec3  `json:"planeOrigin,omitempty"`  // lock across a stroke
	SphereCenter     *matrix.Vec3  `json:"sphereCenter,omitempty"` // radial height
	Snap             matrix.Float  `json:"snap,omitempty"`         // quantize the height target
	Side             string        `json:"side,omitempty"`         // both, raise or lower
	Slope            *matrix.Float `json:"slope,omitempty"`        // degrees, defaults to 30
	ErosionBias      matrix.Float  `json:"erosionBias,omitempty"`  // -1 deposits, +1 removes
	SmoothingBlend   matrix.Float  `json:"smoothingBlend,omitempty"`
	Channels         string        `json:"channels,omitempty"` // vertex color components (rgba)
	Action           string        `json:"action,omitempty"`   // attribute editor command
	Name             string        `json:"name,omitempty"`     // destination of copy or rename
	ColorBlend       string        `json:"colorBlend,omitempty"`
	Secondary        string        `json:"secondary,omitempty"`
	Symmetry         string        `json:"symmetry,omitempty"`
	GroupLayer       string        `json:"groupLayer,omitempty"`
	EraseColor       matrix.Color  `json:"eraseColor,omitzero"`
	ErasePressure    bool          `json:"erasePressure,omitempty"`
	SourceComponent  string        `json:"sourceComponent,omitempty"`
	TargetComponent  string        `json:"targetComponent,omitempty"`
	HardEdges        bool          `json:"hardEdges,omitempty"`
	FaceAngle        matrix.Float  `json:"faceAngle,omitempty"`
	StopUV           bool          `json:"stopUV,omitempty"`
	StopNormals      bool          `json:"stopNormals,omitempty"`
	Visibility       string        `json:"visibility,omitempty"`
	Eye              matrix.Vec3   `json:"eye,omitzero"`
	PaintView        string        `json:"paintView,omitempty"`
	FlatShading      bool          `json:"flatShading,omitempty"`
	ShowHitColor     bool          `json:"showHitColor,omitempty"`
	Isolate          bool          `json:"isolate,omitempty"`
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
	case "linear", "boxLinear":
		return x
	case "tip":
		return x * x
	case "inverse", "boxInverse":
		return x * x * x
	case "sphere", "round", "boxRound":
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
	// Index of this vertex's corner in each incident triangle. Only needed
	// by the cotangent smoothers, which recalculate weights on each pass.
	corners []int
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
	return brushRegionFrame(m, op, frameForStamp(op))
}

func brushRegionFrame(m *Mesh, op Operation, frame stampFrame) []brushVertex {
	mask := m.Weights[op.Mask]
	filter := filterSurface(m, op)
	var region []brushVertex
	nearest, closest := 0, matrix.Inf(1)
	radius2 := op.Radius * op.Radius
	stamp := op.Brush.SculptStamp && IsSculptStamp(op.Tool)
	for i, p := range m.Positions {
		if filter != nil && !filter[i] {
			continue
		}
		if dx := p.X() - op.Center.X(); !frame.column && !frame.box && dx*dx > radius2 {
			continue
		}
		if frame.radial != nil && p.Subtract(*frame.radial).Dot(frame.axis) < 0 {
			continue
		}
		d := p.Subtract(op.Center)
		d2 := frame.distanceSquared(d)
		if d2 > radius2 {
			continue
		}
		r := matrix.Sqrt(d2) / op.Radius
		w := brushWeight(r, op.Falloff, op.Brush.Profile)
		if stamp {
			w = sculptInfluence(op, r)
		}
		w *= brushMask(mask, i, op.Brush.InvertMask)
		if op.Raster != nil {
			w *= matrix.Clamp(op.Raster.Sample(.5+.5*d.Dot(frame.x)/op.Radius, .5+.5*d.Dot(frame.z)/op.Radius), 0, 1)
		}
		if distance := d.LengthSquared(); distance < closest {
			nearest, closest = len(region), distance
		}
		region = append(region, brushVertex{id: i, weight: w})
	}
	ring := op.Brush.Connected || (op.Tool == "vertexPaint" && op.Mode == "smooth")
	switch op.Tool {
	case "smooth", "smoothFill", "heightSmooth", "slopeErode", "paintSmooth":
		ring = true
	}
	trackEdges := op.Brush.LockBoundaries || op.Brush.FavorSections && len(m.Sections) > 0
	ring = ring || trackEdges
	normals := op.Tool == "inflate" || op.Tool == "smoothFill"
	normals = normals || stamp && op.Tool == "flatten" && op.Brush.PlaneOrigin == nil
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
	var corners []int
	if stamp && (op.Tool == "heightSmooth" || op.Tool == "smooth" && op.Brush.PreserveUV) {
		corners = make([]int, 6*len(region))
	}
	if ring {
		// Eight slots cover both valences on a grid. Arbitrary input meshes
		// can still grow individual lists without touching their neighbors.
		neighbors = make([]int, 8*len(region))
	}
	for i, v := range region {
		local[v.id-first] = uint32(i + 1)
		if corners != nil {
			region[i].corners = corners[i*6 : i*6 : i*6+6]
		}
		if ring {
			region[i].neighbors = neighbors[i*8 : i*8 : i*8+8]
		}
	}
	var edges map[refinementEdge]stampEdge
	if trackEdges {
		edges = make(map[refinementEdge]stampEdge, len(region)*3)
	}
	for i := 0; i < len(m.Indices); i += 3 {
		tri := m.Indices[i : i+3]
		for j, id := range tri {
			k := lookup(int(id))
			if k < 0 {
				continue
			}
			v := &region[k]
			if corners != nil {
				v.corners = append(v.corners, i+j)
			}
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
					if trackEdges && (v.id < n || lookup(n) < 0) {
						key := refinementKey(id, uint32(n))
						edge := edges[key]
						if len(m.Sections) > 0 {
							section := m.Sections[i/3]
							edge.seam = edge.seam || edge.count > 0 && section != edge.section
							edge.section = section
						}
						edge.count++
						edges[key] = edge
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
	if trackEdges {
		applyEdgeConstraints(region, edges, op.Brush)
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
		if op.ColorUtility() {
			return applyColorUtility(m, op)
		}
		if op.Tool == "vertexPaint" && op.Mode == "section" && op.Brush.GroupLayer != "" {
			// A fill can read an alternate group layer without changing
			// publication boundaries, including when hard edges split corners.
			sections := m.Sections
			if err := restoreGroups(m, m.Weights[op.Brush.GroupLayer]); err != nil {
				return fmt.Errorf("group layer %q: %w", op.Brush.GroupLayer, err)
			}
			defer func() { m.Sections = sections }()
		}
		switch op.Mode {
		case "", "brush":
		case "erase":
			if op.Tool != "paint" {
				return fmt.Errorf("use eraseColor for vertex paint")
			}
			op.Value = 0
		case "soften", "eraseColor":
			if op.Tool != "vertexPaint" {
				return fmt.Errorf("invalid weight paint mode %q", op.Mode)
			}
		case "smooth":
			if op.Tool == "paint" {
				op.Tool = "paintSmooth"
			}
		case "fill", "triangle", "flood", "section", "lasso", "floodBrush":
			if op.Mode == "floodBrush" {
				if op.Tool != "paint" || op.Radius <= 0 {
					return fmt.Errorf("flood brush requires attribute paint and a positive radius")
				}
				// Flood assigns the strength itself to every touched island.
				op.Value, op.Strength = matrix.Clamp(op.Strength, 0, 1), 1
			}
			region, err := paintSelection(m, op)
			if err != nil {
				return err
			}
			return paintBrush(m, base, op, region)
		default:
			return fmt.Errorf("unknown paint mode %q", op.Mode)
		}
	}
	if op.Brush.AdaptiveSize > 0 && len(m.Positions) > 0 {
		lo, hi := m.Positions[0], m.Positions[0]
		for _, p := range m.Positions[1:] {
			lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
		}
		op.Radius = op.BrushRadius(hi.Subtract(lo))
	}
	if op.Radius <= 0 || op.Falloff < 0 || op.Falloff > 1 || op.Iterations < 0 || op.Iterations > 100 {
		return fmt.Errorf("brush requires positive radius, falloff in [0,1] and at most 100 iterations")
	}
	switch op.Brush.Profile {
	case "", "smooth", "linear", "tip", "sphere", "inverse", "round", "boxSmooth", "boxLinear", "boxInverse", "boxRound":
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
	if op.Tool == "heightFlatten" && op.Brush.StrokeStart {
		op.SetStrokeHeight(points[0])
	}
	if (op.Tool == "flatten" && !op.Brush.SculptStamp || op.Tool == "planeBrush") && op.Brush.PlaneOrigin == nil {
		op.Brush.PlaneOrigin = &points[0]
	}
	for i, p := range points {
		op.Center = p
		if i > 0 {
			if op.Tool == "pinch" {
				op.Delta = p.Subtract(points[i-1])
			}
			if op.Brush.AlphaRandom > 0 {
				op.Seed++
			}
		}
		region := brushRegion(m, op)
		switch op.Tool {
		case "paint", "paintSmooth", "paintErase", "vertexPaint":
			if err := paintBrush(m, base, op, region); err != nil {
				return err
			}
		default:
			if op.Brush.SculptStamp && IsSculptStamp(op.Tool) {
				if err := applySculptStamp(m, base, op, region); err != nil {
					return err
				}
				continue
			}
			if err := sculptBrush(m, base, op, region); err != nil {
				return err
			}
		}
	}
	return nil
}
