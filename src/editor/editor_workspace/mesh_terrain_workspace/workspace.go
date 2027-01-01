// Package mesh_terrain_workspace owns the interactive terrain document and preview.
package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"strconv"

	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

const ID = "mesh-terrain"
const page = "editor/ui/workspace/mesh_terrain_workspace.go.html"

func init() { editor_workspace_registry.Register(&Workspace{}) }

type Workspace struct {
	pcg         pointDraft
	profileOpen bool
	profileName string
	mode        modeSettings
	modeOpen    bool
	lastTool    toolTarget
	common_workspace.CommonWorkspace
	ed                         editor_workspace.WorkspaceEditorInterface
	view                       terrainViewport
	session                    *terrain.Session
	assetID                    string // Content GUID, distinct from Doc.ID used by published sections.
	stopWatchingAsset          func()
	preview                    *terrain.Session
	stackBuild                 *terrain.BuildMeasure
	stackProfile               *stackProfile
	buildBounds                bool
	proposal                   *terrain.Session
	previewReplace             bool
	previewFromAutomation      bool
	previewRetool              bool // Explicit Replace also permits a different tool.
	tips                       common_workspace.RowTooltips
	opened                     bool
	revealLayer                bool
	op                         terrain.Operation
	operation, species         int
	pointIndex, pinIndex       int
	outputIndex                int
	inspectVertex, inspectFace int
	rasterOpen                 bool
	rasterSample               int
	loaded                     bool
	plants                     foliageEditing
	snapshot                   snapshotSelection
	presetName                 string
	presetsOpen                bool
}

func (*Workspace) ID() string                         { return ID }
func (*Workspace) DisplayName() string                { return "Terrain" }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }

func (w *Workspace) el(id string) *document.Element {
	e, ok := w.Doc.GetElementById(id)
	if !ok {
		panic("Mesh Terrain template missing " + id)
	}
	return e
}
func (w *Workspace) label(id, text string) { w.el(id).InnerLabel().SetText(text) }
func (w *Workspace) status(text string) {
	w.label("status", text)
	w.el("status").SetAttribute("title", text)
}
func (w *Workspace) show(id string, visible bool, classes ...string) {
	if !visible {
		classes = append(classes, "hidden")
	}
	w.Doc.SetElementClasses(w.el(id), classes...)
}
func (w *Workspace) highlight(id string, active bool) {
	if active {
		w.Doc.SetElementClasses(w.el(id), "active")
	} else {
		w.Doc.SetElementClasses(w.el(id))
	}
}
func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	w.mode = modeSettings{HideExperimental: true, AcceptOnEscape: true, AcceptOnExit: true}
	s, err := w.fresh()
	if err != nil {
		return err
	}
	w.session = s
	w.operation = -1
	w.op = defaultOperation("rectangle")
	if err := w.InitializeWithUI(ed.Host(), page, layout(ed.Host().Messages), w.callbacks()); err != nil {
		return err
	}
	w.view.init(w)
	w.watchTerrainAsset()
	w.view.cook.options = clusterOptions{edge: 1, minimum: 1000}
	w.showClusterOptions()
	w.tips.Init(&w.UiMan)
	w.tips.Bind(w.Doc, "propertyRow", "hint")
	w.tips.BindRow(w.el("title"))
	for _, e := range w.Doc.GetElementsByTagName("button") {
		if e.Attribute("title") != "" {
			w.tips.BindRow(e)
		}
	}
	return nil
}
func (w *Workspace) callbacks() map[string]func(*document.Element) {
	return map[string]func(*document.Element){
		"new": func(*document.Element) { w.newDocument() },
		"shapeDocument": func(*document.Element) {
			if err := w.newShapeDocument(); err != nil {
				w.status(w.terrainDiagnostic(err))
			}
		},
		"profile":     func(e *document.Element) { w.profileControl(e.Attribute("data-action")) },
		"modeSetting": func(e *document.Element) { w.modeControl(e.Attribute("data-action")) },
		"relaunchTool": func(*document.Element) {
			if err := w.relaunchTool(); err != nil {
				w.status(w.terrainDiagnostic(err))
			}
		},
		"preset":      func(e *document.Element) { w.presetControl(e.Attribute("data-action")) },
		"open":        func(*document.Element) { w.chooseTerrain() },
		"save":        func(*document.Element) { w.Save() },
		"saveAs":      func(*document.Element) { w.SaveAs() },
		"foliageMode": func(e *document.Element) { w.chooseFoliage(e.UI.ToSelect().Value()) },
		"compile":     func(*document.Element) { w.Compile() },
		"profileStack": func(e *document.Element) {
			if err := w.profileStack(e.Attribute("data-action")); err != nil {
				w.status(w.terrainDiagnostic(err))
			}
		},
		"clusterOption": func(e *document.Element) { w.clusterOption(e.Attribute("id")) },
		"pcg": func(e *document.Element) {
			if err := w.pcgControl(e); err != nil {
				w.showPCG()
				w.status(w.inputDiagnostic(err))
			}
		},
		"region": func(e *document.Element) {
			if err := w.regionControl(e.Attribute("data-action")); err != nil {
				w.status(w.terrainDiagnostic(err))
			}
		},
		"buildTo": func(e *document.Element) {
			if err := w.buildTo(e.Attribute("data-action")); err != nil {
				w.status(w.terrainDiagnostic(err))
			}
		},
		"publish":        func(*document.Element) { w.publish() },
		"undo":           func(*document.Element) { w.Undo() },
		"redo":           func(*document.Element) { w.Redo() },
		"frame":          func(*document.Element) { w.view.frame() },
		"display":        func(*document.Element) { w.label("display", terrainLabel(w.messages(), w.view.cycleDisplay())) },
		"camera":         func(e *document.Element) { w.view.cameraControl(e.Attribute("data-action")) },
		"elements":       func(e *document.Element) { w.view.elementControl(e) },
		"diagnostics":    func(e *document.Element) { w.view.diagnosticControl(e) },
		"snapshot":       func(e *document.Element) { w.snapshotControl(e.Attribute("data-action")) },
		"group":          func(e *document.Element) { w.selectGroup(e.Attribute("data-group")) },
		"tool":           func(e *document.Element) { w.selectTool(e.Attribute("data-tool")) },
		"field":          w.editField,
		"inspectSurface": func(e *document.Element) { w.inspectSurface(e.Attribute("data-action"), e.UI.ToInput().Text()) },
		"apply":          func(*document.Element) { w.apply() },
		"preview":        func(*document.Element) { w.tryTool(false) },
		"tryUpdate":      func(*document.Element) { w.tryTool(true) },
		"tryReplace":     func(*document.Element) { w.tryReplacement() },
		"cancel":         func(*document.Element) { w.cancelTrial() },
		"acceptProposal": func(*document.Element) {
			if err := w.AcceptTerrain(); err != nil {
				w.status(w.terrainDiagnostic(err))
			}
		},
		"asset": func(e *document.Element) { w.asset(e.Attribute("data-asset"), e.Attribute("data-clear") != "") },
		"snapshotFile": func(e *document.Element) {
			w.snapshotFile(e.Attribute("data-kind"), e.Attribute("data-action") == "save")
		},
		"raster":         func(*document.Element) { w.readRaster() },
		"clearRaster":    func(*document.Element) { w.op.Raster = nil; w.showTool(); w.refreshTrial() },
		"rasterValue":    func(e *document.Element) { w.rasterValue(e.Attribute("data-action")) },
		"point":          func(e *document.Element) { w.point(e.Attribute("data-action")) },
		"modifierOutput": func(e *document.Element) { w.modifierOutput(e.Attribute("data-action")) },
		"channel":        func(e *document.Element) { w.channelAction(e.Attribute("data-action")) },
		"pin":            func(e *document.Element) { w.pinAction(e.Attribute("data-action")) },
		"placement":      func(e *document.Element) { w.placementAction(e.Attribute("data-action")) },
		"layer":          func(e *document.Element) { w.layerAction(e.Attribute("data-action")) },
		"layerRow":       w.layerRow,
		"operation":      func(e *document.Element) { w.operationAction(e.Attribute("data-action")) },
		"species":        func(e *document.Element) { w.speciesAction(e.Attribute("data-action")) },
	}
}
func (w *Workspace) Open() {
	w.CommonOpen()
	w.opened = true
	w.refreshFolderHint()
	sourceErr := w.followTerrainAsset()
	w.showTool()
	if len(w.session.Mesh.Indices) == 0 {
		w.status(w.messages().Label("editor.terrain.addARectangleImportAHeightmapOr", "Add a rectangle, import a heightmap or open a terrain."))
	} else {
		w.status(w.session.Doc.Name)
	}
	if err := w.view.open(); err != nil {
		w.status(w.terrainDiagnostic(err))
	}
	w.changed()
	w.view.frame()
	if sourceErr != nil {
		w.status(w.terrainDiagnostic(sourceErr))
	}
}
func (w *Workspace) Blur() { w.tips.Hide(); w.view.blur(); w.CommonWorkspace.Blur() }
func (w *Workspace) Close() {
	w.finishModePreview(w.mode.AcceptOnExit && !w.previewFromAutomation)
	w.opened = false
	w.clearTrial()
	w.tips.Hide()
	w.view.close()
	w.CommonClose()
}
func (w *Workspace) Shutdown() {
	if w.stopWatchingAsset != nil {
		w.stopWatchingAsset()
	}
	if w.opened {
		// Teardown is not an artist request to switch modes.
		w.clearTrial()
		w.Close()
	}
	w.CommonShutdown()
	*w = Workspace{}
}
func (w *Workspace) Update(dt float64) {
	if w.IsBlurred || w.UiMan.IsUpdateDisabled() {
		return
	}
	w.tips.Update(dt)
	if w.revealLayer {
		list := w.el("layers")
		if i := w.session.Active + 1; i > 0 && i < len(list.Children) {
			list.UIPanel.ScrollToChild(list.Children[i].UI)
		}
		w.revealLayer = false
	}
	w.view.update(dt)
}

func (w *Workspace) Undo() {
	if w.preview != nil {
		w.cancelTrial()
		return
	}
	if w.session.Undo() {
		w.operation = -1
		w.changed()
		w.status(w.messages().Label("editor.terrain.undidTerrainEdit", "Undid terrain edit."))
	}
}
func (w *Workspace) Redo() {
	if w.preview != nil {
		w.cancelTrial()
		return
	}
	if w.session.Redo() {
		w.operation = -1
		w.changed()
		w.status(w.messages().Label("editor.terrain.redidTerrainEdit", "Redid terrain edit."))
	}
}

func (w *Workspace) replace(s *terrain.Session) {
	w.session = s
	w.assetID = ""
	if s.Path != "" {
		if cc, err := w.ed.Cache().Resolve(s.Path); err == nil && !cc.Missing {
			w.assetID = cc.Id()
		}
	}
	w.resetFolder()
	w.resetInspector()
	if w.opened {
		w.changed()
		w.view.frame()
	}
}

// Drop draft controls that still refer to the previous document or revision.
// The viewport camera stays in place on an external edit.
func (w *Workspace) resetInspector() {
	w.pcg = pointDraft{}
	w.lastTool = toolTarget{}
	w.view.savedSelection = nil
	w.view.elements.IDs = nil
	w.profileName = ""
	w.presetName = ""
	w.clearTrial()
	w.plants.selected = nil
	w.view.channel = ""
	w.operation, w.species = -1, 0
	w.plants.placement = 0
	w.pointIndex, w.pinIndex, w.loaded = 0, 0, false
	w.inspectVertex, w.inspectFace = 0, 0
	w.rasterOpen, w.rasterSample = false, 0
	w.op = defaultOperation("rectangle")
	if len(w.session.Mesh.Indices) > 0 {
		w.op = defaultOperation("offset")
	}
	if w.opened {
		w.showTool()
	}
}

func (w *Workspace) changed() {
	if w.stackProfile != nil {
		w.stackProfile = nil
		if w.opened {
			w.show("profilePanel", false)
		}
	}
	w.clearTrial()
	if !w.opened {
		return
	}
	w.showDocument()
	w.trialControls()
	w.view.refresh()
}
func (w *Workspace) outcome(err error, success string) {
	if err != nil {
		w.showDocument()
		w.status(w.terrainDiagnostic(err))
		return
	}
	w.changed()
	w.status(terrainFeedback(w.messages(), success))
}

func (w *Workspace) showDocument() {
	w.showProfiles()
	w.showPresets()
	s := w.session
	caption := s.Doc.Name
	if s.Dirty {
		caption = "* " + caption
	}
	w.label("title", caption)
	w.el("title").SetAttribute("title", s.Path)
	w.fillFields(documentFields, &s.Doc)
	w.assetLabel("material", s.Doc.Material, "Default")
	w.assetLabel("terrainRVT", s.Doc.RuntimeVirtualTexture, "None")
	for i, asset := range s.Doc.AdditionalVirtualTextures {
		w.assetLabel(fmt.Sprintf("terrainRVT%d", i+2), asset, "None")
	}
	w.showLayers()
	w.showPCG()
	w.showSpecies()
	w.showChannels()
	w.el("counts").SetAttribute("title", s.Path)
}

func selected(e *document.Element) int {
	index, err := strconv.Atoi(e.UI.ToSelect().Value())
	if err != nil {
		return -1
	}
	return index
}

func (w *Workspace) place(p, n matrix.Vec3) {
	p = w.mode.snap(p)
	if w.op.Tool == "inspect" || w.op.Tool == "foliage" || w.op.Tool == "attribute" || w.op.Tool == "editAttributes" {
		return
	}
	if w.op.Tool == "boolean" && w.op.Source != nil {
		w.op.Delta = p.Subtract(w.op.Source.Pivot)
		w.showTool()
		w.view.showPath()
		w.status(w.messages().Label("editor.terrain.cutterPlacedChoosePreviewToInspectThe", "Cutter placed. Choose Preview to inspect the result."))
		return
	}
	w.op.Center = p
	if w.op.Tool != "split" && w.op.Tool != "drawSpline" && w.op.Mode != "lasso" && !w.op.UsesInstanceCenters() {
		w.op.Normal = n
	}
	if w.op.Tool == "drawSpline" || w.op.Tool == "spline" || w.op.Tool == "splineRemesh" || w.op.Mode == "lasso" || w.op.UsesInstanceCenters() || w.op.Tool == "water" && w.op.Mode != "ocean" && w.op.PathLabel == "" {
		w.point("add")
		return
	}
	w.showTool()
	w.view.showPath()
	w.status(w.messages().Label("editor.terrain.centerSetChooseApplyToAddThis", "Center set. Choose Apply to add this operation."))
}

// Trial operations render a separate document. File actions, automation
// and undo history only see edits that the designer has accepted.
func (w *Workspace) previewSession() *terrain.Session {
	if w.preview != nil {
		return w.preview
	}
	return w.session
}

func (w *Workspace) trialControls() {
	s := w.previewSession()
	if w.op.Tool == "inspect" {
		w.inspectMesh()
	}
	w.label("counts", w.messages().FormatLabel("editor.terrain.verticesVerticesFacesFacesPlantsPlants", "Vertices {vertices}    Faces {faces}    Plants {plants}", localization.Args{"vertices": len(s.Mesh.Positions), "faces": len(s.Mesh.Indices) / 3, "plants": len(s.Placements)}))
	w.show("trialPanel", w.preview != nil, "propertyRow")
	w.showShapeOutput()
	w.show("acceptProposal", w.proposal != nil)
	w.show("applyPanel", w.stackBuild == nil && w.proposal == nil && w.op.Tool != "inspect" && w.op.Tool != "foliage", "propertyRow")
	w.show("buildStats", w.stackBuild != nil, "group")
	if w.stackBuild != nil {
		w.label("trialLabel", w.messages().Label("editor.terrain.buildTo", "Build To"))
		w.label("cancel", w.messages().Label("editor.terrain.fullStack", "Full stack"))
	} else if w.proposal != nil {
		w.el("tools").UI.ToPanel().SetScrollY(0)
		w.label("trialLabel", w.messages().Label("editor.terrain.aiProposal", "AI proposal"))
		w.label("cancel", w.messages().Label("editor.terrain.discard", "Discard"))
	} else {
		w.label("trialLabel", w.messages().Label("editor.terrain.previewActive", "Preview active"))
		w.label("cancel", w.messages().Label("editor.terrain.discardPreview", "Discard preview"))
	}
	if w.preview != nil && w.previewRetool {
		w.label("apply", w.messages().Label("editor.terrain.replace", "Replace"))
	} else if w.preview != nil && w.previewReplace {
		w.label("apply", w.messages().Label("editor.terrain.update", "Update"))
	} else {
		w.label("apply", w.messages().Label("editor.terrain.apply", "Apply"))
	}
}

func (w *Workspace) clearTrial() {
	w.stackBuild = nil
	w.preview, w.proposal = nil, nil
	w.previewFromAutomation = false
	w.previewReplace, w.previewRetool = false, false
}

func (w *Workspace) cancelTrial() {
	if w.preview == nil {
		return
	}
	w.clearTrial()
	w.trialControls()
	w.view.refresh()
	w.status(w.messages().Label("editor.terrain.previewDiscarded", "Preview discarded."))
}

func (w *Workspace) refreshTrial() {
	if w.preview != nil && w.proposal == nil && w.stackBuild == nil {
		w.tryToolMode(w.previewReplace, w.previewRetool)
	}
}

func (w *Workspace) tryTool(replace bool) error {
	return w.tryToolMode(replace, false)
}

func (w *Workspace) tryReplacement() error {
	return w.tryToolMode(true, true)
}

// Evaluate the complete downstream stack before installing a new trial.
// This also lets an inspector edit fail without losing the existing trial.
func (w *Workspace) evaluateTrial(op terrain.Operation, replace, retool bool) (*terrain.Session, error) {
	if w.stackBuild != nil {
		return nil, errors.New("return to the full stack before previewing edits")
	}
	if op.Tool == "inspect" || op.Tool == "foliage" {
		return nil, errors.New("select a mesh operation")
	}
	trial := w.session.Clone()
	if replace {
		return trial, w.writeOperation(trial, op, retool)
	}
	return trial, appendTool(trial, op)
}

func (w *Workspace) tryToolMode(replace, retool bool) error {
	if w.proposal != nil {
		w.status(w.messages().Label("editor.terrain.acceptOrDiscardTheAIProposalFirst", "Accept or discard the AI proposal first."))
		return errors.New("pending Mesh Terrain proposal")
	}
	if w.session.Stroking() {
		w.status(w.messages().Label("editor.terrain.finishTheActiveStrokeFirst", "Finish the active stroke first."))
		return errors.New("active Mesh Terrain stroke")
	}
	trial, err := w.evaluateTrial(w.op, replace, retool)
	if err != nil {
		w.cancelTrial()
		w.status(w.terrainDiagnostic(err))
		return err
	}
	w.preview, w.previewReplace, w.previewRetool = trial, replace, retool
	w.trialControls()
	w.view.refresh()
	if len(w.session.Mesh.Indices) == 0 {
		w.view.frame()
	}
	if retool {
		w.status(w.messages().Label("editor.terrain.previewingADifferentOperationChooseReplaceTo", "Previewing a different operation. Choose Replace to keep it."))
	} else if replace {
		w.status(w.messages().Label("editor.terrain.previewingEditedSettingsChooseUpdateToKeep", "Previewing edited settings. Choose Update to keep them."))
	} else {
		w.status(w.messages().Label("editor.terrain.previewingANewOperationChooseApplyTo", "Previewing a new operation. Choose Apply to keep it."))
	}
	return nil
}
