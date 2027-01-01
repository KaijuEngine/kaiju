package editor_stage_view

import (
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/localization"
)

// A single, lazily created label serves every marker and every pane.
type markerTooltip struct {
	man   ui.Manager
	panel *ui.Panel
	label *ui.Label
}

func (v *StageView) updateMarkerHover() {
	mouse := &v.host.Window.Mouse
	if v.open && !stageMouseHeld(mouse) && !stageMousePressed(mouse) &&
		!v.transformMan.IsBusy() && !v.vertexSnap.IsBusy() &&
		v.viewport.ContainsScreenPosition(mouse.ScreenPosition()) {
		point := v.viewport.LocalTopFromScreen(mouse.ScreenPosition())
		if e := v.manager.MarkerAtPoint(v.activeCamera().Camera(), point); e != nil {
			v.manager.HoverMarker(e)
			label := e.Name()
			if n := len(v.manager.AudioMarkerStack(e)); n > 1 {
				label = v.host.Messages.FormatLabel("editor.stage.ui.audioStack", "{count} audio sources · Click to cycle · Right-click to choose", localization.Args{"count": n})
			} else if n == 1 && v.AudioMarkerLabel != nil {
				label = v.AudioMarkerLabel(e, true)
			}
			v.markerTip.show(v.host, label)
			return
		}
	}
	v.hideMarkerHover()
}

func (v *StageView) hideMarkerHover() {
	v.manager.HoverMarker(nil)
	if p := v.markerTip.panel; p != nil && p.Base().IsActive() {
		p.Base().Hide()
	}
}

func (t *markerTooltip) show(host *engine.Host, name string) {
	if name == "" {
		name = host.Messages.Label("editor.entity", "Entity")
	}
	if t.panel == nil {
		t.man.Init(host)
		t.panel = t.man.Add().ToPanel()
		t.panel.Init(nil, ui.ElementTypePanel)
		t.panel.EnableMarkupOrder()
		t.panel.SetPointerEvents(-1)
		t.panel.SetColor(editor_theme.Header)
		t.panel.Base().Layout().SetPositioning(ui.PositioningAbsolute)
		t.panel.Base().Layout().SetZ(20)
		t.label = t.man.Add().ToLabel()
		t.label.Init("")
		t.label.SetColor(editor_theme.Text)
		t.panel.AddChild(t.label.Base())
	}
	panel := t.panel.Base()
	if !panel.IsActive() || name != t.label.Text() {
		win := host.Window
		r := win.ScalePixels(2)
		t.panel.SetBorderRadius(r, r, r, r)
		pad := win.ScalePixels(8)
		panel.Layout().SetPadding(pad, r, pad, r)
		t.label.SetFontSize(win.ScalePixels(12))
		t.label.SetMaxWidth(max(1, min(win.ScalePixels(320), float32(win.Width())-2*pad)))
		t.label.SetText(name)
		panel.Show()
		panel.Clean()
	}
	common_workspace.PositionTooltip(panel)
}
