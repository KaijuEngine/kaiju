// Package viewport_display owns the editor's shared display controls. It
// intentionally has no connection to the lighting profile or stage history.
package viewport_display

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_overlay/color_picker"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

type Panel struct {
	ProbePlatform           func() string
	Document                *document.Document
	ed                      editor_workspace.WorkspaceEditorInterface
	trigger                 *document.Element
	lighting, open, invalid bool
	shown                   rendering.ViewportDisplay
}

var contrast = []string{"auto", "light", "dark", "custom"}
var scales = []string{"adaptive", "fixed", "snap"}
var backgrounds = []string{"sky", "neutral", "custom", "hidden"}
var occlusion = []string{"ghost", "visible", "occluded"}

func (p *Panel) el(id string) *document.Element {
	el, _ := p.Document.GetElementById(id)
	return el
}

func (p *Panel) Init(ed editor_workspace.WorkspaceEditorInterface, man *ui.Manager, trigger *document.Element, lighting bool) error {
	p.ed, p.trigger, p.lighting = ed, trigger, lighting
	callbacks := map[string]func(*document.Element){
		"toggleProbes": func(*document.Element) {
			v := ed.StageView()
			if !p.el("probeMarkers").UI.ToCheckbox().IsChecked() {
				v.HideProbeLayout()
				p.status(p.ed.Host().Messages.Label("editor.stage.probesHidden", "Probe overlay hidden."))
				return
			}
			_, platform := ed.Host().LightingProfiles.Scope(v.Manager().StageId(), runtime.GOOS)
			if p.ProbePlatform != nil {
				platform = p.ProbePlatform()
			}
			plan, err := v.PlanGI(context.Background(), platform)
			if err == nil {
				err = v.ShowProbeLayout(platform, plan, "")
			}
			if err != nil {
				p.status(err.Error())
				p.refresh()
				return
			}
			state := v.ProbeDisplay()
			p.status(p.ed.Host().Messages.FormatLabel("editor.stage.ui.probes", "Showing {shown} of {total} probes", localization.Args{"shown": state.Shown, "total": state.Total}))
		},
		"close":     func(*document.Element) { p.Close() },
		"edit":      func(*document.Element) { p.edit() },
		"pickColor": p.pickColor,
		"preset": func(e *document.Element) {
			if d, err := rendering.ViewportPreset(e.Attribute("data-preset")); err == nil {
				d.ViewDistance = ed.StageView().ViewportDisplay().ViewDistance
				p.apply(d)
			}
		},
		"tab": func(e *document.Element) { p.tab(e.Attribute("data-tab")) },
		"resetEnvironment": func(*document.Element) {
			d := ed.StageView().ViewportDisplay()
			d.Environment = rendering.DefaultViewportDisplay().Environment
			p.apply(d)
		},
		"resetGrid": func(*document.Element) {
			d := ed.StageView().ViewportDisplay()
			d.Grid = ed.StageView().SavedViewportDisplay().Grid
			p.apply(d)
		},
		"saveGrid": func(*document.Element) {
			if p.invalid {
				return
			}
			g := ed.StageView().ViewportDisplay().Grid
			ed.Settings().ShowGrid, ed.Settings().ViewportGrid = g.Visible, g
			ed.UpdateSettings()
			p.status(p.ed.Host().Messages.Label("editor.stage.gridSaved", "Grid saved in editor preferences."))
		},
		"resetMarkers": func(*document.Element) {
			d := ed.StageView().ViewportDisplay()
			d.Markers = ed.StageView().SavedViewportDisplay().Markers
			p.apply(d)
		},
		"saveMarkers": func(*document.Element) {
			if p.invalid {
				return
			}
			ed.Settings().ViewportMarkers = ed.StageView().ViewportDisplay().Markers
			ed.UpdateSettings()
			p.status(p.ed.Host().Messages.Label("editor.stage.markersSaved", "Markers saved in editor preferences."))
		},
	}
	doc, err := markup.DocumentFromHTMLAsset(man, "editor/ui/workspace/viewport_display.go.html", struct{ Lighting bool }{lighting}, callbacks)
	if err != nil {
		return err
	}
	p.Document = doc
	editor_theme.StyleNativeControls(doc)
	doc.Deactivate()
	options := func(id string, labels, values []string) {
		s := p.el(id).UI.ToSelect()
		for i, label := range labels {
			s.AddOption(label, values[i])
		}
	}
	options("contrast", []string{ed.Host().Messages.Label("editor.stage.automatic", "Automatic"), ed.Host().Messages.Label("editor.stage.bright", "Light"), ed.Host().Messages.Label("editor.stage.dark", "Dark"), ed.Host().Messages.Label("editor.stage.customRGB", "Custom RGB")}, contrast)
	options("scale", []string{ed.Host().Messages.Label("editor.stage.adaptive", "Adaptive"), ed.Host().Messages.Label("editor.stage.fixed", "Fixed"), ed.Host().Messages.Label("editor.stage.snap", "Translate snap")}, scales)
	options("markerOcclusion", []string{ed.Host().Messages.Label("editor.stage.ghost", "Ghost"), ed.Host().Messages.Label("editor.stage.visible", "Visible"), ed.Host().Messages.Label("editor.stage.hidden", "Hidden")}, occlusion)
	if !lighting {
		options("background", []string{ed.Host().Messages.Label("editor.stage.sky", "Sky"), ed.Host().Messages.Label("editor.stage.neutral", "Neutral"), ed.Host().Messages.Label("editor.stage.customRGB", "Custom RGB"), ed.Host().Messages.Label("editor.stage.hidden", "Hidden")}, backgrounds)
	}
	return nil
}

func (p *Panel) tab(active string) {
	for _, name := range []string{"grid", "markers", "environment"} {
		if name == "environment" && p.lighting {
			continue
		}
		tab, fields := p.el(name+"Tab"), p.el(name+"Fields")
		if name == active {
			p.Document.SetElementClasses(tab, "tab", "active")
			p.Document.SetElementClasses(fields, "section")
		} else {
			p.Document.SetElementClasses(tab, "tab")
			p.Document.SetElementClasses(fields, "section", "hidden")
		}
	}
	p.panelClasses(p.el("displayPanel").HasClass("wide"))
	p.el("displayPanel").UIPanel.SetScrollY(0)
	if p.invalid {
		p.refresh()
	}
}

func (p *Panel) panelClasses(wide bool) {
	var classes []string
	if p.lighting {
		classes = append(classes, "lighting")
	} else if wide {
		classes = append(classes, "wide")
	}
	if p.el("markersTab").HasClass("active") {
		classes = append(classes, "compact")
	}
	p.Document.SetElementClasses(p.el("displayPanel"), classes...)
}

func (p *Panel) Toggle(wide bool) {
	if p.open {
		p.Close()
		return
	}
	p.Document.Activate()
	p.open = true
	p.panelClasses(wide)
	p.refresh()
	p.Document.MarkDirty()
}

func (p *Panel) Close() {
	if p.open {
		p.Document.Deactivate()
		p.open = false
	}
}

func (p *Panel) Destroy() {
	if p.Document != nil {
		p.Document.Destroy()
	}
	*p = Panel{}
}

func (p *Panel) IsOpen() bool { return p.open }

func (p *Panel) contains(e *document.Element) bool {
	win := p.ed.Host().Window
	pos, size := e.UI.Entity().Transform.WorldPosition(), e.UI.Layout().PixelSize()
	cursor := win.Mouse.ScreenPosition()
	return matrix.Abs(cursor.X()-matrix.Float(win.Width())*.5-pos.X()) <= size.X()*.5 &&
		matrix.Abs(cursor.Y()-matrix.Float(win.Height())*.5+pos.Y()) <= size.Y()*.5
}

// Consume dismissal presses before a click can select geometry behind the panel.
func (p *Panel) Update() bool {
	if !p.open {
		return false
	}
	if p.shown != p.ed.StageView().ViewportDisplay() || p.el("probeMarkers").UI.ToCheckbox().IsChecked() != p.ed.StageView().ProbeDisplay().Enabled {
		p.refresh()
	}
	win := p.ed.Host().Window
	switch {
	case win.Keyboard.KeyDown(hid.KeyboardKeyEscape):
		p.Close()
	case win.Mouse.Pressed(hid.MouseButtonLeft) || win.Mouse.Pressed(hid.MouseButtonRight):
		if !p.contains(p.el("displayPanel")) && !p.contains(p.trigger) &&
			!p.el("scale").UI.ToSelect().IsOpen() && !p.el("contrast").UI.ToSelect().IsOpen() &&
			!p.el("markerOcclusion").UI.ToSelect().IsOpen() &&
			(p.lighting || !p.el("background").UI.ToSelect().IsOpen()) {
			p.Close()
		}
	}
	return true
}

func (p *Panel) status(msg string) { p.el("displayState").InnerLabel().SetText(msg) }

func (p *Panel) pickColor(el *document.Element) {
	grid := el == p.el("gridSwatch")
	p.ed.BlurInterface()
	_, err := color_picker.Show(p.ed.Host(), color_picker.Config{
		Color:    el.UIPanel.Color(),
		OnCancel: p.ed.FocusInterface,
		OnAccept: func(c matrix.Color) {
			p.ed.FocusInterface()
			d := p.ed.StageView().ViewportDisplay()
			rgb := matrix.Vec3{matrix.Float(c.R()), matrix.Float(c.G()), matrix.Float(c.B())}
			if grid {
				d.Grid.Contrast, d.Grid.Color = "custom", rgb
			} else {
				d.Environment.Background, d.Environment.Color = "custom", rgb
			}
			p.apply(d)
		},
	})
	if err != nil {
		p.ed.FocusInterface()
		p.status(err.Error())
	}
}

func (p *Panel) apply(d rendering.ViewportDisplay) {
	if err := p.ed.StageView().SetViewportDisplay(d); err != nil {
		p.invalid = true
		p.status(displayDiagnostic(p.ed.Host().Messages, err.Error()))
		return
	}
	p.refresh()
}

func (p *Panel) refresh() {
	p.shown = p.ed.StageView().ViewportDisplay()
	p.invalid = false
	g, e := p.shown.Grid, p.shown.Environment
	check := func(id string, v bool) { p.el(id).UI.ToCheckbox().SetCheckedWithoutEvent(v) }
	num := func(id string, x float32) {
		// Input changes fire on each keystroke. Preserve a trailing decimal
		// point and cursor position while the artist is typing.
		input := p.el(id).UI.ToInput()
		if !input.IsFocused() {
			input.SetTextWithoutEvent(strconv.FormatFloat(float64(x), 'f', -1, 32))
		}
	}
	check("helpers", p.shown.Helpers)
	check("probeMarkers", p.ed.StageView().ProbeDisplay().Enabled)
	m := p.shown.Markers
	check("markersEnabled", m.Enabled)
	check("markerLights", m.Lights)
	check("markerCameras", m.Cameras)
	check("markerEffects", m.Effects)
	check("markerAudio", m.Audio)
	num("markerSize", m.Size)
	p.el("markerOcclusion").UI.ToSelect().PickOptionWithoutEvent(slices.Index(occlusion, m.Occlusion))
	hint := p.el("markerHint").InnerLabel()
	switch {
	case !p.shown.Helpers:
		hint.SetText(p.ed.Host().Messages.Label("editor.stage.enableHelpers", "Turn on Helpers to see markers."))
	case !m.Enabled:
		hint.SetText(p.ed.Host().Messages.Label("editor.stage.enableMarkers", "Turn on Show markers to see icons."))
	case !m.Lights && !m.Cameras && !m.Effects:
		hint.SetText(p.ed.Host().Messages.Label("editor.stage.selectType", "Choose at least one type to show."))
	case m.Occlusion == "ghost":
		hint.SetText(p.ed.Host().Messages.Label("editor.stage.faded", "Markers fade to 25% behind geometry."))
	case m.Occlusion == "visible":
		hint.SetText(p.ed.Host().Messages.Label("editor.stage.throughGeometry", "Markers stay visible through geometry."))
	default:
		hint.SetText(p.ed.Host().Messages.Label("editor.stage.occluded", "Geometry blocks markers behind it."))
	}
	check("gridVisible", g.Visible)
	check("axes", g.Axes)
	num("opacity", g.Opacity)
	num("axisOpacity", g.AxisOpacity)
	num("spacing", g.Spacing)
	num("majorDivisions", float32(g.MajorDivisions))
	num("thickness", g.Thickness)
	p.el("contrast").UI.ToSelect().PickOptionWithoutEvent(slices.Index(contrast, g.Contrast))
	p.el("scale").UI.ToSelect().PickOptionWithoutEvent(slices.Index(scales, g.Scale))
	p.el("gridSwatch").UIPanel.SetColor(matrix.ColorFromVec3(g.Color))
	for i := range 3 {
		num("gridColor"+strconv.Itoa(i), float32(g.Color[i]))
		if !p.lighting {
			num("skyColor"+strconv.Itoa(i), float32(e.Color[i]))
		}
	}
	if !p.lighting {
		p.el("background").UI.ToSelect().PickOptionWithoutEvent(slices.Index(backgrounds, e.Background))
		p.el("skySwatch").UIPanel.SetColor(matrix.ColorFromVec3(e.Color))
		num("brightness", e.Brightness*100)
		check("fog", e.Fog)
		check("shafts", e.Shafts)
		check("cameraEffects", e.CameraEffects)
		check("cameraPasses", e.CameraPasses)
		check("fullQuality", e.FullQuality)
	}
	switch {
	case p.lighting:
		p.status(p.ed.Host().Messages.Label("editor.stage.authored", "Authored environment · Stage overrides paused."))
	case e.CameraPasses && !e.CameraEffects:
		p.status(p.ed.Host().Messages.Label("editor.stage.passEffects", "Camera passes require Camera effects."))
	case p.ed.StageView().ReducedPreview():
		p.status(p.ed.Host().Messages.Label("editor.stage.fast", "Faster preview · See Environment"))
	case e.FullQuality:
		p.status(p.ed.Host().Messages.Label("editor.stage.qualityStage", "Full quality · Stage only"))
	case e != rendering.DefaultViewportDisplay().Environment:
		p.status(p.ed.Host().Messages.Label("editor.stage.override", "Stage override active · Editor only"))
	default:
		p.status(p.ed.Host().Messages.Label("editor.stage.editingStage", "Editing · Camera passes off"))
	}
}

func (p *Panel) edit() {
	d := p.ed.StageView().ViewportDisplay()
	g, e := &d.Grid, &d.Environment
	var err error
	number := func(id string) float32 {
		if err != nil {
			return 0
		}
		x, parseErr := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(p.el(id).UI.ToInput().Text()), ",", "."), 32)
		if parseErr != nil {
			m := p.ed.Host().Messages
			err = errors.New(m.FormatLabel("editor.stage.ui.number", "Enter a number for {field}.", localization.Args{"field": numberCaption(m, id)}))
		}
		return float32(x)
	}
	checked := func(id string) bool { return p.el(id).UI.ToCheckbox().IsChecked() }
	d.Helpers = checked("helpers")
	d.Markers = rendering.ViewportMarkers{
		Enabled: checked("markersEnabled"), Size: number("markerSize"),
		Occlusion: p.el("markerOcclusion").UI.ToSelect().Value(),
		Lights:    checked("markerLights"), Cameras: checked("markerCameras"),
		Effects: checked("markerEffects"), Audio: checked("markerAudio"),
	}
	g.Visible, g.Axes = checked("gridVisible"), checked("axes")
	g.Contrast = p.el("contrast").UI.ToSelect().Value()
	g.Scale = p.el("scale").UI.ToSelect().Value()
	g.Opacity, g.AxisOpacity = number("opacity"), number("axisOpacity")
	g.Spacing, g.Thickness = number("spacing"), number("thickness")
	for i := range 3 {
		g.Color[i] = matrix.Float(number("gridColor" + strconv.Itoa(i)))
		if !p.lighting {
			e.Color[i] = matrix.Float(number("skyColor" + strconv.Itoa(i)))
		}
	}
	if !p.lighting {
		e.Background = p.el("background").UI.ToSelect().Value()
		if e.Color != p.shown.Environment.Color {
			e.Background = "custom"
		}
		if percent := number("brightness"); percent != e.Brightness*100 {
			if percent < 0 || percent > 200 {
				err = errors.New(p.ed.Host().Messages.Label("editor.stage.ui.brightness", "Sky brightness must be 0–200%."))
			}
			e.Brightness = percent / 100
		}
		e.Fog, e.Shafts, e.CameraEffects = checked("fog"), checked("shafts"), checked("cameraEffects")
		e.CameraPasses = checked("cameraPasses")
		e.FullQuality = checked("fullQuality")
	}
	if g.Color != p.shown.Grid.Color {
		g.Contrast = "custom"
	}
	if err != nil {
		p.invalid = true
		p.status(err.Error())
		return
	}
	g.MajorDivisions, err = strconv.Atoi(p.el("majorDivisions").UI.ToInput().Text())
	if err != nil {
		p.invalid = true
		p.status(p.ed.Host().Messages.Label("editor.stage.whole", "Enter a whole number of divisions."))
		return
	}
	p.apply(d)
}

func numberCaption(m *localization.Messages, id string) string {
	switch id {
	case "markerSize":
		return m.Label("editor.stage.markerSize", "Size (12–96 px)")
	case "opacity":
		return m.Label("editor.stage.opacity", "Opacity (0–1)")
	case "axisOpacity":
		return m.Label("editor.stage.ui.axisOpacity", "Axis opacity")
	case "spacing":
		return m.Label("editor.stage.ui.gridStep", "Grid spacing")
	case "thickness":
		return m.Label("editor.stage.ui.thickness", "Grid thickness")
	case "brightness":
		return m.Label("editor.stage.skyBrightness", "Sky brightness (%)")
	}
	return m.Label("editor.stage.color", "Color RGB")
}

func displayDiagnostic(m *localization.Messages, reason string) string {
	switch reason {
	case "marker size must be in [12,96]":
		return m.Label("editor.stage.ui.sizeRange", "Set marker size to 12–96 pixels.")
	case "grid and axis opacity must be in [0,1]":
		return m.Label("editor.stage.ui.opacityRange", "Set grid and axis opacity between 0 and 1.")
	case "grid spacing must be finite and positive":
		return m.Label("editor.stage.ui.spacingRange", "Enter a positive finite grid spacing.")
	case "major divisions must be in [2,100]":
		return m.Label("editor.stage.ui.divisions", "Enter 2–100 major divisions.")
	case "grid thickness must be in [0.5,3]":
		return m.Label("editor.stage.ui.thicknessRange", "Set grid thickness between 0.5 and 3.")
	case "sky brightness must be in [0,2]":
		return m.Label("editor.stage.ui.brightness", "Sky brightness must be 0–200%.")
	case "grid and background colors require RGB values in [0,1]":
		return m.Label("editor.stage.ui.rgbRange", "Use RGB values from 0 to 1 for grid and background colors.")
	}
	return reason
}
