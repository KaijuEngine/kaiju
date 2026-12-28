package mesh_terrain

import (
	"errors"
	"maps"
	"slices"
	"time"

	"kaijuengine.com/matrix"
)

// BuildMeasure describes one row, excluding replay of its prerequisites.
// Indices are one-based for the inspector. Operation zero means a whole
// layer including its children. Timing excludes bounds analysis and scatter.
type BuildMeasure struct {
	Layer          int         `json:"layer"`
	Operation      int         `json:"operation"`
	Muted          bool        `json:"muted"`
	Milliseconds   float64     `json:"milliseconds"`
	ChangedFaces   int         `json:"changedFaces"`
	Sections       []int       `json:"sections"`
	Min            matrix.Vec3 `json:"min"`
	Max            matrix.Vec3 `json:"max"`
	ScatterWarning string      `json:"scatterWarning,omitempty"`
}

type buildTrace struct {
	stops     map[*Layer]bool
	target    *Layer
	operation int
	before    Mesh
	start     time.Time
	measure   BuildMeasure
	profile   *operationProfile
}

type operationProfile struct {
	layerIDs             map[*Layer]int
	bounds               *matrix.Vec3MinMax
	offset, limit, total int
	rows                 []BuildMeasure
}

// ProfileOperations records row costs during one replay. Filter bounds are
// inclusive, in terrain coordinates. Limit retained results for long strokes.
func (s *Session) ProfileOperations(bounds *matrix.Vec3MinMax, offset, limit int) ([]BuildMeasure, int, error) {
	if offset < 0 || limit < 1 || limit > 1024 {
		return nil, 0, errors.New("use nonnegative offset and limit 1..1024")
	}
	if bounds != nil && (!validVector(bounds.Min) || !validVector(bounds.Max) || matrix.Vec3Min(bounds.Min, bounds.Max) != bounds.Min) {
		return nil, 0, errors.New("expected finite, ordered terrain bounds")
	}
	p := &operationProfile{layerIDs: make(map[*Layer]int), bounds: bounds, offset: offset, limit: limit, rows: []BuildMeasure{}}
	for i, r := range layerRefs(&s.Doc) {
		p.layerIDs[r.layer] = i + 1
	}
	_, err := evaluate(&s.Doc, &buildTrace{profile: p})
	if err != nil {
		return nil, 0, err
	}
	return p.rows, p.total, nil
}

func (p *operationProfile) include(r BuildMeasure) {
	if p.bounds != nil {
		if r.ChangedFaces == 0 {
			return
		}
		for axis := range 3 {
			if r.Max[axis] < p.bounds.Min[axis] || r.Min[axis] > p.bounds.Max[axis] {
				return
			}
		}
	}
	if p.total >= p.offset && len(p.rows) < p.limit {
		p.rows = append(p.rows, r)
	}
	p.total++
}

// BuildTo evaluates the visible prefix through a zero-based layer or
// operation (-1 for the entire layer). Only a temporary replay plan is
// shortened. Even the returned preview contains the complete source.
func (s *Session) BuildTo(layer, operation int) (*Session, BuildMeasure, error) {
	return s.previewBuild(layer, operation, false)
}

// BuildWithout replays all downstream rows with one operation temporarily
// disabled. Its cost measures full replay and bounds include downstream effects.
func (s *Session) BuildWithout(layer, operation int) (*Session, BuildMeasure, error) {
	if operation < 0 {
		return nil, BuildMeasure{}, errors.New("choose an operation to mute")
	}
	return s.previewBuild(layer, operation, true)
}

func (s *Session) previewBuild(layer, operation int, mute bool) (*Session, BuildMeasure, error) {
	if s.Stroking() {
		return nil, BuildMeasure{}, errors.New("finish the current stroke before building")
	}
	plan := s.Doc.clone(false)
	refs := layerRefs(&plan)
	if layer < 0 || layer >= len(refs) || operation < -1 || operation >= len(refs[layer].layer.Operations) {
		return nil, BuildMeasure{}, errors.New("choose an existing layer and operation to build")
	}
	ref := refs[layer]
	trace := buildTrace{target: ref.layer, operation: operation}
	trace.measure.Layer, trace.measure.Operation = layer+1, operation+1
	var m Mesh
	var err error
	if mute {
		if ref.hidden || ref.layer.Operations[operation].Hidden {
			return nil, BuildMeasure{}, errors.New("choose a visible operation to mute")
		}
		ref.layer.Operations[operation].Hidden = true
		trace.measure.Muted = true
		trace.before = s.Mesh
		trace.start = time.Now()
		m, err = Evaluate(&plan)
		if err == nil {
			trace.finish(&m)
		}
	} else {
		// Preserve source indices, including later rows with lower priorities.
		trace.stops = make(map[*Layer]bool)
		for r := ref; r != nil; r = r.parent {
			trace.stops[r.layer] = true
		}
		m, err = evaluate(&plan, &trace)
	}
	if err != nil {
		return nil, BuildMeasure{}, err
	}
	// Later layers may define a species mask or create the first surface.
	// Keep a valid intermediate surface inspectable in either case.
	plants, err := Scatter(&m, plan.Foliage)
	if err != nil {
		plants = nil
		trace.measure.ScatterWarning = err.Error()
	}
	preview := &Session{Doc: s.Doc.clone(true), Active: layer, Revision: s.Revision, Path: s.Path, Dirty: s.Dirty, Mesh: m, Placements: plants}
	return preview, trace.measure, nil
}

func (t *buildTrace) begin(m *Mesh) {
	t.before = m.Clone()
	t.start = time.Now()
}

func (t *buildTrace) finish(m *Mesh) {
	r := &t.measure
	r.Milliseconds = float64(time.Since(t.start)) / float64(time.Millisecond)
	before := &t.before
	changed := make([]bool, max(len(before.Positions), len(m.Positions)))
	markChanged(changed, before.Positions, m.Positions)
	markChanged(changed, before.NormalGroups, m.NormalGroups)
	markChanged(changed, before.UVs, m.UVs)
	markChangedWithDefault(changed, before.Colors, m.Colors, matrix.ColorWhite())
	for key, weights := range before.Weights {
		markChanged(changed, weights, m.Weights[key])
	}
	for key, weights := range m.Weights {
		if _, ok := before.Weights[key]; !ok {
			markChanged(changed, nil, weights)
		}
	}
	// Include both old and new positions, including triangles removed by
	// a cut. Reindexing counts as a change to an indexed face.
	sections := make(map[int]bool)
	box := matrix.NewVec3MinMax()
	for i := 1; i <= max(len(m.Indices), len(before.Indices))/3; i++ {
		a, hasA := before.InspectFace(i)
		b, hasB := m.InspectFace(i)
		if a == b && hasA && hasB && !changed[a.Corners[0]-1] && !changed[a.Corners[1]-1] && !changed[a.Corners[2]-1] {
			continue
		}
		r.ChangedFaces++
		include := func(mesh *Mesh, f FaceInspection) {
			sections[f.Section] = true
			for _, id := range f.Corners {
				p := mesh.Positions[id-1]
				box.Min, box.Max = matrix.Vec3Min(box.Min, p), matrix.Vec3Max(box.Max, p)
			}
		}
		if hasA {
			include(before, a)
		}
		if hasB {
			include(m, b)
		}
	}
	if r.ChangedFaces > 0 {
		r.Min, r.Max = box.Min, box.Max
	}
	r.Sections = slices.Sorted(maps.Keys(sections))
	t.before = Mesh{}
	if t.profile != nil {
		t.profile.include(*r)
	}
}

func markChanged[T comparable](dirty []bool, a, b []T) {
	var zero T
	markChangedWithDefault(dirty, a, b, zero)
}

func markChangedWithDefault[T comparable](dirty []bool, a, b []T, zero T) {
	for i := 0; i < max(len(a), len(b)); i++ {
		x, y := zero, zero
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			dirty[i] = true
		}
	}
}
