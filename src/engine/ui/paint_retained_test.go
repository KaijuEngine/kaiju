package ui

import (
	"bytes"
	"cmp"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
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
	t      *testing.T
	tex    *rendering.Texture
	mat    *rendering.Material
	list   *Panel
	rows   []*Panel
	labels []*Label
}

func newPaintScene(t *testing.T) *paintScene {
	t.Helper()
	s := &paintScene{uiPerfScene: newUIPerfScene(t, 0, false), t: t}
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
	sd.InitModel.Translate(matrix.Vec3{(float32(i)*7 - 20 + offset) / 100, -5.0 / 20, 0})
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
	for _, rec := range n.records {
		rec.destroy()
	}
	for _, l := range n.layers {
		man.releaseLayer(l)
	}
	n.records, n.layers, n.roots = records, layers, roots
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

// samePlace reports whether a and b are the same placement but for order.
func samePlace(a, b rendering.UIPaintPlacement) bool {
	a.Order, b.Order = 0, 0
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
		case !bytes.Equal(got.data, want.data):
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
	row.SetPaintTranslation(matrix.Vec2{10 * t, 0})
	row.SetPaintScale(matrix.Vec2{1 + t/2, 1 + t/2})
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
		// Scrolls the first rows out of the list and back, culling their glyphs.
		{"scroll", func(s *paintScene, frame int) { s.list.SetScrollY(float32(frame&1) * 100) }},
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

// TestRetainedPaintScrollsGlyphsInPlace guards that glyphs scrolled out of
// their clip and back keep their slots and paint orders, so scrolling paints
// them in place instead of walking.
func TestRetainedPaintScrollsGlyphsInPlace(t *testing.T) {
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
	s.list.SetScrollY(100)
	s.frame()
	if n := painted(); n != 0 {
		t.Errorf("the first label paints %d glyphs scrolled out of the list, want 0", n)
	}
	s.requirePaintMatchesFullWalk("scrolled out")
	s.list.SetScrollY(0)
	s.frame()
	if n := painted(); n != visible {
		t.Errorf("the first label paints %d glyphs scrolled back, want %d", n, visible)
	}
	s.requirePaintMatchesFullWalk("scrolled back")
	if s.walks() != walks {
		t.Errorf("scrolling made %d full walks, want none", s.walks()-walks)
	}
}
