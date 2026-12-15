// Copyright (c) 2026 Brent Farris. MIT License.
package material_workspace

import (
	"fmt"
	"image"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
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
		w.status("Release Compare and node preview before entering Explore.")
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
	w.status("Choose a tool in Explore. Escape restores the previous view.")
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
	x, p := &w.exploration, &w.preview
	if x.camera == nil {
		return
	}
	x.gallery.cancelSheet()
	w.cancelDiagnostics()
	restore := x.audition != nil || x.sampling
	w.clearAudition()
	x.drag, x.busy = nil, false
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
	r.choose("Explore", tools, x.tool, func(tool string) {
		w.cancelDiagnostics()
		x.drag, x.busy = nil, false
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
	r.check("Dock left", w.panes.inspectorLeft, func(v bool) { w.panes.inspectorLeft = v; w.panes.width = 0; w.refresh() })
}
func (w *Workspace) updateExploration(dt float64) {
	x, p := &w.exploration, &w.preview
	if w.inspector != "explore" || x.camera == nil {
		return
	}
	if p.view != nil {
		if x.frozen {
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
	mouse := &w.Host.Window.Mouse
	pt, ok := p.panel.CursorPositionInBox()
	inside := ok && p.panel.PaintContainsPoint(mouse.CenteredPosition()) && pt[0] >= 0 && pt[1] >= 0 && pt[0] < 1 && pt[1] < 1
	if inside && mouse.Pressed(hid.MouseButtonLeft) && w.panes.drag == "" {
		if p.pinned != nil {
			w.status("Release Compare before editing the surface.")
			return
		}
		if w.previewStatus() != "Live" {
			w.status("Wait for a live preview.")
			return
		}
		x.drag = make([]image.Point, 0, 64)
	}
	if x.drag == nil {
		return
	}
	if inside {
		size := p.panel.Layout().PixelSize()
		point := image.Pt(int(pt[0]*size[0]), int(pt[1]*size[1]))
		n := len(x.drag)
		if n == 0 || point != x.drag[n-1] {
			if n < 1024 {
				x.drag = append(x.drag, point)
			} else {
				x.drag[n-1] = point
			}
		}
	}
	if mouse.Held(hid.MouseButtonLeft) || mouse.Pressed(hid.MouseButtonLeft) {
		return
	}
	points := x.drag
	x.drag = nil
	if len(points) == 0 || !inside {
		w.status("Gesture canceled")
		return
	}
	w.sampleGesture(points)
}
func (w *Workspace) sampleGesture(points []image.Point) {
	x := &w.exploration
	x.busy = true
	w.status("Sampling the visible surface…")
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
				w.status("No visible surface here.")
			} else {
				w.status(fmt.Sprintf("Pixel %d, %d  ·  closest surviving fragment", last.X, last.Y))
			}
			w.refresh()
		})
		return
	}
	tool, layer, brush, curve, stop := x.tool, x.layer, x.brush, w.currentCurve(), x.stop
	shape := w.preview.shape
	if tool == "Paint" && !w.preview.checkUV().available {
		x.busy = false
		w.status("Choose a mesh with usable UVs in the first tile.")
		return
	}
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
			w.status("Surface changed. Repeat the gesture.")
			return
		}
		if tool == "Sculpt" {
			if len(samples) == 0 || !samples[0].Hit {
				w.status("Drag onto a lit surface.")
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
		mask := w.currentMask()
		strokes := projectStrokes(samples, brush, w.preview.checkUV().atlas)
		if len(strokes) == 0 {
			w.status("No paintable UVs. Choose a mesh with UVs in the first tile.")
			return
		}
		mask.Strokes = append(mask.Strokes, strokes...)
		if w.edit(func(s *ms.State) error { return ms.SetMask(s, mask) }) {
			x.stroke = len(mask.Strokes) - 1
			w.status("Painted " + layer)
		}
	})
}

// Empty pixels and UV discontinuities split a stroke so the rasterizer cannot
// connect a visible island to another through an occluded region.
func projectStrokes(samples []ms.ProbeResult, brush ms.Stroke, atlases ...*ms.UVAtlas) []ms.Stroke {
	var atlas *ms.UVAtlas
	if len(atlases) > 0 {
		atlas = atlases[0]
	}
	var out []ms.Stroke
	var last ms.ProbeResult
	for _, s := range samples {
		if !s.Hit || !(s.UV[0] >= 0 && s.UV[1] >= 0 && s.UV[0] <= 1 && s.UV[1] <= 1) {
			last = ms.ProbeResult{}
			continue
		}
		clip, ok := atlas.ChartAt(s.UV)
		if !ok {
			last = ms.ProbeResult{}
			continue
		}
		if !last.Hit || brush.Chart != clip || s.UV.Subtract(last.UV).Length() > max(.08, brush.Radius*2) || s.Normal.Dot(last.Normal) < 0 {
			brush.Chart = clip
			brush.Points = nil
			out = append(out, brush)
		}
		stroke := &out[len(out)-1]
		stroke.Points = append(stroke.Points, s.UV)
		last = s
	}
	return out
}
func (w *Workspace) probePanel(r controls) {
	x := &w.exploration
	r.heading("Pixel inspector")
	r.hint("Click a point on the model. Choose a graph path to sample a specific value.")
	r.field("Node path", x.origin, func(v string) { x.origin = v })
	if w.selected != "" && w.graph.Scope() == "" {
		r.button("Use selected node", func() { x.origin = "nodes/" + w.selected; w.refresh() })
	}
	v := x.probe
	if !v.Hit {
		return
	}
	r.heading("Visible fragment")
	row := func(name string, val ...matrix.Float) { r.hint(name + "  " + format(val...)) }
	row("UV", v.UV[:]...)
	row("Position", v.Position[:]...)
	row("Normal", v.Normal[:]...)
	row("Tangent", v.Tangent[:]...)
	row("View", v.View[:]...)
	row("Light", v.Light[:]...)
	row("Diffuse / specular / rim", v.Diffuse, v.Highlight, v.Rim)
	row("Roughness / metal", v.Roughness, v.Metallic)
	row("Occlusion / transmission", v.Occlusion, v.Transmission)
	row("Linear HDR", v.HDR[:]...)
	row("Composited", v.Display[:]...)
	if len(v.Value) > 0 {
		row(v.Type, v.Value...)
	}
	if len(v.Differences) > 0 {
		r.heading("Visual change without layer")
	}
	for _, d := range v.Differences {
		r.button(d.Layer, func() { w.goToOrigin(d.Path) })
		row("Display delta", d.DisplayDelta[:]...)
	}
	if len(v.Origins) > 0 || len(v.Dependencies) > 0 {
		r.heading("Trace in graph")
	}
	for _, path := range append(slices.Clone(v.Origins), v.Dependencies...) {
		r.button(path, func() { w.goToOrigin(path) })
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
			w.status("Unresolved path " + path)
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
