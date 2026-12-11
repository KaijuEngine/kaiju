package css

import (
	"testing"

	"kaijuengine.com/engine/ui/markup/css/pseudos"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func matchNES(t *testing.T, selector, html, tag string) []bool {
	t.Helper()
	s := style.StyleSheet{}
	s.Add(selector+`{color:red}`, style.OriginAuthor, "")
	root := document.NewHTML(html)
	var out []bool
	for _, e := range root.FindElementsByTag(tag) {
		_, ok := pseudos.Match(e, e, s.Groups[0].Selectors[0], "")
		out = append(out, ok)
	}
	return out
}

func TestNESAncestorStateIsNotTargetState(t *testing.T) {
	got := matchNES(t, `.parent:hover span`, `<div class="parent"><span>A</span></div>`, "span")
	if got[0] {
		t.Fatal("unobserved ancestor hover was incorrectly bound to target state")
	}
	// A structural source predicate remains matchable; checked is read at source.
	got = matchNES(t, `.parent:first-child span`, `<div class="parent"><span>A</span></div>`, "span")
	if !got[0] {
		t.Fatal("structural ancestor predicate was rejected")
	}
}

func TestNESPseudoNeverStylesOwner(t *testing.T) {
	got := matchNES(t, `button::after`, `<button>A</button>`, "button")
	if got[0] {
		t.Fatal("pseudo-element selector matched authored owner")
	}
	got = matchNES(t, `*`, `<button>A</button>`, "button")
	if !got[0] {
		t.Fatal("universal selector does not match authored element")
	}
}

func TestNESBooleanAttributeNegation(t *testing.T) {
	got := matchNES(t, `a:not([href]):not([tabindex])`, `<a>one</a><a href="">two</a><a tabindex="">three</a>`, "a")
	if len(got) != 3 || !got[0] || got[1] || got[2] {
		t.Fatalf("attribute presence lost: %v", got)
	}
	for _, sel := range []string{`[type=button]`, `[type='button']`, `[type="button"]`} {
		got := matchNES(t, sel, `<input type="button"><input>`, "input")
		if len(got) != 2 || !got[0] || got[1] {
			t.Fatalf("%s matches=%v", sel, got)
		}
	}
	got = matchNES(t, `[missing=""]`, `<a></a>`, "a")
	if got[0] {
		t.Fatal("missing attribute equals empty value")
	}
}

func TestNESAdjacentSibling(t *testing.T) {
	for _, tc := range []struct {
		selector, markup string
		want             bool
	}{
		{`.nes-checkbox:checked+span`, `<div><input class="nes-checkbox" type="checkbox" checked><!--x--> text<span>A</span></div>`, true},
		{`.nes-checkbox:checked + span`, `<div><input class="nes-checkbox" type="checkbox" checked><b></b><span>A</span></div>`, false},
		{`.nes-checkbox:checked~span`, `<div><input class="nes-checkbox" type="checkbox" checked><b></b><span>A</span></div>`, true},
		{`.nes-checkbox:checked+span`, `<div><input class="nes-checkbox" type="checkbox"><span>A</span></div>`, false},
	} {
		if got := matchNES(t, tc.selector, tc.markup, "span"); len(got) != 1 || got[0] != tc.want {
			t.Fatalf("%s on %s got=%v want=%v", tc.selector, tc.markup, got, tc.want)
		}
	}
}
