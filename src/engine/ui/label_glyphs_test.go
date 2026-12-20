/******************************************************************************/
/* label_glyphs_test.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"os"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

// Tests that rebuilding a label's glyphs keeps the glyph drawings it can,
// destroys the ones it can't, and allocates nothing when the glyphs fit in
// the drawings the label has. The test host has no renderer, so the tests
// hand the rebuild their own glyphs, as the font cache would.

func newGlyphTestLabel(t *testing.T) *Label {
	t.Helper()
	host := engine.NewHost("label glyphs", nil, assets.NewMockDB(nil))
	host.Window = windowing.NewHeadless(800, 600)
	man := &Manager{Host: host}
	l := man.Add().ToLabel()
	l.Init("")
	return l
}

// testGlyph returns a glyph drawn with material and mesh, x pixels right.
func testGlyph(material *rendering.Material, mesh *rendering.Mesh, x float32) rendering.TextGlyph {
	g := rendering.TextGlyph{Material: material, Mesh: mesh, Model: matrix.Mat4Identity(), FgColor: matrix.ColorWhite()}
	g.Model.Translate(matrix.NewVec3(x, 0, 0))
	return g
}

// rebuild replaces l's glyphs with glyphs and returns the new drawings.
func rebuild(l *Label, glyphs ...rendering.TextGlyph) []rendering.Drawing {
	r := glyphRebuild{label: l}
	for _, g := range glyphs {
		r.add(g)
	}
	return r.finish()
}

func TestGlyphRebuildKeepsDrawingsWithTheSameMaterialAndMesh(t *testing.T) {
	l := newGlyphTestLabel(t)
	ld := l.LabelData()
	atlas, mesh := &rendering.Material{}, &rendering.Mesh{}
	added := rebuild(l, testGlyph(atlas, mesh, 0), testGlyph(atlas, mesh, 8), testGlyph(atlas, mesh, 16))
	if len(added) != 3 || len(ld.runeShaderData) != 3 {
		t.Fatalf("the first build added %d drawings for %d glyphs, want 3", len(added), len(ld.runeShaderData))
	}
	for i, d := range added {
		if d.ShaderData != ld.runeShaderData[i] || d.Transform != &l.entity.Transform || d.Layer != rendering.RenderLayerUI {
			t.Errorf("drawing %d doesn't draw its glyph with the label", i)
		}
	}
	before := append([]*rendering.TextShaderData(nil), ld.runeShaderData...)
	l.entity.Transform.ResetDirty()
	moved := []rendering.TextGlyph{testGlyph(atlas, mesh, 1), testGlyph(atlas, mesh, 9), testGlyph(atlas, mesh, 17)}
	if added := rebuild(l, moved...); len(added) != 0 {
		t.Errorf("a rebuild with matching glyphs added %d drawings, want 0", len(added))
	}
	for i, sd := range ld.runeShaderData {
		if sd != before[i] || sd.IsDestroyed() {
			t.Errorf("glyph %d didn't keep its drawing", i)
		}
		if sd.InitModel != moved[i].Model {
			t.Errorf("glyph %d kept its old placement", i)
		}
	}
	if !l.entity.Transform.IsDirty() {
		t.Error("the label's transform isn't dirty, so kept glyphs won't move")
	}
	allocs := testing.AllocsPerRun(100, func() { rebuild(l, moved...) })
	if allocs != 0 {
		t.Errorf("%v allocations rebuilding glyphs into kept drawings, want 0", allocs)
	}
}

func TestGlyphRebuildReplacesDrawingsFromTheFirstMismatch(t *testing.T) {
	l := newGlyphTestLabel(t)
	ld := l.LabelData()
	atlas, strike, mesh := &rendering.Material{}, &rendering.Material{}, &rendering.Mesh{}
	rebuild(l, testGlyph(atlas, mesh, 0), testGlyph(atlas, mesh, 8), testGlyph(atlas, mesh, 16))
	old := append([]*rendering.TextShaderData(nil), ld.runeShaderData...)
	added := rebuild(l, testGlyph(atlas, mesh, 0), testGlyph(strike, mesh, 8), testGlyph(atlas, mesh, 16))
	if ld.runeShaderData[0] != old[0] || old[0].IsDestroyed() {
		t.Error("the glyph before the mismatch didn't keep its drawing")
	}
	if !old[1].IsDestroyed() || !old[2].IsDestroyed() {
		t.Error("drawings from the mismatch on weren't destroyed")
	}
	if len(added) != 2 || added[0].Material != strike || added[1].Material != atlas || added[0].ShaderData != ld.runeShaderData[1] {
		t.Errorf("added %d drawings, want new ones for glyphs 1 and 2", len(added))
	}
}

func TestGlyphRebuildDestroysLeftoverAndDestroyedDrawings(t *testing.T) {
	l := newGlyphTestLabel(t)
	ld := l.LabelData()
	atlas, mesh := &rendering.Material{}, &rendering.Mesh{}
	rebuild(l, testGlyph(atlas, mesh, 0), testGlyph(atlas, mesh, 8), testGlyph(atlas, mesh, 16))
	old := append([]*rendering.TextShaderData(nil), ld.runeShaderData...)
	if added := rebuild(l, testGlyph(atlas, mesh, 0), testGlyph(atlas, mesh, 8)); len(added) != 0 || len(ld.runeDrawings) != 2 {
		t.Fatalf("shorter text has %d drawings and added %d, want 2 and 0", len(ld.runeDrawings), len(added))
	}
	if !old[2].IsDestroyed() || old[0].IsDestroyed() || old[1].IsDestroyed() {
		t.Error("only the drawing past the shorter text should be destroyed")
	}
	old[0].Destroy() // As if the renderer dropped it.
	if added := rebuild(l, testGlyph(atlas, mesh, 0), testGlyph(atlas, mesh, 8)); len(added) != 2 || ld.runeShaderData[0] == old[0] {
		t.Error("a destroyed drawing was kept")
	}
}

// TestLabelMeasureAllocationFree guards that measuring a label's text again
// at another width, as layout does when the space for it changes, allocates
// nothing.
func TestLabelMeasureAllocationFree(t *testing.T) {
	data, err := os.ReadFile("../../editor/editor_embedded_content/editor_content/fonts/OpenSans-Regular.bin")
	if err != nil {
		t.Fatal(err)
	}
	l := newGlyphTestLabel(t)
	*l.Base().Host().FontCache() = rendering.NewFontCache(nil, assets.NewMockDB(map[string][]byte{
		string(rendering.FontRegular) + ".bin": data,
	}))
	l.SetText("A setting with a name long enough to wrap onto more lines")
	l.SetFontFace(rendering.FontRegular)
	l.SetFontSize(14)
	wide, narrow := l.measure(200), l.measure(120)
	if narrow.Y() <= wide.Y() || wide.X() == 0 {
		t.Fatalf("measured %v at 200px and %v at 120px, want real text that wraps more when narrower", wide, narrow)
	}
	width := float32(200)
	allocs := testing.AllocsPerRun(100, func() {
		width = 320 - width // Alternates between 120 and 200.
		l.measure(width)
	})
	if allocs != 0 {
		t.Errorf("%v allocations measuring text at a new width, want 0", allocs)
	}
}
