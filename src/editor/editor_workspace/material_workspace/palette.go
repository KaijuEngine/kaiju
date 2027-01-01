package material_workspace

import (
	"fmt"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/klib"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

type paletteItem struct {
	name, category, description, search, drag string
	pick                                      func()
}

func (w *Workspace) items() []paletteItem {
	var items []paletteItem
	add := func(name, category, description string, fn func()) {
		items = append(items, paletteItem{name: name, category: category, description: description, pick: fn})
	}
	node := func(n m.Node) {
		if w.tab != "graph" {
			w.showTab("graph")
		}
		w.graph.Add(n)
	}
	switch w.catalog {
	case "Materials":
		for _, p := range ms.Presets() {
			add(p.Name, p.Category, p.Description, func() { w.confirm(func() { w.preset(p.ID) }) })
		}
	case "Effects":
		for _, e := range ms.Effects() {
			add(e.Name, e.Category, e.Description, func() { w.addEffect(e.ID, -1) })
			items[len(items)-1].drag = e.ID
		}
	case "Nodes":
		if w.graph.Scope() == "" && m.SupportsBakeOutput(w.state.Doc.Domain) {
			add("Connect Bake Output", "Baked GI", "Link surface channels to empty bake pins. Replace individual links to change only the baked lighting.", func() {
				if w.tab != "graph" {
					w.showTab("graph")
				}
				if w.graph.edit(func(_ *ms.Graph, s *ms.State) error { return ms.ConnectBakeOutput(&s.Doc) }) {
					w.graph.Select(ms.GraphOutput)
					w.status(w.messages().Label("editor.misc.staticBake", "Edit the bake pins on Material output. Connect a float constant to bake_time for a static snapshot."))
				}
			})
		}
		if w.graph.Scope() == "" && w.state.Doc.Domain == m.DomainSurface {
			add("RVT Sample group", "Runtime Virtual Texture", "Add the page table, atlas, world position and decoded sample outputs.", func() { w.addRVT(false) })
			add("Connect RVT Output", "Runtime Virtual Texture", "Wire the surface color, roughness and normal to available runtime virtual texture output pins.", func() { w.addRVT(true) })
		}
		if w.graph.Scope() == "" && w.state.Doc.Domain != m.DomainCamera {
			names := w.terrainChannelNames()
			for _, slot := range ms.TerrainChannels(names) {
				add(slot.Name+"  ·  "+slot.Texture+"."+slot.Component, "Mesh Terrain weights",
					fmt.Sprintf("Add %s as an editable scalar sampled from %s.%s. Connect one channel from each page before publishing.", slot.Name, slot.Texture, slot.Component),
					func() { w.addTerrainSample(names, slot.Name) })
			}
		}
		typ := m.Type("")
		if g := w.graph.model; g != nil {
			typ = g.Types[w.selected]
		}
		for _, op := range m.Operations() {
			if !m.AllowedInDomain(w.state.Doc.Domain, op.Name) {
				continue
			}
			category := op.Category
			if w.state.Doc.Domain == m.DomainCamera && op.Name == "time" {
				category = "Camera Effect"
			}
			add(op.Name, category, op.Description, func() { node(m.Node{Op: op.Name}) })
			item := &items[len(items)-1]
			item.search = strings.Join(op.Aliases, " ")
			if typ != "" && slices.ContainsFunc(op.Signatures, func(s m.Signature) bool { return slices.Contains(s.Inputs, typ) }) {
				item.category = "Connect " + string(typ)
				item.search += " " + op.Category
			}
		}
		if w.state.Doc.Domain != m.DomainCamera {
			add("interpolate", "Vertex", "Interpolate a vertex result over the surface.", func() { node(m.Node{Op: "interpolate"}) })
		}
		slices.SortStableFunc(items, func(a, b paletteItem) int {
			if strings.HasPrefix(a.category, "Connect ") != strings.HasPrefix(b.category, "Connect ") {
				if strings.HasPrefix(a.category, "Connect ") {
					return -1
				}
				return 1
			}
			return strings.Compare(a.category, b.category)
		})
	case "Functions":
		add("Import from material", "Project", "Copy the functions and dependencies from another Studio asset.", w.importFunctions)
		for _, f := range w.state.Doc.Functions {
			name := f.Label
			if name == "" {
				name = f.ID
			}
			add("Edit "+name, "Functions", "Open the shared graph for function "+f.ID+". Edits affect all its calls.", func() { w.enter(f.ID) })
			add("+ Call "+name, "Functions", fmt.Sprintf("Insert a call with %d inputs that returns %s.", len(f.Inputs), f.Output), func() { node(m.Node{Op: "call", Ref: f.ID}) })
			if f.ID == w.graph.Scope() {
				for _, p := range f.Inputs {
					add("+ Input "+p.ID, "Functions", "Insert a reference to this function's "+string(p.Type)+" input.", func() { node(m.Node{Op: "input", Ref: p.ID}) })
				}
			}
		}
	case "Values":
		if w.state.Doc.Domain != m.DomainCamera {
			add("Texture from Content", "Project", "Create a color texture parameter from a project asset.", func() {
				w.pick("Texture", func(asset string) {
					id := ms.UniqueParameter(&w.state.Doc, "albedo")
					if w.tab != "graph" {
						w.showTab("graph")
					}
					w.graph.edit(func(g *ms.Graph, s *ms.State) error {
						s.Doc.Parameters = append(s.Doc.Parameters, m.Parameter{ID: id, Type: m.ColorTexture, Asset: asset})
						key, err := g.Add(m.Node{Op: "param", Ref: id, ID: id, Position: w.graph.world(w.graph.size.Scale(.5))}, "")
						if err == nil {
							w.graph.selectIDs([]string{key})
						}
						return err
					})
				})
			})
		}
		for _, color := range []bool{true, false} {
			name := "Curve"
			if color {
				name = "Gradient"
			}
			add(name, "Ramps", "Editable three-stop function. Connect a float to position.", func() {
				var id string
				if w.edit(func(s *ms.State) error { var err error; id, err = ms.AddRamp(&s.Doc, color); return err }) {
					node(m.Node{Op: "call", Ref: id})
				}
			})
		}
		for _, t := range valueTypes {
			add(string(t), "Constants", "Add a literal. Expose it in Selection to create a control.", func() { node(m.Constant("", t, make([]matrix.Float, width(t))...)) })
		}
	case "Parameters":
		for _, p := range w.state.Doc.Parameters {
			add(p.ID, "Use parameter", "Add a graph reference to this control. "+localizedParameterHelp(w.messages(), &w.state.Doc, p), func() { node(m.Node{Op: "param", Ref: p.ID}) })
		}
		types := valueTypes
		if w.state.Doc.Domain != m.DomainCamera {
			types = append(slices.Clone(types), m.ColorTexture, m.Texture2D, m.Sampler)
		}
		for _, t := range types {
			add("+ "+string(t), "New parameter", "Create a material control and insert its node.", func() {
				id := ms.UniqueParameter(&w.state.Doc, string(t))
				n := m.Node{Op: "param", Ref: id, ID: id}
				if w.tab != "graph" {
					w.showTab("graph")
				}
				w.graph.edit(func(g *ms.Graph, s *ms.State) error {
					p := m.Parameter{ID: id, Type: t, Default: make([]matrix.Float, width(t))}
					if t == m.ColorTexture || t == m.Texture2D {
						p.Asset = "square.png"
					}
					if t == m.Sampler {
						p.Asset = "Linear"
					}
					s.Doc.Parameters = append(s.Doc.Parameters, p)
					n.Position = w.graph.world(w.graph.size.Scale(.5))
					key, err := g.Add(n, "")
					if err == nil {
						w.graph.selectIDs([]string{key})
					}
					return err
				})
			})
		}
	}
	return items
}

func (w *Workspace) terrainChannelNames() []string {
	if w.ed == nil {
		return nil
	}
	workspace, _ := w.ed.Workspace("mesh-terrain")
	if terrain, ok := workspace.(interface{ TerrainMaterialChannels() []string }); ok {
		return terrain.TerrainMaterialChannels()
	}
	return nil
}

func (w *Workspace) addRVT(output bool) {
	if w.tab != "graph" {
		w.showTab("graph")
	}
	var id string
	if w.graph.edit(func(g *ms.Graph, s *ms.State) error {
		if output {
			return ms.ConnectRVTOutput(&s.Doc)
		}
		var err error
		id, err = ms.AddRVTSample(&s.Doc, "", nil)
		return err
	}) && !output {
		w.graph.Select(id)
		w.status(w.messages().Label("editor.misc.rvtValid", "Connect the sample attributes to the surface. Use RVT Valid to mask uncovered pixels."))
	}
}

func (w *Workspace) addTerrainSample(names []string, channel string) {
	if !slices.Equal(names, w.terrainChannelNames()) {
		w.repalette = true
		w.status(w.messages().Label("editor.material.controls.theTerrainChannelOrderHasChangedChoose", "The terrain channel order has changed. Choose the channel again."))
		return
	}
	if w.tab != "graph" {
		w.showTab("graph")
	}
	var key string
	if w.graph.edit(func(g *ms.Graph, s *ms.State) error {
		var err error
		key, err = ms.AddTerrainSample(&s.Doc, names, channel, "", nil)
		return err
	}) {
		w.graph.Select(key)
		w.status(w.messages().Label("editor.misc.weight", "Connect the selected weight to the material. Use at least one weight from each atlas page."))
	}
}

var valueTypes = []m.Type{m.Float, m.Color, m.Vec2, m.Vec3, m.Vec4, m.Bool, m.Int, m.Mat3, m.Mat4, m.UV, m.WorldNormal, m.ObjectNormal, m.TangentNormal, m.WorldPosition, m.ObjectPosition, m.WorldDirection}

func width(t m.Type) int {
	switch t {
	case m.Texture2D, m.ColorTexture, m.Sampler:
		return 0
	case m.Float, m.Bool, m.Int:
		return 1
	case m.UV, m.Vec2:
		return 2
	case m.Vec4:
		return 4
	case m.Mat3:
		return 9
	case m.Mat4:
		return 16
	}
	return 3
}
func (w *Workspace) palette() {
	r := w.rows("palette")
	q := w.el("search").UI.ToInput().Text()
	items := slices.DeleteFunc(w.items(), func(i paletteItem) bool {
		return !klib.ContainsAllTokens(i.name+" "+i.category+" "+i.description+" "+i.search, q)
	})
	const count = 24
	pages := max(1, (len(items)+count-1)/count)
	w.page = max(0, min(pages-1, w.page))
	w.el("page").InnerLabel().SetText(fmt.Sprintf("%d / %d  ·  %d", w.page+1, pages, len(items)))
	w.el("back").UI.SetDisabled(w.page == 0)
	w.el("next").UI.SetDisabled(w.page+1 == pages)
	if len(items) == 0 {
		r.hint(r.w.messages().Label("editor.material.controls.noMatches", "No matches"))
	}
	group := ""
	for _, item := range items[w.page*count : min(len(items), (w.page+1)*count)] {
		if item.category != group {
			r.heading(item.category)
			group = item.category
		}
		b := r.button(item.name, item.description, item.pick)
		b.UI.AddEvent(ui.EventTypeEnter, func() { w.status(item.description) })
		if item.drag != "" {
			b.UI.AddEvent(ui.EventTypeDragStart, func() { w.dragEffect = item.drag })
		}
	}
	r.root.UIPanel.ResetScroll()
}
func (w *Workspace) enter(id string) {
	if w.tab != "graph" {
		w.showTab("graph")
	}
	w.graph.Enter(id)
	w.inspect("selection")
	w.repalette = true
}
func (w *Workspace) importFunctions() {
	w.pick("Material", func(id string) {
		data, err := w.read(id)
		if err != nil {
			w.report(err)
			return
		}
		source, err := ms.ReadSource(data)
		if err != nil {
			w.report(err)
			return
		}
		if len(source.Doc.Functions) == 0 {
			w.status(w.messages().Label("editor.material.controls.thisMaterialHasNoFunctions", "This material has no functions"))
			return
		}
		w.edit(func(s *ms.State) error {
			for _, f := range source.Doc.Functions {
				if err := ms.ImportFunction(&s.Doc, source.Doc, f.ID); err != nil {
					return err
				}
			}
			return nil
		})
	})
}
