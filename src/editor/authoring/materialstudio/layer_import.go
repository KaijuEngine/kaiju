// Copyright (c) 2015-present Brent Farris. MIT License.

package materialstudio

import (
	"fmt"
	"strings"

	"kaijuengine.com/materials"
)

// AppendStack stamps an independent copy of a saved material's effects onto
// the current surface. The destination keeps its body, opacity, renderer
// settings and hand-authored graph. Shared functions stay linked within the
// copy. Masks, local functions and controls follow their graph dependencies.
func AppendStack(dst *materials.Document, src materials.Document) error {
	return appendEffects(dst, src, "")
}

func appendEffects(dst *materials.Document, src materials.Document, layer string) error {
	source, err := materials.Link(src, nil)
	if err != nil {
		return err
	}
	if _, err := materials.Compile(source); err != nil {
		return err
	}
	from := readStack(&source)
	if len(from.layers) == 0 {
		return fmt.Errorf("%s has no editable effects", src.Name)
	}
	if err := from.checkConnections(); err != nil {
		return err
	}
	// Detach only the structural wire. A custom mask may still refer to
	// nodes in the original body, which should travel with the mask.
	if layer != "" {
		i, err := from.find(layer)
		if err != nil {
			return err
		}
		from.layers = from.layers[i : i+1]
	}
	from.base = ""
	from.wire()
	return editStack(dst, func(s *layerStack) error {
		namespace := nextGraphID("Stack", s.namespaceTaken)
		prefix := namespace + "."
		label := namespace + " / "
		nodes, functions, params := map[string]bool{}, map[string]bool{}, map[string]bool{}
		declarations := make(map[string]*materials.Function, len(source.Functions))
		for i := range source.Functions {
			f := &source.Functions[i]
			declarations[f.ID] = f
		}
		// Resolve by ID before rewriting. Function inputs are local to each
		// definition, so only calls and exposed parameter IDs need namespacing.
		var visit func(*materials.Node) error
		visit = func(n *materials.Node) error {
			switch n.Op {
			case "param":
				params[n.Ref] = true
				n.Ref = prefix + n.Ref
			case "call":
				f := declarations[n.Ref]
				n.Ref = prefix + n.Ref
				if !functions[f.ID] {
					functions[f.ID] = true
					for i := range f.Nodes {
						if err := visit(&f.Nodes[i]); err != nil {
							return err
						}
					}
				}
			case "scene_color", "scene_depth":
				return fmt.Errorf("%s needs scene inputs, copy its transparent material instead", n.ID)
			}
			return nil
		}
		var collect func(string) error
		collect = func(id string) error {
			if id == "" || nodes[id] {
				return nil
			}
			nodes[id] = true
			n := from.nodes[id]
			if n == nil {
				return fmt.Errorf("missing layer dependency %q", id)
			}
			for i, arg := range n.Args {
				if err := collect(arg); err != nil {
					return err
				}
				n.Args[i] = prefix + arg
			}
			return visit(n)
		}
		for _, l := range from.layers {
			// Muted effects and their blend helpers are intentionally outside
			// the output's reachability tree, but remain editable.
			if err := collect(l.ID); err != nil {
				return err
			}
			if err := collect(l.ID + ".effect"); err != nil {
				return err
			}
			if l.Blend != "mix" {
				if err := collect(l.ID + ".blend"); err != nil {
					return err
				}
			}
			l.ID = prefix + l.ID
			l.Name = label + l.Name
			s.layers = append(s.layers, l)
		}
		// Preserve source order and layout, offset to the right of the
		// destination. Never relocate existing nodes on import.
		start := len(s.doc.Nodes)
		for _, n := range source.Nodes {
			if !nodes[n.ID] {
				continue
			}
			n.ID = prefix + n.ID
			if id, ok := strings.CutPrefix(n.Role, "control:"); ok {
				n.Role = "control:" + prefix + id
			}
			s.doc.Nodes = append(s.doc.Nodes, n)
		}
		for _, p := range source.Parameters {
			if !params[p.ID] {
				continue
			}
			p.ID = prefix + p.ID
			p.Group = label + p.Group
			s.doc.Parameters = append(s.doc.Parameters, p)
		}
		for _, f := range source.Functions {
			if !functions[f.ID] {
				continue
			}
			f.ID = prefix + f.ID
			f.Label = label + f.Label
			s.doc.Functions = append(s.doc.Functions, f)
		}
		s.placeLayerNodes(start, true)
		return nil
	})
}
