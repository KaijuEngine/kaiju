package style

import (
	"slices"
	"testing"
)

func TestCandidatesKeepEverySelectorThatCanMatch(t *testing.T) {
	s := StyleSheet{}
	s.Add(`
		* { color: red }
		div { color: red }
		.row { color: red }
		.row.selected { color: red }
		#save { color: red }
		div#save.row { color: red }
		.list > .row { color: red }
		span { color: red }
		.other { color: red }
		#other { color: red }
		:hover { color: red }
		[data-x] { color: red }
		.row::before { content: "" }
		::after { content: "" }`, OriginAuthor, "")
	// passes reports whether sel's target and the id, class and tag tests of
	// its last compound pass for q.
	passes := func(sel Selector, q CandidateQuery) bool {
		if sel.Target != q.Target {
			return false
		}
		for _, p := range sel.Steps[len(sel.Steps)-1].Parts {
			switch {
			case p.Kind == SelectorID && p.Name != q.ID,
				p.Kind == SelectorClass && !slices.Contains(q.Classes, p.Name),
				p.Kind == SelectorTag && p.Name != "*" && p.Name != q.Tag:
				return false
			}
		}
		return true
	}
	queries := []CandidateQuery{
		{Tag: "div"},
		{Tag: "div", ID: "save", Classes: []string{"row", "selected"}},
		{Tag: "span", Classes: []string{"row", "row", ""}},
		{Tag: "p", ID: "other", Classes: []string{"other"}},
		{Tag: "div", Classes: []string{"row"}, Target: "before"},
		{Tag: "div", Target: "after"},
	}
	for _, q := range queries {
		got, ok := s.Candidates(nil, q)
		if !ok {
			t.Fatal("a sheet built with Add has no index")
		}
		if !slices.IsSorted(got) || len(slices.Compact(slices.Clone(got))) != len(got) {
			t.Fatalf("%+v: candidates %v are not in sheet order or repeat", q, got)
		}
		for _, ref := range got {
			if sel := s.Groups[ref.Group()].Selectors[ref.Selector()]; sel.Target != q.Target {
				t.Errorf("%+v: candidate group %d targets %q", q, ref.Group(), sel.Target)
			}
		}
		for gi := range s.Groups {
			for si, sel := range s.Groups[gi].Selectors {
				if passes(sel, q) && !slices.Contains(got, newSelectorRef(gi, si)) {
					t.Errorf("%+v: group %d left out but can match", q, gi)
				}
			}
		}
	}
}

func TestCandidatesWithoutIndex(t *testing.T) {
	s := StyleSheet{}
	s.Add(`.row { color: red }`, OriginAuthor, "")
	copied := s
	copied.Groups = slices.Clone(s.Groups)
	if got, ok := copied.Candidates(nil, CandidateQuery{Classes: []string{"row"}}); ok || len(got) != 0 {
		t.Fatalf("a sheet given other groups used the index: %v %v", got, ok)
	}
}

func TestChangeScopeWithoutIndex(t *testing.T) {
	s := StyleSheet{}
	s.Add(`.row { color: red }`, OriginAuthor, "")
	copied := s
	copied.Groups = slices.Clone(s.Groups)
	if got := copied.ClassChangeScope(nil, []string{"row"}); got != ScopeDocument {
		t.Fatalf("scope without an index = %d, want ScopeDocument", got)
	}
}

func TestClassChangeScope(t *testing.T) {
	s := StyleSheet{}
	s.Add(`
		.self { color: red }
		.parent .child { color: red }
		.parent2 > .child2 { color: red }
		.prev + .next { color: red }
		.older ~ .younger { color: red }
		.outer .prev2 + .next2 { color: red }
		.list:has(.picked) { color: red }
		.row:not(.muted) { color: red }
		:is(.anc .self2) { color: red }
		:is(.sib + .x) .y { color: red }
		#main .item { color: red }`, OriginAuthor, "")
	s.Add(`@starting-style { .entering { opacity: 0 } }`, OriginAuthor, "")
	for _, c := range []struct {
		class string
		want  Scope
	}{
		{"unused", ScopeNone},
		{"self", ScopeSubtree},
		{"parent", ScopeSubtree},
		{"child", ScopeSubtree},
		{"parent2", ScopeSubtree},
		{"child2", ScopeSubtree},
		{"prev", ScopeSiblings},
		{"next", ScopeSubtree},
		{"older", ScopeSiblings},
		{"younger", ScopeSubtree},
		{"outer", ScopeSubtree},
		{"prev2", ScopeSiblings},
		{"next2", ScopeSubtree},
		{"list", ScopeSubtree},
		{"picked", ScopeDocument},
		{"row", ScopeSubtree},
		{"muted", ScopeSubtree},
		{"anc", ScopeSubtree},
		{"self2", ScopeSubtree},
		{"sib", ScopeSiblings},
		{"x", ScopeSubtree},
		{"y", ScopeSubtree},
		{"item", ScopeSubtree},
		{"entering", ScopeSubtree},
	} {
		if got := s.ClassChangeScope(nil, []string{c.class}); got != c.want {
			t.Errorf("adding %q: scope %d, want %d", c.class, got, c.want)
		}
	}
}

func TestClassChangeScopeComparesClassLists(t *testing.T) {
	s := StyleSheet{}
	s.Add(`.self { color: red } .parent .child { color: red } .prev + .next { color: red } .list:has(.picked) { color: red }`, OriginAuthor, "")
	for _, c := range []struct {
		before, after []string
		want          Scope
	}{
		{[]string{"self"}, []string{"self"}, ScopeNone},
		{[]string{"self", "unused"}, []string{"self"}, ScopeNone},
		{[]string{"self"}, nil, ScopeSubtree},
		{[]string{"parent"}, []string{"child"}, ScopeSubtree},
		{[]string{"prev"}, []string{"self"}, ScopeSiblings},
		{[]string{"self"}, []string{"picked"}, ScopeDocument},
	} {
		if got := s.ClassChangeScope(c.before, c.after); got != c.want {
			t.Errorf("%v -> %v: scope %d, want %d", c.before, c.after, got, c.want)
		}
	}
	// An attribute selector on class sees every class change.
	s.Add(`[class^="warn"] + p { color: red }`, OriginAuthor, "")
	if got := s.ClassChangeScope(nil, []string{"unused"}); got != ScopeSiblings {
		t.Errorf("[class] sibling selector: scope %d, want ScopeSiblings", got)
	}
}

func TestAttributeAndIDChangeScope(t *testing.T) {
	s := StyleSheet{}
	s.Add(`#main .item { color: red } [data-mode] { color: red } [title] + p { color: red }`, OriginAuthor, "")
	for _, c := range []struct {
		name string
		want Scope
	}{
		{"id", ScopeSubtree},
		{"class", ScopeSubtree},
		{"data-mode", ScopeSubtree},
		{"data-unused", ScopeNone},
		{"title", ScopeSiblings},
		{"checked", ScopeNone},
	} {
		if got := s.AttributeChangeScope(c.name); got != c.want {
			t.Errorf("attribute %q: scope %d, want %d", c.name, got, c.want)
		}
	}
	if got := s.IDChangeScope("", "main"); got != ScopeSubtree {
		t.Errorf("id main: scope %d, want ScopeSubtree", got)
	}
	if got := s.IDChangeScope("", "other"); got != ScopeNone {
		t.Errorf("unreferenced id: scope %d, want ScopeNone", got)
	}
	// Pseudo-classes read attributes such as checked, and the id of the
	// element a label or form control refers to.
	s.Add(`input:checked + label { color: red }`, OriginAuthor, "")
	for _, name := range []string{"checked", "id", "disabled"} {
		if got := s.AttributeChangeScope(name); got != ScopeSiblings {
			t.Errorf("attribute %q with :checked: scope %d, want ScopeSiblings", name, got)
		}
	}
	if got := s.AttributeChangeScope("data-unused"); got != ScopeNone {
		t.Errorf("data-* attribute with :checked: scope %d, want ScopeNone", got)
	}
	if got := s.IDChangeScope("", "other"); got != ScopeSiblings {
		t.Errorf("id with :checked: scope %d, want ScopeSiblings", got)
	}
}
