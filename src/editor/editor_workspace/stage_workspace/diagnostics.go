package stage_workspace

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	view "kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/engine/cameras"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

var diagnosticModes = []viewMenuRow{
	{"order", "Draw order", "\uE53B", "#77C8FA", "", "Number visible batches in render order. Hover a surface to see its sorting layer and order."},
	{"overdraw", "Overdraw", "\uE3B7", "#F57768", "", "Sample projected triangles before depth and alpha tests. Blue is one layer. Yellow and red show overlap."},
	{"batches", "Batches", "\uE86B", "#8FCE78", "", "Color visible instance groups by material binding. Hover for group number, material and instance count."},
	{"atlas", "Atlas usage", "\uE3EC", "#F0CE69", "", "Color surfaces by primary texture page. Hover for the page key, dimensions and number of visible batches using it."},
	{"geometry", "Geometry", "\uE53B", "#8CA5FF", "", "Show captured visibility triangles and the total vertex and triangle counts."},
	{"collision", "Collision", "\uE3E0", "#66E6A0", "", "Show 2D shapes, triggers and composite tile boundaries, including collision-only layers."},
	{"lights", "Lights", "\uE3A9", "#EDA55E", "", "Inspect light contributions to a flat XY surface on the hovered sorting layer, including filtering and shadows."},
}

func diagnosticTitle(mode string) string {
	for _, row := range diagnosticModes {
		if mode == row.Action {
			return row.Title
		}
	}
	return ""
}

type diagnostics2D struct {
	*view.StageView
	pane    view.StageViewportKind
	area    stageWorkspaceUIBounds
	mode    string
	overlay transform_tools.Overlay
	delay   float64
}

// Clip to the pane that opened the menu even as the cursor crosses another.
func (d *diagnostics2D) ViewportRect() (float32, float32, float32, float32) {
	b := d.area
	return b.left, b.top, b.width, b.height
}

func (d *diagnostics2D) stop() {
	d.mode = ""
	d.overlay.Hide()
}

func (w *StageWorkspace) setDiagnostic(kind view.StageViewportKind, mode string) error {
	d := &w.diagnostic
	if mode == "off" {
		d.stop()
		return nil
	}
	if diagnosticTitle(mode) == "" {
		return errors.New("choose order, overdraw, batches, atlas, geometry, collision, lights or off")
	}
	if w.stageView.ViewportLabel(kind) != "2D" {
		return errors.New("switch the Stage viewport to 2D first")
	}
	d.StageView, d.pane, d.mode, d.delay = w.stageView, kind, mode, 0
	return nil
}
func (w *StageWorkspace) SetDiagnostic(mode string) error {
	w.closeViewMenu()
	return w.setDiagnostic(w.diagnosticKind(), mode)
}

func (w *StageWorkspace) DiagnosticStatus() (DiagnosticReport, error) {
	d := &w.diagnostic
	if d.mode == "" {
		d.StageView, d.pane = w.stageView, w.diagnosticKind()
	}
	return d.scan(w, false)
}

func (w *StageWorkspace) drawDiagnostics2D(dt float64) {
	d := &w.diagnostic
	if d.mode == "" {
		return
	}
	d.delay -= dt
	if d.delay > 0 {
		return
	}
	d.delay = .08
	if _, err := d.scan(w, true); err != nil {
		d.stop()
	}
}

func (d *diagnostics2D) scan(w *StageWorkspace, paint bool) (DiagnosticReport, error) {
	area := w.stageViewport.viewportBounds(d.pane)
	renderView := d.ViewportRenderView(d.pane)
	if renderView == nil || d.ViewportLabel(d.pane) != "2D" || area.width < 2 || area.height < 2 {
		return DiagnosticReport{}, errors.New("open a 2D Stage pane first")
	}
	cam, ok := renderView.Camera().(cameras.Camera)
	if !ok {
		return DiagnosticReport{}, errors.New("viewport camera is still initializing")
	}
	size := matrix.Vec2{area.width, area.height}
	proj := newDiagnosticCamera(cam, size)
	scale := w.Host.UIScale()
	o := &d.overlay
	if paint {
		d.area = area
		o.Begin(w.Host, d, size)
		defer o.End()
	}
	screen := w.Host.Window.Mouse.ScreenPosition()
	p := matrix.Vec2{screen[0] - area.left, area.top + area.height - screen[1]}
	if p[0] < 0 || p[0] >= area.width || p[1] < 0 || p[1] >= area.height {
		p = size.Scale(.5)
	}
	rows := w.Host.Drawings.WorldBatches(renderView, 32768)
	g := coverageGrid{column: min(sampleW-1, int(p[0]*sampleW/area.width)), row: min(sampleH-1, int(p[1]*sampleH/area.height))}
	var wire func(a, b, c matrix.Vec2)
	if paint && d.mode == "geometry" {
		count := 0
		wire = func(a, b, c matrix.Vec2) {
			if count >= 2048 {
				g.incomplete = true
				return
			}
			if max(a[0], b[0], c[0]) < 0 || max(a[1], b[1], c[1]) < 0 || min(a[0], b[0], c[0]) > area.width || min(a[1], b[1], c[1]) > area.height {
				return
			}
			color := matrix.Color{.45, .96, 1, .85}
			o.Line(a, b, scale, color)
			o.Line(b, c, scale, color)
			o.Line(c, a, scale, color)
			count++
		}
	}
	g.rasterize(proj, rows, wire)
	report := g.report(rows)
	report.Mode = d.mode
	if report.Mode == "" {
		report.Mode = "off"
	}
	hover := g.pixels[g.row][g.column]
	var batch rendering.WorldBatch
	if hover.hits != 0 {
		batch = rows[hover.last]
		if batch.Order != nil {
			report.Layer = batch.Order.Layer
		}
	}
	probe, ok := cam.TryPlaneHit(matrix.Vec2{p[0], area.height - p[1]}, matrix.Vec3{}, matrix.Vec3{0, 0, 1})
	if ok {
		report.Probe = probe.AsVec2()
	}
	if !paint || d.mode == "lights" {
		report.Lights = w.Host.Lights2D().Contributions(report.Probe, report.Layer, matrix.Vec3{})
	}
	if !paint || d.mode == "collision" {
		d.collisions(proj, &report, paint)
	}
	if !paint {
		return report, nil
	}
	var title, detail string
	switch d.mode {
	case "geometry":
		title = fmt.Sprintf("%d triangles   %d vertices", report.Triangles, report.Vertices)
		if hover.hits != 0 {
			detail = fmt.Sprintf("Batch %d   %d tris   %s", hover.last+1, batch.Triangles, shortKey(batch.Mesh))
		}
	case "lights":
		title, detail = d.lights(w, cam, report, size)
	case "collision":
		title = fmt.Sprintf("%d outlines   %d edges", report.Outlines, report.Edges)
		detail = "Shapes in blue    Tile boundaries in green"
	default:
		title, detail = d.heatmap(w, &g, report, size, hover)
	}
	if report.Incomplete && d.mode != "collision" {
		title += "   (sampled)"
	}
	o.Label(matrix.Vec2{10, 10}.Scale(scale), title, matrix.ColorWhite())
	if detail != "" {
		o.Label(matrix.Vec2{10, 39}.Scale(scale), detail, matrix.ColorWhite())
	}
	return report, nil
}

func shortKey(s string) string {
	if len(s) > 26 {
		runes := []rune(s)
		if len(runes) > 26 {
			return "…" + string(runes[len(runes)-25:])
		}
	}
	return s
}

func (d *diagnostics2D) collisions(proj diagnosticCamera, r *DiagnosticReport, paint bool) {
	drawn := 0
	for _, e := range d.Manager().List() {
		if !e.IsActive() || e.IsDeleted() || e.IsIsolatedOut() {
			continue
		}
		world := e.Transform.WorldMatrix()
		outline := func(points []matrix.Vec2, closed bool, tint matrix.Color) {
			r.Outlines++
			r.Edges += len(points)
			if !closed {
				r.Edges--
			}
			if !paint {
				return
			}
			for i, p := range points {
				if !closed && i+1 == len(points) {
					break
				}
				if drawn >= 8192 {
					r.Incomplete = true
					return
				}
				a := proj.project(world.TransformPoint(p.AsVec3()))
				b := proj.project(world.TransformPoint(points[(i+1)%len(points)].AsVec3()))
				if max(a[0], b[0]) < 0 || max(a[1], b[1]) < 0 || min(a[0], b[0]) > proj.size[0] || min(a[1], b[1]) > proj.size[1] {
					continue
				}
				d.overlay.Line(a, b, 2, tint)
				drawn++
			}
		}
		for _, b := range e.DataBindingsByKey(shape.BindingKey()) {
			if s, err := shapeSettings[shape.ShapeEntityData](b).Shape(); err == nil {
				outline(s.Outline(32), s.Closed(), matrix.Color{.2, .72, 1, 1})
			}
		}
		if c := data_binding_renderer.TileCollider(e); c != nil {
			for _, s := range c.Outlines() {
				outline(s.Points, s.Closed, matrix.Color{.35, 1, .43, 1})
			}
		}
	}
}

func (d *diagnostics2D) lights(w *StageWorkspace, cam cameras.Camera, r DiagnosticReport, size matrix.Vec2) (string, string) {
	const columns, lines = 20, 12
	probe := w.Host.Lights2D().Probe()
	dx, dy := size[0]/columns, size[1]/lines
	for y := range lines {
		for x := range columns {
			pos := matrix.Vec2{(matrix.Float(x) + .5) * dx, (matrix.Float(y) + .5) * dy}
			hit, ok := cam.TryPlaneHit(matrix.Vec2{pos[0], size[1] - pos[1]}, matrix.Vec3{}, matrix.Vec3{0, 0, 1})
			if !ok {
				continue
			}
			var rgb matrix.Vec3
			for _, light := range probe.Contributions(hit.AsVec2(), r.Layer, matrix.Vec3{}) {
				rgb.AddAssign(light.Color)
			}
			if strength := max(rgb[0], rgb[1], rgb[2]); strength > .005 {
				color := matrix.Color{rgb[0] / strength, rgb[1] / strength, rgb[2] / strength, min(strength, .75)}
				d.overlay.Line(pos.Subtract(matrix.Vec2{dx / 2, 0}), pos.Add(matrix.Vec2{dx / 2, 0}), dy, color)
			}
		}
	}
	count := 0
	var strongest rendering.Light2DContribution
	for _, l := range r.Lights {
		if !l.Filtered && l.Color.Length() > 0 {
			count++
		}
		if l.Color.Length() > strongest.Color.Length() {
			strongest = l
		}
	}
	title := fmt.Sprintf("Layer %d   %d of %d lights at cursor", r.Layer, count, len(r.Lights))
	if count == 0 {
		return title, "Flat XY surface   No contribution"
	}
	key := strongest.ID
	for _, e := range d.Manager().List() {
		if e.StageData.Description.Id == key {
			key = e.Name()
			break
		}
	}
	return title, fmt.Sprintf("%s   RGB %.2f %.2f %.2f   Shadow %.0f%%", shortKey(key), strongest.Color[0], strongest.Color[1], strongest.Color[2], 100*strongest.Shadow)
}

func (d *diagnostics2D) heatmap(w *StageWorkspace, g *coverageGrid, r DiagnosticReport, size matrix.Vec2, hover sampleCell) (string, string) {
	assetName := func(id string) string {
		if cc, err := w.ed.Cache().Read(id); err == nil && cc.Config.Name != "" {
			return shortKey(cc.Config.Name)
		}
		return shortKey(id)
	}
	palette := []matrix.Color{{.13, .75, 1, .58}, {1, .73, .13, .58}, {.55, 1, .49, .58}, {1, .39, .65, .58}, {.67, .48, 1, .58}, {.32, 1, .79, .58}}
	pages := map[string]int{}
	uses := map[string]int{}
	for _, b := range r.Rows {
		if _, ok := pages[b.Texture]; !ok {
			pages[b.Texture] = len(pages)
		}
		uses[b.Texture]++
	}
	dx, dy := size[0]/sampleW, size[1]/sampleH
	for y := range sampleH {
		for x, p := range g.pixels[y] {
			if p.hits == 0 {
				continue
			}
			row := r.Rows[p.last]
			color := palette[p.last%len(palette)]
			switch d.mode {
			case "overdraw":
				if p.hits == 1 {
					color = palette[0]
				} else if p.hits == 2 {
					color = palette[1]
				} else {
					color = matrix.Color{1, .1, .11, min(.92, .48+matrix.Float(p.hits)*.08)}
				}
			case "batches":
				color = palette[(row.Binding-1)%len(palette)]
			case "atlas":
				color = palette[pages[row.Texture]%len(palette)]
			}
			a := matrix.Vec2{matrix.Float(x) * dx, (matrix.Float(y) + .5) * dy}
			d.overlay.Line(a, a.Add(matrix.Vec2{dx, 0}), dy, color)
		}
	}
	var title, detail string
	var b rendering.WorldBatch
	if hover.hits != 0 {
		b = r.Rows[hover.last]
	}
	switch d.mode {
	case "overdraw":
		title = fmt.Sprintf("Projected overdraw   mean %.2fx   peak %dx", r.MeanCoverage, r.PeakCoverage)
		detail = fmt.Sprintf("Cursor %dx    Blue 1    Gold 2    Red 3+", hover.hits)
	case "batches":
		title = fmt.Sprintf("Batches %d   Binding changes %d", r.Batches, r.BindingChanges)
		if hover.hits != 0 {
			detail = fmt.Sprintf("Batch %d   %s   Instances %d", hover.last+1, assetName(b.Material), b.Instances)
		}
	case "atlas":
		title = fmt.Sprintf("Textures %d   Page changes %d", r.Textures, r.TextureChanges)
		if b.Texture != "" {
			detail = fmt.Sprintf("%s   %d × %d   Batches %d", assetName(b.Texture), b.Width, b.Height, uses[b.Texture])
		}
	case "order":
		title = fmt.Sprintf("%d groups in pass order   %d blended", r.Batches, r.Transparent)
		if hover.hits != 0 {
			var stack []string
			if len(r.CursorBatches) > 4 {
				stack = append(stack, "…")
			}
			for _, n := range r.CursorBatches[max(0, len(r.CursorBatches)-4):] {
				stack = append(stack, fmt.Sprintf("#%d", n))
			}
			if b.Order != nil {
				for _, e := range d.Manager().List() {
					if e.StageData.Description.Id == b.Order.Entity {
						stack = append(stack, shortKey(e.Name()))
						break
					}
				}
				stack = append(stack, fmt.Sprintf("Layer %d   Order %d", b.Order.Layer, b.Order.Order))
			}
			detail = strings.Join(stack, "   ")
		}
		// One label per visible group, placed on an interior sample.
		seen := map[int]bool{}
		for y := sampleH - 4; y >= 0; y-- {
			if matrix.Float(y)*dy < 72 {
				break
			}
			for x, p := range g.pixels[y] {
				if p.hits == 0 || seen[p.last] || len(seen) >= 32 {
					continue
				}
				seen[p.last] = true
				d.overlay.Label(matrix.Vec2{matrix.Float(x) * dx, matrix.Float(y) * dy}, fmt.Sprintf("#%d", p.last+1), matrix.ColorWhite())
			}
		}
	}
	return title, detail
}
