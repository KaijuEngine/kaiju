// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"image"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

var tools = []string{"Inspect", "Sculpt", "Paint", "Gallery", "Audition", "Responses", "Performance", "Quality"}
var modes = []string{"step", "linear", "smooth"}

type studyCamera struct {
	motion                          previewMotion
	mesh                            *rendering.Mesh
	id                              string
	rig                             int
	exposure, sun, yaw, pitch, zoom matrix.Float
	orbit, spin                     bool
}
type explorationState struct {
	plotTarget                string
	tool, layer, axis, origin string
	stop, stroke              int
	brush                     ms.Stroke
	paint                     paintSetup
	pressure                  []matrix.Float
	penPressure               bool
	paintJob                  *paintJob
	painter                   ms.MaskPainter
	drag                      []image.Point
	busy                      bool
	probe                     ms.ProbeResult
	camera                    *studyCamera
	frozen                    bool
	clock                     matrix.Float
	audition                  *ms.State
	response, target, preset  string
	value                     matrix.Float
	playing, sampling         bool
	updateSlider              func(matrix.Float)
	gallery                   galleryView
	profile                   *ms.GPUProfile
	coverage                  *image.RGBA
}

func (w *Workspace) startExploration() {
	if w.inspector == "explore" {
		return
	}
	p, x := &w.preview, &w.exploration
	if p.pinned != nil || w.soloID != "" {
		w.status(w.messages().Label("editor.panel.releaseCompareAndNodePreviewBeforeEntering", "Release Compare and node preview before entering Explore."))
		return
	}
	w.expanded = false
	x.camera = &studyCamera{p.motion, p.shape, p.meshID, p.rig, p.exposure, p.azimuth, matrix.Rad2Deg(p.camera.Yaw()), matrix.Rad2Deg(p.camera.Pitch()), p.camera.Zoom(), p.orbit, p.spin}
	p.spin, p.orbit = false, false
	x.frozen = true
	if x.tool == "" {
		x.tool = "Inspect"
		x.brush = ms.Stroke{Radius: .06, Hardness: .7, Spacing: .2, Strength: 1}
		x.stop = 1
		x.preset = "charge"
	}
	if w.layer != "" {
		x.layer = w.layer
	}
	w.inspect("explore")
	w.loadGallery()
	w.status(w.messages().Label("editor.panel.chooseAToolInExploreEscapeRestores", "Choose a tool in Explore. Escape restores the previous view."))
}
func (w *Workspace) previewSource() ms.State {
	x := &w.exploration
	if x.sampling {
		r := w.response()
		s := w.state.Clone()
		for _, track := range r.Tracks {
			v := track.Sample(w.scrubPosition(r))
			if p := ms.Parameter(&s.Doc, track.Parameter); p != nil {
				p.Default = v[:len(track.Keys[0].Value)]
			}
		}
		return s
	}
	if x.audition != nil {
		return *x.audition
	}
	return w.state
}
func (w *Workspace) surfaceTool() bool {
	x := &w.exploration
	return w.inspector == "explore" && (x.tool == "Inspect" || x.tool == "Paint" || x.tool == "Sculpt")
}
func (w *Workspace) clearAudition() {
	x := &w.exploration
	w.quality.candidate, w.quality.cost = nil, nil
	x.gallery.cancelSheet()
	x.gallery.images = nil
	x.gallery.evaluation = ""
	x.audition = nil
	x.playing, x.sampling = false, false
	x.updateSlider = nil
	if x.gallery.comparing && w.preview.pinned != nil {
		_ = w.preview.compare()
	}
	x.gallery.comparing = false
	x.probe = ms.ProbeResult{}
	x.profile, x.coverage = nil, nil
}
func (w *Workspace) endExploration() {
	w.quality.cancelJob()
	x, p := &w.exploration, &w.preview
	if x.camera == nil {
		return
	}
	x.gallery.cancelSheet()
	w.cancelDiagnostics()
	restore := x.audition != nil || x.sampling
	w.clearAudition()
	x.drag, x.busy, x.paintJob = nil, false, nil
	x.painter = ms.MaskPainter{}
	w.preview.paintUV = nil
	c := x.camera
	x.camera = nil
	if p.view != nil {
		p.view.ClearShaderTime()
	}
	if p.camera != nil {
		if p.shape != c.mesh && c.mesh != nil {
			w.report(p.setMesh(c.id, c.mesh, c.motion))
		}
		p.rig, p.exposure, p.azimuth, p.orbit, p.spin = c.rig, c.exposure, c.sun, c.orbit, c.spin
		p.camera.SetYawPitchZoom(c.yaw, c.pitch, c.zoom)
		w.syncStudyMenus()
	}
	if restore && w.active {
		w.requestPreview()
	}
}
func (w *Workspace) syncStudyMenus() {
	p := &w.preview
	w.el("rig").UI.ToSelect().PickOptionWithoutEvent(p.rig)
	index := slices.Index([]string{"sphere", "cube", "plane", "capsule", "selected", "bottle"}, p.meshID)
	if index < 0 {
		index = 6
	}
	w.el("mesh").UI.ToSelect().PickOptionWithoutEvent(index)
}
func (w *Workspace) explorePanel(r controls) {
	x := &w.exploration
	r.chooseFixed(r.w.messages().Label("editor.material.explore", "Explore"), w.messages().Label("editor.material.help.explore.tool", "Choose a tool for inspecting pixels, sculpting lighting, painting masks, comparing variants, testing responses or measuring shader cost."), tools, x.tool, func(tool string) {
		w.quality.cancelJob()
		w.cancelDiagnostics()
		x.drag, x.busy, x.paintJob = nil, false, nil
		w.clearAudition()
		x.tool = tool
		if w.surfaceTool() {
			w.preview.orbit, w.preview.spin = false, false
		}
		w.requestPreview()
		w.inspect("explore")
		if tool == "Gallery" {
			w.loadGallery()
		}
	})
	switch x.tool {
	case "Inspect":
		w.probePanel(r)
	case "Sculpt", "Paint":
		w.surfacePanel(r)
	case "Gallery":
		w.galleryPanel(r)
	case "Audition":
		w.auditionPanel(r)
	case "Responses":
		w.responsePanel(r)
	case "Performance":
		w.perfPanel(r)
	case "Quality":
		w.qualityPanel(r)
	}
	r.check(r.w.messages().Label("editor.panel.dockLeft", "Dock left"), w.messages().Label("editor.material.help.explore.swap", "Move the inspector to the left side of the workspace and the material library to the right."), w.panes.inspectorLeft, func(v bool) { w.panes.inspectorLeft = v; w.panes.width = 0; w.refresh() })
}
func (w *Workspace) updateExploration(dt float64) {
	x, p := &w.exploration, &w.preview
	if w.inspector != "explore" || x.camera == nil {
		return
	}
	if p.view != nil {
		if x.frozen || x.tool == "Quality" {
			p.view.SetShaderTime(x.clock)
		} else {
			p.view.ClearShaderTime()
		}
	}
	if w.IsBlurred {
		x.drag = nil
		return
	}
	if !w.IsFocusedOnInput() && w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeyEscape) {
		w.inspect("controls")
		return
	}
	if x.playing {
		x.value += matrix.Float(dt) * .35
		if x.value > 1 {
			x.value -= matrix.Floor(x.value)
		}
		w.scrub()
		if x.updateSlider != nil {
			x.updateSlider(x.value)
		}
	}
	if !w.surfaceTool() || w.expanded || x.busy || p.panel == nil {
		return
	}
	window := w.Host.Window
	cursor := &window.Cursor
	pos := cursor.Position().Subtract(matrix.Vec2{matrix.Float(window.Width()) * .5, matrix.Float(window.Height()) * .5})
	pt, ok := p.panel.CursorPositionInBox()
	inside := ok && p.panel.PaintContainsPoint(pos) && pt[0] >= 0 && pt[1] >= 0 && pt[0] < 1 && pt[1] < 1
	if inside && cursor.Pressed() && w.panes.drag == "" {
		if p.pinned != nil {
			w.status(w.messages().Label("editor.panel.releaseCompareBeforeEditingTheSurface", "Release Compare before editing the surface."))
			return
		}
		if w.previewStatus() != "Live" {
			w.status(w.messages().Label("editor.panel.waitForALivePreview", "Wait for a live preview."))
			return
		}
		x.drag = make([]image.Point, 0, 64)
		x.pressure = nil
		if x.tool == "Paint" && x.penPressure && window.Stylus.IsActive() {
			x.pressure = make([]matrix.Float, 0, 64)
		}
	}
	if x.drag == nil {
		return
	}
	if inside {
		size := p.panel.Layout().PixelSize()
		point := image.Pt(int(pt[0]*size[0]), int(pt[1]*size[1]))
		x.addPoint(point, matrix.Clamp(matrix.Float(window.Stylus.Pressure), 0, 1))
	}
	if !cursor.Released() && (cursor.Held() || cursor.Pressed()) {
		return
	}
	points := x.drag
	x.drag = nil
	if len(points) == 0 || !inside {
		w.status(w.messages().Label("editor.panel.gestureCanceled", "Gesture canceled"))
		return
	}
	w.sampleGesture(points)
}

// A GPU diagnostic gathers at most 1,024 pixels. Keep long gestures in one
// frozen capture and one undo action. Thin older samples together with their
// pressure values instead of losing all motion after the buffer fills.
func (x *explorationState) addPoint(point image.Point, pressure matrix.Float) {
	n := len(x.drag)
	if n > 0 && point == x.drag[n-1] {
		if x.pressure != nil {
			x.pressure[n-1] = max(x.pressure[n-1], pressure)
		}
		return
	}
	if n == 1024 {
		for i := 1; i < n/2; i++ {
			x.drag[i] = x.drag[i*2]
			if x.pressure != nil {
				x.pressure[i] = x.pressure[i*2]
			}
		}
		x.drag = x.drag[:n/2]
		if x.pressure != nil {
			x.pressure = x.pressure[:n/2]
		}
	}
	x.drag = append(x.drag, point)
	if x.pressure != nil {
		x.pressure = append(x.pressure, pressure)
	}
}

func (w *Workspace) sampleGesture(points []image.Point) {
	x := &w.exploration
	x.busy = true
	w.status(w.messages().Label("editor.panel.samplingTheVisibleSurface", "Sampling the visible surface…"))
	last := points[len(points)-1]
	if x.tool == "Inspect" {
		w.RequestProbe(last.X, last.Y, x.origin, func(v ms.ProbeResult, err error) {
			x.busy = false
			if err != nil {
				w.report(err)
				return
			}
			x.probe = v
			if !v.Hit {
				w.status(w.messages().Label("editor.panel.noVisibleSurfaceHere", "No visible surface here."))
			} else {
				w.status(w.messages().FormatLabel("editor.material.more.pixel", "Pixel {x}, {y}  ·  closest surviving fragment", localization.Args{"x": last.X, "y": last.Y}))
			}
			w.refresh()
		})
		return
	}
	tool, layer, brush, curve, stop := x.tool, x.layer, x.brush, w.currentCurve(), x.stop
	shape := w.preview.shape
	mask, pressure := w.currentMask(), x.pressure
	revision := ms.Revision(w.state)
	if tool == "Sculpt" {
		points = points[len(points)-1:]
	}
	w.RequestSurfaceStroke(points, func(samples []ms.ProbeResult, err error) {
		x.busy = false
		if err != nil {
			w.report(err)
			return
		}
		if ms.Revision(w.state) != revision || layer != x.layer || tool != x.tool || shape != w.preview.shape {
			w.status(w.messages().Label("editor.panel.surfaceChangedRepeatTheGesture", "Surface changed. Repeat the gesture."))
			return
		}
		if tool == "Sculpt" {
			if len(samples) == 0 || !samples[0].Hit {
				w.status(w.messages().Label("editor.panel.dragOntoALitSurface", "Drag onto a lit surface."))
				return
			}
			p := samples[0]
			pos := map[string]matrix.Float{"diffuse": p.Diffuse, "highlight": p.Highlight, "rim": p.Rim}[curve.Axis]
			if stop < 1 || stop >= len(curve.Stops) {
				return
			}
			hi := matrix.Float(1)
			if stop+1 < len(curve.Stops) {
				hi = curve.Stops[stop+1].Position - .0001
			}
			curve.Stops[stop].Position = matrix.Clamp(pos, curve.Stops[stop-1].Position+.0001, hi)
			w.setCurve(curve)
			return
		}
		w.commitPaint(mask, samples, brush, pressure)
	})
}

// Empty pixels and UV discontinuities split a stroke so the rasterizer cannot
// connect a visible island to another through an occluded region.
func projectStrokes(samples []ms.ProbeResult, brush ms.Stroke, atlases ...*ms.UVAtlas) []ms.Stroke {
	var atlas *ms.UVAtlas
	if len(atlases) > 0 {
		atlas = atlases[0]
	}
	return pressureStrokes(samples, brush, atlas, nil)
}

func pressureStrokes(samples []ms.ProbeResult, brush ms.Stroke, atlas *ms.UVAtlas, pressure []matrix.Float) []ms.Stroke {
	var out []ms.Stroke
	var last ms.ProbeResult
	for i, s := range samples {
		if !s.Hit {
			last = ms.ProbeResult{}
			continue
		}
		clip, ok := atlas.ChartAt(s.UV)
		if !ok {
			last = ms.ProbeResult{}
			continue
		}
		if !last.Hit || brush.Chart != clip || !atlas.Connected(last.UV, s.UV, brush.WrapU, brush.WrapV, max(.08, brush.Radius*2)) || s.Normal.Dot(last.Normal) < 0 {
			brush.Chart = clip
			brush.Points, brush.Pressure = nil, nil
			out = append(out, brush)
		}
		stroke := &out[len(out)-1]
		stroke.Points = append(stroke.Points, s.UV)
		if len(pressure) == len(samples) {
			stroke.Pressure = append(stroke.Pressure, pressure[i])
		}
		last = s
	}
	return out
}
func (w *Workspace) probePanel(r controls) {
	x := &w.exploration
	r.heading(r.w.messages().Label("editor.panel.pixelInspector", "Pixel inspector"))
	r.hint(w.messages().Label("editor.material.help.explore.inspect", "Click a point on the model. Choose a graph path to sample a specific value."))
	r.field(r.w.messages().Label("editor.panel.nodePath", "Node path"), w.messages().Label("editor.material.help.explore.nodePath", "Enter a graph path such as nodes/tint to inspect that node's value at the next point you click on the mesh."), x.origin, func(v string) { x.origin = v })
	if w.selected != "" && w.graph.Scope() == "" {
		r.button(r.w.messages().Label("editor.panel.useSelectedNode", "Use selected node"), w.messages().Label("editor.material.help.explore.sample", "Use the selected top-level node as the value to sample the next time you click the model."), func() { x.origin = "nodes/" + w.selected; w.refresh() })
	}
	v := x.probe
	if !v.Hit {
		return
	}
	r.heading(r.w.messages().Label("editor.panel.visibleFragment", "Visible fragment"))
	row := func(name, help string, val ...matrix.Float) { r.readout(name+"  "+format(val...), help) }
	row("UV", w.messages().Label("editor.material.help.explore.uv", "Texture coordinates at the sampled point. U runs across the texture and V runs along its other axis."), v.UV[:]...)
	row(w.messages().Label("editor.position", "Position"), w.messages().Label("editor.material.help.explore.position", "Interpolated position of the visible point on the preview mesh."), v.Position[:]...)
	row(w.messages().Label("editor.vfx.normal", "Normal"), w.messages().Label("editor.material.help.explore.normal", "Surface direction used at the sampled point for lighting calculations."), v.Normal[:]...)
	row(w.messages().Label("editor.terrain.tangent", "Tangent"), w.messages().Label("editor.material.help.explore.tangent", "Direction along the mesh's U coordinate used to orient tangent-space detail."), v.Tangent[:]...)
	row(w.messages().Label("editor.view", "View"), w.messages().Label("editor.material.help.explore.view", "Direction from this point toward the preview camera."), v.View[:]...)
	row(w.messages().Label("editor.light", "Light"), w.messages().Label("editor.material.help.explore.light", "Direction toward the light used by the probe at this point."), v.Light[:]...)
	row(w.messages().Label("editor.material.more.diffuseSpec", "Diffuse / specular / rim"), w.messages().Label("editor.material.help.explore.coordinates", "Lighting coordinates for diffuse shading, the reflected highlight and the view-dependent rim at the selected pixel."), v.Diffuse, v.Highlight, v.Rim)
	row(w.messages().Label("editor.material.more.roughMetal", "Roughness / metal"), w.messages().Label("editor.material.help.explore.surface", "Surface roughness controls reflection spread. Metallic controls how much the base color tints the reflection."), v.Roughness, v.Metallic)
	row(w.messages().Label("editor.material.more.occTrans", "Occlusion / transmission"), w.messages().Label("editor.material.help.explore.occlusion", "Occlusion regulates ambient light. Transmission describes how much light passes through the surface."), v.Occlusion, v.Transmission)
	row(w.messages().Label("editor.material.more.hdrLinear", "Linear HDR"), w.messages().Label("editor.material.help.explore.linear", "Linear color before the preview maps high dynamic range values to the display."), v.HDR[:]...)
	row(w.messages().Label("editor.material.more.composite", "Composited"), w.messages().Label("editor.material.help.explore.final", "Final display color after combining the surface with the scene and applying the display transform."), v.Display[:]...)
	if len(v.Value) > 0 {
		row(v.Type, w.messages().Label("editor.material.help.explore.value", "Value computed by the requested graph node at this pixel."), v.Value...)
	}
	if len(v.Differences) > 0 {
		r.heading(r.w.messages().Label("editor.panel.visualChangeWithoutLayer", "Visual change without layer"))
	}
	for _, d := range v.Differences {
		r.button(d.Layer, w.messages().Format("editor.material.help.explore.operation", localization.Args{"name": d.Layer}), func() { w.goToOrigin(d.Path) })
		row(w.messages().Label("editor.material.more.displayDelta", "Display delta"), w.messages().Label("editor.material.help.explore.delta", "Change in displayed color at this point when this layer is removed."), d.DisplayDelta[:]...)
	}
	if len(v.Origins) > 0 || len(v.Dependencies) > 0 {
		r.heading(r.w.messages().Label("editor.panel.traceInGraph", "Trace in graph"))
	}
	for _, path := range append(slices.Clone(v.Origins), v.Dependencies...) {
		r.button(path, w.messages().Format("editor.material.help.explore.origin", localization.Args{"name": path}), func() { w.goToOrigin(path) })
	}
}
func (w *Workspace) goToOrigin(path string) {
	tokens := strings.Split(strings.TrimPrefix(path, "nodes/"), "/")
	scope := ""
	var nID string
	for i, id := range tokens {
		if i%2 == 1 {
			continue
		}
		n := ms.FindNode(&w.state.Doc, scope, id)
		if n == nil {
			w.status(w.messages().Label("editor.panel.unresolvedPath", "Unresolved path ") + path)
			return
		}
		nID = id
		if i+1 < len(tokens) {
			scope = n.Ref
		}
	}
	w.showTab("graph")
	w.graph.Enter(scope)
	w.graph.Select(nID)
}
