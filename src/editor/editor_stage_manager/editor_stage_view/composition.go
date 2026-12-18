package editor_stage_view

import (
	"fmt"
	"slices"

	"kaijuengine.com/editor/composition"
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type compositionTool struct {
	view       *StageView
	overlay    transform_tools.Overlay
	menu       func([]ToolAction)
	stage      string
	snap       composition.Snapping
	alpha      bool
	placeGuide string
	nextPick   string
	message    string
	gesture    composeGesture
}

type composeGesture struct {
	edit       *composeEdit
	mode       string
	handle     int
	selection  editor_stage_manager.SelectionMode
	start, end matrix.Vec2
	bounds     composition.Box
	targets    []composition.Box
	settings   composition.Snapping
	match      composition.Match
	moved      bool
}

func (v *StageView) BeginComposition(menu func([]ToolAction)) bool {
	if menu == nil || v.activeCamera().Mode() != editor_controls.EditorCameraMode2d {
		return false
	}
	t := &v.composition
	if !v.BeginInteractiveTool(t) {
		return false
	}
	t.view, t.menu = v, menu
	t.resetStage()
	return true
}
func (t *compositionTool) resetStage() {
	if id := t.view.manager.StageId(); t.stage != id {
		t.stage = id
		t.snap.GuidesX = nil
		t.snap.GuidesY = nil
	}
}
func (t *compositionTool) ViewportToolLabel() string { return "Compose" }
func (t *compositionTool) StopViewportTool() {
	t.overlay.Hide()
	t.gesture = composeGesture{}
	t.placeGuide, t.message, t.nextPick = "", "", ""
}
func (t *compositionTool) ViewportToolResume() func() InteractiveViewportTool {
	stage := t.stage
	return func() InteractiveViewportTool {
		if stage != t.view.manager.StageId() || t.view.activeCamera().Mode() != editor_controls.EditorCameraMode2d {
			return nil
		}
		return t
	}
}
func (t *compositionTool) ViewportToolControls() ToolControls {
	return ToolControls{Overlay: t.paint, Toolbar: []ToolAction{
		{Label: "Arrange", Run: t.arrangeMenu},
		{Label: "Snap", Run: t.snapMenu},
		{Label: "Pick", Run: t.pickMenu},
	}}
}
func (t *compositionTool) arrangeMenu() {
	var actions []ToolAction
	for _, op := range []struct{ title, id string }{
		{"Align left", "left"}, {"Center horizontally", "centerX"}, {"Align right", "right"},
		{"Align top", "top"}, {"Center vertically", "centerY"}, {"Align bottom", "bottom"},
		{"Equal horizontal gaps", "distributeX"}, {"Equal vertical gaps", "distributeY"},
	} {
		actions = append(actions, ToolAction{Label: op.title, Run: func() { t.arrange(op.id) }})
	}
	t.menu(actions)
}
func toggleOption(label string, p *bool) ToolAction {
	state := "Off"
	if *p {
		state = "On"
	}
	return ToolAction{Label: fmt.Sprintf("%s   %s", label, state), Run: func() { *p = !*p }}
}
func (t *compositionTool) pickMenu() {
	t.menu([]ToolAction{
		toggleOption("Ignore transparent pixels", &t.alpha),
		{Label: "Select behind (Alt + click)", Run: func() {
			t.nextPick, t.message, t.placeGuide = "cycle", "Click a stack to select the next sprite", ""
		}},
		{Label: "Start box over a sprite", Run: func() {
			t.nextPick, t.message, t.placeGuide = "box", "Drag a box, even over a background", ""
		}},
	})
}
func (t *compositionTool) snapMenu() {
	s := &t.snap
	t.menu([]ToolAction{
		toggleOption("Sprite edges", &s.Edges), toggleOption("Sprite centers", &s.Centers),
		toggleOption("Camera frame", &s.Camera), toggleOption("Rotation", &s.Rotation), toggleOption("Grid", &s.Grid),
		{Label: "Add vertical guide", Run: func() { t.placeGuide = "vertical" }},
		{Label: "Add horizontal guide", Run: func() { t.placeGuide = "horizontal" }},
		{Label: "Clear guides", Run: func() { s.GuidesX, s.GuidesY = nil, nil; t.placeGuide = "" }},
	})
}

// Use the pinned preview aspect, or the same fallback as the camera preview.
// Multiple main cameras have no unique composition target.
func (v *StageView) compositionCamera() composition.Box {
	var frame composition.Box
	for _, e := range v.manager.List() {
		if !e.IsActive() {
			continue
		}
		for _, b := range e.DataBindingsByKey(camera.BindingKey()) {
			if b.FieldValueByName("IsMainCamera") != true {
				continue
			}
			if frame.Valid() {
				return composition.Box{}
			}
			width, height := v.cameraPreviewProjectionSize(b)
			cam := cameraPreviewCameraFromBinding(e, b, width, height)
			if !cam.IsOrthographic() || !cam.Forward().XY().Equals(matrix.Vec2Zero()) {
				return composition.Box{}
			}
			center := cam.Position().AsVec2()
			half := matrix.Vec2{cam.Width() / 2, cam.Height() / 2}
			frame = composition.Box{Min: center.Subtract(half), Max: center.Add(half)}
		}
	}
	return frame
}

func (t *compositionTool) settings() composition.Snapping {
	s := t.snap
	if s.Camera {
		s.CameraBounds = t.view.compositionCamera()
	}
	step := t.view.ViewportSnap()
	if step <= 0 {
		step = 1
	}
	s.GridSize = matrix.Vec2{step, step}
	s.Degrees = t.view.settings.Snapping.RotateIncrement
	if s.Degrees <= 0 {
		s.Degrees = 15
	}
	s.Tolerance = t.view.host.Window.ScalePixels(6) * t.pixelSize()[0]
	return s
}

func (t *compositionTool) boxSelect(from, to matrix.Vec2, mode editor_stage_manager.SelectionMode) {
	area := composition.Box{Min: from, Max: from}.Union(composition.Box{Min: to, Max: to})
	var entities []*editor_stage_manager.StageEntity
	for _, e := range t.view.manager.List() {
		if s, ok := t.view.composed(e, true); ok && s.intersects(area) {
			entities = append(entities, e)
		}
	}
	t.view.manager.SelectEntities(entities, mode)
}

func (t *compositionTool) UpdateViewportTool(v *StageView) bool {
	win := v.host.Window
	m, kb := &win.Mouse, &win.Keyboard
	cursor := v.ViewportMousePosition(m)
	point := t.toWorld(cursor)
	if v.ToolStrokeActive() {
		t.drag(point, m.Released(hid.MouseButtonLeft))
		return true
	}
	if !m.Pressed(hid.MouseButtonLeft) {
		return true
	}
	t.message = ""
	if t.placeGuide != "" {
		if t.placeGuide == "vertical" {
			t.snap.GuidesX = append(t.snap.GuidesX, point[0])
		} else {
			t.snap.GuidesY = append(t.snap.GuidesY, point[1])
		}
		t.placeGuide, t.nextPick = "", ""
		return true
	}
	mode := stageSelectionMode(kb)
	d := composeGesture{start: point, end: point, selection: mode, mode: "move"}
	selection := v.manager.Selection()
	cycle, box := kb.HasAlt() || t.nextPick == "cycle", t.nextPick == "box"
	t.nextPick = ""
	if !cycle && !box && mode == editor_stage_manager.SelectionModeReplace && len(selection) == 1 {
		if s, ok := v.composed(selection[0], false); ok {
			for _, h := range t.handles(s) {
				if h.at.Distance(cursor) <= win.ScalePixels(7) {
					d.mode, d.handle = h.mode, h.index
					break
				}
			}
		}
	}
	if d.mode == "move" {
		var hits []*editor_stage_manager.StageEntity
		if !box {
			hits = t.pick(point)
		}
		if len(hits) == 0 {
			d.edit = &composeEdit{view: v}
			d.mode = "box"
			if v.BeginToolStroke(d.edit) {
				t.gesture = d
			}
			return true
		}
		e := hits[0]
		if cycle {
			if len(selection) > 0 {
				idx := slices.Index(hits, selection[len(selection)-1])
				e = hits[(idx+1)%len(hits)]
			}
			v.manager.SelectEntities([]*editor_stage_manager.StageEntity{e}, mode)
			return true
		}
		if mode != editor_stage_manager.SelectionModeReplace || !v.manager.IsSelected(e) {
			v.manager.SelectEntities([]*editor_stage_manager.StageEntity{e}, mode)
			if mode != editor_stage_manager.SelectionModeReplace {
				return true
			}
		}
	}
	d.edit = v.compositionEdit()
	if d.edit == nil || len(d.edit.changes) == 0 || !v.BeginToolStroke(d.edit) {
		return true
	}
	d.settings = t.settings()
	d.bounds = d.edit.changes[0].sprite.bounds
	for _, c := range d.edit.changes {
		d.bounds = d.bounds.Union(c.sprite.bounds)
	}
	if d.settings.Edges || d.settings.Centers {
		for _, e := range v.manager.List() {
			if !v.manager.IsSelected(e) {
				if s, ok := v.composed(e, false); ok {
					d.targets = append(d.targets, s.bounds)
				}
			}
		}
	}
	t.gesture = d
	return true
}
