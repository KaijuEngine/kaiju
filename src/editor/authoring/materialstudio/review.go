// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	m "kaijuengine.com/materials"
)

// NodeInfo includes the synthetic output and the possible types of each
// input pin after applying constraints from other incoming wires.
type NodeInfo struct {
	ID        string    `json:"id"`
	Op        string    `json:"op"`
	Label     string    `json:"label,omitempty"`
	Role      string    `json:"role,omitempty"`
	Ref       string    `json:"ref,omitempty"`
	Type      m.Type    `json:"type,omitempty"`
	Inputs    []PinInfo `json:"inputs,omitempty"`
	Consumers []string  `json:"consumers,omitempty"`
}

type PinInfo struct {
	Name   string   `json:"name"`
	Source string   `json:"source,omitempty"`
	Types  []m.Type `json:"types,omitempty"`
}

func InspectGraph(s State, scope string) ([]NodeInfo, error) {
	g, err := OpenGraph(&s.Doc, scope)
	if err != nil {
		return nil, err
	}
	nodes := make([]NodeInfo, len(g.Order))
	consumers := map[string][]string{}
	for i, id := range g.Order {
		n := g.Nodes[id]
		item := NodeInfo{ID: id, Op: n.Op, Label: n.Label, Role: n.Role, Ref: n.Ref, Type: g.Types[id]}
		for pin, name := range g.Pins[id] {
			input := PinInfo{Name: name, Types: g.InputTypes(id, pin)}
			if pin < len(n.Args) && n.Args[pin] != "" {
				input.Source = n.Args[pin]
				consumers[input.Source] = append(consumers[input.Source], id+"/"+name)
			}
			item.Inputs = append(item.Inputs, input)
		}
		nodes[i] = item
	}
	for i := range nodes {
		nodes[i].Consumers = consumers[nodes[i].ID]
	}
	return nodes, nil
}

type Lock struct {
	Kind  string `json:"kind"`
	Scope string `json:"scope,omitempty"`
	ID    string `json:"id"`
}

// Snapshot the protected declaration and its referenced controls and functions.
// Following ordinary data wires here would freeze the entire input surface
// whenever a layer near the end of the stack was locked.
func protected(s State, lock Lock) (map[Lock]any, error) {
	values := map[Lock]any{}
	var visit func(Lock) error
	visit = func(k Lock) error {
		if _, seen := values[k]; seen {
			return nil
		}
		missing := fmt.Errorf("unknown %s %q in scope %q", k.Kind, k.ID, k.Scope)
		if k.ID == "" || (k.Scope != "" && k.Kind != "node" && k.Kind != "group") {
			return missing
		}
		switch k.Kind {
		case "node":
			if k.ID == GraphOutput {
				g, err := OpenGraph(&s.Doc, k.Scope)
				if err != nil {
					return err
				}
				values[k] = g.Nodes[k.ID]
				return nil
			}
			n := FindNode(&s.Doc, k.Scope, k.ID)
			if n == nil {
				return missing
			}
			values[k] = n
			switch n.Op {
			case "param":
				return visit(Lock{Kind: "parameter", ID: n.Ref})
			case "call":
				return visit(Lock{Kind: "function", ID: n.Ref})
			}
		case "parameter":
			p := Parameter(&s.Doc, k.ID)
			if p == nil {
				return missing
			}
			values[k] = p
			for _, r := range s.Responses {
				for _, track := range r.Tracks {
					if track.Parameter == k.ID {
						// The response range, default and type affect this track.
						// Other controls driven by the same input remain editable.
						driver := r
						driver.Tracks = []ResponseTrack{track}
						values[Lock{Kind: "response", Scope: r.ID, ID: k.ID}] = driver
					}
				}
			}
		case "function":
			f := (&Graph{doc: &s.Doc}).function(k.ID)
			if f == nil {
				return missing
			}
			values[k] = f
			for _, n := range f.Nodes {
				if n.Op == "call" || n.Op == "param" {
					if err := visit(Lock{Kind: "node", Scope: k.ID, ID: n.ID}); err != nil {
						return err
					}
				}
			}
		case "group":
			for _, f := range s.Frames {
				if f.Scope == k.Scope && f.Label == k.ID {
					if values[k] != nil {
						return fmt.Errorf("ambiguous group %q", k.ID)
					}
					values[k] = f
					for _, id := range f.Nodes {
						if err := visit(Lock{Kind: "node", Scope: k.Scope, ID: id}); err != nil {
							return err
						}
					}
				}
			}
			if values[k] == nil {
				return missing
			}
		case "layer":
			stack := readStack(&s.Doc)
			i, err := stack.find(k.ID)
			if err != nil {
				return err
			}
			values[k] = stack.layers[i]
			for _, c := range s.Lighting {
				if c.Layer == k.ID {
					values[Lock{Kind: "lighting", ID: k.ID}] = c
				}
			}
			for _, m := range s.Masks {
				if m.Layer == k.ID {
					values[Lock{Kind: "mask", ID: k.ID}] = m
				}
			}
			for _, n := range s.Doc.Nodes {
				if n.ID == k.ID || strings.HasPrefix(n.ID, k.ID+".") || n.Role == "control:"+k.ID {
					if err := visit(Lock{Kind: "node", ID: n.ID}); err != nil {
						return err
					}
				}
			}
		default:
			return fmt.Errorf("unknown lock kind %q", k.Kind)
		}
		return nil
	}
	return values, visit(lock)
}

func NormalizeLocks(s State, locks []Lock) ([]Lock, error) {
	var out []Lock
	seen := map[Lock]bool{}
	for _, lock := range locks {
		if seen[lock] {
			continue
		}
		if _, err := protected(s, lock); err != nil {
			return nil, err
		}
		seen[lock] = true
		out = append(out, lock)
	}
	return out, nil
}

// ProtectionOwners maps each affected declaration to a protection the
// artist can release. Prefer direct protections over inherited ones.
func (s State) ProtectionOwners() map[Lock]Lock {
	if len(s.Protections) == 0 {
		return nil
	}
	out := map[Lock]Lock{}
	for _, target := range s.Protections {
		out[target] = target
		values, _ := protected(s, target)
		for k := range values {
			if _, ok := out[k]; !ok {
				out[k] = target
			}
		}
	}
	return out
}

// CheckLocks compares complete snapshots, including the indirect effects of
// operations such as rewiring a layer or editing a shared effect definition.
func CheckLocks(before, after State, locks []Lock) error {
	if !slices.Equal(before.Protections, after.Protections) {
		return fmt.Errorf("change artist protections in Material Studio")
	}
	if err := checkTargets(before, after, before.Protections); err != nil {
		return fmt.Errorf("%w. Release the artist protection in Settings", err)
	}
	return checkTargets(before, after, locks)
}

func checkTargets(before, after State, locks []Lock) error {
	for _, lock := range locks {
		a, err := protected(before, lock)
		if err != nil {
			return err
		}
		b, err := protected(after, lock)
		if err != nil || !reflect.DeepEqual(a, b) {
			return fmt.Errorf("would change locked %s %q", lock.Kind, lock.ID)
		}
	}
	return nil
}

type Change struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Before any    `json:"before,omitempty"`
	After  any    `json:"after,omitempty"`
}

// Each selectable path is a complete, typed declaration. Keep diff and merge
// on the same traversal so a review never offers a change it cannot apply.
type review struct {
	changes  []Change
	selected map[string]bool
}

func (r *review) choose(path string, a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return false
	}
	c := Change{Path: path, Kind: "modify", Before: a, After: b}
	if a == nil {
		c.Kind = "add"
	} else if b == nil {
		c.Kind = "remove"
	}
	r.changes = append(r.changes, c)
	if !r.selected[path] {
		return false
	}
	delete(r.selected, path)
	return true
}

func declarations[T any](r *review, kind string, a, b []T, id func(T) string) []T {
	old, next := map[string]T{}, map[string]T{}
	var before, after []string
	for _, v := range a {
		old[id(v)] = v
		before = append(before, id(v))
	}
	for _, v := range b {
		next[id(v)] = v
		after = append(after, id(v))
	}
	out := make([]T, 0, len(a))
	var expected []string
	for _, v := range a {
		key := id(v)
		if w, ok := next[key]; ok {
			expected = append(expected, key)
			if r.choose(kind+"/"+key, v, w) {
				v = w
			}
		} else if r.choose(kind+"/"+key, v, nil) {
			continue
		}
		out = append(out, v)
	}
	for _, v := range b {
		key := id(v)
		if _, ok := old[key]; !ok {
			expected = append(expected, key)
			if r.choose(kind+"/"+key, nil, v) {
				out = append(out, v)
			}
		}
	}
	// Ordinary append/delete operations keep their own order. Present an
	// explicit order change only for insertions and authored reordering.
	if !slices.Equal(expected, after) && r.choose(kind+"-order", before, after) {
		// Keep slots occupied by later artist additions in place. Reorder
		// only declarations present in both the merge and the proposal.
		indices := make([]int, 0, len(out))
		shared := map[string]T{}
		for i, v := range out {
			if _, ok := next[id(v)]; ok {
				indices = append(indices, i)
				shared[id(v)] = v
			}
		}
		for _, key := range after {
			if v, ok := shared[key]; ok {
				out[indices[0]] = v
				indices = indices[1:]
				delete(shared, key)
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (r *review) merge(a, b State) State {
	if r.choose("name", a.Doc.Name, b.Doc.Name) {
		a.Doc.Name = b.Doc.Name
	}
	if r.choose("domain", a.Doc.Domain, b.Doc.Domain) {
		a.Doc.Domain = b.Doc.Domain
	}
	if r.choose("blend", a.Blend, b.Blend) {
		a.Blend = b.Blend
	}
	if r.choose("twoSided", a.TwoSided, b.TwoSided) {
		a.TwoSided = b.TwoSided
	}
	if r.choose("pbr", a.PBR, b.PBR) {
		a.PBR = b.PBR
	}
	if r.choose("shadows", a.Shadows, b.Shadows) {
		a.Shadows = b.Shadows
	}
	if r.choose("skinned", a.Skinned, b.Skinned) {
		a.Skinned = b.Skinned
	}
	if r.choose("cutoff", a.Cutoff, b.Cutoff) {
		a.Cutoff = b.Cutoff
	}
	if r.choose("frames", a.Frames, b.Frames) {
		a.Frames = b.Frames
	}
	if r.choose("routes", a.Routes, b.Routes) {
		a.Routes = b.Routes
	}
	if !reflect.DeepEqual(a.Quality, b.Quality) {
		var from, to any
		if a.Quality != nil {
			from = a.Quality
		}
		if b.Quality != nil {
			to = b.Quality
		}
		if r.choose("quality", from, to) {
			a.Quality = b.Quality
		}
	}
	a.Lighting = declarations(r, "lighting", a.Lighting, b.Lighting, func(c LightingCurve) string { return c.Layer })
	a.Masks = declarations(r, "mask", a.Masks, b.Masks, func(m PaintMask) string { return m.Layer })
	a.Responses = declarations(r, "response", a.Responses, b.Responses, func(v Response) string { return v.ID })
	a.Doc.Parameters = declarations(r, "parameter", a.Doc.Parameters, b.Doc.Parameters, func(p m.Parameter) string { return p.ID })
	a.Doc.Functions = declarations(r, "function", a.Doc.Functions, b.Doc.Functions, func(f m.Function) string { return f.ID })
	a.Doc.Nodes = declarations(r, "node", a.Doc.Nodes, b.Doc.Nodes, func(n m.Node) string { return n.ID })
	outputs := maps.Clone(a.Doc.Outputs)
	if outputs == nil {
		outputs = map[string]string{}
	}
	maps.Copy(outputs, b.Doc.Outputs)
	for _, key := range slices.Sorted(maps.Keys(outputs)) {
		x, y := a.Doc.Outputs[key], b.Doc.Outputs[key]
		var from, to any
		if x != "" {
			from = x
		}
		if y != "" {
			to = y
		}
		if r.choose("output/"+key, from, to) {
			x = y
		}
		if x == "" {
			delete(outputs, key)
		} else {
			outputs[key] = x
		}
	}
	a.Doc.Outputs = outputs
	return a
}

func Compare(a, b State) []Change {
	var r review
	r.merge(a, b)
	return r.changes
}

// Accept rejects stale/unknown paths and incomplete dependency selections.
// A nil selection means the whole proposal. No data aliases either input.
func Accept(base, proposal State, paths []string, locks []Lock) (State, error) {
	if paths == nil {
		// Policies belong to the working material, not the proposal's
		// historical snapshot. The resulting content still has to match.
		proposal.Protections = base.Protections
		return checkedEdit(base, proposal.clone(), locks)
	}
	if len(paths) == 0 {
		return State{}, fmt.Errorf("select at least one change")
	}
	r := review{selected: map[string]bool{}}
	for _, p := range paths {
		r.selected[p] = true
	}
	next := r.merge(base, proposal).clone()
	if len(r.selected) > 0 {
		return State{}, fmt.Errorf("unknown or unchanged paths %v", slices.Sorted(maps.Keys(r.selected)))
	}
	return checkedEdit(base, next, locks)
}

func validateLayout(next State) error {
	clean := next.clone()
	cleanLayout(&clean)
	if !reflect.DeepEqual(clean.Routes, next.Routes) || !reflect.DeepEqual(clean.Frames, next.Frames) {
		return fmt.Errorf("include matching frame and route changes for deleted nodes")
	}
	return nil
}
