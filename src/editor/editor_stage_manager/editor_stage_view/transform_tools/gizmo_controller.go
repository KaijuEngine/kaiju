package transform_tools

import (
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// TransformGizmo owns the transient state of one stage viewport. A detached
// handle only changes the display origin. A temporary pivot changes the
// world-space center of rotation and scale without modifying the asset.
type TransformGizmo struct {
	stage               StageInterface
	settings            *editor_settings.Settings
	canvas              gizmoCanvas
	handles             gizmoHandles
	snap                gizmoSnap
	drag                gizmoDrag
	pivot               matrix.Vec3
	detachedAt          matrix.Vec2
	temporary, detached bool
	LocalAxes           bool
	cursor              ToolState
	lastTime            float64
	expansion           matrix.Float
}

func (g *TransformGizmo) Initialize(host *engine.Host, stage StageInterface, settings *editor_settings.Settings) {
	g.stage, g.settings = stage, settings
	g.canvas.init(host, stage)
}

func (g *TransformGizmo) Busy() bool { return g.drag.handle.kind != ToolStateNone }

// Basis is fixed during a drag, including duplication and multi-selection.
// The zero quaternion denotes the default world frame.
func (g *TransformGizmo) Basis() matrix.Quaternion {
	if g.Busy() {
		return g.drag.basis
	}
	if g.LocalAxes && g.stage.Manager().HasSelection() {
		return matrix.QuaternionFromEuler(g.stage.Manager().LastSelected().Transform.WorldRotation())
	}
	return matrix.Quaternion{}
}

func (g *TransformGizmo) Hide() {
	g.setCursor(ToolStateNone)
	g.canvas.hide()
	g.handles = gizmoHandles{}
	g.drag = gizmoDrag{}
	g.snap = gizmoSnap{}
	g.detached = false
}

func (g *TransformGizmo) ResetPivot() { g.temporary = false }

func (g *TransformGizmo) setCursor(kind ToolState) {
	if kind == g.cursor {
		return
	}
	w := g.stage.WorkspaceHost().Window
	if g.cursor != ToolStateNone {
		w.CursorStandard()
	}
	switch kind {
	case ToolStateMove, ToolStateScale:
		w.CursorSizeAll()
	case ToolStateRotate:
		w.CursorHand()
	}
	g.cursor = kind
}

func (g *TransformGizmo) begin(f *gizmoFrame, h gizmoHandle, gesture, pivotEdit, duplicate bool) {
	sel := g.stage.Manager()
	// A preview can manipulate a bound target without a Stage selection.
	up := matrix.Vec3Up()
	if len(sel.Selection()) > 0 {
		up = matrix.QuaternionFromEuler(sel.LastSelected().Transform.WorldRotation()).MultiplyVec3(up)
	}
	g.drag = gizmoDrag{handle: h, start: f.cursor, last: f.cursor, center: f.center, pivot: f.pivot,
		gesture: gesture, pivotEdit: pivotEdit, duplicate: duplicate, bounds: sel.SelectionBounds(),
		up: up, basis: f.basis}
	if h.kind == ToolStateMove {
		g.snap.begin(g.stage, f.pivot)
	}
}

func (g *TransformGizmo) hover(f *gizmoFrame, kb *hid.Keyboard) (h gizmoHandle, gesture, pivotEdit bool) {
	h = g.handles.pick(f)
	if kb.KeyHeld(hid.KeyboardKeyI) && g.snap.overSelection(g.stage, f) {
		h = padHandle(f.mode)
		gesture = true
	} else if h.axis == 3 {
		switch {
		case kb.KeyHeld(hid.KeyboardKeyK):
			h.kind = ToolStateMove
			pivotEdit = true
		case kb.KeyHeld(hid.KeyboardKeyL):
			if f.mode == ToolStateUnified {
				h.kind = ToolStateScale
			} else if h.kind == ToolStateRotate {
				h.axis = 5
			}
		}
	} else if h.plane && f.mode == ToolStateUnified && kb.KeyHeld(hid.KeyboardKeyL) {
		h.kind = ToolStateScale
	}
	return
}

// Update also runs without input while the camera moves or another tool
// owns the cursor, keeping the overlay registered to the selected object.
func (g *TransformGizmo) Update(mode ToolState, origin matrix.Vec3, interactive bool) (edit GizmoEdit) {
	host := g.stage.WorkspaceHost()
	w := host.Window
	kb := &w.Keyboard
	d := &g.drag
	pivot := origin
	if g.temporary {
		pivot = g.pivot
	}
	if g.Busy() {
		pivot = d.pivot
	}
	camera := g.stage.Camera()
	now := host.Runtime()
	f := gizmoFrame{mode: mode, dt: matrix.Clamp(matrix.Float(now-g.lastTime), .001, .1)}
	g.lastTime = now
	f.basis = g.Basis()
	if !f.setup(camera.Camera(), camera.Mode(), g.stage.ViewportSize(), pivot, g.settings.Gizmo) {
		edit.Cancel = g.Busy() && !d.pivotEdit
		g.Hide()
		return
	}
	f.cursor = g.stage.ViewportCursorPosition(editor_controls.EditorCameraMode3d, &w.Cursor)
	if interactive && !g.Busy() {
		for _, p := range kb.KeyPresses() {
			if p.Key != hid.KeyboardKeyB || p.HasCtrlOrMeta() {
				continue
			}
			g.detached = !g.detached
			g.detachedAt = f.cursor
			break
		}
		if kb.KeyDown(hid.KeyboardKeyEscape) {
			g.detached = false
			g.temporary = false
		}
	}
	target := matrix.Float(0)
	if interactive && kb.KeyHeld(hid.KeyboardKeyQ) {
		target = 1
	}
	if !g.Busy() {
		g.expansion = matrix.Lerp(g.expansion, target, min(1, f.dt/max(.001, .04*f.animation)))
		if matrix.Abs(g.expansion-target) < .005 {
			g.expansion = target
		}
	}
	f.length *= 1 + g.expansion
	if g.detached {
		f.center = g.detachedAt
	}
	g.canvas.begin(f.size)
	defer g.canvas.end()
	var hover gizmoHandle
	started := false
	if !g.Busy() && interactive {
		var gesture, pivotEdit bool
		hover, gesture, pivotEdit = g.hover(&f, kb)
		if hover.kind != ToolStateNone && w.Cursor.Pressed() {
			g.begin(&f, hover, gesture, pivotEdit, hover.kind == ToolStateMove && kb.HasShift() && !pivotEdit)
			started = true
		}
	}
	if g.Busy() {
		if kb.KeyDown(hid.KeyboardKeyEscape) || (!w.Cursor.Held() && !w.Cursor.Pressed() && !w.Cursor.Released()) {
			edit.ConsumedPress = started
			edit.Cancel = !d.pivotEdit
			g.Hide()
			return
		}
		f.center = d.center
		edit = d.preview(&f, kb, w.Mouse.Scroll().Y(), &g.settings.Snapping, &g.snap)
		edit.Start, edit.Duplicate = started, d.duplicate
		if d.handle.kind == ToolStateMove {
			f.center = d.center.Add(f.project(d.pivot.Add(edit.Delta)).Subtract(f.project(d.pivot)))
		}
		g.feedback(&f, edit)
		hover = d.handle
		done := w.Cursor.Released() || kb.KeyDown(hid.KeyboardKeyEnter) || kb.KeyDown(hid.KeyboardKeyReturn)
		if done && d.invalid {
			edit.Cancel = true
		} else if done {
			edit.Commit = true
		}
		if d.pivotEdit {
			if edit.Commit {
				g.pivot = d.pivot.Add(edit.Delta)
				g.temporary = true
			}
			edit = GizmoEdit{}
		} else if edit.Commit && g.temporary {
			g.pivot = g.pivot.Add(edit.Delta)
		}
		if done {
			g.drag = gizmoDrag{}
			g.snap = gizmoSnap{}
			g.detached = false
		}
	}
	if g.detached || g.temporary || d.pivotEdit {
		g.canvas.line(f.project(origin), f.center, 1.25, matrix.Color{1, 1, 1, .58})
		g.canvas.disc(f.project(origin), 3, matrix.ColorWhite())
	}
	edit.ConsumedPress = started
	g.setCursor(hover.kind)
	g.handles.draw(&g.canvas, &f, hover)
	if !g.Busy() && !g.detached && !g.temporary && g.stage.Manager().HasSelection() {
		e := g.stage.Manager().LastSelected()
		for _, binding := range e.DataBindings() {
			if binding.Gen.RegisterKey == engine_entity_data_camera.BindingKey() {
				g.cameraDirection(&f, e.Transform.WorldMatrix().ViewForward().Normal())
				break
			}
		}
	}
	return
}
