package authoring

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/project"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

const pagePath = "Content/UI.atlas"

func TestAtlasImportValidation(t *testing.T) {
	d, _, p := atlasFixture(t)
	for _, mutate := range []func(*db.AtlasDocument){
		func(a *db.AtlasDocument) { a.Version++ },
		func(a *db.AtlasDocument) { a.Kind = "sprite" },
		func(a *db.AtlasDocument) { a.Padding = -3 },
		func(a *db.AtlasDocument) { a.Inputs[0].Baseline.Source[0] = 0 },
		func(a *db.AtlasDocument) { a.Inputs = append(a.Inputs, a.Inputs[0]) },
		func(a *db.AtlasDocument) {
			second := a.Inputs[0]
			second.ID = "other"
			second.Baseline.ID = "different"
			a.Inputs = append(a.Inputs, second)
		},
	} {
		raw, err := d.Files.ReadFile(pagePath)
		if err != nil {
			t.Fatal(err)
		}
		def, err := db.DecodeAtlas(raw, p.Definition.ContentID)
		if err != nil {
			t.Fatal(err)
		}
		mutate(&def)
		raw, err = json.Marshal(def)
		if err != nil {
			t.Fatal(err)
		}
		write(t, d.Files.Name(), "Bad.atlas", string(raw))
		if _, err := db.PlanProjectImport(d.Files, "Bad.atlas", ""); err == nil {
			t.Fatal("accepted invalid atlas", string(raw))
		}
	}
}

func mustAtlas(t *testing.T, d *Document, r AtlasRequest) *AtlasPreview {
	t.Helper()
	if r.Path == "" {
		r.Path = pagePath
	}
	p, err := PreviewAtlas(d.Files, d.Cache, r)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func atlasFixture(t *testing.T) (*Document, *SpriteEditor, *AtlasPreview) {
	d, e := spriteFixture(t)
	if err := d.Cache.SetTextureFilter(d.Files, e.Document().Texture, "Linear"); err != nil {
		t.Fatal(err)
	}
	doc := e.Document()
	r := &doc.Regions[0]
	r.ID = "panel"
	r.Source = matrix.Vec4i{3, 2, 3, 2}
	r.Trim = matrix.Vec2i{1, 1}
	r.Size = matrix.Vec2i{5, 4}
	r.Pivot = matrix.Vec2{2, 3}
	r.Borders = &v.Borders{Insets: [4]matrix.Float{1, 1, 2, 1}, Fill: true}
	if err := e.Edit(doc); err != nil {
		t.Fatal(err)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	size := 32
	p := mustAtlas(t, d, AtlasRequest{PageSize: &size, Inputs: []string{e.Path() + "#panel"}})
	if !p.Changed || len(p.Added) != 3 || p.Reused != 0 {
		t.Fatal("expected new atlas")
	}
	if err := p.ApplyTo(d.Files, d.Cache); err != nil {
		t.Fatal(err)
	}
	return d, e, p
}

func TestAtlasPackingAndRepack(t *testing.T) {
	d, e, p := atlasFixture(t)
	if err := d.Cache.Build(d.Files); err != nil {
		t.Fatal(err)
	}
	a := p.Definition
	if cc, err := d.Cache.Resolve(pagePath); err != nil || cc.Config.Type != "Atlas" || cc.Id() != a.ContentID {
		t.Fatal(cc, err)
	}
	open := func() *SpriteEditor {
		ed, err := OpenSprite(d.Files, d.Cache, a.Sprite)
		if err != nil {
			t.Fatal(err)
		}
		return ed
	}
	source := e.Document().Regions[0]
	m := open()
	r := m.Document().Regions[0]
	if r.Source != (matrix.Vec4i{2, 2, 3, 2}) || r.Trim != source.Trim || r.Size != source.Size || r.Pivot != source.Pivot || *r.Borders != *source.Borders || !r.Packed {
		t.Fatal(r)
	}
	// Linear interpolation on the left or top edge must sample the same
	// color on both sides. Verify all four edges including partial alpha.
	for y := 0; y < 6; y++ {
		for x := 0; x < 7; x++ {
			expected := color.NRGBA{}
			if x > 0 && y > 0 && x < 6 && y < 5 {
				expected = color.NRGBAModel.Convert(e.Image().At(3+min(max(x-2, 0), 2), 2+min(max(y-2, 0), 1))).(color.NRGBA)
			}
			if got := color.NRGBAModel.Convert(m.Image().At(x, y)); got != expected {
				t.Fatalf("%d %d got %v expected %v", x, y, got, expected)
			}
		}
	}
	if next := mustAtlas(t, d, AtlasRequest{}); next.Changed || next.Reused != 1 || next.Filter != "Linear" {
		t.Fatal("unchanged pack", next.Changed, next.Reused, next.Filter)
	}
	// Override on the generated editable sprite, save, reopen and then
	// restore after another source joins the atlas.
	edit := m.Document()
	edit.Regions[0].Name = "Manual"
	edit.Regions[0].Borders.Insets[0] = 2
	if err := m.Edit(edit); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if got := open().Document().Regions[0]; got.Name != "Manual" || got.Borders.Insets[0] != 2 {
		t.Fatal(got)
	}
	if err := d.Cache.SetTextureFilter(d.Files, a.Texture, "Nearest"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Duplicate("panel"); err != nil {
		t.Fatal(err)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	add := mustAtlas(t, d, AtlasRequest{Inputs: []string{e.Path()}})
	if add.Reused != 1 || add.Moved != 0 || len(add.Definition.Inputs) != 2 {
		t.Fatal(add.Reused, add.Moved, add.Definition)
	}
	if err := add.ApplyTo(d.Files, d.Cache); err != nil {
		t.Fatal(err)
	}
	margin := 3
	moved := mustAtlas(t, d, AtlasRequest{Extrusion: &margin})
	if moved.Moved == 0 || moved.Filter != "Nearest" {
		t.Fatal(moved.Moved, moved.Filter)
	}
	if err := moved.ApplyTo(d.Files, d.Cache); err != nil {
		t.Fatal(err)
	}
	m = open()
	out := m.Document()
	changed, ok := out.Region(r.ID)
	if !ok || changed.Source == r.Source || changed.Name != "Manual" || changed.Borders.Insets[0] != 2 || changed.Pivot != r.Pivot || out.Texture != a.Texture {
		t.Fatal(changed)
	}
	if _, err := changed.Quad(m.Size(), out.PixelsPerUnit, false, false); err != nil {
		t.Fatal(err)
	}
	out.Regions[0].Name = r.Name
	out.Regions[0].Borders = r.Borders
	if err := m.Edit(out); err != nil {
		t.Fatal(err)
	}
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if got := open().Document().Regions[0]; got.Name != r.Name || *got.Borders != *r.Borders {
		t.Fatal(got)
	}
	if stale := mustAtlas(t, d, AtlasRequest{}); stale.Changed || stale.Reused != 2 {
		t.Fatal("restored override changed layout")
	}
	// Changing source pixels leaves layout untouched and refreshes the page.
	img := image.NewNRGBA(image.Rect(0, 0, 12, 6))
	img.SetNRGBA(3, 2, color.NRGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	write(t, d.Files.Name(), "Content/Test.png", buf.String())
	refresh := mustAtlas(t, d, AtlasRequest{})
	if refresh.Reused != 0 || refresh.Moved != 0 || !refresh.Changed {
		t.Fatal(refresh.Reused, refresh.Moved, refresh.Changed)
	}
	if err := refresh.ApplyTo(d.Files, d.Cache); err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(open().Image().At(int(changed.Source[0]), int(changed.Source[1]))); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatal(got)
	}
}

func TestAtlasRejectsStaleAndDestructiveEdits(t *testing.T) {
	d, e, p := atlasFixture(t)
	if err := p.ApplyTo(d.Files, d.Cache); err == nil {
		t.Fatal("stale create")
	}
	small, bad := 6, -1
	for _, req := range []AtlasRequest{{PageSize: &small}, {Padding: &bad}, {Inputs: []string{e.Path() + "#missing"}}, {Inputs: []string{p.SpritePath}}} {
		req.Path = pagePath
		if _, err := PreviewAtlas(d.Files, d.Cache, req); err == nil {
			t.Fatal(req)
		}
	}
	before := mustAtlas(t, d, AtlasRequest{})
	doc := e.Document()
	doc.Regions[0].Name = "Renamed"
	if err := e.Edit(doc); err != nil {
		t.Fatal(err)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	if err := before.ApplyTo(d.Files, d.Cache); err == nil {
		t.Fatal("accepted stale source")
	}
	if _, err := e.Duplicate("panel"); err != nil {
		t.Fatal(err)
	}
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	swap := mustAtlas(t, d, AtlasRequest{Inputs: []string{e.Path() + "#" + e.Document().Regions[1].ID}})
	if err := swap.ApplyTo(d.Files, d.Cache); err == nil || !strings.Contains(err.Error(), "confirmRemoved") {
		t.Fatal(err)
	}
	write(t, d.Files.Name(), p.TexturePath, "edited")
	if err := before.ApplyTo(d.Files, d.Cache); err == nil {
		t.Fatal("overwrote modified page")
	}
}

func TestAtlasArchive(t *testing.T) {
	d, e, p := atlasFixture(t)
	root := d.Files.Name()
	t.Chdir(root)
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := d.Files.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	d.Name = "Atlas"
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	var proj project.Project
	if err := proj.Open(root); err != nil {
		t.Fatal(err)
	}
	defer proj.FileSystem().Close()
	a := p.Definition
	found := false
	err := proj.FindReferencesWithCallback(e.Document().ContentID+"#region=panel", func(ref project.ContentReference) {
		if ref.Id == a.ContentID {
			found = true
		}
	})
	if !found {
		t.Fatal("atlas missing from source region references", err)
	}
	if err := proj.CacheDatabase().Expose(proj.FileSystem(), a.Sprite, "AtlasPanel"); err != nil {
		t.Fatal(err)
	}
	if err := proj.PackageDebug(); err != nil {
		t.Fatal(err)
	}
	debug, err := assets.NewDebugContentDatabase()
	if err != nil {
		t.Fatal(err)
	}
	defer debug.Close()
	if err := proj.Package(debug); err != nil {
		t.Fatal(err)
	}
	archive, err := assets.NewArchiveDatabase(filepath.Join(root, "build", "game.dat"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, reader := range []assets.Database{debug, archive} {
		raw, err := reader.Read(a.Sprite)
		if err != nil {
			t.Fatal(err)
		}
		out, err := v.DecodeSprite(raw, a.Sprite)
		if err != nil {
			t.Fatal(err)
		}
		r, ok := out.Region(a.Inputs[0].Baseline.ID)
		if !ok || r.Borders == nil || r.Borders.Insets[2] != 2 || !reader.Exists(a.Texture) {
			t.Fatal("atlas mapping not packaged")
		}
		if reader.(interface{ ContentFilter(string) string }).ContentFilter(a.Texture) != "Linear" {
			t.Fatal("missing atlas filter")
		}
	}
	if archive.Exists(a.ContentID) || archive.Exists(e.Document().Texture) || archive.Exists(e.Document().ContentID) {
		t.Fatal("unpacked sources leaked into archive")
	}
	raw, err := d.Files.ReadFile(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.DecodeAtlas(raw, a.ContentID); err != nil {
		t.Fatal(err)
	}
}

func TestAtlasNamesAndValidation(t *testing.T) {
	d, e, p := atlasFixture(t)
	for id, name := range map[string]string{p.Definition.Texture: "MovedPage", p.Definition.Sprite: "MovedSheet", e.Document().ContentID: "MovedSource", e.Document().Texture: "MovedPixels"} {
		if _, err := d.Cache.Rename(id, name, d.Files); err != nil {
			t.Fatal(err)
		}
	}
	d = open(t, d.Files.Name(), "")
	next := mustAtlas(t, d, AtlasRequest{})
	if next.Changed || next.Reused != 1 || next.SpritePath != "Content/MovedSheet.sprite" || next.TexturePath != "Content/MovedPage.png" {
		t.Fatal("rename lost mapping")
	}
	if report, err := d.ValidateProject(t.Context()); err != nil || !report.Valid {
		t.Fatal(err, report.Issues)
	}
	src, err := OpenSprite(d.Files, d.Cache, e.Document().ContentID)
	if err != nil {
		t.Fatal(err)
	}
	if err := src.Rename("Changed", 1); err != nil {
		t.Fatal(err)
	}
	if err := src.Save(); err != nil {
		t.Fatal(err)
	}
	if report, err := d.ValidateProject(t.Context()); err != nil || report.Valid || len(report.Issues) != 1 || report.Issues[0].Code != "atlas.stale" {
		t.Fatal(err, report.Issues)
	}
	next = mustAtlas(t, d, AtlasRequest{})
	if err := next.ApplyTo(d.Files, d.Cache); err != nil {
		t.Fatal(err)
	}
	if report, err := d.ValidateProject(t.Context()); err != nil || !report.Valid {
		t.Fatal(err, report.Issues)
	}
}
