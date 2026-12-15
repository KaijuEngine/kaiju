package authoring

import (
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine/ui/kui"
)

func TestUIStudioDuplicateLayers(t *testing.T) {
	const source = `<kui version="1"><prop name="text" type="string" default="hello"/>
<body key="root">
<div key="card" title=" key='fake'" id="panel">
<!-- key="stay" --><input key="input" id="name"/><label key='caption' for="name">{text}</label>
</div><a key="link" href="#panel">Open</a><span key="card2"></span>
</body></kui>`
	s := studioFixture(t, open(t, fixture(t), ""), source)
	edits, keys, err := DuplicateLayers(source, []string{"link", "caption", "card"})
	if err != nil || !slices.Equal(keys, []string{"card3", "link2"}) || len(edits) != 2 {
		t.Fatal(keys, edits, err)
	}
	if err := s.Patch(s.Revision(), edits); err != nil {
		t.Fatal(err)
	}
	compiled, err := kui.Compile(s.Source(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`id="panel2"`, `id="name2"`, `for="name2"`, `href="#panel2"`, `data-kui-path="root/card3/caption2"`} {
		if !strings.Contains(compiled.HTML, part) {
			t.Fatalf("missing %q in %s", part, compiled.HTML)
		}
	}
	for _, part := range []string{`<!-- key="stay" -->`, `title=" key='fake'"`, `{text}`} {
		if strings.Count(s.Source(), part) != 2 {
			t.Fatalf("damaged %s in %s", part, s.Source())
		}
	}
	if err := s.Undo(s.Revision()); err != nil || s.Source() != source {
		t.Fatal("failed single undo", err)
	}
	if _, _, err := DuplicateLayers(source, []string{"root", "input"}); err == nil {
		t.Fatal("duplicated root")
	}
}

func TestUIStudioLayerEditAtomicity(t *testing.T) {
	const source = `<kui version="1"><body key="root"><span key="title"/></body></kui>`
	s := studioFixture(t, open(t, fixture(t), ""), source)
	duplicate := StudioEdit{Op: "duplicate", Keys: []string{"title"}}
	for _, invalid := range []StudioEdit{
		{Op: "group", Keys: []string{"title", "missing"}, Value: "Row"},
		{Op: "duplicate", Keys: []string{"title", "title"}},
		{Op: "group", Keys: []string{"title", "title2"}, Value: "wrap"},
	} {
		if err := s.Patch(s.Revision(), []StudioEdit{duplicate, invalid}); err == nil || s.Source() != source {
			t.Fatal("accepted invalid edit", invalid)
		}
	}
	if err := s.Patch(s.Revision(), []StudioEdit{duplicate, {Op: "group", Keys: []string{"title", "title2"}, Value: "Grid"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Undo(s.Revision()); err != nil || s.Source() != source {
		t.Fatal(err)
	}
}

func TestUIStudioDuplicatePrivateStyles(t *testing.T) {
	s := studioFixture(t, open(t, fixture(t), ""), `<kui version="1"><style>.shared {font-size: 22px}</style><body key="root"><span key="title" class="shared"/></body></kui>`)
	if err := s.Patch(s.Revision(), []StudioEdit{
		{Op: "rule", Key: "title", Name: "color", Value: "red"},
		{Op: "rule", Key: "title", MaxWidth: 640, State: "hover", Name: "color", Value: "blue"},
		{Op: "duplicate", Keys: []string{"title"}},
		{Op: "rule", Key: "title", Name: "color", Value: "green"},
	}); err != nil {
		t.Fatal(err)
	}
	d, err := kui.Parse(s.Source())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(d.Nodes[2].Attrs["class"], "shared ui-title2-") || strings.Count(s.Source(), "blue") != 2 || strings.Count(s.Source(), "red;") != 1 {
		t.Fatal(s.Source())
	}
}

func TestUIStudioGroupLayers(t *testing.T) {
	const source = `<kui version="1"><body key="root"><b key="a"/><div key="b"><span key="nested"/></div><i key="c"/><div key="group"/></body></kui>`
	tree, err := kui.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, keys := range [][]string{nil, {"root"}, {"a", "c"}, {"a", "nested"}} {
		if _, _, err := GroupLayers(tree, keys, "Column"); err == nil {
			t.Fatal("grouped", keys)
		}
	}
	for _, layout := range []string{"Column", "Row", "Grid"} {
		edits, key, err := GroupLayers(tree, []string{"c", "nested", "b"}, layout)
		if err != nil || key != "group2" {
			t.Fatal(key, err)
		}
		s := studioFixture(t, open(t, fixture(t), ""), source)
		if err := s.Patch(s.Revision(), edits); err != nil {
			t.Fatal(err)
		}
		res, err := kui.Compile(s.Source(), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		for _, n := range res.Nodes {
			paths = append(paths, n.Path)
		}
		if !slices.Equal(paths, []string{"root", "root/a", "root/group2", "root/group2/b", "root/group2/b/nested", "root/group2/c", "root/group"}) {
			t.Fatal(paths)
		}
		if err := s.Undo(s.Revision()); err != nil || s.Source() != source {
			t.Fatal(err)
		}
	}
}
