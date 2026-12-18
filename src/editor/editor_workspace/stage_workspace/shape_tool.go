package stage_workspace

import (
	"fmt"
	"reflect"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	view "kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/shape2d"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	light2d "kaijuengine.com/engine_entity_data/engine_entity_data_light2d"
	body "kaijuengine.com/engine_entity_data/engine_entity_data_physics2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

type shapeToolUI struct {
	panel, launch, options, hint, trace *document.Element
	active                              *shapeTool
	overlay                             transform_tools.Overlay
}

type shapeTool struct {
	w            *StageWorkspace
	e            *editor_stage_manager.StageEntity
	b            *entity_data_binding.EntityDataEntry
	drag         *shapeEdit
	draft        shape2d.Shape
	base         shape2d.Shape
	source       shape.ShapeEntityData
	handle       int
	delta, start matrix.Vec2
}

func (s *shapeToolUI) init(w *StageWorkspace) {
	get := func(id string) *document.Element { e, _ := w.detailsDoc.GetElementById(id); return e }
	s.panel, s.launch, s.options, s.hint, s.trace = get("shapeTools"), get("editShape"), get("shapeOptions"), get("shapeHint"), get("shapeTrace")
	s.panel.UI.Hide()
	s.options.UI.Hide()
	s.launch.UI.AddEvent(ui.EventTypeClick, func() {
		if s.active != nil {
			w.stageView.StopInteractiveTool()
			return
		}
		if e, b := shapeTarget(w); e != nil {
			if w.stageView.BeginInteractiveTool(&shapeTool{w: w, e: e, b: b}) {
				s.launch.InnerLabel().SetText("Finish Shape")
			}
		}
	})
	for _, id := range []string{"shapeKind", "shapeSimplify", "shapeTrace"} {
		get(id).UI.AddEvent(ui.EventTypeClick, func() {
			if t := s.active; t != nil && !w.stageView.ToolStrokeActive() {
				t.action(id)
			}
		})
	}
}

func shapeTarget(w *StageWorkspace) (*editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
	sel := w.stageView.Manager().Selection()
	if len(sel) != 1 || (w.detailsUI.pinned != nil && w.detailsUI.pinned != sel[0]) {
		return nil, nil
	}
	e := sel[0]
	if e.IsLocked() || e.IsDeleted() || !e.IsActive() || e.IsIsolatedOut() {
		return nil, nil
	}
	if list := e.DataBindingsByKey(shape.BindingKey()); len(list) == 1 {
		return e, list[0]
	}
	return nil, nil
}

func (s *shapeToolUI) update(w *StageWorkspace) {
	if s.panel == nil {
		return
	}
	e, b := shapeTarget(w)
	if t := s.active; t != nil && (t.e != e || t.b != b) {
		w.stageView.StopInteractiveTool()
	}
	s.panel.UI.SetVisibility(e != nil)
}

func (t *shapeTool) ViewportToolLabel() string { return "Shape" }
func (t *shapeTool) status(msg string)         { t.w.shapeUI.hint.InnerLabel().SetText(msg) }
func (t *shapeTool) instructions() {
	t.status("Drag handles to resize or move. Shift-click to insert a point. Alt-click a point to remove it.")
}

func (t *shapeTool) ViewportToolControls() view.ToolControls {
	s := &t.w.shapeUI
	s.active = t
	s.options.UI.Show()
	s.trace.UI.SetVisibility(len(t.e.DataBindingsByKey(sprite.BindingKey())) == 1)
	t.instructions()
	return view.ToolControls{SelectionBound: true, Overlay: t.paint}
}
func (t *shapeTool) StopViewportTool() {
	s := &t.w.shapeUI
	s.active = nil
	s.overlay.Hide()
	s.options.UI.Hide()
	s.launch.InnerLabel().SetText("Edit Shape")
}

func (t *shapeTool) settings() shape.ShapeEntityData {
	return shapeSettings[shape.ShapeEntityData](t.b)
}

func shapeSettings[T engine.EntityData](b *entity_data_binding.EntityDataEntry) T {
	var d T
	r := reflect.ValueOf(&d).Elem()
	for i := range r.NumField() {
		name := r.Type().Field(i).Name
		engine.TrySetEntityDataValue(r.Field(i), b.FieldValueByName(name))
	}
	return d
}

type shapeEdit struct {
	w             *StageWorkspace
	e             *editor_stage_manager.StageEntity
	b             *entity_data_binding.EntityDataEntry
	before, after shape.ShapeEntityData
	applied       bool
}

func (h *shapeEdit) store(d shape.ShapeEntityData) {
	if !slices.Contains(h.e.DataBindings(), h.b) {
		return
	}
	r := reflect.ValueOf(d)
	for i := range r.NumField() {
		h.b.SetFieldByName(r.Type().Field(i).Name, r.Field(i).Interface())
	}
	h.w.detailsUI.reload()
}
func (h *shapeEdit) Undo() {
	if h.applied {
		h.store(h.before)
	}
}
func (h *shapeEdit) Redo()   { h.store(h.after); h.applied = true }
func (h *shapeEdit) Delete() {}
func (h *shapeEdit) Exit()   {}

func (t *shapeTool) edit() *shapeEdit {
	return &shapeEdit{w: t.w, e: t.e, b: t.b, before: t.settings()}
}

func (t *shapeTool) commit(s shape2d.Shape, h *shapeEdit) bool {
	// Keep incompatible edits out of history, including a traced concave
	// silhouette on a dynamic body.
	if lights := t.e.DataBindingsByKey(light2d.BindingKey()); len(lights) == 1 && lights[0].FieldValueByName("Kind") == "polygon" && s.Kind != "polygon" {
		t.status("A polygon light needs a polygon shape. Change the light kind first.")
		return false
	}
	var err error
	if bindings := t.e.DataBindingsByKey(body.BindingKey()); len(bindings) == 1 {
		err = shapeSettings[body.BodyEntityData](bindings[0]).ValidateShape(s)
	} else {
		err = s.Validate()
	}
	if err != nil {
		t.status(err.Error())
		return false
	}
	push := h == nil
	if push {
		h = t.edit()
	}
	h.after = shape.FromShape(s)
	h.after.Priority = h.before.Priority
	if h.before == h.after || h.before != t.settings() {
		return false
	}
	h.Redo()
	if push {
		t.w.ed.History().Add(h)
	}
	t.instructions()
	return true
}

func (t *shapeTool) action(name string) {
	d := t.settings()
	switch name {
	case "shapeKind":
		var options []view.ToolAction
		for _, kind := range []string{"rectangle", "circle", "capsule", "polygon", "edge", "chain"} {
			options = append(options, view.ToolAction{Label: kind, Run: func() { t.commit(shapePreset(kind, d.Center), nil) }})
		}
		t.w.compositionMenu(options)
	case "shapeTrace":
		bindings := t.e.DataBindingsByKey(sprite.BindingKey())
		if len(bindings) != 1 {
			t.status("Select an entity with one Sprite Renderer.")
			return
		}
		settings, ok := data_binding_renderer.SpriteSettings(bindings[0])
		if !ok {
			t.status("Cannot read Sprite Renderer.")
			return
		}
		trace, err := authoring.TraceSpriteShape(t.w.ed.ProjectFileSystem(), t.w.ed.Cache(), settings, 128, 1)
		if err != nil {
			t.status(err.Error())
			return
		}
		if !t.commit(trace.Shape, nil) {
			return
		}
		message := fmt.Sprintf("Traced %d points.", len(trace.Shape.Points))
		if trace.Islands > 1 {
			message += fmt.Sprintf(" Omitted %d smaller islands.", trace.Islands-1)
		}
		if trace.Holes > 0 {
			message += fmt.Sprintf(" Filled %d holes.", trace.Holes)
		}
		t.status(message + " Drag a handle to adjust.")
	case "shapeSimplify":
		s, err := d.Shape()
		if err != nil {
			t.status(err.Error())
			return
		}
		if s.Kind != "polygon" && s.Kind != "chain" {
			t.status("Simplify a polygon or chain.")
			return
		}
		px := max(t.project(matrix.Vec2{1, 0}).Distance(t.project(matrix.Vec2{})), t.project(matrix.Vec2{0, 1}).Distance(t.project(matrix.Vec2{})))
		if px <= 0 {
			return
		}
		n := len(s.Points)
		s.Points = shape2d.Simplify(s.Points, s.Closed(), 1/px)
		if len(s.Points) == n {
			t.status("No redundant points at this zoom.")
			return
		}
		t.commit(s, nil)
	}
}

func (t *shapeTool) project(local matrix.Vec2) matrix.Vec2 {
	v := t.w.stageView
	camera := v.Camera().Camera()
	world := t.e.Transform.WorldMatrix()
	size := v.ViewportSize()
	projection := camera.Projection()
	p, ok := matrix.Mat4ToScreenSpace(world.TransformPoint(matrix.Vec3{local[0], local[1], 0}), camera.View(), projection, matrix.Vec4{0, 0, size[0], size[1]})
	if !ok {
		return matrix.Vec2{-1e4, -1e4}
	}
	if projection[matrix.Mat4x1y1] < 0 {
		p[1] = size[1] - p[1]
	}
	return p.AsVec2()
}

func (t *shapeTool) paint(v *view.StageView) {
	c := &t.w.shapeUI.overlay
	c.Begin(t.w.Host, v, v.ViewportSize())
	defer c.End()
	s := t.draft
	tint := matrix.Color{.2, .93, .8, 1}
	if !v.ToolStrokeActive() {
		t.drag = nil
		settings := t.settings()
		if t.base.Kind == "" || t.source != settings {
			parsed, err := settings.Shape()
			if err != nil {
				t.status(err.Error())
				return
			}
			t.base, t.source = parsed, settings
		}
		s = t.base
	} else if err := s.Validate(); err != nil {
		tint = matrix.Color{1, .25, .23, 1}
	}
	points := s.Outline(40)
	scale := t.w.Host.Window.UIScale()
	for i, p := range points {
		if i == 0 && !s.Closed() {
			continue
		}
		c.Line(t.project(points[(i+len(points)-1)%len(points)]), t.project(p), 2*scale, tint)
	}
	for i, p := range shapeHandles(s) {
		at := t.project(p)
		fill := tint
		if i == 0 {
			fill = matrix.Color{1, .65, .1, 1}
		}
		c.Disc(at, 5*scale, matrix.Color{.05, .05, .1, 1})
		c.Disc(at, 3.5*scale, fill)
	}
}

func (t *shapeTool) UpdateViewportTool(v *view.StageView) bool {
	mouse, kb := &t.w.Host.Window.Mouse, &t.w.Host.Window.Keyboard
	p, _, ok := shape2d.LocalRay(t.e.Transform.WorldMatrix(), v.Camera().RayCast(mouse))
	if !ok {
		v.CancelToolStroke()
		return true
	}
	if !v.ToolStrokeActive() {
		if !mouse.Pressed(hid.MouseButtonLeft) {
			return true
		}
		h := t.edit()
		s, err := h.before.Shape()
		if err != nil {
			t.status(err.Error())
			return true
		}
		cursor := v.ViewportMousePosition(mouse)
		handles := shapeHandles(s)
		idx, dist := -1, t.w.Host.Window.ScalePixels(10)
		for i, q := range handles {
			if d := t.project(q).Distance(cursor); d <= dist {
				idx, dist = i, d
			}
		}
		path := s.Kind == "polygon" || !s.Closed()
		if path && kb.HasShift() {
			t.commit(insertShapePoint(s, p), nil)
			return true
		}
		if idx < 0 {
			return true
		}
		if path && kb.HasAlt() && idx > 0 {
			s.Points = slices.Delete(s.Points, idx-1, idx)
			t.commit(s, nil)
			return true
		}
		if v.BeginToolStroke(h) {
			t.handle, t.drag, t.draft = idx, h, s
			t.base, t.source = s, h.before
			t.start = cursor
			t.delta = handles[idx].Subtract(p)
		}
		return true
	}
	if t.start.Distance(v.ViewportMousePosition(mouse)) < 1 {
		t.draft = t.base
		if mouse.Released(hid.MouseButtonLeft) {
			v.CancelToolStroke()
		}
		return true
	}
	t.draft = dragShape(t.base, t.handle, p.Add(t.delta))
	if mouse.Released(hid.MouseButtonLeft) && !t.commit(t.draft, t.drag) {
		v.CancelToolStroke()
	}
	return true
}
