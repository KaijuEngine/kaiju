// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// Layer is a view of ordinary graph nodes, never a second source of truth.
// The mix node feeds the layer above. Its first input and the first argument
// to the effect share the previous color. Mask is an optional scalar node ID.
type Layer struct {
	ID, Name, Function, Blend, Mask string
	Enabled, Solo, Local            bool
	Amount                          matrix.Float
}

type layerStack struct {
	doc     *materials.Document
	nodes   map[string]*materials.Node
	layers  []Layer
	base    string
	surface *materials.Node
}

// Layers returns the intact layer chain from the base to the final surface.
// Hand-wiring a layer's structural pins turns that section into a custom base.
// Nodes inside functions and their exposed inputs remain freely editable.
func Layers(d materials.Document) []Layer {
	return readStack(&d).layers
}

func readStack(d *materials.Document) layerStack {
	s := layerStack{doc: d, base: d.Outputs["color"], nodes: make(map[string]*materials.Node, len(d.Nodes))}
	for i := range d.Nodes {
		s.nodes[d.Nodes[i].ID] = &d.Nodes[i]
	}
	if n := s.nodes[d.Outputs["surface"]]; n != nil && n.Op == "surface" && len(n.Args) == 2 {
		s.surface, s.base = n, n.Args[0]
	}
	seen := map[string]bool{}
	for !seen[s.base] {
		l, ok := s.readLayer(s.base)
		if !ok {
			break
		}
		seen[l.ID] = true
		s.layers = append(s.layers, l)
		s.base = s.nodes[l.ID].Args[0]
	}
	slices.Reverse(s.layers)
	return s
}

func (s layerStack) readLayer(id string) (Layer, bool) {
	n, fx, amount := s.nodes[id], s.nodes[id+".effect"], s.nodes[id+".amount"]
	if n == nil || n.Op != "mix" || len(n.Args) != 3 ||
		(n.Role != "layer" && n.Role != "layer.off" && n.Role != "layer.solo") ||
		fx == nil || fx.Op != "call" || len(fx.Args) == 0 || fx.Args[0] != n.Args[0] ||
		amount == nil || amount.Op != "const" || amount.Type != materials.Float || len(amount.Value) != 1 {
		return Layer{}, false
	}
	l := Layer{ID: id, Name: n.Label, Function: fx.Ref, Local: fx.Ref == id+".local", Enabled: n.Role != "layer.off", Solo: n.Role == "layer.solo", Amount: amount.Value[0], Blend: "mix"}
	source := fx.ID
	if b := s.nodes[id+".blend"]; b != nil {
		if (b.Op != "add" && b.Op != "mul") || len(b.Args) != 2 || b.Args[0] != n.Args[0] || b.Args[1] != fx.ID {
			return Layer{}, false
		}
		source, l.Blend = b.ID, "add"
		if b.Op == "mul" {
			l.Blend = "multiply"
		}
	}
	if n.Args[1] != source && n.Args[1] != n.Args[0] {
		return Layer{}, false
	}
	if n.Args[2] != amount.ID {
		mask, weight := s.nodes[id+".mask"], s.nodes[id+".weight"]
		if mask == nil || mask.Op != "saturate" || len(mask.Args) != 1 ||
			weight == nil || weight.ID != n.Args[2] || weight.Op != "mul" || len(weight.Args) != 2 ||
			weight.Args[0] != amount.ID || weight.Args[1] != mask.ID {
			return Layer{}, false
		}
		l.Mask = mask.Args[0]
	}
	return l, true
}

func (s layerStack) checkConnections() error {
	if s.base == "" || s.nodes[s.base] == nil {
		return fmt.Errorf("connect a base color before adding effects")
	}
	solo := slices.ContainsFunc(s.layers, func(l Layer) bool { return l.Solo })
	for _, l := range s.layers {
		n := s.nodes[l.ID]
		if (n.Args[1] != n.Args[0]) != (l.Enabled && (!solo || l.Solo)) {
			return fmt.Errorf("%s has a custom blend connection", l.ID)
		}
	}
	return nil
}

// Edit a private clone and validate the entire candidate before publishing.
// This also catches cycles introduced by reordering a mask dependency or
// removing nodes still in use elsewhere in a manually edited graph.
func editStack(d *materials.Document, edit func(*layerStack) error) error {
	next, err := materials.Link(*d, nil)
	if err != nil {
		return err
	}
	s := readStack(&next)
	if err := s.checkConnections(); err != nil {
		return err
	}
	if err := edit(&s); err != nil {
		return err
	}
	s.wire()
	if _, err := materials.Compile(next); err != nil {
		return err
	}
	*d = next
	return nil
}

// Rewire only structural inputs. Bypassing the entire effect lets the compiler
// prune expensive samples and lighting when the artist mutes or solos layers.
func (s layerStack) wire() {
	prev := s.base
	solo := slices.ContainsFunc(s.layers, func(l Layer) bool { return l.Solo })
	for _, l := range s.layers {
		n, fx := s.nodes[l.ID], s.nodes[l.ID+".effect"]
		n.Label, n.Role = l.Name, "layer"
		if !l.Enabled {
			n.Role = "layer.off"
		} else if l.Solo {
			n.Role = "layer.solo"
		}
		fx.Args[0] = prev
		source := fx.ID
		if l.Blend != "mix" {
			b := s.nodes[l.ID+".blend"]
			b.Args[0] = prev
			source = b.ID
		}
		if !l.Enabled || (solo && !l.Solo) {
			source = prev
		}
		n.Args[0], n.Args[1] = prev, source
		prev = l.ID
	}
	if s.surface != nil {
		s.surface.Args[0] = prev
	} else {
		s.doc.Outputs["color"] = prev
	}
}

// Appending or deleting nodes can relocate the underlying slice.
func (s *layerStack) reindex() {
	clear(s.nodes)
	for i := range s.doc.Nodes {
		n := &s.doc.Nodes[i]
		s.nodes[n.ID] = n
	}
	if s.surface != nil {
		s.surface = s.nodes[s.doc.Outputs["surface"]]
	}
}

func (s *layerStack) find(id string) (int, error) {
	i := slices.IndexFunc(s.layers, func(l Layer) bool { return l.ID == id })
	if i < 0 {
		return -1, fmt.Errorf("no editable layer %q", id)
	}
	return i, nil
}

// Reserve the entire namespace. Hand-authored and detached nodes, exposed
// controls and local definitions may survive removal of a layer.
func (s *layerStack) namespaceTaken(id string) bool {
	return slices.ContainsFunc(s.doc.Nodes, func(n materials.Node) bool { return n.ID == id || strings.HasPrefix(n.ID, id+".") }) ||
		slices.ContainsFunc(s.doc.Functions, func(f materials.Function) bool { return f.ID == id || strings.HasPrefix(f.ID, id+".") }) ||
		slices.ContainsFunc(s.doc.Parameters, func(p materials.Parameter) bool { return p.ID == id || strings.HasPrefix(p.ID, id+".") })
}

// Place only the new subgraph. Running Arrange on the whole document would
// move hand-positioned nodes and leave existing wire routes behind.
func (s *layerStack) placeLayerNodes(start int, keepLayout bool) {
	newNodes := s.doc.Nodes[start:]
	if !keepLayout {
		arrangeNodes(newNodes)
	}
	left, right := newNodes[0].Position[0], s.doc.Nodes[0].Position[0]
	for _, n := range newNodes {
		left = min(left, n.Position[0])
	}
	for _, n := range s.doc.Nodes[:start] {
		right = max(right, n.Position[0])
	}
	for i := range newNodes {
		newNodes[i].Position[0] += right - left + 236
	}
	s.reindex()
}

func (s *layerStack) appendHelper(id string, columns int, n materials.Node) {
	n.Position = s.nodes[id].Position
	n.Position[0] -= matrix.Float(columns * 236)
	for _, other := range s.doc.Nodes {
		if matrix.Abs(other.Position[0]-n.Position[0]) < 236 {
			n.Position[1] = max(n.Position[1], other.Position[1]+matrix.Float(max(1, len(other.Args))*24+100))
		}
	}
	s.doc.Nodes = append(s.doc.Nodes, n)
}

func AddLayer(d *materials.Document, effectID string) error {
	return editStack(d, func(s *layerStack) error {
		effect, controls, fn, err := effectGraph(effectID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(s.doc.Functions, func(f materials.Function) bool { return f.ID == fn.ID })
		if i < 0 {
			arrangeNodes(fn.Nodes)
			s.doc.Functions = append(s.doc.Functions, fn)
		} else if !slices.Equal(s.doc.Functions[i].Inputs, fn.Inputs) {
			return fmt.Errorf("incompatible inputs on shared effect %q", fn.ID)
		}
		base := "layer." + effect.ID
		id, name := nextGraphID(base, s.namespaceTaken), effect.Name
		if id != base {
			name += " " + strings.TrimPrefix(id, base)
		}
		args := []string{s.base}
		start := len(s.doc.Nodes)
		for _, p := range controls {
			p.ID = id + "." + p.ID
			p.Group = name
			s.doc.Parameters = append(s.doc.Parameters, p)
			s.doc.Nodes = append(s.doc.Nodes, materials.Node{ID: p.ID, Op: "param", Ref: p.ID, Role: "control:" + id})
			args = append(args, p.ID)
		}
		s.doc.Nodes = append(s.doc.Nodes,
			materials.Node{ID: id + ".effect", Op: "call", Ref: fn.ID, Args: args, Label: name},
			materials.Constant(id+".amount", materials.Float, 1),
			materials.Apply(id, "mix", s.base, id+".effect", id+".amount"))
		s.layers = append(s.layers, Layer{ID: id, Name: name, Enabled: true, Blend: "mix"})
		s.placeLayerNodes(start, false)
		return nil
	})
}

// SetLayer changes appearance, leaving the identity and function link intact.
func SetLayer(d *materials.Document, l Layer) error {
	return editStack(d, func(s *layerStack) error {
		i, err := s.find(l.ID)
		if err != nil {
			return err
		}
		if !(l.Amount >= 0 && l.Amount <= 1) {
			return fmt.Errorf("amount must be between 0 and 1")
		}
		if l.Blend != "mix" && l.Blend != "add" && l.Blend != "multiply" {
			return fmt.Errorf("unknown layer blend %q", l.Blend)
		}
		if l.Solo && !l.Enabled {
			if s.layers[i].Enabled {
				l.Solo = false
			} else {
				l.Enabled = true
			}
		}
		id := l.ID
		if old := s.layers[i].Name; l.Name != old {
			for j := range s.doc.Parameters {
				p := &s.doc.Parameters[j]
				if n := s.nodes[p.ID]; n != nil && n.Role == "control:"+id && p.Group == old {
					p.Group = l.Name
				}
			}
			if n := s.nodes[id+".effect"]; n.Label == old {
				n.Label = l.Name
			}
		}
		s.nodes[id+".amount"].Value[0] = l.Amount
		if l.Blend != s.layers[i].Blend {
			if l.Blend == "mix" {
				s.doc.Nodes = slices.DeleteFunc(s.doc.Nodes, func(n materials.Node) bool { return n.ID == id+".blend" })
			} else {
				op := "add"
				if l.Blend == "multiply" {
					op = "mul"
				}
				if b := s.nodes[id+".blend"]; b != nil {
					b.Op = op
				} else {
					s.appendHelper(id, 1, materials.Apply(id+".blend", op, s.base, id+".effect"))
				}
			}
			s.reindex()
		}
		if l.Mask != s.layers[i].Mask {
			if l.Mask == "" {
				s.nodes[id].Args[2] = id + ".amount"
				s.doc.Nodes = slices.DeleteFunc(s.doc.Nodes, func(n materials.Node) bool { return n.ID == id+".mask" || n.ID == id+".weight" })
			} else if s.layers[i].Mask != "" {
				s.nodes[id+".mask"].Args[0] = l.Mask
			} else {
				s.nodes[id].Args[2] = id + ".weight"
				s.appendHelper(id, 2, materials.Apply(id+".mask", "saturate", l.Mask))
				s.appendHelper(id, 1, materials.Apply(id+".weight", "mul", id+".amount", id+".mask"))
			}
			s.reindex()
		}
		s.layers[i] = l
		return nil
	})
}

func MoveLayer(d *materials.Document, id string, to int) error {
	return editStack(d, func(s *layerStack) error {
		i, err := s.find(id)
		if err != nil {
			return err
		}
		if to < 0 || to >= len(s.layers) {
			return fmt.Errorf("layer index %d is out of range", to)
		}
		l := s.layers[i]
		s.layers = slices.Insert(slices.Delete(s.layers, i, i+1), to, l)
		return nil
	})
}

func RemoveLayer(d *materials.Document, id string) error {
	return editStack(d, func(s *layerStack) error {
		i, err := s.find(id)
		if err != nil {
			return err
		}
		l := s.layers[i]
		s.layers = slices.Delete(s.layers, i, i+1)
		owned := map[string]bool{id: true, id + ".effect": true, id + ".amount": true}
		if l.Mask != "" {
			owned[id+".mask"], owned[id+".weight"] = true, true
		}
		if l.Blend != "mix" {
			owned[id+".blend"] = true
		}
		params := map[string]bool{}
		s.doc.Nodes = slices.DeleteFunc(s.doc.Nodes, func(n materials.Node) bool {
			if n.Role == "control:"+id && n.Op == "param" && n.ID == n.Ref {
				params[n.ID] = true
				return true
			}
			return owned[n.ID]
		})
		s.doc.Parameters = slices.DeleteFunc(s.doc.Parameters, func(p materials.Parameter) bool { return params[p.ID] })
		s.reindex()
		return nil
	})
}

// MakeLocal forks a layer's shared implementation without touching any other
// call site. The original stays available in the document's function library.
func MakeLocal(d *materials.Document, id string) error {
	return editStack(d, func(s *layerStack) error {
		i, err := s.find(id)
		if err != nil {
			return err
		}
		l := s.layers[i]
		if l.Local {
			return nil
		}
		for _, fn := range s.doc.Functions {
			if fn.ID == l.Function {
				fn.ID = id + ".local"
				fn.Label = l.Name + " (local)"
				fn.Inputs = slices.Clone(fn.Inputs)
				fn.Nodes = slices.Clone(fn.Nodes)
				for i := range fn.Nodes {
					n := &fn.Nodes[i]
					n.Args = slices.Clone(n.Args)
					n.Value = slices.Clone(n.Value)
				}
				s.doc.Functions = append(s.doc.Functions, fn)
				s.nodes[id+".effect"].Ref = fn.ID
				return nil
			}
		}
		return fmt.Errorf("missing function %q", l.Function)
	})
}
