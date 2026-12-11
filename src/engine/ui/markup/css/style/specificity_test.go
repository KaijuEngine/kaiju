package style

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

func TestNESSpecificity(t *testing.T) {
	for _, tc := range []struct {
		source string
		want   Specificity
	}{
		{`.nes-btn.is-primary`, Specificity{Classes: 2}},
		{`.nes-btn`, Specificity{Classes: 1}},
		{`button:not(.is-disabled)::after`, Specificity{Classes: 1, Types: 2}},
		{`:not([href]):not([tabindex])`, Specificity{Classes: 2}},
		{`:where(#id).x:is(div,#a)`, Specificity{IDs: 1, Classes: 1}},
		{`*::before`, Specificity{Types: 1}},
	} {
		s := StyleSheet{}
		s.Add(tc.source+`{color:red}`, OriginAuthor, "")
		if got := s.Groups[0].Selectors[0].Specificity(); got != tc.want {
			t.Fatalf("%s = %#v want %#v", tc.source, got, tc.want)
		}
	}
	if (Specificity{IDs: 1}).Compare(Specificity{Classes: 100}) <= 0 {
		t.Fatal("specificity comparison is not lexicographic")
	}
}

func TestNthTokenGrammar(t *testing.T) {
	for css, want := range map[string]Nth{
		"OdD": {2, 1}, "+n": {1, 0}, "-n-2": {-1, -2}, "3n- 2": {3, -2},
		"-4N + 1": {-4, 1}, "n/**/+2": {1, 2}, "0": {0, 0}, `2\6e + 1`: {2, 1},
	} {
		nodes, _ := syntax.ParseComponentValues(css)
		if n, ok := ParseNth(nodes); !ok || n != want {
			t.Errorf("%q = %v, %v; want %v", css, n, ok, want)
		}
	}
	for _, css := range []string{"2 n", "+ n", "1.0n", "n 1", "n+ 1.5", "n- -2", "odd 1", "n + +3"} {
		nodes, _ := syntax.ParseComponentValues(css)
		if _, ok := ParseNth(nodes); ok {
			t.Errorf("accepted %q", css)
		}
	}
}

func TestAttributeSelectorComparison(t *testing.T) {
	for _, tc := range []struct {
		source, value string
		want          bool
	}{
		{"[title]", "", true}, {"[title='']", "present", false},
		{"[title^=ab i]", "ABc", true}, {"[title$=k i]", "aK", false},
		{"[title~=b]", "a\tb", true}, {"[title~=b]", "a\u00a0b", false},
	} {
		nodes, _ := syntax.ParseComponentValues(tc.source)
		s := SelectorList(nodes)[0]
		if s.Invalid || len(s.Parts) != 1 || s.Parts[0].Kind != SelectorAttribute || s.Parts[0].MatchesAttribute(tc.value) != tc.want {
			t.Errorf("%s against %q; want %v", tc.source, tc.value, tc.want)
		}
	}
}
