// Package materialstudio owns the editable source that travels with a cooked material.
package materialstudio

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// State contains authored data only. Selection, preview, and undo history
// belong to the editing session. Every published material embeds this source.
type State struct {
	Topology    string             `json:"topology,omitempty"`
	Doc         materials.Document `json:"document"`
	Blend       string             `json:"blend"`
	TwoSided    bool               `json:"twoSided,omitempty"`
	PBR         bool               `json:"pbr,omitempty"`
	Skinned     bool               `json:"skinned,omitempty"`
	Shadows     bool               `json:"shadows,omitempty"`
	Cutoff      matrix.Float       `json:"cutoff,omitempty"`
	Frames      []GraphFrame       `json:"frames,omitempty"`
	Routes      []GraphRoute       `json:"routes,omitempty"`
	Lighting    []LightingCurve    `json:"lighting,omitempty"`
	Masks       []PaintMask        `json:"masks,omitempty"`
	Responses   []Response         `json:"responses,omitempty"`
	Protections []Lock             `json:"protections,omitempty"`
	Quality     *QualitySettings   `json:"quality,omitempty"`
}

func FromPreset(id string) (State, error) {
	for _, p := range Presets() {
		if p.ID != id {
			continue
		}
		d, err := NewPreset(id)
		if err != nil {
			return State{}, err
		}
		Arrange(&d)
		blend := p.Blend
		if blend == "" {
			blend = "opaque"
		}
		return State{Doc: d, Blend: blend, PBR: p.PBR, Cutoff: 0.5}, nil
	}
	return State{}, fmt.Errorf("unknown preset %q", id)
}

var ErrNoGraph = errors.New("This material has no Studio graph. Choose a Material Studio asset.")

func ReadSource(raw []byte) (State, error) {
	var asset struct{ Studio *State }
	if err := json.Unmarshal(raw, &asset); err != nil {
		return State{}, err
	}
	if asset.Studio == nil {
		return State{}, ErrNoGraph
	}
	s := *asset.Studio
	if s.Doc.Version != materials.Version || s.Doc.Outputs == nil {
		return State{}, errors.New("Unsupported or incomplete Material Studio source")
	}
	if _, err := materials.Compile(s.Doc); err != nil {
		return State{}, err
	}
	if err := validateExploration(s); err != nil {
		return State{}, err
	}
	return s, nil
}

// Snapshots are immutable. Only the candidate passed to Edit may be mutated.
// Retain sparse revisions during a drag by using one non-empty merge key
// until the pointer is released.
type History struct {
	undo, redo []State
	merge      string
}

func (h *History) CanUndo() bool { return len(h.undo) > 0 }
func (h *History) CanRedo() bool { return len(h.redo) > 0 }
func (h *History) EndGesture()   { h.merge = "" }

// Copy the editable slices directly. Round-tripping through JSON on every
// pointer event is expensive and collapses empty slices into nil.
func (s State) clone() State {
	cloneNodes := func(nodes []materials.Node) []materials.Node {
		out := slices.Clone(nodes)
		for i := range out {
			out[i].Args = slices.Clone(out[i].Args)
			out[i].Value = slices.Clone(out[i].Value)
		}
		return out
	}
	s.Doc.Nodes = cloneNodes(s.Doc.Nodes)
	s.Doc.Outputs = maps.Clone(s.Doc.Outputs)
	s.Doc.Parameters = slices.Clone(s.Doc.Parameters)
	for i := range s.Doc.Parameters {
		p := &s.Doc.Parameters[i]
		p.Default = slices.Clone(p.Default)
		if p.Range != nil {
			p.Range = new(*p.Range)
		}
	}
	s.Doc.Functions = slices.Clone(s.Doc.Functions)
	for i := range s.Doc.Functions {
		f := &s.Doc.Functions[i]
		f.Inputs = slices.Clone(f.Inputs)
		f.Nodes = cloneNodes(f.Nodes)
	}
	s.Routes = slices.Clone(s.Routes)
	s.Protections = slices.Clone(s.Protections)
	s.Quality = s.Quality.clone()
	s.Lighting = slices.Clone(s.Lighting)
	for i := range s.Lighting {
		s.Lighting[i].Stops = slices.Clone(s.Lighting[i].Stops)
	}
	s.Masks = slices.Clone(s.Masks)
	for i := range s.Masks {
		s.Masks[i] = s.Masks[i].clone()
	}
	s.Responses = slices.Clone(s.Responses)
	for i := range s.Responses {
		s.Responses[i] = s.Responses[i].Clone()
	}
	s.Frames = slices.Clone(s.Frames)
	for i := range s.Frames {
		s.Frames[i].Nodes = slices.Clone(s.Frames[i].Nodes)
	}
	return s
}

func (h *History) Edit(s *State, merge string, fn func(*State) error) (bool, error) {
	next := s.clone()
	if err := fn(&next); err != nil {
		return false, err
	}
	if err := CheckLocks(*s, next, nil); err != nil {
		return false, err
	}
	return h.record(s, next, merge)
}

// SetProtection is the artist-only history operation. It cannot combine a
// release with a graph mutation, including during a drag or a branch checkout.
func (h *History) SetProtection(s *State, target Lock, on bool) (bool, error) {
	index := slices.Index(s.Protections, target)
	if (index >= 0) == on {
		return false, nil
	}
	next := *s
	next.Protections = slices.Clone(s.Protections)
	if on {
		if _, err := protected(*s, target); err != nil {
			return false, err
		}
		next.Protections = append(next.Protections, target)
	} else {
		next.Protections = slices.Delete(next.Protections, index, index+1)
		if len(next.Protections) == 0 {
			next.Protections = nil
		}
	}
	return h.record(s, next, "")
}

func (h *History) record(s *State, next State, merge string) (bool, error) {
	if reflect.DeepEqual(*s, next) {
		return false, nil
	}
	if _, err := json.Marshal(next); err != nil {
		return false, err
	}
	if merge == "" || h.merge != merge {
		if len(h.undo) == 100 {
			h.undo = slices.Delete(h.undo, 0, 1)
		}
		h.undo = append(h.undo, *s)
	}
	h.merge = merge
	h.redo = nil
	*s = next
	return true, nil
}
func (h *History) Step(s *State, redo bool) bool {
	from, to := &h.undo, &h.redo
	if redo {
		from, to = to, from
	}
	n := len(*from)
	if n == 0 {
		return false
	}
	*to = append(*to, *s)
	*s = (*from)[n-1]
	*from = slices.Delete(*from, n-1, n)
	h.merge = ""
	return true
}

func Nodes(d *materials.Document, scope string) []materials.Node {
	if scope == "" {
		return d.Nodes
	}
	for i := range d.Functions {
		if d.Functions[i].ID == scope {
			return d.Functions[i].Nodes
		}
	}
	return nil
}
func FindNode(d *materials.Document, scope, id string) *materials.Node {
	nodes := Nodes(d, scope)
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
	}
	return nil
}

func Parameter(d *materials.Document, id string) *materials.Parameter {
	for i := range d.Parameters {
		if d.Parameters[i].ID == id {
			return &d.Parameters[i]
		}
	}
	return nil
}
func UniqueParameter(d *materials.Document, base string) string {
	id := base
	for i := 2; Parameter(d, id) != nil; i++ {
		id = fmt.Sprintf("%s%d", base, i)
	}
	return id
}

func Expose(d *materials.Document, scope, id string) error {
	n := FindNode(d, scope, id)
	if n == nil || n.Op != "const" {
		return errors.New("select a constant to expose")
	}
	p := materials.Parameter{ID: UniqueParameter(d, id), Type: n.Type, Label: n.Label, Default: n.Value}
	d.Parameters = append(d.Parameters, p)
	n.Op, n.Ref, n.Value, n.Type = "param", p.ID, nil, ""
	return nil
}

// ImportFunction copies a closed set of referenced declarations. Collisions
// must never silently retarget an existing call or parameter binding.
func ImportFunction(dst *materials.Document, src materials.Document, id string) error {
	if _, err := materials.Compile(src); err != nil {
		return err
	}
	src = State{Doc: src}.clone().Doc
	seen := map[string]bool{}
	var functions []materials.Function
	var params []materials.Parameter
	var visit func(string) error
	visit = func(key string) error {
		if seen[key] {
			return nil
		}
		seen[key] = true
		i := slices.IndexFunc(src.Functions, func(f materials.Function) bool { return f.ID == key })
		if i < 0 {
			return fmt.Errorf("missing function %s", key)
		}
		f := src.Functions[i]
		for _, other := range dst.Functions {
			if other.ID == key {
				if !reflect.DeepEqual(f, other) {
					return fmt.Errorf("function %s already exists with a different definition", key)
				}
				f.ID = ""
			}
		}
		for _, n := range f.Nodes {
			switch n.Op {
			case "call":
				if err := visit(n.Ref); err != nil {
					return err
				}
			case "param":
				p := Parameter(&src, n.Ref)
				if old := Parameter(dst, n.Ref); old != nil {
					if old.Type != p.Type {
						return fmt.Errorf("conflicting parameter %s", p.ID)
					}
				} else if !slices.ContainsFunc(params, func(q materials.Parameter) bool { return q.ID == p.ID }) {
					params = append(params, *p)
				}
			}
		}
		if f.ID != "" {
			functions = append(functions, f)
		}
		return nil
	}
	if err := visit(id); err != nil {
		return err
	}
	dst.Parameters = append(dst.Parameters, params...)
	dst.Functions = append(dst.Functions, functions...)
	return nil
}

func ValidateName(name string) error {
	if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "/\\:*?\"<>|") {
		return errors.New("Use a material name without path or file separators")
	}
	return nil
}
