package authoring

import (
	"fmt"
	"testing"

	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

func TestSpriteLayerHistoryAndUIReferences(t *testing.T) {
	d, e := spriteFixture(t)
	draft := e.Document()
	r := draft.Regions[0]
	draft.Regions[0].Borders = &v.Borders{Insets: [4]matrix.Float{1, 2, 1, 2}, Fill: true}
	a := v.SpriteLayer{ID: "base", Name: "Base", Region: r.ID, Visible: true, Tint: matrix.ColorWhite(), Opacity: 1, Order: 2}
	b := v.SpriteLayer{ID: "front", Name: "Front", Texture: draft.Texture, Visible: false, Opacity: .8, Tint: matrix.ColorRed(), Order: 1}
	draft.Layers = []v.SpriteLayer{a, b}
	draft.Variations = []v.Variation{{ID: "evening", Name: "Evening", Layers: []string{a.ID, b.ID}}}
	if err := e.Edit(draft); err != nil {
		t.Fatal(err)
	}
	draft.Regions[0].Borders.Fill = false
	draft.Variations[0].Layers[0] = "missing"
	draft.Layers[0].Name = "uncommitted"
	if err := e.Save(); err != nil {
		t.Fatal(err)
	}
	if !e.Undo() || len(e.Document().Layers) != 0 || !e.Redo() || e.Dirty() {
		t.Fatal("layer undo/redo")
	}
	preview, err := e.Preview(SliceOptions{Mode: "single"})
	if err != nil {
		t.Fatal(err)
	}
	preview.Regions[0].Borders.Fill = false
	if !e.Document().Regions[0].Borders.Fill {
		t.Fatal("preview changed editable border")
	}
	live, err := OpenSprite(d.Files, d.Cache, e.Path())
	if err != nil {
		t.Fatal(err)
	}
	saved := live.Document()
	stack, err := saved.ResolveLayers("evening", "")
	if err != nil || len(stack) != 2 || stack[0].ID != "front" || stack[1].Name != "Base" || !saved.Regions[0].Borders.Fill {
		t.Fatal(stack, err)
	}
	for _, bad := range []func(*v.SpriteDocument){
		func(doc *v.SpriteDocument) { doc.Layers[0].Texture = "both" },
		func(doc *v.SpriteDocument) { doc.Layers[0].Region = "missing" },
		func(doc *v.SpriteDocument) { doc.Layers[0].Opacity = 1.1 },
		func(doc *v.SpriteDocument) { doc.Variations[0].Layers[1] = "base" },
		func(doc *v.SpriteDocument) { doc.Variations[0].Layers[1] = "missing" },
		func(doc *v.SpriteDocument) { doc.Regions[0].Borders.Insets[0] = 9 },
	} {
		invalid := live.Document()
		bad(&invalid)
		if err := live.Edit(invalid); err == nil || live.Dirty() {
			t.Fatal("accepted invalid edit")
		}
	}
	markup := fmt.Sprintf(`<kui version="1"><body key="root"><div key="box" style="border-image-source:url('%s#%s')"></div></body></kui>`, saved.ContentID, r.ID)
	studio, err := NewStudio(d, "Content/Test.kui", markup)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := studio.Compile(d, nil); err != nil || len(studio.ImageDependencies()) != 2 {
		t.Fatal(studio.ImageDependencies(), err)
	}
	if err := studio.Clone().CheckAssets(d, []string{saved.ContentID + "#missing"}); err == nil {
		t.Fatal("accepted missing UI region")
	}
	saved.Regions[0].Borders.Fill = false
	if err := live.Edit(saved); err != nil {
		t.Fatal(err)
	}
	if err := live.Save(); err != nil {
		t.Fatal(err)
	}
	if err := studio.Check(d); err == nil {
		t.Fatal("stale Studio border was not detected")
	}
}
