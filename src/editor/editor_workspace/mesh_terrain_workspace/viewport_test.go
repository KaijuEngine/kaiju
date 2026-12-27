package mesh_terrain_workspace

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func TestTerrainFrameFitsTallAndWidePanes(t *testing.T) {
	b := geometry.AABB{Center: matrix.Vec3{52, -3, 9}, Extent: matrix.Vec3{20, 3, 16}}
	for _, width := range []float32{250, 700, 1250} {
		const h = 600
		c := cameras.ToTurntable(cameras.NewStandardCamera(width, h, width, h, matrix.Vec3Backward()))
		c.SetYawPitchZoom(28, -38, 18)
		frameTerrain(c, b)
		var size matrix.Float
		for _, corner := range b.Corners() {
			eye := c.View().TransformPoint(corner)
			clip := matrix.Mat4MultiplyVec4(c.Projection(), eye.AsVec4WithW(1))
			if clip[3] <= 0 {
				t.Fatal("eye inside terrain bounds")
			}
			size = max(size, matrix.Abs(clip[0]/clip[3]), matrix.Abs(clip[1]/clip[3]))
		}
		if size < .86 || size > .88 {
			t.Fatalf("width %g: coverage %g", width, size)
		}
	}
}

func TestTerrainClusters(t *testing.T) {
	m, err := mesh_terrain.Grid(32, 32, 32, 32)
	if err != nil {
		t.Fatal(err)
	}
	m.Pivot = matrix.Vec3{-2, 1, 3}
	m.Sections = make([]int, len(m.Indices)/3)
	for i := range m.Sections {
		m.Sections[i] = i / (len(m.Sections) / 2)
	}
	cooked := cookClusters(t.Context(), m, 0, clusterOptions{})
	if cooked.err != nil || len(cooked.parts) != 2 {
		t.Fatalf("section cook failed: %v", cooked.err)
	}
	for i, part := range cooked.parts {
		if part.VirtualizedGeometry == nil || len(part.VirtualizedGeometry.Groups) == 0 || len(part.Indexes) != len(m.Indices)/2 || part.Node.Position != m.Pivot {
			t.Fatalf("section %d lost hierarchy, triangles or pivot", i)
		}
		start := i * len(part.Indexes)
		for j, id := range part.Indexes {
			if part.Verts[id].Position.Add(part.Node.Position) != m.Positions[m.Indices[start+j]] {
				t.Fatal("cluster mesh shifted in preview")
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(cookClusters(ctx, m, 0, clusterOptions{}).err, context.Canceled) {
		t.Fatal("canceled preview cooked more sections")
	}
}

func TestTerrainPickRefit(t *testing.T) {
	m, err := mesh_terrain.Grid(4, 4, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Weights = map[string][]matrix.Float{"grass": {0, 1, 0, 1}}
	m.Sections = []int{0, 1}
	var p terrainPicker
	if err := p.sync(&m); err != nil {
		t.Fatal(err)
	}
	r := geometry.Ray{Origin: matrix.Vec3{1, 4, 0}, Direction: matrix.Vec3Down()}
	h, ok := p.pick(r, 5)
	if !ok || h.face != 1 || h.normal != matrix.Vec3Up() || !strings.Contains(h.describe(&m, "grass"), "grass 0.75") {
		t.Fatalf("wrong triangle, winding or interpolation: %+v", h)
	}
	for i := range m.Positions {
		m.Positions[i][1] = 2
	}
	if _, ok := p.pick(r, 3); ok {
		t.Fatal("picker borrowed mutable document vertices")
	}
	if err := p.sync(&m); err != nil {
		t.Fatal(err)
	}
	if h, ok = p.pick(r, 3); !ok || h.point[1] != 2 {
		t.Fatal("picker did not refit")
	}
	var l previewLines
	p.ring(&l, h, .5, .01)
	for _, v := range l.vertices {
		if matrix.Abs(v.Position[1]-2.01) > .00001 {
			t.Fatal("brush lost its surface")
		}
	}
	m.Indices[0], m.Indices[3] = m.Indices[1], m.Indices[5]
	if err := p.sync(&m); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.pick(r, 5); ok {
		t.Fatal("same-length topology edit retained stale faces")
	}
}

func TestTerrainPreviewDiagnostics(t *testing.T) {
	m, err := mesh_terrain.Grid(2, 2, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Sections = []int{0, 1}
	m.Weights = map[string][]matrix.Float{"rock": {1, 0, 0, 0}}
	verts, idx := previewGeometry(&m, sections, "")
	if len(verts) != 6 || verts[idx[0]].Color == verts[idx[3]].Color {
		t.Fatal("section seam blended across triangles")
	}
	verts, _ = previewGeometry(&m, mask, "rock")
	if verts[0].Color[0] <= verts[1].Color[0] || len(m.Colors) != 0 || len(m.Positions) != 4 {
		t.Fatal("mask visualization did not preserve the source")
	}
	start := terrainHit{point: matrix.Vec3{1, 2, 3}, normal: matrix.Vec3Up()}
	next := terrainHit{point: matrix.Vec3{2, 4, 3}, normal: matrix.Vec3Right()}
	op := stampOptions(defaultOperation("flatten"), next, start, matrix.Vec3Down(), false, false)
	if op.Center != next.point || op.Normal != start.normal || op.Brush.PlaneOrigin == nil || *op.Brush.PlaneOrigin != start.point {
		t.Fatal("flatten drifted to the next sample")
	}
	if stampOptions(defaultOperation("paint"), next, start, matrix.Vec3Down(), true, false).Tool != "paintSmooth" {
		t.Fatal("smoothing paint should not deform geometry")
	}
}

func TestTerrainSculptDisplays(t *testing.T) {
	m, err := mesh_terrain.Grid(2, 2, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	m.Normals = []matrix.Vec3{matrix.Vec3Up(), matrix.Vec3Right(), matrix.Vec3Left(), matrix.Vec3Down()}
	tint := matrix.Color{.9, .4, .2, .1}
	m.Colors = []matrix.Color{tint, tint, tint, tint}
	source := slices.Clone(m.Normals)
	wire, _ := previewGeometry(&m, wireframe, "")
	if wire[0].Color == tint || wire[0].Color[3] != 1 {
		t.Fatal("wireframe visibility depends on painted color")
	}
	d, _ := previewGeometry(&m, diffuse, "")
	g, _ := previewGeometry(&m, grey, "")
	s, _ := previewGeometry(&m, soft, "")
	n, _ := previewGeometry(&m, normals, "")
	for i := range m.Positions {
		if g[i].Color[0] != g[i].Color[1] || g[i].Color[1] != g[i].Color[2] || d[i].Color[0] != g[i].Color[0]*tint[0] || d[i].Color[3] != 1 {
			t.Fatal("unexpected grey or diffuse tint")
		}
		if m.Normals[i] != source[i] || m.Colors[i] != tint || g[i].Position != m.Positions[i] {
			t.Fatal("display modified source data")
		}
	}
	if s[1].Color[2] <= g[1].Color[2] || g[1].Color[0] >= g[2].Color[0] {
		t.Fatal("expected sky fill on the shadowed slope")
	}
	if n[0].Color != (matrix.Color{.5, 1, .5, 1}) || n[2].Color != (matrix.Color{0, .5, .5, 1}) {
		t.Fatal("world normal axes encoded incorrectly")
	}
	var v terrainViewport
	for _, want := range []string{"Paint", "Mask", "Wireframe", "Sections", "Clusters", "Diffuse", "Grey", "Soft", "Normals", "Shaded"} {
		if got := v.cycleDisplay(); got != want {
			t.Fatalf("display %q, want %q", got, want)
		}
	}
}

func TestTerrainCutterOverlay(t *testing.T) {
	op := mesh_terrain.Operation{Tool: "boolean", Cutter: "box", Radius: 1, Center: matrix.Vec3{3, 1, 4}}
	var l previewLines
	l.cutter(op)
	if len(l.indices) != 24 {
		t.Fatalf("expected 12 box edges, got %d", len(l.indices)/2)
	}
	for _, p := range l.vertices {
		if p.Position.Subtract(op.Center).Abs() != matrix.Vec3One() {
			t.Fatal("radius preview did not follow the cutter center")
		}
	}
	source, err := mesh_terrain.BooleanCutter(op)
	if err != nil {
		t.Fatal(err)
	}
	op.Source, op.Delta, op.Scale = source, matrix.Vec3{3, 1, 2}, matrix.Vec3{1, 3, 2}
	l = previewLines{}
	l.cutter(op)
	for _, p := range l.vertices {
		if p.Position.Subtract(source.Pivot.Add(op.Delta)).Abs() != op.Scale {
			t.Fatal("source preview did not follow the transformed pivot")
		}
	}
}

type viewportTestEditor struct {
	editor_workspace.WorkspaceEditorInterface
	events   editor_events.EditorEvents
	cache    content_database.Cache
	host     *engine.Host
	settings editor_settings.Settings
	files    *pfs.FileSystem
}

func (e *viewportTestEditor) Host() *engine.Host                  { return e.host }
func (e *viewportTestEditor) Cache() *content_database.Cache      { return &e.cache }
func (e *viewportTestEditor) Events() *editor_events.EditorEvents { return &e.events }
func (e *viewportTestEditor) Settings() *editor_settings.Settings { return &e.settings }
func (e *viewportTestEditor) ProjectFileSystem() *pfs.FileSystem  { return e.files }

func viewportWorkspace(t *testing.T) *Workspace {
	t.Helper()
	const base = "editor/ui/base.css"
	files := map[string][]byte{}
	for _, path := range []string{page, base} {
		data, err := os.ReadFile("../../editor_embedded_content/editor_content/" + path)
		if err != nil {
			t.Fatal(err)
		}
		files[path] = data
	}
	host := engine.NewHost("Mesh Terrain", nil, assets.NewMockDB(files))
	*host.TextureCache() = rendering.NewTextureCache(nil, host.AssetDatabase())
	if _, err := host.TextureCache().InsertRawTexture("editor/ui/workspace/square.png", []byte{255, 255, 255, 255}, 1, 1, textures.TextureFilterLinear); err != nil {
		t.Fatal(err)
	}
	host.Window = windowing.NewHeadless(1280, 720)
	fs, err := pfs.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fs.Close() })
	ed := &viewportTestEditor{host: host, files: &fs}
	ed.settings.EditorCamera.ZoomSpeed = 120
	w := &Workspace{}
	if err := w.Initialize(ed); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Shutdown)
	image := w.el("viewport").UI
	image.Layout().Scale(500, 300)
	image.Entity().Transform.SetWorldPosition(matrix.Vec3{100, 0, 0})
	return w
}

func TestTerrainViewportDragUndoAndClose(t *testing.T) {
	w := viewportWorkspace(t)
	window, _ := w.Host.RenderViews.Default()
	primary, maskBefore := w.Host.PrimaryCamera(), window.LayerMask()
	w.Open()
	view := w.PreviewRenderView()
	if view == nil || view.LayerMask() != rendering.RenderLayerTerrainPreview || window.LayerMask() != rendering.RenderLayerUI || w.Host.PrimaryCamera() != primary {
		t.Fatal("terrain preview changed the stage camera or drawing layers")
	}
	w.op = defaultOperation("rectangle")
	w.op.Segments = 32
	w.apply()
	w.view.update(0)
	before := slices.Clone(w.session.Mesh.Positions)
	mouse := &w.Host.Window.Mouse
	cam := view.Camera().(*cameras.TurntableCamera)
	zoom := cam.Zoom()
	mouse.SetPosition(420, 360, 1280, 720)
	mouse.SetScroll(0, 1)
	w.view.update(0)
	if cam.Zoom() != zoom {
		t.Fatal("zoom outside the pane reached the terrain view")
	}
	mouse.SetPosition(740, 360, 1280, 720)
	w.view.update(0)
	if cam.Zoom() == zoom {
		t.Fatal("camera did not receive zoom inside the pane")
	}
	mouse.EndUpdate()
	mouse.SetDown(hid.MouseButtonLeft)
	w.view.update(0)
	if !w.session.Stroking() || slices.Equal(w.session.Mesh.Positions, before) {
		t.Fatalf("click didn't sculpt: %s", w.view.readout)
	}
	mouse.EndUpdate()
	mouse.MoveTo(775, 360, 1280, 720)
	w.view.update(0)
	mouse.SetUp(hid.MouseButtonLeft)
	w.view.update(0)
	mouse.EndUpdate()
	if w.session.Stroking() || len(w.session.Layer(w.session.Active).Operations) < 2 {
		t.Fatal("drag did not emit a complete stroke")
	}
	w.Undo()
	if !slices.Equal(w.session.Mesh.Positions, before) {
		t.Fatal("undo didn't remove the entire drag")
	}
	mouse.SetDown(hid.MouseButtonLeft)
	w.view.update(0)
	mouse.EndUpdate()
	w.Host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
	w.view.update(0)
	if w.session.Stroking() || !slices.Equal(w.session.Mesh.Positions, before) {
		t.Fatal("escape failed to cancel the stroke")
	}
	w.Close()
	if !view.Destroyed() || window.LayerMask() != maskBefore || w.Host.PrimaryCamera() != primary {
		t.Fatal("closing the preview leaked a render view or changed Stage")
	}
}

func TestTerrainKnotEditsStayInDraft(t *testing.T) {
	w := viewportWorkspace(t)
	w.Open()
	w.selectTool("spline")
	w.place(matrix.Vec3{-4, 1, 2}, matrix.Vec3Up())
	w.place(matrix.Vec3{4, 3, 2}, matrix.Vec3Up())
	original := w.op.Points
	want := slices.Clone(original)
	hit := terrainHit{point: matrix.Vec3{3, 2, 2}, normal: matrix.Vec3Up()}
	if !w.view.editKnot(hit, true, true, false) || w.op.Points[1] != hit.point || !slices.Equal(original, want) {
		t.Fatal("moving a point changed the captured path")
	}
	w.view.finishKnot(true)
	if !slices.Equal(w.op.Points, want) {
		t.Fatal("cancel did not restore the path")
	}
	w.view.editKnot(hit, true, false, true)
	if len(w.op.Points) != 1 || w.op.Points[0] != want[0] || !slices.Equal(original, want) || len(w.session.Layer(0).Operations) > 0 {
		t.Fatal("deleting a point must only change the draft")
	}
}

func TestTerrainSplitDragTargetsOneSection(t *testing.T) {
	w := viewportWorkspace(t)
	w.Open()
	w.op = defaultOperation("rectangle")
	w.op.Segments = 20
	w.apply()
	w.selectTool("split")
	mouse := &w.Host.Window.Mouse
	mouse.SetPosition(740, 360, 1280, 720)
	mouse.SetDown(hid.MouseButtonLeft)
	w.view.update(0)
	mouse.EndUpdate()
	mouse.MoveTo(780, 360, 1280, 720)
	w.view.update(0)
	mouse.SetUp(hid.MouseButtonLeft)
	w.view.update(0)
	layer := w.session.Layer(w.session.Active)
	if len(layer.Operations) < 2 || len(mesh_terrain.Sections(&w.session.Mesh)) != 2 {
		t.Fatalf("expected one split stroke with two sections, got %d stamps", len(layer.Operations))
	}
	w.Undo()
	if len(mesh_terrain.Sections(&w.session.Mesh)) != 1 {
		t.Fatal("undo failed to restore original section")
	}
}

func TestTerrainPreviewIsReadOnly(t *testing.T) {
	w := viewportWorkspace(t)
	w.mode.AcceptOnEscape = false
	w.Open()
	w.op = defaultOperation("rectangle")
	w.op.Segments = 10
	w.apply()
	w.tryTool(false)
	if w.preview == nil || slices.Equal(w.preview.Mesh.Positions, w.session.Mesh.Positions) || !slices.Equal(w.view.picker.points, w.preview.Mesh.Positions) {
		t.Fatal("picking must follow the preview")
	}
	mouse := &w.Host.Window.Mouse
	mouse.SetPosition(740, 360, 1280, 720)
	mouse.SetDown(hid.MouseButtonLeft)
	w.view.update(0)
	if w.session.Stroking() || w.preview.Stroking() {
		t.Fatal("preview consumed an editing stroke")
	}
	mouse.EndUpdate()
	w.Host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
	w.view.update(0)
	if w.preview != nil || !slices.Equal(w.view.picker.points, w.session.Mesh.Positions) {
		t.Fatal("Escape did not restore the active mesh")
	}
}
