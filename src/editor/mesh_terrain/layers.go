package mesh_terrain

import (
	"errors"
	"fmt"
	"slices"
)

// Keep both the local index and the parent's slice so reparenting never
// relies on layer names being unique.
type layerRef struct {
	layer          *Layer
	siblings       *[]Layer
	index          int
	parent         *layerRef
	locked, hidden bool
	flat, depth    int
}

// LayerState describes a row in the depth-first stack. Parent is a zero-based
// row index, or -1 for a top-level layer. Hidden and Locked include ancestors.
type LayerState struct {
	Layer          *Layer
	Parent, Depth  int
	Hidden, Locked bool
}

func (s *Session) LayerStack() []LayerState {
	refs := layerRefs(&s.Doc)
	out := make([]LayerState, len(refs))
	for i, ref := range refs {
		parent := -1
		if ref.parent != nil {
			parent = ref.parent.flat
		}
		out[i] = LayerState{Layer: ref.layer, Parent: parent, Depth: ref.depth, Hidden: ref.hidden, Locked: ref.locked}
	}
	return out
}

func (l Layer) blends() bool {
	return l.Opacity != 1 || l.Mask != "" || l.Blend == "raise" || l.Blend == "lower"
}

func containsLocked(layers []Layer) bool {
	for _, l := range layers {
		if l.Locked || containsLocked(l.Children) {
			return true
		}
	}
	return false
}

func layerRefs(d *Document) []*layerRef {
	var result []*layerRef
	var visit func(*[]Layer, *layerRef)
	visit = func(group *[]Layer, parent *layerRef) {
		for i := range *group {
			l := &(*group)[i]
			r := &layerRef{layer: l, siblings: group, index: i, parent: parent, locked: l.Locked, hidden: l.Hidden || l.Opacity == 0, flat: len(result)}
			if parent != nil {
				r.depth = parent.depth + 1
				r.locked = r.locked || parent.locked
				r.hidden = r.hidden || parent.hidden
			}
			result = append(result, r)
			visit(&l.Children, r)
		}
	}
	visit(&d.Layers, nil)
	return result
}

func (s *Session) Layers() []*Layer {
	refs := layerRefs(&s.Doc)
	layers := make([]*Layer, len(refs))
	for i, r := range refs {
		layers[i] = r.layer
	}
	return layers
}

func (s *Session) LayerLocked(index int) bool {
	refs := layerRefs(&s.Doc)
	return index < 0 || index >= len(refs) || refs[index].locked
}

func (s *Session) Layer(index int) *Layer {
	refs := layerRefs(&s.Doc)
	if index < 0 || index >= len(refs) {
		return nil
	}
	return refs[index].layer
}

func (s *Session) AddLayer(name string) error {
	if s.Stroking() {
		return errors.New("finish the active stroke first")
	}
	d := s.Doc.clone(false)
	d.Layers = append(d.Layers, Layer{Name: name, Opacity: 1})
	return s.replace(d, len(layerRefs(&d))-1)
}

func (s *Session) LayerAction(action string) error {
	return s.LayerActionAt(s.Active, action)
}

// LayerActionAt applies a row button directly. A refused edit leaves the
// previous selection intact, and undo restores the previously active layer.
func (s *Session) LayerActionAt(index int, action string) error {
	if s.Stroking() {
		return errors.New("finish the active stroke first")
	}
	d := s.Doc.clone(false)
	refs := layerRefs(&d)
	if index < 0 || index >= len(refs) {
		return errors.New("select a layer")
	}
	ref := refs[index]
	if ref.locked && !(action == "lock" && (ref.parent == nil || !ref.parent.locked)) {
		return errors.New("layer is locked")
	}
	group, i := ref.siblings, ref.index
	l := *ref.layer
	var selected *Layer
	switch action {
	case "lock":
		ref.layer.Locked = !ref.layer.Locked
	case "hide":
		ref.layer.Hidden = !ref.layer.Hidden
	case "delete":
		if containsLocked(l.Children) {
			return errors.New("cannot delete a group containing locked layers")
		}
		*group = slices.Delete(*group, i, i+1)
	case "group", "merge":
		// Preserve individual opacity, input masks and erase baselines.
		children := []Layer{l}
		if action == "merge" {
			if i == 0 || (*group)[i-1].Locked {
				return errors.New("need an unlocked preceding sibling")
			}
			children = []Layer{(*group)[i-1], l}
			*group = slices.Delete(*group, i, i+1)
			i--
		}
		(*group)[i] = Layer{Name: l.Name + " group", Opacity: 1, Children: children}
		selected = &(*group)[i]
	case "ungroup":
		if len(l.Children) == 0 || len(l.Operations) != 0 || l.blends() || l.Hidden {
			return errors.New("ungroup requires a visible group at full opacity with no operations, mask or blending")
		}
		if slices.ContainsFunc(l.Children, func(child Layer) bool { return child.Locked }) {
			return errors.New("unlock child layers before ungrouping")
		}
		*group = slices.Replace(*group, i, i+1, l.Children...)
		selected = &(*group)[i]
	case "duplicate":
		l.Name += " copy"
		l.Children = cloneLayers(l.Children, false)
		l.Operations = slices.Clone(l.Operations)
		*group = slices.Insert(*group, i+1, l)
		selected = &(*group)[i+1]
	case "up", "down":
		j := i - 1
		if action == "down" {
			j = i + 1
		}
		if j < 0 || j >= len(*group) {
			return errors.New("cannot move layer further")
		}
		items := *group
		if items[j].Locked {
			return errors.New("cannot reorder a locked layer")
		}
		items[i], items[j] = items[j], items[i]
		selected = &items[j]
	case "nest":
		if i == 0 || (*group)[i-1].Locked {
			return errors.New("need an unlocked preceding sibling")
		}
		*group = slices.Delete(*group, i, i+1)
		parent := &(*group)[i-1]
		parent.Children = append(parent.Children, l)
		selected = &parent.Children[len(parent.Children)-1]
	case "unnest":
		if ref.parent == nil {
			return errors.New("already at root")
		}
		*group = slices.Delete(*group, i, i+1)
		dst, j := ref.parent.siblings, ref.parent.index+1
		*dst = slices.Insert(*dst, j, l)
		selected = &(*dst)[j]
	default:
		return fmt.Errorf("unknown layer action %q", action)
	}
	active := index
	if selected != nil {
		for j, r := range layerRefs(&d) {
			if r.layer == selected {
				active = j
				break
			}
		}
	}
	return s.replace(d, active)
}
