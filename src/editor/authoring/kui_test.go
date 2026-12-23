package authoring

import (
	"context"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/ui/kui"
)

const studioHUD = "Content/UI/HUD.kui"

func studioFixture(t *testing.T, d *Document, source string) *StudioDocument {
	t.Helper()
	s, err := NewStudio(d, studioHUD, source)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestUIStudioSourcePatch(t *testing.T) {
	const original = `<kui version="1">
<style>/* token */ .cost { color: pink; color : /*use*/ red !important; --X: 1; }
@media (max-width: 600px) { .cost { color: blue } }</style>
<body key="root"><!-- keep -->
<div key="list"><span key='label' title="A class='oops'" class = 'cost' disabled style='font-size: 11px; padding: 5px'>coin</span></div>
<section key="details"/>
</body></kui>`
	s := studioFixture(t, open(t, fixture(t), ""), original)
	rev := s.Revision()
	s.SetSelection([]string{"label", "list"})
	if s.CanUndo() || s.CanRedo() || s.Revision() != rev {
		t.Fatal("selection alone changed document history")
	}
	edits := []StudioEdit{
		{Op: "css", Selector: ".cost", Name: "color", Value: "var(--accent)"},
		{Op: "attr", Key: "label", Name: "class", Value: "cost loud"},
		{Op: "unset", Key: "label", Name: "disabled"},
		{Op: "style", Key: "label", Name: "padding", Value: "8px"},
		{Op: "insert", Parent: "list", Before: "label", Value: `<b key="badge"/>`},
		{Op: "text", Key: "badge", Value: "A&B <3"},
		{Op: "move", Key: "label", Parent: "details"},
	}
	if err := s.Patch(rev, edits); err != nil {
		t.Fatal(err)
	}
	const expected = `<kui version="1">
<style>/* token */ .cost { color: pink; color : /*use*/ var(--accent) !important; --X: 1; }
@media (max-width: 600px) { .cost { color: blue } }</style>
<body key="root"><!-- keep -->
<div key="list"><b key="badge">A&amp;B &lt;3</b></div>
<section key="details"><span key='label' title="A class='oops'" class = 'cost loud' style='font-size: 11px; padding: 8px'>coin</span></section>
</body></kui>`
	if s.Source() != expected {
		t.Fatalf("unexpected source:\n%s", s.Source())
	}
	s.SetSelection([]string{"badge"})
	if s.Patch(rev, edits) == nil || s.Undo(rev) == nil {
		t.Fatal("accepted stale revision")
	}
	if err := s.Undo(s.Revision()); err != nil || s.Source() != original {
		t.Fatal(err, s.Source())
	}
	if s.CanUndo() || !s.CanRedo() || !slices.Equal(s.Selection(), []string{"label", "list"}) {
		t.Fatal("undo lost the original multi-selection")
	}
	copy := s.Clone()
	if err := copy.Redo(rev); err != nil || s.Source() != original || copy.Source() != expected {
		t.Fatal(err)
	}
	if !copy.CanUndo() || copy.CanRedo() || !slices.Equal(copy.Selection(), []string{"badge"}) {
		t.Fatal("redo lost the new selection")
	}
	if err := s.Patch(rev, []StudioEdit{{Op: "remove", Key: "details"}}); err != nil || s.Redo(s.Revision()) == nil {
		t.Fatal("redo survived divergent edit", err)
	}
}

func TestUIStudioRejectsBrokenTransactions(t *testing.T) {
	s := studioFixture(t, open(t, fixture(t), ""), kui.Blank)
	for _, edit := range []StudioEdit{
		{Op: "remove", Key: "root"},
		{Op: "move", Parent: "badge", Key: "badge"},
		{Op: "insert", Parent: "root", Before: "missing", Value: `<div key="a"/>`},
		{Op: "insert", Parent: "root", Value: `<div key="badge"/>`},
		{Op: "insert", Parent: "root", Value: `<use key="x" src="missing"/>`},
		{Op: "replace", Value: `<kui version="2"></kui>`},
		{Op: "attr", Key: "badge", Name: "key", Value: "x"},
		{Op: "style", Key: "badge", Name: "color", Value: "red; width: 50%"},
		{Op: "text", Key: "root", Value: "lost"},
	} {
		err := s.Patch(s.Revision(), []StudioEdit{{Op: "insert", Parent: "root", Value: `<b key="badge"/>`}, edit})
		if err == nil || s.Source() != kui.Blank || s.Undo(s.Revision()) == nil {
			t.Fatalf("non-atomic edit %+v: %v", edit, err)
		}
	}
}

func TestUIStudioSaveReopen(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	for _, name := range []string{"Content/../file.kui", "Content/file.html", "database/Hud.kui", "Content/Name:stream.kui"} {
		if _, err := NewStudio(d, name, kui.Blank); err == nil {
			t.Fatal("accepted", name)
		}
	}
	s := studioFixture(t, d, kui.Blank)
	if _, err := s.Save(d, ""); err == nil {
		t.Fatal("saved without revision")
	}
	if _, err := s.Save(open(t, fixture(t), ""), s.Revision()); err == nil {
		t.Fatal("saved to wrong project")
	}
	release, err := AcquireEditorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	_, busy := s.Save(d, s.Revision())
	release()
	if busy == nil {
		t.Fatal("saved to busy project")
	}
	id, err := s.Save(d, s.Revision())
	if err != nil || id == "" || s.Dirty() {
		t.Fatal(id, err)
	}
	if _, err := NewStudio(d, studioHUD, kui.Blank); err == nil {
		t.Fatal("accepted duplicate path")
	}
	if err := s.Patch(s.Revision(), []StudioEdit{{Op: "text", Key: "root", Value: "Saved"}}); err != nil || !s.Dirty() {
		t.Fatal(err)
	}
	if saved, err := s.Save(d, s.Revision()); err != nil || saved != id || s.Dirty() {
		t.Fatal(saved, err)
	}
	fresh := open(t, root, "")
	for _, key := range []string{id, studioHUD} {
		loaded, err := OpenStudio(fresh, key)
		if err != nil || loaded.Source() != s.Source() || loaded.Revision() != s.Revision() || loaded.Dirty() {
			t.Fatal(err, key)
		}
	}
	if err := s.Undo(s.Revision()); err != nil || !s.Dirty() || s.Source() != kui.Blank {
		t.Fatal(err)
	}
	if _, err := s.Save(d, s.Revision()); err != nil {
		t.Fatal(err)
	}
	write(t, root, studioHUD, "external edit")
	if _, err := s.Save(d, s.Revision()); err == nil {
		t.Fatal("lost concurrent edit")
	}
}

func TestUIStudioDependencySnapshot(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Card.kui":{"id":"c"},"Base.css":{"id":"b"},"Icon.png":{"id":"i"}}}`)
	write(t, root, "Content/Base.css", `body{color:red}`)
	write(t, root, "Content/Card.kui", `<kui version="1"><style src="b"></style><body key="base"></body></kui>`)
	write(t, root, "Content/Icon.png", "one")
	d := open(t, root, "")
	s := studioFixture(t, d, `<kui version="1"><body key="root"><use key="card" src="c"/></body></kui>`)
	if !slices.Equal(s.Dependencies(), []string{"b", "c"}) {
		t.Fatal(s.Dependencies())
	}
	if err := s.CheckAssets(d, []string{"c"}); err == nil {
		t.Fatal("component accepted as texture")
	}
	if err := s.CheckAssets(d, []string{"i"}); err != nil {
		t.Fatal(err)
	}
	clone := s.Clone()
	if err := clone.CheckAssets(d, nil); err != nil {
		t.Fatal(err)
	}
	write(t, root, "Content/Icon.png", "two")
	if s.Check(d) == nil || clone.Check(d) != nil {
		t.Fatal("missed texture change or leaked clone state")
	}
	write(t, root, "Content/Base.css", `body{color:blue}`)
	css, err := s.Resolve("b")
	if err != nil || css != "body{color:red}" || clone.Check(d) == nil {
		t.Fatal("dependency snapshot changed", css, err)
	}
	if _, err := clone.Save(d, clone.Revision()); err == nil {
		t.Fatal("saved stale dependencies")
	}
	newer := studioFixture(t, d, s.Source())
	if newer.Revision() == s.Revision() {
		t.Fatal("revision omitted transitive CSS")
	}
	write(t, root, "Content/Card.kui", s.Source())
	if _, err := NewStudio(d, studioHUD, s.Source()); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatal(err)
	}
}

func TestUIStudioAssetImport(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	write(t, root, "Card.kui", `<kui version="1"><body key="root"><script key="a"/></body></kui>`)
	if _, err := d.PlanImport(args{"source": "Card.kui"}); err == nil {
		t.Fatal("accepted invalid markup")
	}
	write(t, root, "Card.kui", kui.Blank)
	plan, err := d.PlanImport(args{"source": "Card.kui"})
	if err != nil || plan["kind"] != "Kui" {
		t.Fatal(plan, err)
	}
	info, err := d.ImportAsset(context.Background(), args{"source": "Card.kui", "revision": plan["revision"]})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := OpenStudio(open(t, root, ""), info["id"].(string))
	if err != nil || loaded.Source() != kui.Blank {
		t.Fatal(err)
	}
}
