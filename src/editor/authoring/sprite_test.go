package authoring

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/stages"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
)

func spriteFixture(t *testing.T) (*Document, *SpriteEditor) {
	t.Helper()
	root := fixture(t)
	img := image.NewNRGBA(image.Rect(0, 0, 12, 6))
	for _, p := range []image.Point{{3, 2}, {4, 2}, {3, 3}, {8, 1}, {8, 2}} {
		img.Set(p.X, p.Y, color.White)
	}
	img.Set(5, 3, color.NRGBA{A: 32})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	write(t, root, "Content/Test.png", b.String())
	d := open(t, root, "")
	if err := d.Cache.Build(d.Files); err != nil {
		t.Fatal(err)
	}
	e, err := NewSprite(d.Files, d.Cache, "Test.png", "Content/Sprites/Face.sprite")
	if err != nil {
		t.Fatal(err)
	}
	return d, e
}

func TestSpriteGridPreviewAndReimport(t *testing.T) {
	_, e := spriteFixture(t)
	initial := e.Document()
	if len(initial.Regions) != 1 || initial.Regions[0].Source != (matrix.Vec4i{0, 0, 12, 6}) {
		t.Fatal(initial)
	}
	opts := SliceOptions{Mode: "grid", Cell: matrix.Vec2i{4, 4}, Margin: matrix.Vec2i{1, 1}, Offset: matrix.Vec2i{1, 0}, Spacing: matrix.Vec2i{1, 0}, Trim: true, Threshold: 32}
	p, err := e.Preview(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Regions) != 2 || !slices.Equal(p.Removed, []string{initial.Regions[0].ID}) || !equalSprite(e.Document(), initial) {
		t.Fatalf("incorrect dry run: %+v", p)
	}
	a, b := p.Regions[0], p.Regions[1]
	if a.Source != (matrix.Vec4i{3, 2, 2, 2}) || a.Trim != (matrix.Vec2i{1, 1}) || a.Size != opts.Cell || b.Source != (matrix.Vec4i{8, 1, 1, 2}) || b.Trim != (matrix.Vec2i{1, 0}) {
		t.Fatal(a, b)
	}
	if err := e.Apply(p); err != nil {
		t.Fatal(err)
	}
	doc := e.Document()
	doc.Regions[0].Name = "Hero"
	doc.Regions[0].Pivot = matrix.Vec2{.25, 4}
	doc.PixelsPerUnit = 20
	if err := e.Edit(doc); err != nil {
		t.Fatal(err)
	}
	opts.Trim = false
	replacement, err := e.Preview(opts)
	if err != nil {
		t.Fatal(err)
	}
	if r := replacement.Regions[0]; r.ID != a.ID || r.Name != "Hero" || r.Pivot != doc.Regions[0].Pivot || r.Source != (matrix.Vec4i{2, 1, 4, 4}) {
		t.Fatal(r)
	}
	if err := e.Rename("Idle", 8); err != nil {
		t.Fatal(err)
	}
	if e.Apply(replacement) == nil || e.Document().Regions[1].Name != "Idle9" {
		t.Fatal("accepted stale preview")
	}
	if !e.Undo() || e.Apply(replacement) != nil || e.Redo() {
		t.Fatal("failed undo and branch")
	}
	dup, err := e.Duplicate(a.ID)
	if err != nil || dup == a.ID || len(e.Document().Regions) != 3 {
		t.Fatal(dup, err)
	}
	conflict, err := e.Preview(opts)
	if err != nil || len(conflict.Conflicts) != 1 || e.Apply(conflict) == nil {
		t.Fatal(conflict, err)
	}
	if !e.Undo() || !e.Redo() || !e.Undo() {
		t.Fatal("undo/redo failed")
	}
	before := e.Revision()
	doc = e.Document()
	doc.Regions[0].ID = doc.Regions[1].ID
	if e.Edit(doc) == nil || e.Revision() != before {
		t.Fatal("invalid edit leaked into state")
	}
}

func TestSpriteAlphaAndRectangles(t *testing.T) {
	_, e := spriteFixture(t)
	preview, err := e.Preview(SliceOptions{Mode: "alpha", Threshold: 32})
	if err != nil || len(preview.Regions) != 2 {
		t.Fatal(preview, err)
	}
	if preview.Regions[0].Source != (matrix.Vec4i{8, 1, 1, 2}) || preview.Regions[1].Source != (matrix.Vec4i{3, 2, 2, 2}) {
		t.Fatal(preview)
	}
	preview, err = e.Preview(SliceOptions{Mode: "alpha"})
	if err != nil || len(preview.Regions) != 3 {
		t.Fatal("diagonal pixels should be separate", preview, err)
	}
	p, err := e.Preview(SliceOptions{Mode: "rect", Rect: matrix.Vec4i{2, 1, 4, 4}, Trim: true})
	if err != nil || len(p.Regions) != 2 || p.Regions[1].Source != (matrix.Vec4i{3, 2, 3, 2}) || len(p.Removed) != 0 {
		t.Fatal(p, err)
	}
	p, err = e.Preview(SliceOptions{Mode: "single", Trim: true})
	if err != nil || p.Regions[0].Source != (matrix.Vec4i{3, 1, 6, 3}) || p.Regions[0].ID != e.Document().Regions[0].ID {
		t.Fatal(p, err)
	}
	for _, o := range []SliceOptions{
		{Mode: "bad"}, {Mode: "grid"}, {Mode: "alpha", Threshold: 255},
		{Mode: "grid", Cell: matrix.Vec2i{4, 4}, Margin: matrix.Vec2i{-1, 0}},
		{Mode: "rect", Rect: matrix.Vec4i{1, 1, 1<<31 - 1, 1}},
		{Mode: "rect", Rect: matrix.Vec4i{0, 0, 1, 1}, Trim: true},
	} {
		if _, err := e.Preview(o); err == nil {
			t.Errorf("accepted %+v", o)
		}
	}
}

func TestSpriteSaveAndReopen(t *testing.T) {
	d, e := spriteFixture(t)
	if err := e.Save(); err != nil || e.Dirty() {
		t.Fatal(err)
	}
	saved := e.Document()
	openSprite := func() *SpriteEditor {
		ed, err := OpenSprite(d.Files, d.Cache, saved.ContentID)
		if err != nil {
			t.Fatal(err)
		}
		return ed
	}
	stale := openSprite()
	if err := e.Rename("Talk", 1); err != nil {
		t.Fatal(err)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	if got := openSprite().Document().Regions[0]; got.Name != "Talk1" || got.ID != saved.Regions[0].ID {
		t.Fatal(got)
	}
	if stale.Save() == nil {
		t.Fatal("overwrote external edits")
	}
	if !e.Undo() || !e.Dirty() {
		t.Fatal("saved undo history lost")
	}
	if err := e.Save(); err != nil || !equalSprite(openSprite().Document(), saved) {
		t.Fatal("did not restore original", err)
	}
	if _, err := NewSprite(d.Files, d.Cache, "Test.png", e.Path()); err == nil {
		t.Fatal("accepted conflicting filename")
	}
	if _, err := NewSprite(d.Files, d.Cache, "Test.png", "Content/../test.sprite"); err == nil {
		t.Fatal("accepted outside Content")
	}
	if err := d.Files.WriteFile("Content/Test.png", []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	if e.Save() == nil {
		t.Fatal("published against changed image")
	}
}

func TestSpriteMissingRegionValidation(t *testing.T) {
	d, e := spriteFixture(t)
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	sheet := e.Document()
	fields := map[string]any{"Sprite": sheet.ContentID, "Region": sheet.Regions[0].ID}
	b := stages.EntityDataBinding{RegistraionKey: renderer.BindingKey(), Fields: fields}
	d.Stage.Entities = []stages.EntityDescription{{Id: "actor", Name: "Actor", Scale: matrix.Vec3One(), DataBinding: []stages.EntityDataBinding{b}}}
	report, err := d.ValidateProject(t.Context())
	if err != nil || !report.Valid {
		t.Fatalf("valid sprite: %+v %v", report, err)
	}
	fields["Region"] = "removed"
	report, err = d.ValidateProject(t.Context())
	if err != nil || report.Valid || len(report.Issues) != 1 {
		t.Fatalf("missing region: %+v %v", report, err)
	}
	issue := report.Issues[0]
	if issue.Entity != "actor" || issue.Component != renderer.BindingKey() || issue.Code != "sprite.invalid" || !strings.Contains(issue.Message, "removed") || !strings.Contains(issue.Message, sheet.ContentID) {
		t.Fatal(issue)
	}
}
