package ui

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"math"
	"runtime"
	"slices"
	"testing"
	"unsafe"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

// These tests run CSS paint headless. The scene stands in for the GPU side:
// panels get a background drawing and labels get glyph drawings by hand, as
// ensureBGExists and renderText would with a renderer, and the CSS paint
// materials are plain CPU materials. The paint itself is the real code.

const (
	paintSceneRows   = 20
	paintSceneGlyphs = 5
)

// paintScene is a CSS-painted list:
//
//	root (CSS paint)
//	└── content
//	    └── list (300 tall, scrolls vertically)
//	        └── rows × 20 (24 tall), each holding a label of 5 glyphs
type paintScene struct {
	*uiPerfScene
	t      testing.TB
	tex    *rendering.Texture
	mat    *rendering.Material
	list   *Panel
	rows   []*Panel
	labels []*Label
}

func newPaintScene(t *testing.T) *paintScene {
	t.Helper()
	s := newPaintRoot(t)
	s.list = s.addPanel(s.content, 400, 300, false)
	s.list.SetScrollDirection(PanelScrollDirectionVertical)
	s.giveBackground(s.list)
	for range paintSceneRows {
		s.addRow()
	}
	// Labels render their text once layout settles, which would drop the
	// stand-in glyphs, so they get them afterwards.
	s.settle()
	for _, l := range s.labels {
		s.setGlyphs(l, paintSceneGlyphs, 0)
	}
	s.settle()
	return s
}

// newPaintRoot returns a scene whose root is CSS-painted and whose content
// panel is still empty.
func newPaintRoot(tb testing.TB) *paintScene {
	tb.Helper()
	s := &paintScene{uiPerfScene: newUIPerfScene(tb, 0, false), t: tb}
	s.man.native.headless = true
	s.tex = &rendering.Texture{Key: "paint test"}
	s.tex.Width, s.tex.Height = 16, 16
	// Without a renderer the host has no caches; CPU-only ones will do.
	*s.host.MeshCache() = rendering.NewMeshCache(nil, s.host.AssetDatabase())
	*s.host.MaterialCache() = rendering.NewMaterialCache(nil, s.host.AssetDatabase())
	materials := s.host.MaterialCache()
	s.mat = materials.AddMaterial(&rendering.Material{Id: "paint test", Instances: map[rendering.MaterialInstanceKey]*rendering.Material{}})
	for _, key := range []string{assets.MaterialDefinitionCSSPanel, assets.MaterialDefinitionCSSText} {
		materials.AddMaterial(&rendering.Material{Id: key, Instances: map[rendering.MaterialInstanceKey]*rendering.Material{}})
	}
	s.man.native.white = s.tex
	root := s.root()
	root.EnableCSSPaint()
	s.giveBackground(root)
	return s
}

// giveBackground gives p the background drawing ensureBGExists would.
func (s *paintScene) giveBackground(p *Panel) {
	p.PanelData().drawing = rendering.Drawing{
		Material:   s.mat.CreateInstance([]*rendering.Texture{s.tex}),
		Mesh:       rendering.NewMeshQuad(s.host.MeshCache()),
		ShaderData: p.shaderData,
		Transform:  &p.entity.Transform,
	}
	p.SetColor(matrix.ColorRGBInt(40, 40, 40))
}

// addRow adds a row holding a label without glyphs.
func (s *paintScene) addRow() (*Panel, *Label) {
	row := s.addPanel(s.list, 380, 24, false)
	s.giveBackground(row)
	l := s.man.Add().ToLabel()
	l.Init("")
	l.layout.Scale(100, 20)
	row.AddChild(l.Base())
	s.rows = append(s.rows, row)
	s.labels = append(s.labels, l)
	return row, l
}

// setGlyphs replaces l's glyphs with count stand-ins, as renderText would.
// offset moves them, so the same count can carry new glyph data.
func (s *paintScene) setGlyphs(l *Label, count int, offset float32) {
	l.clearDrawings()
	ld := l.LabelData()
	ld.gridOrigin, ld.gridSnapped = l.pixelGridOrigin()
	mat := s.mat.CreateInstance([]*rendering.Texture{s.tex})
	for i := range count {
		sd := &rendering.TextShaderData{ShaderDataBase: rendering.NewShaderDataBase()}
		placeGlyph(sd, i, offset)
		ld.runeDrawings = append(ld.runeDrawings, rendering.Drawing{Material: mat, Mesh: rendering.NewMeshQuad(s.host.MeshCache()), ShaderData: sd, Transform: &l.entity.Transform})
		ld.runeShaderData = append(ld.runeShaderData, sd)
	}
	l.Base().paintChanged()
}

// rewriteGlyphs gives l the glyphs it had before its text rendered again,
// with new data written into the same shader data, as a glyph rebuild that
// keeps the material and mesh of each glyph does.
func (s *paintScene) rewriteGlyphs(l *Label, before []rendering.Drawing, offset float32) {
	ld := l.LabelData()
	ld.gridOrigin, ld.gridSnapped = l.pixelGridOrigin()
	for i, d := range before {
		sd := d.ShaderData.(*rendering.TextShaderData)
		sd.CancelDestroy()
		placeGlyph(sd, i, offset)
		sd.UVs = matrix.Vec4{0.5, 0, 0.5, 1}
		ld.runeDrawings = append(ld.runeDrawings, d)
		ld.runeShaderData = append(ld.runeShaderData, sd)
	}
}

// placeGlyph places stand-in glyph i of a 100x20 label, offset pixels right.
// InitModel is in the label's local space, which its world matrix scales to
// pixels.
func placeGlyph(sd *rendering.TextShaderData, i int, offset float32) {
	sd.InitModel = matrix.Mat4Identity()
	sd.InitModel.Scale(matrix.Vec3{6.0 / 100, 10.0 / 20, 1})
	sd.InitModel.Translate(matrix.Vec3{matrix.Float((float32(i)*7 - 20 + offset) / 100), -5.0 / 20, 0})
	sd.FgColor = matrix.ColorWhite()
}

// frame runs one host frame: the UI update, then paint, then the transform
// work groups.
func (s *paintScene) frame() { s.frameWith(nil) }

// frameWith is frame with between run after the UI update and before paint,
// where the host runs late UI updates such as event handlers.
func (s *paintScene) frameWith(between func()) {
	s.man.update(uiPerfFrameDelta)
	if between != nil {
		between()
	}
	s.man.paintFrame()
	s.host.WorkGroup().Execute(matrix.TransformWorkGroup, s.host.Threads())
	s.host.WorkGroup().Execute(matrix.TransformResetWorkGroup, s.host.Threads())
}

func (s *paintScene) settle() {
	for range uiPerfWarmupFrames {
		s.frame()
	}
	s.settleCursor()
	s.frame()
}

// walks returns how many full paint walks the manager made so far.
func (s *paintScene) walks() uint64 { return s.man.native.frame }

// primitiveKey names one primitive: an element's slot, or slot -1 for the
// composite of the layer an element paints into.
type primitiveKey struct {
	ui   *UI
	slot int
}

func (k primitiveKey) String() string { return fmt.Sprintf("%p slot %d", k.ui, k.slot) }

// paintedPrimitive is what the renderer would draw for one primitive.
type paintedPrimitive struct {
	data      []byte
	placement rendering.UIPaintPlacement
	// layer is the element whose isolation layer the primitive paints
	// into, nil for the window. A scratch walk makes its own layer views,
	// so views are compared by the element that owns them.
	layer   *UI
	texture *rendering.Texture
	mesh    *rendering.Mesh
	glyph   bool
	changed bool
}

func snapshotPrimitive(man *Manager, p *nativePrimitive) paintedPrimitive {
	out := paintedPrimitive{texture: p.texture, mesh: p.mesh, changed: p.instance.Base().DataChanged()}
	switch inst := p.instance.(type) {
	case *orderedPanel:
		out.data, out.placement = slices.Clone(panelBytes(&inst.ShaderData)), inst.placement
	case *orderedGlyph:
		out.data, out.placement, out.glyph = slices.Clone(glyphBytes(&inst.TextShaderData)), inst.placement, true
	}
	out.placement.ExtraAxes = slices.Clone(out.placement.ExtraAxes)
	for u, l := range man.native.layers {
		if l.view == out.placement.View {
			out.layer = u
		}
	}
	out.placement.View = nil
	return out
}

// snapshotPaint returns every primitive the renderer would draw. Hidden
// elements keep deactivated primitives, which draw nothing, so they are
// left out.
func snapshotPaint(man *Manager) map[primitiveKey]paintedPrimitive {
	out := map[primitiveKey]paintedPrimitive{}
	for u, rec := range man.native.records {
		for i, p := range rec.slots {
			if p != nil && p.instance.Base().IsInView() {
				out[primitiveKey{u, i}] = snapshotPrimitive(man, p)
			}
		}
	}
	for u, l := range man.native.layers {
		if l.composite != nil {
			out[primitiveKey{u, -1}] = snapshotPrimitive(man, l.composite)
		}
	}
	return out
}

// clearPaintChanges forgets the changes marked for the renderer, as the
// renderer does once it copied them.
func clearPaintChanges(man *Manager) {
	for _, rec := range man.native.records {
		for _, p := range rec.slots {
			if p != nil {
				p.instance.Base().ClearDataChanged()
			}
		}
	}
	for _, l := range man.native.layers {
		if l.composite != nil {
			l.composite.instance.Base().ClearDataChanged()
		}
	}
}

// changedPrimitives returns the primitives marked changed for the renderer.
func changedPrimitives(man *Manager) []primitiveKey {
	var out []primitiveKey
	for k, p := range snapshotPaint(man) {
		if p.changed {
			out = append(out, k)
		}
	}
	return out
}

// scratchFullWalk paints the scene with a full walk into new primitives and
// returns what it painted. The retained paint is left as it was.
func scratchFullWalk(man *Manager) map[primitiveKey]paintedPrimitive {
	n := &man.native
	records, layers, roots := n.records, n.layers, n.roots
	frame, width, height, foreign := n.frame, n.width, n.height, n.foreign
	structure := n.marks.structure.Load()
	n.records, n.layers, n.roots = nil, nil, nil
	man.fullWalk()
	painted := snapshotPaint(man)
	for u, rec := range n.records {
		rec.destroy(u)
	}
	for _, l := range n.layers {
		man.releaseLayer(l)
	}
	n.records, n.layers, n.roots = records, layers, roots
	for u, rec := range records {
		if u.IsValid() {
			*u.paintLink() = paintLink{record: rec}
		}
	}
	n.frame, n.width, n.height, n.foreign = frame, width, height, foreign
	n.marks.structure.Store(structure)
	return painted
}

// paintRanks returns where each primitive draws among those of its view,
// the window or a layer.
// The renderer sorts them by root Z, manager and order and uses order for
// nothing else, so two paints with the same ranks draw the same.
func paintRanks(painted map[primitiveKey]paintedPrimitive) map[primitiveKey]int {
	keys := slices.Collect(maps.Keys(painted))
	slices.SortFunc(keys, func(a, b primitiveKey) int {
		pa, pb := painted[a].placement, painted[b].placement
		return cmp.Or(cmp.Compare(pa.RootZ, pb.RootZ), cmp.Compare(pa.Manager, pb.Manager), cmp.Compare(pa.Order, pb.Order))
	})
	ranks := map[primitiveKey]int{}
	next := map[*UI]int{}
	for _, k := range keys {
		layer := painted[k].layer
		ranks[k] = next[layer]
		next[layer]++
	}
	return ranks
}

// paintPositionTolerance is how far, in pixels, the positions of a retained
// primitive may be from a full walk's: an element scrolled in place keeps
// the world position it was painted at, moved by the whole pixels of the
// scroll, while a full walk reads its transform again, which carries the
// float error of the transform's own update at the new place. It is the
// rasterizer's subpixel step, so such a difference draws nothing different.
const paintPositionTolerance = 1.0 / 256

// samePaintData reports whether a and b, the data of two panel or glyph
// primitives, are the same, but for float error in positions: the model's
// translation and the scissor (see paintPositionTolerance).
func samePaintData(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	// Both layouts start with the model, UVs and two always-FP32 colors,
	// then the scissor. Use CPU offsets before conversion to GPU data.
	const width = int(unsafe.Sizeof(matrix.Float(0)))
	const scissor = 20*width + 2*int(unsafe.Sizeof(matrix.Color{}))
	for _, pos := range [...]int{12 * width, 13 * width, scissor, scissor + width, scissor + 2*width, scissor + 3*width} {
		x, y := *(*matrix.Float)(unsafe.Pointer(&a[pos])), *(*matrix.Float)(unsafe.Pointer(&b[pos]))
		if x != y && !matrix.ApproxTo(x, y, paintPositionTolerance) {
			return false
		}
	}
	return bytes.Equal(a[:12*width], b[:12*width]) &&
		bytes.Equal(a[14*width:scissor], b[14*width:scissor]) &&
		bytes.Equal(a[scissor+4*width:], b[scissor+4*width:])
}

// samePlace reports whether a and b are the same placement but for order,
// and for float error in their bounds (see paintPositionTolerance).
func samePlace(a, b rendering.UIPaintPlacement) bool {
	for i := range a.Bounds {
		if matrix.Abs(a.Bounds[i]-b.Bounds[i]) > paintPositionTolerance {
			return false
		}
	}
	a.Order, b.Order = 0, 0
	a.Bounds = b.Bounds
	return placementEqual(&a, &b)
}

// requirePaintMatchesFullWalk fails when the retained paint differs from
// what a full walk into a scratch state paints: which primitives exist, a
// primitive's data (model, scissor, colors, UVs), texture, mesh, kind or
// placement, and its paint order. Hidden elements keep their paint orders,
// leaving gaps a full walk closes, so orders are compared by rank.
func (s *paintScene) requirePaintMatchesFullWalk(name string) {
	s.t.Helper()
	retained := snapshotPaint(s.man)
	full := scratchFullWalk(s.man)
	retainedRanks, fullRanks := paintRanks(retained), paintRanks(full)
	for k, want := range full {
		got, ok := retained[k]
		switch {
		case !ok:
			s.t.Errorf("%s: a full walk paints %v, retained paint does not", name, k)
		case !samePaintData(got.data, want.data):
			s.t.Errorf("%s: %v retained data differs from a full walk", name, k)
		case got.layer != want.layer || !samePlace(got.placement, want.placement):
			s.t.Errorf("%s: %v retained placement %+v, full walk %+v", name, k, got.placement, want.placement)
		case retainedRanks[k] != fullRanks[k]:
			s.t.Errorf("%s: %v draws at rank %d, a full walk draws it at %d", name, k, retainedRanks[k], fullRanks[k])
		case got.texture != want.texture || got.mesh != want.mesh || got.glyph != want.glyph:
			s.t.Errorf("%s: %v retained paint uses another texture, mesh or kind", name, k)
		}
	}
	for k := range retained {
		if _, ok := full[k]; !ok {
			s.t.Errorf("%s: retained paint still draws %v, a full walk does not", name, k)
		}
	}
}

// A host updater can hide or show a panel after the UI paint pass, before
// the renderer captures the frame. Count both native and ordered drawings.
func TestRetainedPaintVisibilityBeforeCapture(t *testing.T) {
	t.Run("native", func(t *testing.T) { testVisibilityBeforeCapture(t, nil) })
	t.Run("css", func(t *testing.T) { testVisibilityBeforeCapture(t, (*Panel).EnableCSSPaint) })
	t.Run("markup", func(t *testing.T) { testVisibilityBeforeCapture(t, (*Panel).EnableMarkupOrder) })
}

func testVisibilityBeforeCapture(t *testing.T, configure func(*Panel)) {
	s := newPaintRoot(t)
	root := s.man.Add().ToPanel()
	root.Init(nil, ElementTypePanel)
	if configure != nil {
		configure(root)
	}
	root.DontFitContent()
	root.layout.Scale(280, 110)
	label := s.man.Add().ToLabel()
	label.Init("")
	label.layout.Scale(100, 20)
	label.SetSelectable(true)
	root.AddChild(label.Base())
	s.settle()
	s.setGlyphs(label, 5, 0)
	s.frame()

	draws := label.LabelData().runeDrawings
	group := rendering.NewDrawInstanceGroup(draws[0].Mesh, draws[0].ShaderData.Size(), nil)
	group.MaterialInstance = draws[0].Material
	group.Layer = rendering.RenderLayerUI
	for _, d := range draws {
		group.AddInstance(d.ShaderData)
	}
	check := func(want int) {
		t.Helper()
		group.CaptureDataForView(rendering.LightsForRender{}, rendering.RenderViewFrame{})
		got := group.VisibleCount()
		if configure != nil && got != 0 {
			t.Errorf("CSS paint bypassed by %d native glyphs", got)
		}
		for k := range snapshotPaint(s.man) {
			if k.ui == label.Base() {
				got++
			}
		}
		if got != want {
			t.Errorf("visible glyphs: got %d, want %d", got, want)
		}
	}
	check(5)
	root.Base().Hide()
	check(0)
	root.Base().Show()
	check(5)
	s.man.native.records[label.Base()].slots[0].cull()
	root.Base().Hide()
	root.Base().Show()
	check(4) // The clipped glyph must stay clipped.

	// Native drawings return immediately. For CSS, reopen from a host
	// updater after the normal paint and check the frame it produces.
	reopen := func(show func()) {
		if configure == nil {
			show()
			return
		}
		id := s.host.Updater.AddUpdate(func(float64) { show() })
		s.host.Update(uiPerfFrameDelta)
		s.host.Updater.RemoveUpdate(&id)
	}
	root.Base().Hide()
	s.man.Suspend()
	check(0)
	reopen(func() {
		root.Base().Show()
		s.man.EnableUpdate()
	})
	check(5)
	s.man.paintFrame()
	check(5)
	s.man.Suspend()
	root.Base().Hide()
	check(0)
	reopen(func() {
		s.man.EnableUpdate()
		root.Base().Show()
	})
	check(5)
	if configure == nil {
		return
	}

	for _, suppress := range []func(){
		func() { root.SetCSSOpacity(0) },
		func() { root.SetPaintClipEmpty(true) },
	} {
		root.Base().SetDocumentHidden(true)
		s.man.Suspend()
		reopen(func() {
			suppress()
			root.Base().SetDocumentHidden(false)
			s.man.EnableUpdate()
		})
		check(0)
		root.SetCSSOpacity(1)
		root.SetPaintClipEmpty(false)
		s.man.paintFrame()
		check(5)
	}

	root.Base().SetDocumentHidden(true)
	s.man.Suspend()
	reopen(func() {
		root.Base().SetDocumentHidden(false)
		s.man.EnableUpdate()
		root.Base().SetDocumentHidden(true)
		s.man.Suspend()
	})
	check(0)
	if s.man.native.records != nil {
		t.Fatal("pending restore repainted a suspended manager")
	}
}

// Zero opacity suppresses native drawings even when the CSS tree has
// never painted a retained copy of them.
func TestRetainedPaintTransparentPreview(t *testing.T) {
	s := newPaintRoot(t)
	root := s.root()
	root.SetCSSOpacity(0)
	p := s.addPanel(root, 100, 20, false)
	s.giveBackground(p)
	s.settle()
	d := p.PanelData().drawing
	group := rendering.NewDrawInstanceGroup(d.Mesh, d.ShaderData.Size(), nil)
	group.MaterialInstance = d.Material
	group.Layer = rendering.RenderLayerUI
	group.AddInstance(d.ShaderData)
	visible := func() int {
		group.CaptureDataForView(rendering.LightsForRender{}, rendering.RenderViewFrame{})
		return group.VisibleCount()
	}
	if visible() != 0 || s.man.native.records[p.Base()] != nil {
		t.Fatal("transparent root should suppress the panel without painting it")
	}
	p.Base().Hide()
	root.RemoveChild(p.Base())
	s.man.Suspend()
	s.man.EnableUpdate()
	p.Base().Show()
	if visible() != 1 {
		t.Fatal("detached panel missing before the next paint")
	}
}

func TestRetainedPaintDetachedPreview(t *testing.T) {
	s := newPaintRoot(t)
	guest := &Manager{Host: s.host}
	p := guest.Add().ToPanel()
	p.Init(nil, ElementTypePanel)
	p.DontFitContent()
	p.layout.Scale(80, 30)
	s.giveBackground(p)
	s.content.AddChild(p.Base())
	s.settle()
	key := primitiveKey{p.Base(), 0}
	if _, ok := snapshotPaint(s.man)[key]; !ok {
		t.Fatal("preview was not painted")
	}
	p.Base().Hide()
	s.man.paintFrame() // The full walk retires the last foreign record.
	if s.man.native.records[p.Base()] != nil {
		t.Fatal("hidden preview still has a record")
	}
	s.host.LateUpdater.AddUpdate(func(float64) { p.Base().Show() })
	s.host.Update(uiPerfFrameDelta)
	if _, ok := snapshotPaint(s.man)[key]; !ok {
		t.Fatal("preview missing from the root manager before capture")
	}
	s.content.RemoveChild(p.Base())
	p.Base().Hide()
	if _, ok := snapshotPaint(s.man)[key]; ok {
		t.Fatal("hidden preview still paints in its former manager")
	}
}

// TestRetainedPaintMatchesFullWalk changes the scene in each way paint has
// to follow, then checks that the retained paint is what a full walk would
// paint. Changes to paint inputs only must not walk; structural changes
// must.
func TestRetainedPaintMatchesFullWalk(t *testing.T) {
	s := newPaintScene(t)
	var modal *Panel
	var added *Label
	var glyphs []rendering.Drawing
	cases := []struct {
		name   string
		walk   bool
		change func()
		// between runs after the UI update, before paint, where the host
		// runs event handlers. Here it also stands in for renderText.
		between func()
	}{
		{name: "idle"},
		{name: "hover color", change: func() { s.rows[2].SetColor(matrix.ColorRGBInt(80, 80, 90)) }},
		{name: "color set by an event handler", between: func() { s.rows[3].SetColor(matrix.ColorRGBInt(90, 70, 70)) }},
		{name: "class change", change: func() {
			row := s.rows[4]
			row.SetColor(matrix.ColorRGBInt(20, 60, 20))
			row.SetBorderColor(matrix.ColorRed(), matrix.ColorRed(), matrix.ColorRed(), matrix.ColorRed())
			row.SetBorderRadius(4, 4, 4, 4)
			row.layout.SetPadding(6, 2, 6, 2)
		}, between: func() { s.setGlyphs(s.labels[4], paintSceneGlyphs, 0) }}, // The label lays out again and renders its text.
		{name: "element move", change: func() { s.rows[5].layout.SetOffset(3, 0) }},
		{name: "container move", change: func() { s.list.layout.SetOffset(0, 2) }},
		{name: "scroll", change: func() { s.list.SetScrollY(37) }},
		{name: "scroll back", change: func() { s.list.SetScrollY(0) }},
		{name: "text change, same length", change: func() { s.labels[1].Base().SetDirty(DirtyTypeGenerated) },
			between: func() { s.setGlyphs(s.labels[1], paintSceneGlyphs, 2) }},
		{name: "glyphs rebuilt in place", change: func() {
			glyphs = slices.Clone(s.labels[1].LabelData().runeDrawings)
			s.labels[1].Base().SetDirty(DirtyTypeGenerated)
		}, between: func() { s.rewriteGlyphs(s.labels[1], glyphs, 4) }},
		{name: "text change, other length", walk: true, change: func() { s.labels[1].Base().SetDirty(DirtyTypeGenerated) },
			between: func() { s.setGlyphs(s.labels[1], paintSceneGlyphs+2, 0) }},
		{name: "add element", walk: true, change: func() { _, added = s.addRow() },
			between: func() { s.setGlyphs(added, paintSceneGlyphs, 0) }},
		{name: "remove element", walk: true, change: func() {
			row := s.rows[len(s.rows)-1]
			s.list.RemoveChild(row.Base())
			s.host.DestroyEntity(row.Base().Entity())
			s.rows, s.labels = s.rows[:len(s.rows)-1], s.labels[:len(s.labels)-1]
		}},
		{name: "hide element", change: func() { s.rows[6].Base().Hide() }},
		{name: "change while hidden", change: func() { s.rows[6].SetColor(matrix.ColorRGBInt(5, 5, 5)) }},
		{name: "show element", change: func() { s.rows[6].Base().Show() }},
		{name: "z-index", walk: true, change: func() {
			s.rows[7].layout.SetPositioning(PositioningRelative)
			s.rows[7].SetCSSZIndex(5)
		}},
		{name: "opacity layer", walk: true, change: func() { s.rows[8].SetCSSOpacity(0.5) }},
		{name: "inside an opacity layer", change: func() { s.rows[8].SetColor(matrix.ColorRGBInt(10, 20, 30)) }},
		// A CSS transform makes a stacking context, so starting one walks.
		{name: "transition start", walk: true, change: func() { s.transition(0.25) }},
		{name: "transition mid-flight", change: func() { s.transition(0.5) }},
		{name: "transition end", change: func() { s.transition(1) }},
		{name: "modal open", walk: true, change: func() {
			modal = s.man.Add().ToPanel()
			modal.Init(nil, ElementTypePanel)
			modal.DontFitContent()
			modal.layout.Scale(200, 100)
			modal.EnableCSSPaint()
			s.giveBackground(modal)
			s.man.SetModalLayer(modal.Base(), nil)
		}},
		{name: "modal color", change: func() { modal.SetColor(matrix.ColorRGBInt(1, 2, 3)) }},
		{name: "modal close", walk: true, change: func() {
			s.man.SetModalLayer(nil, nil)
			modal.Base().Hide()
		}},
	}
	for _, c := range cases {
		if c.change != nil {
			c.change()
		}
		walks := s.walks()
		s.frameWith(c.between)
		if walked := s.walks() != walks; walked != c.walk {
			t.Errorf("%s: full walk %v, want %v", c.name, walked, c.walk)
		}
		s.requirePaintMatchesFullWalk(c.name)
		// The scene settles, and settled frames paint nothing new.
		s.frame()
		clearPaintChanges(s.man)
		walks = s.walks()
		s.frame()
		if s.walks() != walks {
			t.Errorf("%s: a settled frame made a full walk", c.name)
		}
		if changed := changedPrimitives(s.man); len(changed) > 0 {
			t.Errorf("%s: a settled frame marked %v changed", c.name, changed)
		}
	}
}

// transition steps a CSS transition of row 9 to progress t: its paint
// translation, scale and color all animate, as CSS motion samples do.
func (s *paintScene) transition(t float32) {
	row := s.rows[9]
	row.SetPaintTranslation(matrix.NewVec2(10*t, 0))
	row.SetPaintScale(matrix.NewVec2(1+t/2, 1+t/2))
	row.SetColor(matrix.ColorMix(matrix.ColorRGBInt(40, 40, 40), matrix.ColorRGBInt(200, 40, 40), t))
}

// TestRetainedPaintMarksOnlyWhatChanged guards the renderer contract: only
// primitives whose data or placement changed are marked, so the renderer
// copies only those.
func TestRetainedPaintMarksOnlyWhatChanged(t *testing.T) {
	s := newPaintScene(t)
	clearPaintChanges(s.man)
	s.frame()
	if changed := changedPrimitives(s.man); len(changed) > 0 {
		t.Errorf("an idle frame marked %v changed", changed)
	}
	row := s.rows[2]
	row.SetColor(matrix.ColorRGBInt(80, 80, 90))
	s.frame()
	changed := changedPrimitives(s.man)
	if len(changed) != 1 || changed[0] != (primitiveKey{row.Base(), 0}) {
		t.Errorf("a hover color change marked %v changed, want only the row's background", changed)
	}
	clearPaintChanges(s.man)
	s.man.fullWalk()
	if changed := changedPrimitives(s.man); len(changed) > 0 {
		t.Errorf("a full walk of an unchanged scene marked %v changed", changed)
	}
}

// TestRetainedPaintFramesDoNotAllocate guards that idle frames and frames
// that move elements, paint included, make no heap allocations, and that
// idle frames repaint nothing.
func TestRetainedPaintFramesDoNotAllocate(t *testing.T) {
	cases := []struct {
		name   string
		change func(s *paintScene, frame int)
	}{
		{"idle", nil},
		{"container move", func(s *paintScene, frame int) { s.list.layout.SetOffset(0, float32(frame&1)) }},
		{"element move", func(s *paintScene, frame int) { s.rows[3].layout.SetOffset(float32(frame&1), 0) }},
		// Scrolls the first rows out of the list and back. The renderer moves
		// them, so neither paint nor the hit index sees the scroll.
		{"scroll", func(s *paintScene, frame int) { s.list.SetScrollY(float32(frame&1) * 100) }},
		// Each pointer move looks the cursor up in the list's content space.
		{"scroll under a moving pointer", func(s *paintScene, frame int) {
			s.list.SetScrollY(float32(frame&1) * 100)
			s.pointAt(s.rows[frame%paintSceneRows].Base(), 0, 0)
		}},
		// A fractional scroll repaints what it scrolls.
		{"fractional scroll", func(s *paintScene, frame int) { s.list.SetScrollY(float32(frame&1) * 10.5) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newPaintScene(t)
			frame := 0
			step := func() {
				frame++
				if c.change != nil {
					c.change(s, frame)
				}
				s.frame()
			}
			for range uiPerfWarmupFrames {
				step()
			}
			walks := s.walks()
			allocs := testing.AllocsPerRun(20, func() {
				runtime.GC()
				step()
			})
			if allocs != 0 {
				t.Errorf("%v allocations per frame after a GC, want 0", allocs)
			}
			if s.walks() != walks {
				t.Errorf("made %d full walks, want none", s.walks()-walks)
			}
			if c.change == nil && len(s.man.native.marks.dirty) > 0 {
				t.Errorf("%d elements are queued for a repaint after idle frames", len(s.man.native.marks.dirty))
			}
		})
	}
}

// addScroller adds a w by h panel to parent that scrolls vertically and
// holds rows of the scene's kind, with their labels' glyphs left to set.
func (s *paintScene) addScroller(parent *Panel, w, h float32, rows int) (*Panel, []*Label) {
	scroller := s.addPanel(parent, w, h, false)
	scroller.SetScrollDirection(PanelScrollDirectionVertical)
	s.giveBackground(scroller)
	var labels []*Label
	for range rows {
		row := s.addPanel(scroller, w-20, 24, false)
		s.giveBackground(row)
		l := s.man.Add().ToLabel()
		l.Init("")
		l.layout.Scale(100, 20)
		row.AddChild(l.Base())
		labels = append(labels, l)
	}
	return scroller, labels
}

// contentChanges returns the primitives of the elements below scroller that
// are marked changed for the renderer.
func contentChanges(man *Manager, scroller *Panel) []primitiveKey {
	var out []primitiveKey
	for _, k := range changedPrimitives(man) {
		if k.ui.entity.HasParent(&scroller.entity) {
			out = append(out, k)
		}
	}
	return out
}

// requireNodePlaced fails unless the renderer's table places scroller's
// content where its current scroll and clip say.
func (s *paintScene) requireNodePlaced(name string, scroller *Panel) {
	s.t.Helper()
	node := scroller.PanelData().scrollNode
	if node == nil {
		s.t.Fatalf("%s: the scroller is not a scroll node", name)
	}
	want := rendering.UINode{Offset: scroller.contentOffset(), Clip: scroller.nodeClip()}
	if got := s.host.Drawings.UINodes().Node(node.id); got != want {
		s.t.Errorf("%s: the renderer places the scroller's content at %+v, want %+v", name, got, want)
	}
}

// TestRetainedPaintScrollsInPlace guards the scroll node contract: a scroll
// by whole pixels moves the list's node in the renderer's table and changes
// no primitive of what it scrolls, not even glyphs scrolled out of the list
// and back, while the retained paint stays what a full walk paints.
func TestRetainedPaintScrollsInPlace(t *testing.T) {
	s := newPaintScene(t)
	label := s.labels[0].Base()
	painted := func() int {
		count := 0
		for _, p := range s.man.native.records[label].slots {
			if p != nil && !p.culled {
				count++
			}
		}
		return count
	}
	visible := painted()
	if visible == 0 {
		t.Fatal("the first label paints no glyphs")
	}
	walks := s.walks()
	// 100 scrolls the first rows out of the list; the list scrolls at most
	// 180 pixels, so 500 stops there.
	for _, y := range []float32{100, 0, 37, 500, 0} {
		name := fmt.Sprintf("scrolled to %v", y)
		clearPaintChanges(s.man)
		s.list.SetScrollY(y)
		s.frame()
		if changed := contentChanges(s.man, s.list); len(changed) > 0 {
			t.Errorf("%s: the scroll changed %v", name, changed)
		}
		if n := painted(); n != visible {
			t.Errorf("%s: the first label paints %d glyphs, want %d", name, n, visible)
		}
		s.requireNodePlaced(name, s.list)
		s.requirePaintMatchesFullWalk(name)
	}
	if s.walks() != walks {
		t.Errorf("scrolling made %d full walks, want none", s.walks()-walks)
	}
}

// TestRetainedPaintScrollsNestedNodes scrolls a scroller inside the list's
// content, and the list around it. The inner content's offset follows both,
// and neither scroll changes a primitive of either's content.
func TestRetainedPaintScrollsNestedNodes(t *testing.T) {
	s := newPaintScene(t)
	inner, labels := s.addScroller(s.list, 360, 100, 10)
	s.settle()
	for _, l := range labels {
		s.setGlyphs(l, paintSceneGlyphs, 0)
	}
	s.settle()
	if inner.PanelData().scrollNode == nil {
		t.Fatal("the inner scroller is not a scroll node")
	}
	walks := s.walks()
	steps := []struct {
		name     string
		scroller *Panel
		y        float32
	}{
		{"outer", s.list, 200},
		{"inner", inner, 60},
		{"outer back", s.list, 0},
		{"inner back", inner, 0},
	}
	for _, step := range steps {
		clearPaintChanges(s.man)
		step.scroller.SetScrollY(step.y)
		s.frame()
		if changed := contentChanges(s.man, s.list); len(changed) > 0 {
			t.Errorf("%s: the scroll changed %v", step.name, changed)
		}
		s.requireNodePlaced(step.name, s.list)
		s.requireNodePlaced(step.name, inner)
		s.requirePaintMatchesFullWalk(step.name)
	}
	if want := s.list.scrollOffset().Add(inner.scrollOffset()); inner.contentOffset() != want {
		t.Errorf("the inner content offset is %v, want the sum of both scrolls, %v", inner.contentOffset(), want)
	}
	if s.walks() != walks {
		t.Errorf("scrolling made %d full walks, want none", s.walks()-walks)
	}
}

func TestUnclippedPaintScissor(t *testing.T) {
	s := newUIPerfScene(t, 0, false)
	base := s.man.Add()
	base.ToPanel().Init(nil, ElementTypePanel)
	want := matrix.Vec4{-math.MaxFloat32, -math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}
	if clip := worldSpace().clip; clip != want {
		t.Error("paint bounds exceed the shader range")
	}
	if base.hasScissor() || base.selfScissor() != want {
		t.Error("new panel should be unclipped")
	}
	s.content.AddChild(base)
	clip := matrix.Vec4{-10, -20, 30, 40}
	base.setScissor(clip)
	if !base.hasScissor() || base.selfScissor() != clip {
		t.Fatal("explicit clip ignored")
	}
	s.content.RemoveChild(base)
	if base.hasScissor() || base.selfScissor() != want {
		t.Error("detaching a panel should remove its clip")
	}
}

// TestRetainedPaintScrollsInsideClippedBox scrolls the list inside a box
// that clips it, with a row inside it that clips its own label. The list's
// node clips to both the list and the box, and only the row's clip, which
// scrolls with the content, is in the label's primitives.
func TestRetainedPaintScrollsInsideClippedBox(t *testing.T) {
	s := newPaintScene(t)
	s.content.SetOverflow(OverflowHidden)
	s.content.DontFitContent()
	s.content.layout.Scale(300, 200)
	row := s.rows[1]
	row.SetOverflow(OverflowHidden)
	row.layout.Scale(40, 24)
	s.settle()
	s.setGlyphs(s.labels[1], paintSceneGlyphs, 0)
	s.settle()
	clip := s.list.nodeClip()
	box := s.content.Base().paintBoxModel()
	if clip[3] > box[13]+box[5]/2 || clip[2] > box[12]+box[0]/2 {
		t.Errorf("the list's node clip %v is not cut to the box around it", clip)
	}
	label := s.labels[1].Base()
	culled := 0
	for _, p := range s.man.native.records[label].slots {
		if p == nil || p.culled {
			culled++
		}
	}
	if culled == 0 {
		t.Fatal("the narrow row culls none of its label's glyphs")
	}
	walks := s.walks()
	for _, y := range []float32{30, 120, 0} {
		name := fmt.Sprintf("scrolled to %v", y)
		clearPaintChanges(s.man)
		s.list.SetScrollY(y)
		s.frame()
		if changed := contentChanges(s.man, s.list); len(changed) > 0 {
			t.Errorf("%s: the scroll changed %v", name, changed)
		}
		s.requireNodePlaced(name, s.list)
		s.requirePaintMatchesFullWalk(name)
	}
	if s.walks() != walks {
		t.Errorf("scrolling made %d full walks, want none", s.walks()-walks)
	}
}

// TestRetainedPaintScrollFallsBackToRepaint guards the scrolls that the
// renderer cannot apply: a scroll by a fraction of a pixel repaints the
// content, and still matches a full walk.
func TestRetainedPaintScrollFallsBackToRepaint(t *testing.T) {
	s := newPaintScene(t)
	clearPaintChanges(s.man)
	s.list.SetScrollY(10.5)
	s.frame()
	if changed := contentChanges(s.man, s.list); len(changed) == 0 {
		t.Error("a scroll by a fraction of a pixel repainted nothing")
	}
	s.requireNodePlaced("fractional scroll", s.list)
	s.requirePaintMatchesFullWalk("fractional scroll")
	s.list.SetScrollY(20.5)
	s.frame()
	s.requirePaintMatchesFullWalk("whole-pixel scroll from a fraction")
}

// TestScrollInPlaceLeavesContentAlone guards the UI side of a scroll that
// the renderer applies: the scrolled elements are not refreshed, updated or
// noted in the hit index, yet the cursor still hovers them where they now
// are.
func TestScrollInPlaceLeavesContentAlone(t *testing.T) {
	s := newPaintScene(t)
	row := s.rows[8]
	setTestBackground(row)
	// Right of the list, where no row is under the cursor to be updated.
	s.pointAt(s.list.Base(), 300, 0)
	s.frame() // Builds the hit index.
	s.settleCursor()
	s.frame()
	s.resetUpdated()
	noted := len(s.man.hits.pending) + len(s.man.hits.moved)
	s.list.SetScrollY(120)
	s.frame()
	for i, r := range s.rows {
		if wasUpdated(r.Base()) || wasUpdated(s.labels[i].Base()) {
			t.Fatalf("scrolled row %d was updated", i)
		}
	}
	// The list and its scroll bars are noted; what it scrolls is not.
	if n := len(s.man.hits.pending) + len(s.man.hits.moved) - noted; n > 3 {
		t.Errorf("the scroll noted %d elements in the hit index, want at most the list and its scroll bars", n)
	}
	s.pointAt(row.Base(), 0, 0)
	s.frame()
	s.man.Group.lateUpdate()
	if !row.Base().flags.hovering() {
		t.Error("the row scrolled under the cursor is not hovered")
	}
	// Every row containing a point over the list is found where it now is.
	list := s.list.Base().paintBoxModel()
	for x := list[12] - list[0]/2; x <= list[12]+list[0]/2; x += 17 {
		for y := list[13] - list[5]/2; y <= list[13]+list[5]/2; y += 5 {
			p := matrix.Vec2{x, y}
			found := s.man.hits.appendAt(p, nil)
			for _, elm := range found {
				elm.flags &^= uiBitsTargeted | uiBitsUnderCursor
			}
			for _, r := range s.rows {
				if containsForHover(r.Base(), p) && !slices.Contains(found, r.Base()) {
					t.Fatalf("the hit index missed a scrolled row containing %v", p)
				}
			}
		}
	}
}

// TestRemovedScrollNodeLeavesNoHitSpace removes a scroll node that the hit
// index has a content space for, and reuses its pooled UI and its rows' as
// labels. Pointer moves then look the cursor up in every space, which must
// not read a reused UI as the node it was.
func TestRemovedScrollNodeLeavesNoHitSpace(t *testing.T) {
	s := newPaintScene(t)
	s.pointAt(s.rows[0].Base(), 0, 0)
	s.frame()
	s.settleCursor()
	if _, ok := s.man.hits.spaceOf[s.list]; !ok {
		t.Fatal("the list has no hit space to remove")
	}
	// The host cleans destroyed entities up at the start of the next frame,
	// which removes their UI from the manager.
	var doomed []*engine.Entity
	var collect func(e *engine.Entity)
	collect = func(e *engine.Entity) {
		doomed = append(doomed, e)
		for _, c := range e.Children {
			collect(c)
		}
	}
	collect(s.list.Base().Entity())
	s.content.RemoveChild(s.list.Base())
	s.host.DestroyEntity(s.list.Base().Entity())
	for _, e := range doomed {
		e.ForceCleanup()
	}
	s.frame()
	for range 2*len(s.rows) + 2 {
		l := s.man.Add().ToLabel()
		l.Init("reused")
		s.content.AddChild(l.Base())
	}
	s.pointAt(s.content.Base(), 3, 3)
	s.frame()
	s.settleCursor()
	if _, ok := s.man.hits.spaceOf[s.list]; ok {
		t.Error("the removed list still has a hit space")
	}
}

// TestScrollInPlaceUnderAStillCursorUpdatesHover scrolls a row away from a
// cursor that does not move and another under it: the hover follows the
// scroll, though the renderer applied it.
func TestScrollInPlaceUnderAStillCursorUpdatesHover(t *testing.T) {
	s := newPaintScene(t)
	first, later := s.rows[0], s.rows[5]
	setTestBackground(first)
	setTestBackground(later)
	s.pointAt(first.Base(), 0, 0)
	s.frame()
	s.man.Group.lateUpdate()
	s.settleCursor()
	if !first.Base().flags.hovering() {
		t.Fatal("the row under the cursor is not hovered")
	}
	rowStep := later.Base().entity.Transform.WorldPosition().Y() - first.Base().entity.Transform.WorldPosition().Y()
	s.list.SetScrollY(float32(matrix.Abs(rowStep)))
	s.frame()
	s.man.Group.lateUpdate()
	if first.Base().flags.hovering() || !later.Base().flags.hovering() {
		t.Errorf("after the scroll the first row hovers %v and the row scrolled under the cursor %v, want false and true",
			first.Base().flags.hovering(), later.Base().flags.hovering())
	}
	if !s.list.scrollsInPlace(matrix.Vec2{0, 1}) {
		t.Error("the list does not scroll in place")
	}
}

// requireLayoutMatchesFull lays the whole tree out again from its root and
// fails if any element moves or resizes: the passes that ran must have left
// every transform where a full layout puts it. Scissors are not compared,
// since the content of a scroll the renderer applies keeps the ones it had
// (see scroll_nodes.go).
func (s *paintScene) requireLayoutMatchesFull(name string) {
	s.t.Helper()
	root := s.root().Base()
	tree := appendUITree([]*UI{root}, root.Entity())
	before := make([]layoutBox, len(tree))
	for i, elm := range tree {
		before[i] = layoutBoxOf(elm)
	}
	root.SetDirty(DirtyTypeGenerated)
	s.frame()
	for i, elm := range tree {
		after := layoutBoxOf(elm)
		if !matrix.Vec3Approx(before[i].pos, after.pos) || !matrix.Vec2Approx(before[i].size, after.size) {
			s.t.Errorf("%s: element %d was at %v size %v, a full layout puts it at %v size %v",
				name, i, before[i].pos, before[i].size, after.pos, after.size)
		}
	}
}

// TestScrollInPlaceDoesNotWalkContent guards that a scroll the renderer
// applies does not look below the scroller's children. A row is given a
// paint-only change without queuing it, which any pass over the content
// would find and apply; the scroll leaves it alone.
func TestScrollInPlaceDoesNotWalkContent(t *testing.T) {
	s := newPaintScene(t)
	label := s.labels[6].Base()
	s.list.SetScrollY(40)
	if !s.list.scrollsAlone() {
		t.Fatal("the list's scroll is not applied by moving its children alone")
	}
	label.dirtyType = uint8(DirtyTypeColorChange)
	s.frame()
	if label.dirty() != DirtyTypeColorChange {
		t.Error("the scroll walked the content and applied a change it was not given")
	}
	label.SetDirty(DirtyTypeColorChange)
	s.frame()
	if label.dirty() != DirtyTypeNone {
		t.Error("the change queued after the scroll was not applied")
	}
	s.requirePaintMatchesFullWalk("after the scroll")
}

// TestScrollInPlaceDefersContentTransforms guards that a scroll the
// renderer applies marks only the transforms that it moves, the
// scroller's children, and that every transform below them still gives
// readers its new world position, through a nested scroller too. Once the
// list is no longer a scroll node, its transform stops deferring.
func TestScrollInPlaceDefersContentTransforms(t *testing.T) {
	s := newPaintScene(t)
	inner, labels := s.addScroller(s.list, 360, 100, 10)
	s.settle()
	for _, l := range labels {
		s.setGlyphs(l, paintSceneGlyphs, 0)
	}
	s.settle()
	row, label, nested := s.rows[5].Base(), s.labels[5].Base(), labels[3].Base()
	where := func() (matrix.Vec3, matrix.Vec3, matrix.Vec3) {
		return row.entity.Transform.WorldPosition(), label.entity.Transform.WorldPosition(), nested.entity.Transform.WorldPosition()
	}
	steps := []struct {
		name     string
		scroller *Panel
		y        float32
		marked   *UI
		deferred []*UI
	}{
		{"list", s.list, 40, row, []*UI{label, nested}},
		{"nested", inner, 30, nested.parentUI(), []*UI{nested, label}},
	}
	for _, step := range steps {
		rowBefore, labelBefore, nestedBefore := where()
		step.scroller.SetScrollY(step.y)
		if !step.scroller.scrollsAlone() {
			t.Fatalf("%s: the scroll is not applied by moving the scroller's children alone", step.name)
		}
		s.man.update(uiPerfFrameDelta)
		if !step.marked.entity.Transform.IsDirty() {
			t.Errorf("%s: the moved child of the scroller is not marked", step.name)
		}
		for _, u := range step.deferred {
			if u.entity.Transform.IsDirty() {
				t.Errorf("%s: a transform below the scroller's children was marked", step.name)
			}
		}
		rowAfter, labelAfter, nestedAfter := where()
		switch step.name {
		case "list":
			delta := rowAfter.Subtract(rowBefore)
			if !matrix.Approx(delta.Y(), 40) || !matrix.Vec3Approx(labelAfter.Subtract(labelBefore), delta) ||
				!matrix.Vec3Approx(nestedAfter.Subtract(nestedBefore), delta) {
				t.Errorf("list: the row moved by %v, its label by %v and the nested label by %v, want all by the same 40 up",
					delta, labelAfter.Subtract(labelBefore), nestedAfter.Subtract(nestedBefore))
			}
		case "nested":
			delta := nestedAfter.Subtract(nestedBefore)
			if !matrix.Approx(delta.Y(), 30) || rowAfter != rowBefore || labelAfter != labelBefore {
				t.Errorf("nested: the nested label moved by %v, want 30 up, and the list's rows not at all", delta)
			}
		}
		s.man.paintFrame()
		s.host.WorkGroup().Execute(matrix.TransformWorkGroup, s.host.Threads())
		s.host.WorkGroup().Execute(matrix.TransformResetWorkGroup, s.host.Threads())
		s.requireNodePlaced(step.name, s.list)
		s.requireNodePlaced(step.name, inner)
		s.requirePaintMatchesFullWalk(step.name)
		s.requireLayoutMatchesFull(step.name)
	}
	last := s.rows[len(s.rows)-1]
	s.list.ScrollToChild(last.Base())
	s.frame()
	listBox, rowBox := s.list.Base().paintBoxModel(), last.Base().paintBoxModel()
	if rowBox[13]-rowBox[5]/2 < listBox[13]-listBox[5]/2-0.5 {
		t.Errorf("ScrollToChild left the last row's bottom at %v, below the list's at %v",
			rowBox[13]-rowBox[5]/2, listBox[13]-listBox[5]/2)
	}
	s.requireLayoutMatchesFull("scroll to child")
	s.list.SetScrollDirection(PanelScrollDirectionNone)
	s.settle()
	if s.list.PanelData().scrollNode != nil {
		t.Fatal("the list is still a scroll node")
	}
	row.entity.Transform.SetPosition(row.entity.Transform.Position().Add(matrix.Vec3{1, 0, 0}))
	if !label.entity.Transform.IsDirty() {
		t.Error("the list's transform still defers its children's moves once it is no longer a scroll node")
	}
}

// TestFrameAfterAScrollInPlaceIsIdle guards that a scroll the renderer
// applies leaves nothing for the frames after it: they update no element,
// change no primitive and walk no paint.
func TestFrameAfterAScrollInPlaceIsIdle(t *testing.T) {
	s := newPaintScene(t)
	s.list.SetScrollY(40)
	s.frame()
	s.resetUpdated()
	clearPaintChanges(s.man)
	walks := s.walks()
	for range 3 {
		s.frame()
	}
	s.man.pools.Each(func(elm *UI) {
		if wasUpdated(elm) {
			t.Errorf("an element was updated after the scroll: %p", elm)
		}
	})
	if changed := changedPrimitives(s.man); len(changed) != 0 {
		t.Errorf("%d primitives changed after the scroll", len(changed))
	}
	if s.walks() != walks {
		t.Error("a frame after the scroll walked the paint")
	}
}

// TestWheelAndClickOverAScrollNode wheels the list under a still cursor,
// which scrolls it in place, and clicks: the row now under the cursor is
// hovered and gets the click, and no other row does.
func TestWheelAndClickOverAScrollNode(t *testing.T) {
	s := newPaintScene(t)
	clicks := make([]int, len(s.rows))
	for i, r := range s.rows {
		r.Base().AddEvent(EventTypeClick, func() { clicks[i]++ })
	}
	w := s.host.Window
	step := func(input func()) {
		w.Mouse.EndUpdate()
		if input != nil {
			input()
		}
		w.Cursor.Poll()
		s.man.update(uiPerfFrameDelta)
		s.man.Group.lateUpdate()
		s.man.paintFrame()
		s.host.WorkGroup().Execute(matrix.TransformWorkGroup, s.host.Threads())
		s.host.WorkGroup().Execute(matrix.TransformResetWorkGroup, s.host.Threads())
	}
	// Off the row's center, so no scroll by whole rows puts the cursor on
	// the edge between two.
	pos := s.rows[3].entity.Transform.WorldPosition()
	cursor := matrix.Vec2{pos.X(), pos.Y() + 5}
	step(func() {
		w.Mouse.SetPosition(float32(cursor.X()+uiPerfWindowWidth/2), float32(uiPerfWindowHeight/2-cursor.Y()),
			uiPerfWindowWidth, uiPerfWindowHeight)
	})
	step(nil)
	for range 3 {
		step(func() { w.Mouse.SetScroll(0, -1) })
	}
	step(nil)
	if s.list.ScrollY() == 0 {
		t.Fatal("the wheel did not scroll the list")
	}
	var under *UI
	for _, r := range s.rows {
		if containsForHover(r.Base(), cursor) {
			under = r.Base()
		}
	}
	if under == nil || under == s.rows[3].Base() {
		t.Fatal("the wheel did not bring another row under the cursor")
	}
	if !under.flags.hovering() || s.rows[3].Base().flags.hovering() {
		t.Error("the row under the cursor after the wheel is not the hovered one")
	}
	step(func() { w.Mouse.SetDown(hid.MouseButtonLeft) })
	step(func() { w.Mouse.SetUp(hid.MouseButtonLeft) })
	for i, r := range s.rows {
		want := 0
		if r.Base() == under {
			want = 1
		}
		if clicks[i] != want {
			t.Errorf("row %d got %d clicks, want %d", i, clicks[i], want)
		}
	}
	s.requireNodePlaced("after the wheel", s.list)
	s.requirePaintMatchesFullWalk("after the wheel")
}

// TestScrollLeavesOtherChangesToTheirStarts scrolls the list in the same
// frames as changes below it, which the scroll leaves to their own layout
// starts: a row's color, a row's move, and the scroll of a scroller inside
// the list. The rows that did not change are not updated, and the result is
// what a full paint walk and a full layout give.
func TestScrollLeavesOtherChangesToTheirStarts(t *testing.T) {
	s := newPaintScene(t)
	inner, labels := s.addScroller(s.list, 360, 100, 10)
	s.settle()
	for _, l := range labels {
		s.setGlyphs(l, paintSceneGlyphs, 0)
	}
	s.settle()
	steps := []struct {
		name   string
		y      float32
		change func()
	}{
		{"color", 40, func() { s.rows[2].SetColor(matrix.ColorRGBInt(90, 20, 20)) }},
		{"move", 80, func() { s.rows[3].layout.SetOffset(2, 0) }},
		{"nested scroll", 120, func() { inner.SetScrollY(30) }},
		{"all at once", 0, func() {
			s.rows[2].SetColor(matrix.ColorRGBInt(20, 90, 20))
			s.rows[3].layout.SetOffset(0, 0)
			inner.SetScrollY(0)
		}},
	}
	for _, step := range steps {
		s.resetUpdated()
		s.list.SetScrollY(step.y)
		step.change()
		s.frame()
		for i := 10; i < paintSceneRows; i++ {
			if wasUpdated(s.rows[i].Base()) || wasUpdated(s.labels[i].Base()) {
				t.Errorf("%s: unchanged row %d was updated", step.name, i)
			}
		}
		s.requireNodePlaced(step.name, s.list)
		s.requireNodePlaced(step.name, inner)
		s.requirePaintMatchesFullWalk(step.name)
		s.requireLayoutMatchesFull(step.name)
	}
}

// TestScrollWalksContentPlacedFromOutside guards the scrolls that must lay
// out part of what they scroll. An element placed from outside the list's
// content, below one of the list's children, marks the list, so its scroll
// walks the content and lays that element out. An absolute element placed
// from a box inside the content, or a child of the list, which the scroll
// places itself, does not. Once nothing below the list is placed from
// outside, laying the list out clears the mark.
func TestScrollWalksContentPlacedFromOutside(t *testing.T) {
	cases := []struct {
		name   string
		marks  bool
		anchor func(s *paintScene) *Panel
	}{
		{"absolute from a box inside the content", false, func(s *paintScene) *Panel {
			box := s.addPanel(s.rows[5], 40, 20, false)
			box.EnableCSSPaint()
			box.layout.SetPositioning(PositioningRelative)
			return s.addPanel(box, 10, 10, false)
		}},
		{"fixed child of the list", false, func(s *paintScene) *Panel {
			s.addPanel(s.list, 20, 10, false).layout.SetPositioning(PositioningFixed)
			return nil
		}},
		{"fixed", true, func(s *paintScene) *Panel {
			fixed := s.addPanel(s.rows[6], 20, 10, false)
			fixed.layout.SetPositioning(PositioningFixed)
			return fixed
		}},
		{"absolute from the list", true, func(s *paintScene) *Panel {
			s.list.layout.SetPositioning(PositioningRelative)
			return s.addPanel(s.rows[6], 20, 10, false)
		}},
		{"absolute from above the list", true, func(s *paintScene) *Panel {
			return s.addPanel(s.rows[6], 20, 10, false)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newPaintScene(t)
			walks := func() bool { return s.list.PanelData().flags.scrollWalks() }
			anchored := c.anchor(s)
			if anchored != nil {
				anchored.EnableCSSPaint()
				if anchored.layout.Positioning() == PositioningStatic {
					anchored.layout.SetPositioning(PositioningAbsolute)
				}
			}
			s.settle()
			if walks() != c.marks {
				t.Fatalf("the list is marked %v, want %v", walks(), c.marks)
			}
			s.list.SetScrollY(50)
			if s.list.scrollsAlone() == c.marks {
				t.Errorf("the list scrolls by moving its children alone: %v, want %v", !c.marks, !c.marks)
			}
			s.frame()
			s.requirePaintMatchesFullWalk("scroll")
			s.requireLayoutMatchesFull("scroll")
			if !c.marks {
				return
			}
			anchored.layout.SetPositioning(PositioningStatic)
			s.frame()
			s.list.Base().SetDirty(DirtyTypeLayout)
			s.frame()
			if walks() {
				t.Error("the list is still marked once nothing below it is placed from outside")
			}
			s.list.SetScrollY(0)
			if !s.list.scrollsAlone() {
				t.Error("the list's scroll does not move its children alone once the mark is cleared")
			}
			s.frame()
			s.requirePaintMatchesFullWalk("scroll once the mark is cleared")
			s.requireLayoutMatchesFull("scroll once the mark is cleared")
		})
	}
}

// TestScrollWalksContentOfAnotherManager guards rooted previews: an element
// of another manager inside the list's content marks the list, so a scroll
// of the list tells that manager to check hover again.
func TestScrollWalksContentOfAnotherManager(t *testing.T) {
	s := newPaintScene(t)
	other := &Manager{Host: s.host}
	guest := other.Add().ToPanel()
	guest.Init(nil, ElementTypePanel)
	guest.DontFitContent()
	guest.layout.Scale(20, 10)
	s.rows[4].AddChild(guest.Base())
	s.settle()
	if !s.list.PanelData().flags.scrollWalks() {
		t.Fatal("an element of another manager inside the content does not mark the list")
	}
	other.layoutChanged.Store(false)
	s.list.SetScrollY(60)
	s.frame()
	if !other.layoutChanged.Load() {
		t.Error("the scroll did not tell the other manager to check hover again")
	}
}

// newScrollScene builds a scene shaped like a long settings page: the
// list scrolls one content panel, which holds rows rows of three cells.
//
//	root (CSS paint)
//	└── content
//	    └── list (300 tall, scrolls vertically)
//	        └── page (as tall as its rows)
//	            └── rows × N (24 tall)
//	                └── cells × 3
//
// A scene with N rows has N*4+4 elements.
func newScrollScene(tb testing.TB, rows int) *paintScene {
	tb.Helper()
	s := newPaintRoot(tb)
	s.list = s.addPanel(s.content, 400, 300, false)
	s.list.SetScrollDirection(PanelScrollDirectionVertical)
	s.giveBackground(s.list)
	page := s.addPanel(s.list, 380, float32(rows)*24, false)
	for range rows {
		row := s.addPanel(page, 380, 24, false)
		s.giveBackground(row)
		for range 3 {
			s.addPanel(row, 100, 20, false)
		}
		s.rows = append(s.rows, row)
	}
	s.settle()
	return s
}

// BenchmarkUIVisibility measures closing and reopening a retained list,
// including the paint pass after each change.
func BenchmarkUIVisibility(b *testing.B) {
	s := newScrollScene(b, 250)
	b.ReportAllocs()
	for b.Loop() {
		s.list.Base().Hide()
		s.man.paintFrame()
		s.list.Base().Show()
		s.man.paintFrame()
	}
}

// BenchmarkUIScrollInPlace measures a frame, paint included, in which a
// long list scrolls by whole pixels, the scroll the renderer applies. The
// scroll moves the list's one child, so the cost does not grow with what
// the list holds.
func BenchmarkUIScrollInPlace(b *testing.B) {
	for _, rows := range uiPerfBenchmarkRows {
		b.Run(fmt.Sprintf("%d_elements", rows*4+4), func(b *testing.B) {
			s := newScrollScene(b, rows)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				s.list.SetScrollY(float32(i&1) * 40)
				s.frame()
			}
		})
	}
}
