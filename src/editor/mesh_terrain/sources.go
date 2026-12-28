package mesh_terrain

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"

	"kaijuengine.com/matrix"
)

// A source is immutable once captured. Keep lookup tables local to an edit,
// a deep copy or an encoding pass. No cache holds discarded assets alive.
type sourceCopies struct {
	meshes  map[*Mesh]*Mesh
	rasters map[*Raster]*Raster
}

func copyMesh(m *Mesh) *Mesh {
	copy := m.Clone()
	return &copy
}

func copyRaster(r *Raster) *Raster {
	return &Raster{Width: r.Width, Height: r.Height, Values: slices.Clone(r.Values), Colors: slices.Clone(r.Colors)}
}

func sameRaster(a, b *Raster) bool {
	return a.Width == b.Width && a.Height == b.Height && slices.Equal(a.Values, b.Values) && slices.Equal(a.Colors, b.Colors)
}

func sameMesh(a, b *Mesh) bool {
	return a.Pivot == b.Pivot && slices.Equal(a.Positions, b.Positions) &&
		slices.Equal(a.Indices, b.Indices) && slices.Equal(a.UVs, b.UVs) &&
		slices.Equal(a.Normals, b.Normals) && slices.Equal(a.NormalGroups, b.NormalGroups) && slices.Equal(a.Colors, b.Colors) &&
		slices.Equal(a.Sections, b.Sections) && maps.EqualFunc(a.Weights, b.Weights, slices.Equal[[]matrix.Float])
}

func capture[T any](copies *map[*T]*T, input *T, clone func(*T) *T, equal func(*T, *T) bool) *T {
	if input == nil {
		return nil
	}
	if v := (*copies)[input]; v != nil {
		return v
	}
	if *copies == nil {
		*copies = make(map[*T]*T)
	}
	stored := input
	if equal != nil {
		for _, existing := range *copies {
			if equal(input, existing) {
				(*copies)[input] = existing
				return existing
			}
		}
	}
	if clone != nil {
		stored = clone(input)
	}
	(*copies)[input] = stored
	return stored
}

func visitOperations(layers []Layer, visit func(*Operation)) {
	for i := range layers {
		for j := range layers[i].Operations {
			visit(&layers[i].Operations[j])
		}
		visitOperations(layers[i].Children, visit)
	}
}

// List presets last to preserve existing layer operation ordinals.
func (d *Document) visitSources(visit func(*Operation)) {
	visitOperations(d.Layers, visit)
	for i := range d.Presets {
		visit(&d.Presets[i].Settings)
	}
}

func existingSources(d *Document) sourceCopies {
	var pool sourceCopies
	d.visitSources(func(op *Operation) {
		capture(&pool.meshes, op.Source, nil, nil)
		capture(&pool.rasters, op.Raster, nil, nil)
	})
	return pool
}

// External callers can reuse a mutable buffer between strokes. Compare to
// the frozen data, never to the address of the caller's buffer.
func (s *Session) captureOperation(op Operation) Operation {
	op = op.CloneSettings()
	if op.Source == nil && op.Raster == nil {
		return op
	}
	pool := existingSources(&s.Doc)
	op.Source = capture(&pool.meshes, op.Source, copyMesh, sameMesh)
	op.Raster = capture(&pool.rasters, op.Raster, copyRaster, sameRaster)
	return op
}

// Arbitrary Edit callbacks receive a private deep copy. Before recording
// that document, share the unchanged snapshots with its undo state.
func (s *Session) reuseSources(d *Document) {
	if sameMesh(&d.Base, &s.Doc.Base) {
		d.Base = s.Doc.Base
	}
	pool := existingSources(&s.Doc)
	d.visitSources(func(op *Operation) {
		op.Source = capture(&pool.meshes, op.Source, nil, sameMesh)
		op.Raster = capture(&pool.rasters, op.Raster, nil, sameRaster)
	})
}

// Keep the first occurrence of each source inline as in version one.
// Repeated operations reference that occurrence by its one-based ordinal
// in depth-first layer order. References are private to a single encoding,
// so reordering an operation or deleting the first stamp is safe.
type sourceFile struct {
	Document
	CustomName  bool              `json:"customName,omitempty"`  // artist label independent of the asset filename
	ActiveLayer int               `json:"activeLayer,omitempty"` // one-based depth-first index, absent selects the last layer
	References  []sourceReference `json:"references,omitempty"`
}

type sourceReference struct {
	Operation int `json:"operation"`
	Mesh      int `json:"mesh,omitempty"`
	Raster    int `json:"raster,omitempty"`
}

func reference[T any](seen map[*T]int, p **T, ordinal int) int {
	if *p == nil {
		return 0
	}
	if first := seen[*p]; first > 0 {
		*p = nil
		return first
	}
	seen[*p] = ordinal
	return 0
}

// EncodeSource is shared by disk persistence and the automation revision
// calculation. Never materialize a full image per brush stamp.
func EncodeSource(w io.Writer, d *Document) error {
	return sourceFile{Document: *d}.encode(w)
}

func (file sourceFile) encode(w io.Writer) error {
	file.Layers = cloneLayers(file.Layers, false)
	file.Presets = slices.Clone(file.Presets)
	meshes, rasters := make(map[*Mesh]int), make(map[*Raster]int)
	ordinal := 0
	file.visitSources(func(op *Operation) {
		ordinal++
		ref := sourceReference{Operation: ordinal, Mesh: reference(meshes, &op.Source, ordinal), Raster: reference(rasters, &op.Raster, ordinal)}
		if ref.Mesh != 0 || ref.Raster != 0 {
			file.References = append(file.References, ref)
		}
	})
	return json.NewEncoder(w).Encode(file)
}

func (f *sourceFile) resolve() error {
	var ops []*Operation
	f.visitSources(func(op *Operation) { ops = append(ops, op) })
	last := 0
	for _, r := range f.References {
		if r.Operation <= last || r.Operation > len(ops) || r.Mesh < 0 || r.Raster < 0 || r.Mesh >= r.Operation || r.Raster >= r.Operation || (r.Mesh == 0 && r.Raster == 0) {
			return fmt.Errorf("invalid terrain source reference at operation %d", r.Operation)
		}
		last = r.Operation
		op := ops[last-1]
		if r.Mesh > 0 {
			if op.Source != nil || ops[r.Mesh-1].Source == nil {
				return fmt.Errorf("invalid mesh reference at operation %d", last)
			}
			op.Source = ops[r.Mesh-1].Source
		}
		if r.Raster > 0 {
			if op.Raster != nil || ops[r.Raster-1].Raster == nil {
				return fmt.Errorf("invalid raster reference at operation %d", last)
			}
			op.Raster = ops[r.Raster-1].Raster
		}
	}
	// Canonicalize duplicate inline snapshots from older saves.
	var empty Session
	empty.reuseSources(&f.Document)
	return nil
}
