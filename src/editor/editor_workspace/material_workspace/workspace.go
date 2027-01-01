// Package material_workspace presents the editable source of runtime materials.
package material_workspace

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering/materialbuild"
)

const ID = "material"

func init() { editor_workspace_registry.Register(&Workspace{}) }

type Workspace struct {
	exploration explorationState
	diagnostics diagnosticJobs
	quality     qualityState
	binding     bindingState
	common_workspace.CommonWorkspace
	tooltips                                    common_workspace.RowTooltips
	panes                                       paneLayout
	ed                                          editor_workspace.WorkspaceEditorInterface
	state, baseline                             ms.State
	history                                     ms.History
	assetID                                     string
	returnToCamera                              func()
	original                                    []byte
	stale                                       map[string]bool
	cancelSave                                  context.CancelFunc
	saveDone                                    func(error)
	active, dirty, rebuild, repalette, expanded bool
	graph                                       graphView
	preview                                     studioPreview
	selected, layer, tab, inspector, catalog    string
	paramID, soloID, soloScope                  string
	page, codePage                              int
	folded                                      map[string]bool
	message, build                              string
	dragEffect, dragLayer                       string
	frameLabel                                  string
}

type element = document.Element

func (*Workspace) ID() string                         { return ID }
func (*Workspace) DisplayName() string                { return "Materials" }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }
func (w *Workspace) el(id string) *element            { e, _ := w.Doc.GetElementById(id); return e }
func (w *Workspace) status(s string) {
	w.message = s
	if w.Doc != nil {
		w.el("message").InnerLabel().SetText(s)
	}
}
func (w *Workspace) report(err error) {
	if err != nil {
		w.status(w.diagnostic(err.Error()))
	}
}
func (w *Workspace) options(e *element, values []string, selected string) {
	fillOptions(e, values, selected, w.optionLabel)
}
func fillOptions(e *element, values []string, selected string, caption func(string) string) {
	s := e.UI.ToSelect()
	s.ClearOptions()
	for _, v := range values {
		name := v
		if caption != nil {
			name = caption(v)
		}
		s.AddOption(name, v)
	}
	s.PickOptionWithoutEvent(max(0, slices.Index(values, selected)))
}

var catalogs = []string{"Materials", "Effects", "Nodes", "Values", "Functions", "Parameters"}
var cameraCatalogs = []string{"Materials", "Nodes", "Values", "Functions", "Parameters"}
var rigs = []string{"Studio", "Daylight", "Night", "Stage"}

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	*w = Workspace{ed: ed, tab: "appearance", inspector: "controls", catalog: "Materials", folded: map[string]bool{}, stale: map[string]bool{}, frameLabel: "Group"}
	callbacks := map[string]func(*element){
		"resize":   func(e *element) { w.panes.drag = e.Attribute("id") },
		"action":   func(e *element) { w.action(e.Attribute("id")) },
		"tab":      func(e *element) { w.showTab(e.Attribute("id")) },
		"inspect":  func(e *element) { w.inspect(e.Attribute("id")) },
		"category": func(e *element) { w.category(e.UI.ToSelect().Value()) },
		"search":   func(*element) { w.page = 0; w.repalette = true },
		"rename": func(e *element) {
			v := e.UI.ToInput().Text()
			w.edit(func(s *ms.State) error { s.Doc.Name = v; return nil })
		},
		"backend": func(*element) { w.codePage = 0; w.refresh() },
		"rig":     func(e *element) { w.preview.lighting(slices.Index(rigs, e.UI.ToSelect().Value()), w.preview.exposure) },
		"mesh": func(e *element) {
			id := e.UI.ToSelect().Value()
			if id == "Project" {
				e.UI.ToSelect().PickOptionWithoutEvent(0)
				w.pick("Mesh", func(id string) { w.report(w.preview.mesh(id)) })
			} else {
				w.report(w.preview.mesh(strings.ToLower(id)))
			}
		},
	}
	if err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/material_workspace.go.html", nil, callbacks); err != nil {
		return err
	}
	w.tooltips.Init(&w.UiMan)
	w.tooltips.Bind(w.Doc, "row")
	for _, bar := range w.Doc.GetElementsByClass("strip") {
		for _, item := range bar.Children {
			if item.Attribute("id") != "" {
				w.tooltips.BindRow(item)
			}
		}
	}
	w.options(w.el("catalog"), catalogs, w.catalog)
	w.options(w.el("mesh"), []string{"Sphere", "Cube", "Plane", "Capsule", "Selected", "Bottle", "Project"}, "Sphere")
	w.options(w.el("rig"), rigs, "Studio")
	w.options(w.el("backend"), []string{"Mesh GLSL", "GLSL", "WGSL"}, "Mesh GLSL")
	w.graph.Bind(w)
	return nil
}
func (w *Workspace) Open() {
	w.CommonOpen()
	w.active = true
	w.preview.onChange = func() { w.requestPreview(); w.refresh() }
	w.preview.open(w.ed, w.el("preview").UI)
	if w.state.Doc.Version == 0 {
		w.preset("toon-glass")
	} else {
		w.changed()
	}
	w.repalette = true
	w.layout()
	w.render()
}
func (w *Workspace) Blur() {
	w.tooltips.Hide()
	w.CommonWorkspace.Blur()
}
func (w *Workspace) Close() {
	w.tooltips.Hide()
	if !w.active {
		return
	}
	w.endExploration()
	if w.inspector == "explore" {
		w.inspector = "controls"
		w.refresh()
	}
	w.cancelDiagnostics()
	w.active = false
	w.preview.close()
	w.CommonClose()
}
func (w *Workspace) Shutdown() {
	if w.cancelSave != nil {
		w.cancelSave()
		w.cancelSave = nil
	}
	w.Close()
	w.graph.Close()
	w.tooltips = common_workspace.RowTooltips{}
	w.CommonShutdown()
}
func (w *Workspace) Update(dt float64) {
	if !w.active {
		return
	}
	w.layout()
	w.render()
	if x := &w.exploration; w.inspector == "explore" && x.camera != nil && !x.frozen && x.tool == "Quality" && !w.IsBlurred {
		// Motion sampling and the render view must see the same scrub time.
		x.clock += matrix.Float(dt)
	}
	w.updateMotion(dt)
	w.preview.update(dt, !w.IsBlurred && !w.expanded && !w.surfaceTool())
	w.updateExploration(dt)
	if status := w.previewStatus(); w.build != status {
		w.build = status
		w.el("build").InnerLabel().SetText(w.previewLabel(w.build))
	}
	if w.IsBlurred {
		return
	}
	w.tooltips.Update(dt)
	if w.tab == "graph" && w.panes.drag == "" {
		w.graph.Update()
	}
	if !w.Host.Window.Mouse.Held(hid.MouseButtonLeft) {
		w.history.EndGesture()
		w.dragEffect, w.dragLayer = "", ""
	}
}

func (w *Workspace) refresh() {
	w.rebuild = true
	if w.tab == "graph" {
		if w.catalog == "Nodes" || w.catalog == "Functions" {
			w.repalette = true
		}
	}
}
func (w *Workspace) requestPreview() {
	if !w.active {
		return
	}
	var project *authoring.Document
	if w.ed != nil {
		project = &authoring.Document{Cache: w.ed.Cache(), Files: w.ed.ProjectFileSystem()}
	}
	if w.soloID != "" && w.state.Doc.Domain != materials.DomainCamera {
		node, err := previewNode(w.state.Doc, w.soloScope, w.soloID)
		if err == nil {
			virtual, err := project.StudioVirtualTextures(node)
			if err != nil {
				w.report(err)
				return
			}
			w.preview.request(node, materialbuild.Options{Blend: "transparent", TwoSided: w.state.TwoSided || w.state.Blend == "masked", Skinned: w.preview.motion.palette != nil, VirtualTextures: virtual})
			w.status(w.messages().Label("editor.panel.soloPreview", "Solo preview · ") + w.soloID + " · " + w.messages().Label("editor.material.more.appearance", "Appearance restores the full material"))
			return
		}
		w.soloID = ""
	}
	s := w.previewSource()
	opt := authoring.StudioOptions(s, "studio")
	virtual, err := project.StudioVirtualTextures(s.Doc)
	if err != nil {
		w.report(err)
		return
	}
	opt.VirtualTextures = virtual
	opt.Skinned = w.preview.motion.palette != nil
	opt.CastShadows = w.preview.shadows && !materials.IsBlended(opt.Blend)
	w.preview.request(s.Doc, opt, w.exploration.painter.Updates()...)
}
func (w *Workspace) changed() {
	w.clearAudition()
	w.dirty = !reflect.DeepEqual(w.baseline, w.state)
	w.graph.Refresh()
	w.refresh()
	if w.catalog == "Functions" || w.catalog == "Parameters" {
		w.repalette = true
	}
	w.requestPreview()
}
func (w *Workspace) edit(fn func(*ms.State) error) bool { return w.gesture("", fn) }
func (w *Workspace) gesture(key string, fn func(*ms.State) error) bool {
	ok, err := w.history.Edit(&w.state, key, fn)
	if err != nil {
		w.report(err)
		// Undo optimistic control display changes such as a slider dragged
		// against a protected value.
		w.refresh()
		return false
	}
	if ok {
		if key != "" {
			w.clearAudition()
			w.dirty = true
			w.requestPreview()
			w.graph.Refresh()
			w.header()
		} else {
			w.changed()
		}
	}
	return ok
}
func (w *Workspace) Undo() { w.step(false) }
func (w *Workspace) Redo() { w.step(true) }
func (w *Workspace) step(redo bool) {
	if w.history.Step(&w.state, redo) {
		if _, err := ms.OpenGraph(&w.state.Doc, w.graph.Scope()); err != nil {
			w.graph.Reset()
		}
		w.changed()
		if redo {
			w.status(w.messages().Label("editor.panel.redidEdit", "Redid edit"))
		} else {
			w.status(w.messages().Label("editor.panel.undidEdit", "Undid edit"))
		}
	}
}
func (w *Workspace) category(c string) {
	w.catalog = c
	choices := catalogs
	if w.state.Doc.Domain == materials.DomainCamera {
		choices = cameraCatalogs
	}
	w.el("catalog").UI.ToSelect().PickOptionWithoutEvent(slices.Index(choices, c))
	w.el("search").UI.ToInput().SetTextWithoutEvent("")
	w.page = 0
	w.repalette = true
}
func (w *Workspace) inspect(name string) {
	if name != "explore" {
		w.endExploration()
	}
	w.inspector = name
	w.el("properties").UIPanel.ResetScroll()
	w.refresh()
}
func (w *Workspace) showTab(t string) {
	w.tab = t
	if t != "graph" && w.soloID != "" {
		w.soloID = ""
		w.requestPreview()
	}
	if t == "appearance" {
		w.expanded = false
	}
	switch t {
	case "graph":
		w.category("Nodes")
		w.inspect("selection")
		w.graph.Refresh()
	case "layers":
		w.category("Effects")
		w.inspect("selection")
	case "appearance":
		w.inspect("controls")
	case "code":
		if w.inspector == "explore" {
			w.inspect("controls")
		}
		w.codePage = 0
	}
	w.refresh()
}
func (w *Workspace) header() {
	s := w.ed.Cache().SourcePath(w.assetID)
	if s == "" {
		s = w.messages().Label("editor.material.newMaterial", "New material")
		if w.state.Doc.Domain == materials.DomainCamera {
			s = w.messages().Label("editor.matControls.newCamera", "New Camera Effect")
		}
	}
	if w.dirty {
		s = "* " + s
	}
	if w.cancelSave != nil {
		s = w.messages().Label("editor.panel.building", "Building ") + s
	}
	w.el("source").InnerLabel().SetText(s)
	// Long paths may be elided in the toolbar. The tooltip always shows
	// the full path and any pending save or build status.
	w.el("source").SetAttribute("title", s+"\n"+w.messages().Label("editor.material.sourceTip", "Shows the source path and build state. An asterisk marks unsaved changes."))
	if i := w.el("name").UI.ToInput(); i.Text() != w.state.Doc.Name {
		i.SetTextWithoutEvent(w.state.Doc.Name)
	}
	w.el("undo").UI.SetDisabled(!w.history.CanUndo())
	w.el("redo").UI.SetDisabled(!w.history.CanRedo())
	label := w.messages().Label("editor.material.apply", "Apply to Stage")
	applyHelp := w.messages().Label("editor.material.help.apply", "Assign the saved material to the Stage selection. Review and save the change in Stage.")
	compareHelp := w.messages().Label("editor.material.help.pin", "Pin the current preview alongside your edits. Click again to remove the pinned copy.")
	if w.state.Doc.Domain == materials.DomainCamera {
		label = w.messages().Label("editor.matControls.camera", "Add to Camera")
		applyHelp = w.messages().Label("editor.material.help.cameraPass", "Add the saved camera effect to the camera pass list in Lighting.")
		compareHelp = w.messages().Label("editor.material.help.toggleCamera", "Toggle between the camera effect and the image before the effect is applied.")
		if w.returnToCamera != nil {
			label = w.messages().Label("editor.matControls.back", "Back to Camera")
			applyHelp = w.messages().Label("editor.material.help.returnCamera", "Return to the existing camera pass in Lighting after saving the effect.")
		}
	}
	w.el("apply").InnerLabel().SetText(label)
	w.el("apply").SetAttribute("title", applyHelp)
	w.el("compare").SetAttribute("title", compareHelp)
	w.el("apply").UI.SetDisabled(w.dirty || w.assetID == "" || w.cancelSave != nil || w.stale[w.assetID])
}
func (w *Workspace) class(id string, show bool, classes ...string) {
	if !show {
		classes = append(classes, "hide")
	}
	w.Doc.SetElementClassesWithoutApply(w.el(id), classes...)
}
func (w *Workspace) activeButton(id string, chosen bool, classes ...string) {
	if chosen {
		classes = append(classes, "active")
	}
	w.class(id, true, classes...)
}
func (w *Workspace) render() {
	if !w.rebuild && !w.repalette {
		return
	}
	if w.repalette {
		w.repalette = false
		w.palette()
	}
	if w.rebuild {
		w.rebuild = false
		w.header()
		for _, id := range []string{"controls", "selection", "settings"} {
			w.activeButton(id, w.inspector == id, "medium")
		}
		for _, id := range []string{"layers", "code", "graph"} {
			w.activeButton(id, w.tab == id)
		}
		w.activeButton("appearance", w.tab == "appearance", "medium")
		w.activeButton("explore", w.inspector == "explore", "medium")
		w.activeButton("orbit", w.preview.orbit)
		w.activeButton("spin", w.preview.spin)
		camera := w.state.Doc.Domain == materials.DomainCamera
		w.el("layers").UI.SetDisabled(camera)
		w.el("explore").UI.SetDisabled(camera)
		if camera {
			w.class("layers", false)
			w.class("explore", false)
		}
		label := w.messages().Label("editor.material.compare", "Compare")
		if camera && w.preview.comparing() {
			label = w.messages().Label("editor.matControls.show", "Show effect")
		}
		w.el("compare").InnerLabel().SetText(label)
		w.activeButton("compare", w.preview.comparing(), "medium")
		w.class("expand", w.tab != "appearance", "medium")
		w.el("expand").InnerLabel().SetText(map[bool]string{true: w.messages().Label("editor.matControls.split", "Split"), false: w.messages().Label("editor.material.expand", "Expand")}[w.expanded])
		mode := ""
		if w.expanded {
			mode = "focus"
		} else if w.tab != "appearance" {
			mode = "split"
		}
		if mode != "" {
			w.class("center", true, mode)
		} else {
			w.class("center", true)
		}
		w.class("lower", w.tab != "appearance")
		w.class("canvas", w.tab == "graph")
		w.class("graphBar", w.tab == "graph", "strip")
		w.class("layerRows", w.tab == "layers")
		w.class("layerBar", w.tab == "layers", "strip")
		w.class("codeRows", w.tab == "code")
		w.class("codeBar", w.tab == "code", "strip")
		if w.tab == "layers" {
			w.layers()
		}
		if w.tab == "code" {
			w.code()
		}
		w.properties()
	}
	w.Doc.ApplyStyles()
}
func (w *Workspace) action(id string) {
	switch id {
	case "explore":
		if w.inspector == "explore" {
			w.inspect("controls")
		} else {
			w.startExploration()
		}
	case "open":
		w.pick("Material", w.OpenAsset)
	case "new":
		w.confirm(func() {
			d := materials.New("New Material", materials.DomainSurface)
			n := materials.Constant("base", materials.Color, .55, .55, .55)
			n.Label = "Base color"
			d.Nodes = []materials.Node{n}
			d.Outputs["color"] = n.ID
			w.install(ms.State{Doc: d, Blend: "opaque", Cutoff: .5}, "", nil)
			w.showTab("graph")
			w.graph.Select(n.ID)
		})
	case "save", "copyAsset":
		w.report(w.Save(id == "copyAsset"))
	case "undo":
		w.Undo()
	case "redo":
		w.Redo()
	case "apply":
		w.apply()
	case "orbit":
		w.preview.orbit = !w.preview.orbit
	case "spin":
		w.preview.spin = !w.preview.spin
	case "frame":
		w.preview.frame()
	case "compare":
		w.report(w.preview.compare())
	case "expand":
		w.expanded = !w.expanded
		w.graph.Refresh()
	case "up":
		w.graph.Up()
	case "arrange":
		w.graph.Arrange()
	case "align":
		w.graph.Align()
	case "collapse":
		w.graph.Collapse()
	case "delete":
		w.graph.Delete()
	case "fit":
		w.graph.Frame()
	case "back", "next":
		if id == "back" {
			w.page--
		} else {
			w.page++
		}
		w.repalette = true
	case "prevCode", "nextCode":
		if id == "prevCode" {
			w.codePage--
		} else {
			w.codePage++
		}
	case "effect":
		w.category("Effects")
	}
	w.refresh()
}

func (w *Workspace) code() {
	rows := w.rows("codeRows")
	b := w.el("backend").UI.ToSelect().Value()
	var backend materials.Backend = materials.GLSL{}
	s := w.state
	camera := s.Doc.Domain == materials.DomainCamera
	w.el("backend").UI.SetDisabled(camera)
	if camera {
		backend = materials.CameraGLSL{}
	} else if b == "Mesh GLSL" {
		backend = materials.RendererGLSL{Blend: s.Blend, TwoSided: s.TwoSided, PBR: s.PBR, Skinned: s.Skinned, AlphaCutoff: s.Cutoff}
	} else if b == "WGSL" {
		backend = materials.WGSL{}
	}
	p, err := materials.Compile(s.Doc)
	if err != nil {
		rows.hint(w.diagnostic(err.Error()))
		return
	}
	src, err := p.Emit(backend)
	if err != nil {
		rows.hint(w.diagnostic(err.Error()))
		return
	}
	var lines []string
	for _, stage := range src {
		lines = append(lines, "// "+string(stage.Stage))
		for i, line := range strings.Split(stage.Code, "\n") {
			lines = append(lines, fmt.Sprintf("%4d   %s", i+1, line))
		}
	}
	n := max(1, (len(lines)+49)/50)
	w.codePage = min(n-1, max(0, w.codePage))
	w.el("codePage").InnerLabel().SetText(w.messages().Label("editor.matControls.page", "Page") + " " + strconv.Itoa(w.codePage+1) + " / " + strconv.Itoa(n))
	for _, line := range lines[w.codePage*50 : min(len(lines), w.codePage*50+50)] {
		rows.label("line", line)
	}
	w.el("codeRows").UIPanel.ResetScroll()
}
