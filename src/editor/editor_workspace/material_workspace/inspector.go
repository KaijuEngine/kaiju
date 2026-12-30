package material_workspace

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

func (w *Workspace) properties() {
	r := w.rows("properties")
	switch w.inspector {
	case "explore":
		w.explorePanel(r)
	case "parameter":
		w.parameterEditor(r, w.paramID)
	case "settings":
		w.settings(r)
	case "selection":
		if w.tab == "layers" {
			w.layerControls(r)
		} else {
			w.nodeControls(r)
		}
	default:
		var groups []string
		for _, p := range w.state.Doc.Parameters {
			if !slices.Contains(groups, p.Group) {
				groups = append(groups, p.Group)
			}
		}
		if len(groups) == 0 {
			r.hint("Select a graph constant and expose it here.")
		}
		for _, group := range groups {
			label := group
			if label == "" {
				label = "Material"
				if w.state.Doc.Domain == m.DomainCamera {
					label = "Camera Effect"
				}
			}
			if w.folded[group] {
				label = "+  " + label
			} else {
				label = "−  " + label
			}
			click(r.help(r.label("group", label), "Expand or collapse this section without changing its values."), func() { w.folded[group] = !w.folded[group]; w.refresh() })
			if w.folded[group] {
				continue
			}
			for _, p := range w.state.Doc.Parameters {
				if p.Group == group {
					w.control(r, p)
				}
			}
		}
		r.button("Reset all to saved defaults", "Restore matching controls from the last saved or loaded material. New controls and painted masks keep their current values.", func() {
			w.edit(func(s *ms.State) error {
				for i := range s.Doc.Parameters {
					resetParam(&s.Doc.Parameters[i], &w.baseline.Doc)
				}
				return nil
			})
		})
	}
}
func resetParam(p *m.Parameter, base *m.Document) {
	// The strokes and their generated texture form a single edit.
	if ms.IsPaintTexture(p.ID) && textures.IsEmbeddedBaked(p.Asset) {
		return
	}
	if old := ms.Parameter(base, p.ID); old != nil && old.Type == p.Type {
		p.Default, p.Asset = slices.Clone(old.Default), old.Asset
	}
}

func (w *Workspace) changeParam(id, key string, fn func(*m.Parameter)) {
	w.gesture(key, func(s *ms.State) error {
		p := ms.Parameter(&s.Doc, id)
		if p == nil {
			return fmt.Errorf("unknown parameter %s", id)
		}
		fn(p)
		return nil
	})
}
func (w *Workspace) control(r controls, p m.Parameter) {
	name := p.Label
	if name == "" {
		name = p.ID
	}
	help := parameterHelp(&w.state.Doc, p)
	r.help(r.label("heading", name), help)
	if lock, ok := w.graph.protections[ms.Lock{Kind: "parameter", ID: p.ID}]; ok {
		r.hint("Protected by " + lock.Kind + " " + lock.ID)
	}
	if p.Description != "" {
		r.hint(p.Description)
	}
	update := func(fn func(*m.Parameter)) { w.changeParam(p.ID, "", fn) }
	values := p.Default
	if len(values) == 0 {
		values = make([]matrix.Float, width(p.Type))
	}
	set := func(v []matrix.Float) { update(func(p *m.Parameter) { p.Default = v }) }
	switch p.Type {
	case m.Color:
		r.color(help, values, set)
	case m.Texture2D, m.ColorTexture:
		if textures.IsEmbeddedBaked(p.Asset) {
			if layer, ok := ms.PaintTextureLayer(p.ID); ok {
				for _, mask := range w.state.Masks {
					if mask.Layer != layer {
						continue
					}
					width, height, _ := mask.Dimensions()
					r.readout(fmt.Sprintf("%dx%d · %d brush strokes", width, height, len(mask.Strokes)), "Size of the generated mask and the number of stored strokes used to rebuild it.")
					r.button("Edit painted mask", "Open Paint for the layer that owns this mask. Editing the strokes rebuilds its texture.", func() {
						w.layer = layer
						w.startExploration()
						if w.inspector == "explore" {
							w.exploration.tool = "Paint"
							w.exploration.layer = layer
							w.refresh()
						}
					})
					return
				}
			}
		}
		r.button("Choose texture", help, func() {
			w.pick("Texture", func(id string) { update(func(p *m.Parameter) { p.Asset = id }) })
		})
		if textures.IsEmbeddedBaked(p.Asset) {
			r.hint("Embedded texture · publish to create a project asset.")
		} else {
			r.field("Asset", help, p.Asset, func(id string) { update(func(p *m.Parameter) { p.Asset = id }) })
		}
	case m.Sampler:
		r.choose("Filter", help, []string{"Linear", "Nearest"}, p.Asset, func(v string) { update(func(p *m.Parameter) { p.Asset = v }) })
	case m.Bool:
		r.check("Enabled", help, values[0] != 0, func(b bool) {
			x := matrix.Float(0)
			if b {
				x = 1
			}
			set([]matrix.Float{x})
		})
	case m.Float, m.Int:
		lo, hi := min(0, values[0]), max(1, values[0])
		if p.Range != nil {
			lo, hi = p.Range[0], p.Range[1]
		}
		if p.Range == nil {
			r.vector("Value", help, values, set)
		} else {
			r.slider(help, values[0], lo, hi, p.Type == m.Int, func(v matrix.Float, drag bool) {
				key := ""
				if drag {
					key = p.ID
				}
				w.changeParam(p.ID, key, func(p *m.Parameter) { p.Default = []matrix.Float{v} })
			})
		}
	default:
		r.vector(string(p.Type), help, values, set)
	}
	if w.inspector == "controls" {
		r.pair("Edit the layout and description of "+name+" or reset its value to the last saved or loaded default.", "Edit control", func() { w.paramID = p.ID; w.inspect("parameter") }, "Reset", func() { update(func(p *m.Parameter) { resetParam(p, &w.baseline.Doc) }) })
	}
}

func (w *Workspace) parameterEditor(r controls, id string) {
	p := ms.Parameter(&w.state.Doc, id)
	if p == nil {
		r.hint("Select a parameter in Controls.")
		return
	}
	w.protectionToggle(r, "Protect value", ms.Lock{Kind: "parameter", ID: id})
	w.control(r, *p)
	r.heading("Control layout")
	edit := func(fn func(*m.Parameter)) { w.changeParam(id, "", fn) }
	r.field("Label", "Changes the control's display name. Its parameter ID and existing graph references stay the same.", p.Label, func(v string) { edit(func(p *m.Parameter) { p.Label = v }) })
	r.field("Group", "Sets the collapsible section this control appears in. Use the same group name to place controls together.", p.Group, func(v string) { edit(func(p *m.Parameter) { p.Group = v }) })
	r.field("Description", "Describes the parameter below its heading and in its hover tooltip. Explain how the material changes as the value changes.", p.Description, func(v string) { edit(func(p *m.Parameter) { p.Description = v }) })
	if p.Type == m.Float || p.Type == m.Int {
		bounds := ""
		if p.Range != nil {
			bounds = format(p.Range[:]...)
		}
		r.field("Min  Max", "Enter the lower and upper limits for the value slider, in increasing order. Clear the field to use a numeric input without slider limits.", bounds, func(v string) {
			if v == "" {
				edit(func(p *m.Parameter) { p.Range = nil })
				return
			}
			limits, err := numbers(v, 2)
			if err != nil || limits[0] >= limits[1] {
				w.status("Use two increasing numbers for the range")
				w.refresh()
				return
			}
			edit(func(p *m.Parameter) { p.Range = &[2]matrix.Float{limits[0], limits[1]} })
		})
	}
	move := func(delta int) {
		w.edit(func(s *ms.State) error {
			ps := s.Doc.Parameters
			i := slices.IndexFunc(ps, func(p m.Parameter) bool { return p.ID == id })
			if i >= 0 && i+delta >= 0 && i+delta < len(ps) {
				ps[i+delta], ps[i] = ps[i], ps[i+delta]
			}
			return nil
		})
	}
	r.pair("Move this parameter one place in the control order. Groups appear in the order their first parameters occur.", "Move earlier", func() { move(-1) }, "Move later", func() { move(1) })
	r.pair("Insert a reference to this control in the graph, or remove the control once no graph or function references it.", "Use in graph", func() { w.showTab("graph"); w.graph.Add(m.Node{Op: "param", Ref: id}) }, "Remove", func() {
		w.edit(func(s *ms.State) error {
			used := func(n m.Node) bool { return n.Op == "param" && n.Ref == id }
			for _, f := range s.Doc.Functions {
				if slices.ContainsFunc(f.Nodes, used) {
					return fmt.Errorf("Used in function %s", f.ID)
				}
			}
			if slices.ContainsFunc(s.Doc.Nodes, used) {
				return errors.New("Remove the graph reference first")
			}
			s.Doc.Parameters = slices.DeleteFunc(s.Doc.Parameters, func(p m.Parameter) bool { return p.ID == id })
			w.inspect("controls")
			return nil
		})
	})
}
func (w *Workspace) settings(r controls) {
	s := w.state
	w.protectionSettings(r)
	if s.Doc.Domain == m.DomainCamera {
		r.heading("Camera Effect")
		r.hint("Output display RGB after grading. Save the graph to update all uses in Lighting.")
		r.hint("Use previous_pass for this frame and history_color for the last complete frame.")
		return
	}
	r.heading("Runtime")
	r.choose("Domain", "Sets which shader outputs the graph accepts. Surface supports PBR outputs. Unlit and Lighting use the graph's own shading.", []string{"surface", "unlit", "lighting"}, string(s.Doc.Domain), func(v string) {
		w.edit(func(s *ms.State) error { s.Doc.Domain = m.Domain(v); return nil })
	})
	r.choose("Blend", "Opaque fills the surface. Masked discards pixels below the alpha cutoff. Transparent blends by opacity. Additive adds RGB directly. Both disable shadow casting.", []string{"opaque", "masked", "transparent", "additive"}, s.Blend, func(v string) {
		w.edit(func(s *ms.State) error {
			s.Blend = v
			if m.IsBlended(v) {
				s.Shadows = false
			}
			return nil
		})
	})
	if s.Blend == "masked" {
		r.labeledSlider("Alpha cutoff", "Discard pixels whose opacity is below this threshold. Raising it cuts away more of the masked surface.", s.Cutoff, 0, 1, false, func(v matrix.Float, drag bool) {
			key := ""
			if drag {
				key = "cutoff"
			}
			w.gesture(key, func(s *ms.State) error { s.Cutoff = v; return nil })
		})
	}
	if s.Blend == "additive" {
		r.hint("Additive ignores opacity. Multiply color by a mask or intensity to fade the effect.")
	}
	if s.Blend == "masked" {
		r.hint("Masked materials draw both faces.")
	} else {
		r.check("Two-sided", "Draw both faces and flip the lighting normal for back faces.", s.TwoSided, func(b bool) { w.edit(func(s *ms.State) error { s.TwoSided = b; return nil }) })
	}
	r.check("PBR lighting", "Use physically based shading for a Surface graph. Scene lights and reflections respond to inputs such as roughness, metallic and normal.", s.PBR, func(b bool) { w.edit(func(s *ms.State) error { s.PBR = b; return nil }) })
	r.check("Skinned", "Build a shader that deforms vertices using joint indices, weights and bone transforms for animated meshes.", s.Skinned, func(b bool) { w.edit(func(s *ms.State) error { s.Skinned = b; return nil }) })
	if !m.IsBlended(s.Blend) {
		r.check("Cast shadows", "Build a shadow pass for the material. Masked surfaces use the alpha cutoff to shape their shadow.", s.Shadows, func(b bool) { w.edit(func(s *ms.State) error { s.Shadows = b; return nil }) })
	}
	if m.SupportsBakeOutput(s.Doc.Domain) {
		r.heading("Bake Output")
		r.hint("Empty bake pins inherit the surface. Use Nodes → Connect Bake Output to edit the links. Connect bake_time to a constant in seconds to freeze animation for GI.")
		if _, _, err := s.CompileBakeInputs(); err != nil {
			r.hint(err.Error())
		}
	}
	r.heading("Preview exposure")
	r.field("HDR path", "Load an HDR panorama for reflections in the local preview rigs. Clear the path to remove the panorama.", w.preview.environmentPath, func(path string) { w.report(w.preview.environment(path)) })
	r.slider("Adjust brightness in the local preview rigs. Higher values brighten the view. Stage uses its own environment.", w.preview.exposure, .05, 5, false, func(v matrix.Float, _ bool) { w.preview.lighting(w.preview.rig, v) })
	r.heading("Build diagnostics")
	p, err := m.Compile(s.Doc)
	if err != nil {
		r.hint(err.Error())
		var diag *m.Diagnostic
		if errors.As(err, &diag) {
			path := strings.Split(diag.Path, "/")
			if len(path) >= 2 && path[0] == "nodes" {
				r.button("Show node", "Select the graph node that caused this build diagnostic.", func() { w.enter(""); w.graph.Select(path[1]) })
			}
			if len(path) >= 3 && path[0] == "functions" {
				r.button("Show function", "Open the function containing the error and select the affected node.", func() { w.enter(path[1]); w.graph.Select(path[2]) })
			}
		}
		return
	}
	for _, mod := range p.Modules {
		r.help(r.label("heading", fmt.Sprintf("%s  ·  %d IR operations", mod.Stage, len(mod.Instructions))), "Number of compiled intermediate operations in this shader stage. Different operations can have different GPU costs.")
	}
	if layout, err := p.RendererLayout(); err == nil {
		r.readout(fmt.Sprintf("%d texture slots, %d live attributes", len(layout.Samplers), len(layout.Attributes)), "Texture slots are shader resource bindings. Live attributes supply values that the compiled shader still reads.")
	} else {
		r.hint(err.Error())
	}
}
func (w *Workspace) nodeControls(r controls) {
	scope, id := w.graph.Scope(), w.selected
	n := ms.FindNode(&w.state.Doc, scope, id)
	if n == nil {
		r.hint("Select a node to edit values and exposed parameters.")
	} else {
		edit := func(fn func(*m.Node)) {
			w.edit(func(s *ms.State) error {
				if n := ms.FindNode(&s.Doc, scope, id); n != nil {
					fn(n)
				}
				return nil
			})
		}
		r.heading(n.ID + "  /  " + n.Op)
		w.protectionToggle(r, "Protect node", ms.Lock{Kind: "node", ID: id, Scope: scope})
		for _, frame := range w.state.Frames {
			if frame.Scope == scope && slices.Contains(frame.Nodes, id) {
				r.hint("Group · " + frame.Label)
				w.protectionToggle(r, "Protect group", ms.Lock{Kind: "group", ID: frame.Label, Scope: scope})
			}
		}
		if op, ok := m.Lookup(n.Op); ok {
			r.hint(op.Description)
		}
		r.field("Label", "Changes the name shown on the graph node while preserving its ID and connections.", n.Label, func(v string) { edit(func(n *m.Node) { n.Label = v }) })
		if !strings.Contains(n.Role, ":") {
			r.field("Role", "Sets the node's role in the editable graph. Material Studio uses roles to recognize layer structure and controls.", n.Role, func(v string) { edit(func(n *m.Node) { n.Role = v }) })
		}
		if w.state.Doc.Domain != m.DomainCamera {
			paths := previewScopes(w.state.Doc, scope)
			if w.soloID == id && (w.soloScope == scope || slices.Contains(paths, w.soloScope)) {
				r.button("Return to full material", "Stop previewing a single node and display the complete material again.", func() { w.soloID = ""; w.changed() })
			} else {
				if len(paths) == 0 {
					r.hint("Add a call to preview this function.")
				}
				for _, path := range paths {
					label := "Preview node"
					if len(paths) > 1 {
						label = "Preview " + strings.TrimPrefix(path, "nodes/")
					}
					r.button(label, "Show this node's output on the preview mesh using the inputs from "+path+".", func() {
						if _, err := previewNode(w.state.Doc, path, id); err != nil {
							w.report(err)
							return
						}
						w.soloID, w.soloScope = id, path
						w.expanded = false
						w.changed()
					})
				}
			}
		}
		switch n.Op {
		case "const":
			set := func(v []matrix.Float) { edit(func(n *m.Node) { n.Value = v }) }
			if n.Type == m.Color {
				r.color("Sets the constant RGB color sent to all connections from this node. Use the swatch or enter the three components.", n.Value, set)
			} else {
				r.vector(string(n.Type), "Sets the fixed "+string(n.Type)+" value sent to every connection from this node. Expose it to make it adjustable per material instance.", n.Value, set)
			}
			r.button("Expose in Controls", "Replace this constant with a named parameter that starts at the current value and can be overridden per instance.", func() { w.edit(func(s *ms.State) error { return ms.Expose(&s.Doc, scope, id) }) })
		case "param":
			w.parameterEditor(r, n.Ref)
		case "call":
			w.protectionToggle(r, "Protect code", ms.Lock{Kind: "function", ID: n.Ref})
			r.button("Edit "+n.Ref, "Open the function used by this call. Changes to the definition affect every call that uses it.", func() { w.enter(n.Ref) })
		}
	}
	if scope != "" {
		for _, f := range w.state.Doc.Functions {
			if f.ID == scope {
				r.heading("Function · " + scope)
				w.protectionToggle(r, "Protect code", ms.Lock{Kind: "function", ID: scope})
				r.field("Function", "Sets the function's display name. Existing calls still refer to it by its original ID.", f.Label, func(v string) {
					w.edit(func(s *ms.State) error {
						for i := range s.Doc.Functions {
							if s.Doc.Functions[i].ID == scope {
								s.Doc.Functions[i].Label = v
							}
						}
						return nil
					})
				})
			}
		}
	}
	r.heading("Graph tools")
	r.pair("Copy selected nodes and their internal connections, or paste a copy into the current graph.", "Copy", w.graph.Copy, "Paste", w.graph.Paste)
	r.pair("Duplicate the selected nodes or remove them and their connections from the graph.", "Duplicate", w.graph.Duplicate, "Delete", w.graph.Delete)
	r.field("Frame label", "Sets the caption for the next frame created with Group.", w.frameLabel, func(v string) { w.frameLabel = v })
	r.pair("Enclose the selected nodes in a labeled frame or remove their grouping. Grouping leaves the shader connections intact.", "Group", func() { w.graph.Group(w.frameLabel) }, "Ungroup", w.graph.Ungroup)
	r.hint("Shift drag selects a region. Alt click disconnects a pin. F frames the graph.")
}
