// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"fmt"
	"kaijuengine.com/localization"
	"log/slog"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

const terrainViewName = "mesh-terrain-preview"

type displayMode int

const (
	shaded displayMode = iota
	paint
	mask
	wireframe
	sections
	clusters
	diffuse
	grey
	soft
	normals
	rvtView
)

var displayNames = [...]string{"Shaded", "Paint", "Mask", "Wireframe", "Sections", "Clusters", "Diffuse", "Grey", "Soft", "Normals", "RVT"}

func terrainSun() matrix.Vec3 { return matrix.Vec3{-.88, .32, .34}.Normal() }

type terrainViewport struct {
	region                *workspaceRegion
	w                     *Workspace
	cook                  clusterPreview
	lastCursor            brushCursor
	camera                editor_controls.EditorCamera
	panel                 cameraPanel
	view, window          *rendering.RenderView
	windowMask            rendering.RenderLayerMask
	image                 *ui.UI
	placeholder           *rendering.Texture
	hovered, framePending bool
	mode                  displayMode
	channel               string
	rvtDoc, rvtTarget     string
	shadingTool           string
	surface, cursor, path previewDrawing
	waters                []previewDrawing
	selection             previewDrawing
	cutterSolid           previewDrawing
	elements              elementSelection
	savedSelection        *elementSelection
	savedRevision         uint64
	graph                 *elementGraph
	graphSession          *mesh_terrain.Session
	graphRevision         uint64
	lastElement           int
	handles               [3]previewDrawing
	gizmo                 *gizmoDrag
	overlayRevision       uint64
	diagnostics           inspectorOptions
	diag                  inspectorDraw
	plants                []rendering.DrawInstance
	plantVisible          []bool
	picker                terrainPicker
	frozen                *frozenBrush
	drag                  *brushDrag
	knot                  *knotDrag
	readout, overview     string
}

func (w *Workspace) PreviewRenderView() *rendering.RenderView { return w.view.view }

func (v *terrainViewport) init(w *Workspace) {
	v.w = w
	v.elements = elementSelection{Mode: "object", Frame: "object", Drag: "click", Gizmo: "off"}
	v.diagnostics = defaultDiagnostics()
}

func (w *Workspace) acceptToolPreview() error {
	if w.preview == nil || w.proposal != nil || w.stackBuild != nil {
		return fmt.Errorf("start a tool preview first")
	}
	return w.apply()
}

func targetSize(size matrix.Vec2) (int, int) {
	return max(1, int(matrix.Ceil(size.X()))), max(1, int(matrix.Ceil(size.Y())))
}

// This camera and its input rectangle belong to the preview only. Do not
// change the active Stage camera, selection or any of its split panes.
func (v *terrainViewport) open() error {
	if v.view != nil {
		return nil
	}
	h := v.w.Host
	v.image = v.w.el("viewport").UI
	width, height := targetSize(v.image.Layout().PixelSize())
	target, err := h.RenderTargets.Create(rendering.RenderTargetOptions{
		Name: terrainViewName, Depth: true, Width: width, Height: height,
	})
	if err != nil {
		return err
	}
	v.camera.Settings = &v.w.ed.Settings().EditorCamera
	v.camera.SetModeForRenderView(editor_controls.EditorCameraMode3d, h)
	camera := v.camera.Camera().(*cameras.TurntableCamera)
	camera.SetYawPitchZoom(28, -38, 18)
	camera.SetLookAt(matrix.Vec3Zero())
	v.view, err = h.RenderViews.Create(rendering.RenderViewOptions{
		Name: terrainViewName, Target: target, Camera: camera, Clear: true, Sort: -100,
		LayerMask: rendering.RenderLayerTerrainPreview, Lighting: authoring.StudioLighting(),
		WorldBackground: matrix.Color{.055, .068, .085, 1},
	})
	if err != nil {
		h.RenderTargets.Destroy(terrainViewName)
		return err
	}
	// A low raking light reveals small changes in slope, especially on
	// an unpainted mesh with the default white PBR material.
	env, _ := authoring.StudioEnvironment("Studio", .6, 0)
	env.SunDirection = terrainSun()
	var device *rendering.GPUDevice
	if h.HasRenderer() {
		device = h.Window.GpuInstance.PrimaryDevice()
	}
	v.view.SetIsolatedSky(device, env)
	v.placeholder = v.image.ToPanel().Background()
	v.image.ToPanel().AllowClickThrough()
	if window, ok := h.RenderViews.Default(); ok {
		v.window, v.windowMask = window, window.LayerMask()
		window.SetLayerMask(rendering.RenderLayerUI)
	}
	v.refresh()
	v.frame()
	v.layout()
	return nil
}

func (v *terrainViewport) close() {
	v.camera.StopFlyCamera()
	if v.view == nil {
		return
	}
	if v.panel.open {
		v.cameraControl("toggle")
	}
	h := v.w.Host
	if v.drag != nil {
		v.drag.session.CancelStroke()
	}
	v.endFoliageStroke(true)
	v.finishKnot(true)
	v.retireClusters()
	v.surface.clear(h)
	v.showWater(nil)
	v.cursor.clear(h)
	v.path.clear(h)
	v.selection.clear(h)
	v.cutterSolid.clear(h)
	for i := range v.diag.drawings {
		v.diag.drawings[i].clear(h)
	}
	for i := range v.handles {
		v.handles[i].clear(h)
	}
	v.graph, v.graphSession, v.elements.IDs = nil, nil, nil
	v.clearPlants()
	v.bind(v.placeholder)
	if v.window != nil {
		v.window.SetLayerMask(v.windowMask)
	}
	if err := h.RenderViews.Destroy(terrainViewName); err != nil {
		slog.Error("Closing terrain preview", "error", err)
	}
	if err := h.RenderTargets.Destroy(terrainViewName); err != nil {
		slog.Error("Closing terrain render target", "error", err)
	}
	*v = terrainViewport{w: v.w, mode: v.mode, elements: v.elements, diagnostics: v.diagnostics}
}

func (v *terrainViewport) bind(tex *rendering.Texture) {
	if tex != nil && tex != v.image.ToPanel().Background() {
		v.image.ToImage().SetTexture(tex)
	}
}

func (v *terrainViewport) layout() bool {
	v.hovered = false
	if v.view == nil {
		return false
	}
	size := v.image.Layout().PixelSize()
	if !v.image.IsActive() || size[0] <= 0 || size[1] <= 0 {
		v.camera.StopFlyCamera()
		v.view.SetEnabled(false)
		return false
	}
	v.view.SetEnabled(true)
	win := v.w.Host.Window
	pos := v.image.Entity().Transform.WorldPosition()
	left := (matrix.Float(win.Width())-size[0])*.5 + pos[0]
	top := (matrix.Float(win.Height())-size[1])*.5 - pos[1]
	v.camera.SetViewportBounds(float32(left), float32(top), float32(size[0]), float32(size[1]))
	mouse := win.Mouse.ScreenPosition()
	if mesh_terrain.IsBrush(v.w.op.Tool) && (win.Stylus.Pressed() || win.Stylus.Held()) {
		mouse = matrix.Vec2{matrix.Float(win.Stylus.SX), matrix.Float(win.Stylus.SY)}
	}
	v.hovered = matrix.Vec4{left, top, size[0], size[1]}.BoxContains(mouse.X(), mouse.Y())
	target := v.view.Target()
	target.Resize(targetSize(size))
	// The old attachment can retire before the UI sees the new one.
	if target.ResizeDirty() {
		v.bind(v.placeholder)
	} else if tex, err := target.Texture(rendering.RenderTargetOutputColor); err == nil {
		v.bind(tex)
	}
	v.applyPendingFrame()
	v.syncCamera()
	v.drawDiagnostics(false)
	return true
}

// An automation query can follow Apply before the next UI layout. Resolve
// the queued fit first so picking and asynchronous capture agree.
func (v *terrainViewport) applyPendingFrame() {
	if v.framePending {
		if bounds, ok := v.picker.tree.Bounds(); ok {
			aabb := geometry.AABBFromMinMax(bounds.Min, bounds.Max)
			frameTerrain(v.camera.Camera().(*cameras.TurntableCamera), aabb)
			v.framePending = false
		}
	}
}

func (v *terrainViewport) frame() { v.framePending = true }

// Fit both dimensions independently. On a shallow plateau a bounding sphere
// wastes much of the available height. For each corner the required distance
// is its projected extent minus its depth along the view axis.
func frameTerrain(c *cameras.TurntableCamera, bounds geometry.AABB) {
	const fill = .87
	proj := c.Projection()
	xScale, yScale := matrix.Abs(proj[0])/fill, matrix.Abs(proj[5])/fill
	forward, right, up := cameras.ViewForward(c), c.Right(), c.Up()
	var left, rightEdge, top, bottom, near matrix.Float
	for _, corner := range bounds.Corners() {
		d := corner.Subtract(bounds.Center)
		x, y, z := d.Dot(right)*xScale, d.Dot(up)*yScale, d.Dot(forward)
		left, rightEdge = max(left, -x-z), max(rightEdge, x-z)
		top, bottom = max(top, y-z), max(bottom, -y-z)
		near = max(near, matrix.Float(c.NearPlane())*2-z)
	}
	zoom := max(near, (left+rightEdge)*.5, (top+bottom)*.5)
	center := bounds.Center.Add(right.Scale((rightEdge - left) / (2 * xScale))).Add(up.Scale((top - bottom) / (2 * yScale)))
	c.SetFarPlane(max(c.FarPlane(), float32(zoom+bounds.Extent.Length()*6)))
	c.SetLookAt(center)
	c.SetZoom(zoom)
}

func (v *terrainViewport) cycleDisplay() string {
	v.channel, v.shadingTool = "", ""
	v.mode = (v.mode + 1) % displayMode(len(displayNames))
	if v.mode == rvtView {
		if v.w == nil || v.w.previewSession() == nil {
			v.mode = shaded
		} else if slot, _ := v.selectedRVT(v.w.previewSession()); slot == 0 {
			v.mode = shaded
		}
	}
	v.refresh()
	return displayNames[v.mode]
}

func (v *terrainViewport) refresh() {
	if v.view == nil || v.w.session == nil {
		return
	}
	w, s := v.w, v.w.previewSession()
	_, v.rvtTarget = v.selectedRVT(s)
	v.rvtDoc = s.Doc.ID
	v.syncGraph()
	v.syncDiagnostics()
	if v.drag == nil {
		v.syncElements()
	}
	if v.frozen != nil && (!w.op.Brush.FreezeTarget || v.frozen.session != s || v.frozen.tool != w.op.Tool || !slices.Equal(v.frozen.picker.indices, s.Mesh.Indices)) {
		v.frozen = nil
	}
	if w.op.Tool != v.shadingTool {
		v.shadingTool = ""
	}
	pickMesh := w.op.PaintPreview(s.Mesh)
	region := v.syncRegion(s)
	if region != nil {
		pickMesh = region.mesh
	}
	if err := v.picker.sync(&pickMesh); err != nil {
		w.status(w.terrainDiagnostic(err))
		return
	}
	if region != nil {
		v.picker.sourceFaces = region.faces
	}
	v.lastCursor = brushCursor{}
	if bounds, ok := v.picker.tree.Bounds(); ok {
		d := bounds.Max.Subtract(bounds.Min)
		v.overview = w.messages().FormatLabel("editor.terrain.report.size", "Width {x}    Height {y}    Depth {z}", localization.Args{"x": fmt.Sprintf("%.2f", d[0]), "y": fmt.Sprintf("%.2f", d[1]), "z": fmt.Sprintf("%.2f", d[2])})
	} else if region != nil {
		v.overview = w.messages().Label("editor.terrain.noFacesRemainInThisRegionChoose", "No faces remain in this region. Choose Show all to reset.")
	} else {
		v.overview = w.messages().Label("editor.terrain.clickTheGridToPlaceTheFirst", "Click the grid to place the first surface.")
	}
	if v.drag == nil {
		v.inspect(v.overview)
		v.syncDisplay()
	}
	if !w.Host.HasRenderer() {
		return
	}
	if v.drag == nil {
		display, _ := rendering.ViewportPreset("modeling")
		display.Environment.Background = "custom"
		display.Environment.Color = matrix.Vec3{.14, .165, .195}
		display.Grid.Visible = len(s.Mesh.Indices) == 0
		if err := v.view.SetViewportDisplay(display, rendering.GridXZ, 0); err != nil {
			w.status(w.terrainDiagnostic(err))
		}
	}
	if w.op.Tool == "inspect" {
		pickMesh = v.diagnostics.uvPreview(pickMesh)
	}
	v.showSurface(&pickMesh)
	v.rebuildDiagnostics(&pickMesh)
	v.syncClusters()
	if v.drag == nil {
		v.showPath()
		v.showPlants()
		v.showSelection()
	}
}

func (v *terrainViewport) inspect(text string) {
	if v.mode == clusters && v.view != nil {
		if v.cook.pending != nil {
			text = terrainFeedback(v.w.messages(), "Building virtualized geometry...")
		} else if len(v.cook.drawings) > 0 {
			stats := v.view.GeometryStats()
			text = v.w.messages().FormatLabel("editor.terrain.report.clusters", "{n} clusters    {tri} triangles    {pages} / {total} pages resident", localization.Args{"n": stats.Clusters, "tri": stats.Triangles, "pages": stats.ResidentPages, "total": stats.TotalPages})
		}
	}
	if text != v.readout {
		v.readout = text
		v.w.el("inspect").InnerLabel().SetText(text)
	}
}
