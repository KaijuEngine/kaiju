package authoring

import (
	"strings"
	"testing"

	"kaijuengine.com/engine/ui/kui"
)

func TestUIStudioDesignScopes(t *testing.T) {
	s := studioFixture(t, open(t, fixture(t), ""), kui.Blank)
	edits := []StudioEdit{
		{Op: "rule", Key: "root", Name: "padding", MaxWidth: 720, Value: "8px"},
		{Op: "rule", Key: "root", Name: "padding", MaxWidth: 1080, Value: "12px"},
		{Op: "rule", Key: "root", Name: "padding", MaxWidth: 720, Value: "6px"},
		{Op: "rule", Key: "root", Name: "padding", Value: "16px"},
		{Op: "rule", Key: "root", Name: "color", State: "hover", Value: "var(--ink)"},
		{Op: "rule", Selector: ":root", Name: "--ink", Value: "#ffee33"},
		{Op: "rule", Timeline: "intro", Selector: "0%", Name: "opacity", Value: "0"},
		{Op: "rule", Timeline: "intro", Selector: "to", Name: "opacity", Value: "1"},
		{Op: "rule", Timeline: "intro", Selector: "0%", Name: "opacity", Value: ".25"},
	}
	if err := s.Patch(s.Revision(), edits); err != nil {
		t.Fatal(err)
	}
	source := s.Source()
	tree, err := kui.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	rules := DesignRules(source, tree)
	if len(rules) != 7 || strings.Count(source, "@keyframes") != 1 || strings.Count(source, "class=") != 1 || !strings.Contains(source, "opacity: .25") ||
		strings.Index(source, "padding: 16px") > strings.Index(source, "padding: 12px") || strings.Index(source, "padding: 12px") > strings.Index(source, "padding: 6px") {
		t.Fatal(source, rules)
	}
	if _, err := kui.Compile(source, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Undo(s.Revision()); err != nil || s.Source() != kui.Blank {
		t.Fatal(err, s.Source())
	}
}

func TestUIStudioDesignPreservesSource(t *testing.T) {
	const source = `<kui version="1"><style>/*a*/ @media (max-width:720px) { .team:hover { color: /*brand*/ blue !important; } }</style><body key="root" style="opacity:.4; gap:8px"></body></kui>`
	s := studioFixture(t, open(t, fixture(t), ""), source)
	edits := []StudioEdit{
		{Op: "rule", Selector: ".team", State: "hover", MaxWidth: 720, Name: "color", Value: "red"},
		{Op: "erase", Key: "root", Name: "gap"},
	}
	want := strings.Replace(strings.Replace(source, "blue", "red", 1), "gap:8px", "", 1)
	if err := s.Patch(s.Revision(), edits); err != nil || s.Source() != want {
		t.Fatal(err, s.Source())
	}
	for _, bad := range []StudioEdit{
		{Op: "rule", Selector: ".x{} .y", Name: "opacity", Value: "1"},
		{Op: "rule", Key: "root", Name: "opacity", State: "bad", Value: "1"},
		{Op: "rule", Timeline: "intro", Selector: "300%", Name: "opacity", Value: "1"},
		{Op: "rule", Timeline: "intro", Selector: "0%", Name: "opacity", Value: "1;display:block"},
		{Op: "rule", Key: "root", Name: "background-image", Value: "url(https://example.org/x.png)"},
		{Op: "rule", Key: "root", Name: "color", Value: "red", MaxWidth: -1},
		{Op: "erase", Key: "root", Name: "margin"},
	} {
		if err := s.Patch(s.Revision(), []StudioEdit{bad}); err == nil || s.Source() != want {
			t.Fatal(bad, err, s.Source())
		}
	}
}

func TestUIStudioDesignPromotesInlineForState(t *testing.T) {
	const source = `<kui version="1"><body key="root"><button key="shop" style="opacity:.5; padding:10px">Buy</button></body></kui>`
	s := studioFixture(t, open(t, fixture(t), ""), source)
	if err := s.Patch(s.Revision(), []StudioEdit{{Op: "rule", Key: "shop", Name: "opacity", State: "hover", Value: "1"}}); err != nil {
		t.Fatal(err)
	}
	result := s.Source()
	if !strings.Contains(result, "opacity: .5;") || !strings.Contains(result, ":hover { opacity: 1;") || !strings.Contains(result, `style=" padding:10px"`) {
		t.Fatal(result)
	}
	if err := s.Undo(s.Revision()); err != nil || s.Source() != source {
		t.Fatal(err, s.Source())
	}
}

func TestUIStudioDesignReusedLayerKeys(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		key := "card"
		makeCard := StudioEdit{Op: "insert", Parent: "root", Value: `<div key="card"/>`}
		start := []StudioEdit{makeCard, {Op: "rule", Key: "card", Name: "color", Value: "red"}}
		if duplicate {
			key = "card2"
			makeCard = StudioEdit{Op: "duplicate", Keys: []string{"card"}}
			start = append(start, makeCard)
		}
		s := studioFixture(t, open(t, fixture(t), ""), kui.Blank)
		patch := func(edits ...StudioEdit) {
			t.Helper()
			if err := s.Patch(s.Revision(), edits); err != nil {
				t.Fatal(err)
			}
		}
		class := func() string {
			t.Helper()
			tree, err := kui.Parse(s.Source())
			if err != nil {
				t.Fatal(err)
			}
			return LocalClass(tree.Nodes[len(tree.Nodes)-1])
		}
		patch(start...)
		patch(StudioEdit{Op: "rule", Key: key, State: "hover", MaxWidth: 720, Name: "opacity", Value: ".3"})
		old := class()
		if old == "" {
			t.Fatal(s.Source())
		}
		patch(StudioEdit{Op: "remove", Key: key}, makeCard)
		if duplicate && class() == old || !duplicate && class() != "" {
			t.Fatal(s.Source())
		}
		before := s.Source()
		patch(StudioEdit{Op: "rule", Key: key, Name: "margin", Value: "9px"})
		fresh := class()
		if fresh == old || fresh == "" || !strings.Contains(s.Source(), "."+fresh+" {") || strings.Contains(s.Source(), "."+fresh+":hover") {
			t.Fatal("inherited a deleted layer's local styles", s.Source())
		}
		after := s.Source()
		if err := s.Undo(s.Revision()); err != nil || s.Source() != before {
			t.Fatal(err, s.Source())
		}
		patch(StudioEdit{Op: "rule", Key: key, Name: "margin", Value: "9px"})
		if s.Source() != after {
			t.Fatal("replay changed generated class", s.Source())
		}
	}
}
