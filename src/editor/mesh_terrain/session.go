package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"
	"uuid"
)

// History shares immutable base meshes and imported sources. A drag records
// only the state at mouse-down, even when it produces many individual stamps.
type snapshot struct {
	doc    Document
	active int
	serial uint64
}
type history struct {
	strokePlacements []Placement
	undo, redo       []snapshot
	stroke           *snapshot
	serial, saved    uint64
}

func New(name string, base Mesh) (*Session, error) {
	doc := Document{Version: 1, ID: uuid.NewV4().String(), Name: name, Base: base.Clone(), Layers: []Layer{{Name: "Layer 1", Opacity: 1}}}
	s := &Session{Dirty: true, Revision: 1}
	s.history.serial = 1
	if err := s.install(doc); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Session) install(doc Document) error {
	m, err := Evaluate(&doc)
	if err != nil {
		return err
	}
	placements, err := Scatter(&m, doc.Foliage)
	if err != nil {
		return err
	}
	s.Doc, s.Mesh, s.Placements = doc, m, placements
	return nil
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// CloneSettings isolates editable controls for a preview or partial update.
// Embedded raster and mesh snapshots remain shared and immutable.
func (op Operation) CloneSettings() Operation {
	op.PointWrites = clonePointWrites(op.PointWrites)
	op.PointBounds = clonePtr(op.PointBounds)
	op.Points = slices.Clone(op.Points)
	op.PathTangents = slices.Clone(op.PathTangents)
	op.WaterKnots = slices.Clone(op.WaterKnots)
	op.Outputs = slices.Clone(op.Outputs)
	for i := range op.Outputs {
		op.Outputs[i].Opacity = clonePtr(op.Outputs[i].Opacity)
	}
	if op.Selection != nil {
		op.Selection = clonePtr(op.Selection)
		op.Selection.Vertices = slices.Clone(op.Selection.Vertices)
		op.Selection.Faces = slices.Clone(op.Selection.Faces)
		op.Selection.Groups = slices.Clone(op.Selection.Groups)
		op.Selection.Pivot = clonePtr(op.Selection.Pivot)
	}
	op.Brush.Slope = clonePtr(op.Brush.Slope)
	op.Brush.StampOpacity = clonePtr(op.Brush.StampOpacity)
	op.Brush.SphereCenter = clonePtr(op.Brush.SphereCenter)
	op.Brush.PlaneOrigin = clonePtr(op.Brush.PlaneOrigin)
	return op
}

func cloneLayers(layers []Layer, deep bool) []Layer {
	var copies sourceCopies
	return copies.layers(layers, deep)
}

func (copies *sourceCopies) layers(layers []Layer, deep bool) []Layer {
	out := slices.Clone(layers)
	for i := range out {
		l := &out[i]
		l.Children = copies.layers(l.Children, deep)
		l.Operations = slices.Clone(l.Operations)
		if deep {
			for j, op := range l.Operations {
				op.Source = capture(&copies.meshes, op.Source, copyMesh, nil)
				op.Raster = capture(&copies.rasters, op.Raster, copyRaster, nil)
				l.Operations[j] = op.CloneSettings()
			}
		}
	}
	return out
}

func (d Document) clone(deep bool) Document {
	var copies sourceCopies
	d.Layers = copies.layers(d.Layers, deep)
	d.Presets = slices.Clone(d.Presets)
	d.Profiles = slices.Clone(d.Profiles)
	d.HLODLevels = slices.Clone(d.HLODLevels)
	for i := range d.Profiles {
		d.Profiles[i] = d.Profiles[i].clone()
	}
	d.Variants = slices.Clone(d.Variants)
	if deep {
		for i := range d.Presets {
			op := d.Presets[i].Settings.CloneSettings()
			op.Source = capture(&copies.meshes, op.Source, copyMesh, nil)
			op.Raster = capture(&copies.rasters, op.Raster, copyRaster, nil)
			d.Presets[i].Settings = op
		}
	}
	d.Foliage = cloneFoliage(d.Foliage)
	if deep {
		d.Base = d.Base.Clone()
	}
	return d
}

func (s *Session) Clone() *Session {
	c := *s
	c.Doc = s.Doc.clone(true)
	c.Mesh = s.Mesh.Clone()
	c.Placements = slices.Clone(s.Placements)
	c.history = history{serial: s.history.serial, saved: s.history.saved}
	return &c
}

func (s *Session) current() snapshot { return snapshot{s.Doc, s.Active, s.history.serial} }

func push(stack []snapshot, state snapshot) []snapshot {
	if len(stack) >= 64 {
		stack = slices.Delete(stack, 0, 1)
	}
	return append(stack, state)
}

func (s *Session) record(prior snapshot) {
	if s.history.stroke == nil {
		s.history.undo = push(s.history.undo, prior)
		s.history.redo = nil
	}
	s.Revision++
	s.history.serial = s.Revision
	s.Dirty = true
}

// Edit isolates arbitrary changes from the live document until replay succeeds.
func (s *Session) Edit(change func(*Document) error) error {
	if s.Stroking() {
		return errors.New("finish the active stroke first")
	}
	d := s.Doc.clone(true)
	if err := change(&d); err != nil {
		return err
	}
	s.reuseSources(&d)
	return s.replace(d, s.Active)
}

func (s *Session) replace(d Document, active int) error {
	prior := s.current()
	before := s.Mesh
	if err := s.install(d); err != nil {
		return err
	}
	s.rememberDetached(&before)
	s.Active = min(max(0, active), len(s.Layers())-1)
	s.record(prior)
	return nil
}

func (s *Session) Apply(op Operation) error {
	return s.appendOperation(op, false)
}

// ApplyBase keeps the initial surface and the empty sculpt layer created
// by the workspace together as one undoable action.
func (s *Session) ApplyBase(op Operation) error {
	if s.Stroking() || len(s.Mesh.Indices) != 0 {
		return errors.New("create a base on an empty terrain outside a stroke")
	}
	return s.appendOperation(op, true)
}

func (s *Session) appendOperation(op Operation, createBase bool) error {
	if err := checkGeometryMode(op, Operation{}); err != nil {
		return err
	}
	if err := checkOperation(op); err != nil {
		return err
	}
	d := s.Doc.clone(false)
	refs := layerRefs(&d)
	if s.Active < 0 || s.Active >= len(refs) {
		return errors.New("select a terrain layer")
	}
	ref := refs[s.Active]
	if ref.locked || ref.hidden {
		return errors.New("select a visible, unlocked layer")
	}
	l := ref.layer
	if op.Tool == "water" {
		op.WaterID = uuid.NewV4().String()
	}
	op = s.captureOperation(op)
	l.Operations = append(l.Operations, op)
	if createBase {
		d.Layers = append(d.Layers, Layer{Name: "Sculpt", Opacity: 1})
		var next Session
		if err := next.install(d); err != nil {
			return err
		}
		if len(next.Mesh.Indices) == 0 {
			return errors.New("start with a rectangle, heightmap, source mesh or shape")
		}
		prior := s.current()
		s.Doc, s.Mesh, s.Placements, s.Active = next.Doc, next.Mesh, next.Placements, len(refs)
		s.record(prior)
		return nil
	}
	// An append to the final opaque layer does not invalidate earlier strokes.
	// An erase or bounded sculpt needs the actual input to that layer.
	// Replay resolves masks supplied by hidden writers as zero. The cached
	// mesh may have no such channel until its first reader is appended.
	canAppend := op.Mask == "" || s.Mesh.Weights[op.Mask] != nil
	if op.Tool == "attribute" || op.Tool == "paintSmooth" || op.Tool == "paint" && op.Mode == "smooth" {
		canAppend = canAppend && s.Mesh.Weights[op.Channel] != nil
	}
	if canAppend && ref.parent == nil && s.Active == len(refs)-1 && !l.blends() && !op.Hidden && IsBrush(op.Tool) && !needsLayerInput(op) &&
		!slices.ContainsFunc(d.Layers, func(other Layer) bool { return other.Priority > l.Priority }) &&
		!slices.ContainsFunc(l.Operations, func(other Operation) bool { return other.Subpriority > op.Subpriority }) {
		// Hard paint duplicates shared corners. Other stamps only edit
		// one set of attributes, so isolate just those for fast replay.
		m := s.Mesh
		if op.Tool == "vertexPaint" && op.Brush.HardEdges {
			m = m.Clone()
		} else if toolGroup(op.Tool) == "Paint" {
			m.Colors = slices.Clone(m.Colors)
			m.Weights = cloneWeights(m.Weights)
		} else {
			m.Positions = slices.Clone(m.Positions)
			m.Normals = slices.Clone(m.Normals)
		}
		if err := applyOperation(&m, &s.Mesh, op); err != nil {
			return err
		}
		placements, err := Scatter(&m, d.Foliage)
		if err != nil {
			return err
		}
		prior := s.current()
		s.Doc, s.Mesh, s.Placements = d, m, placements
		s.record(prior)
		return nil
	}
	return s.replace(d, s.Active)
}

func (s *Session) Stroking() bool { return s.history.stroke != nil }

func (s *Session) BeginStroke() {
	if !s.Stroking() {
		s.history.strokePlacements = s.Placements
		state := s.current()
		s.history.stroke = &state
	}
}

func (s *Session) EndStroke() {
	s.history.strokePlacements = nil
	if start := s.history.stroke; start != nil && start.serial != s.history.serial {
		s.history.undo = push(s.history.undo, *start)
		s.history.redo = nil
	}
	s.history.stroke = nil
}

func (s *Session) CancelStroke() {
	s.history.strokePlacements = nil
	if start := s.history.stroke; start != nil && start.serial != s.history.serial {
		s.restore(*start)
	}
	s.history.stroke = nil
}

func (s *Session) restore(state snapshot) bool {
	if s.install(state.doc) != nil {
		return false
	}
	s.Active = state.active
	s.history.serial = state.serial
	s.Revision++
	s.Dirty = state.serial != s.history.saved
	return true
}

func (s *Session) travel(from, to *[]snapshot) bool {
	if s.Stroking() || len(*from) == 0 {
		return false
	}
	last := len(*from) - 1
	current := s.current()
	if !s.restore((*from)[last]) {
		return false
	}
	*from = slices.Delete(*from, last, last+1)
	*to = push(*to, current)
	return true
}

func (s *Session) Undo() bool { return s.travel(&s.history.undo, &s.history.redo) }

func (s *Session) Redo() bool { return s.travel(&s.history.redo, &s.history.undo) }

func (s *Session) OperationAction(index int, action string, op Operation) error {
	if s.Stroking() {
		return errors.New("finish the active stroke first")
	}
	d := s.Doc.clone(false)
	refs := layerRefs(&d)
	if s.Active < 0 || s.Active >= len(refs) || refs[s.Active].locked {
		return errors.New("select an unlocked layer")
	}
	l := refs[s.Active].layer
	ops := l.Operations
	if index < 0 || index >= len(ops) {
		return errors.New("select an operation")
	}
	switch action {
	case "update":
		if err := checkGeometryMode(op, ops[index]); err != nil {
			return err
		}
		if op.Tool == "water" {
			op.WaterID = ops[index].WaterID
		}
		ops[index] = s.captureOperation(op)
	case "duplicate":
		ops = slices.Insert(ops, index+1, ops[index])
		// The artist's copy must survive the next generator refresh.
		ops[index+1].PCGGroup = ""
		if ops[index].Tool == "water" {
			ops[index+1].WaterID = uuid.NewV4().String()
		}
	case "delete":
		ops = slices.Delete(ops, index, index+1)
	case "hide":
		ops[index].Hidden = !ops[index].Hidden
	case "up", "down":
		other := index - 1
		if action == "down" {
			other = index + 1
		}
		if other < 0 || other >= len(ops) {
			return errors.New("cannot move operation further")
		}
		ops[index], ops[other] = ops[other], ops[index]
	default:
		return fmt.Errorf("unknown operation action %q", action)
	}
	l.Operations = ops
	return s.replace(d, s.Active)
}
