/******************************************************************************/
/* parser_test.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package style

import "testing"

const testCSSNarrowTag = `.entry span { display: none; }`
const testCSSNarrowClass = `.entry .wide { display: none; }`
const testCSSChildClass = `.entry > .direct { display: none; }`
const testCSSCommaId = `#id1, #id2, #id3 { display: none; }`
const testCSSInputText = `input[type="text"] { display: none; }`
const testCSSNotClass = `button:not(.materialIcon) { display: none; }`
const testCSSNotId = `.idTile:not(#idBlocked) { display: none; }`
const testCSSVarDeclare = `:root { --ed-menu-bar-height: 24px; }
.test { height: var(--ed-menu-bar-height); }`
const testCSSVarInCalc = `:root { --ed-menu-bar-height: 24px; }
.test { height: calc(100% - var(--ed-menu-bar-height)); }`

// rule appears BEFORE its :root declaration (was broken with eager resolution).
const testCSSVarRuleBeforeRoot = `.test { height: var(--ed-menu-bar-height); }
:root { --ed-menu-bar-height: 24px; }`

// a later :root overriding a token must win for an earlier rule.
const testCSSVarLaterRootWins = `:root { --c: #aaaaaa; }
.x { color: var(--c); }
:root { --c: #111111; }`

// All four components of the custom property survive substitution.
const testCSSVarMultiToken = `:root { --pad: 1px 2px 3px 4px; }
.test { padding: var(--pad); }`

// var inside calc where the override comes after the rule.
const testCSSVarInCalcLaterRoot = `.test { height: calc(100% - var(--h)); }
:root { --h: 24px; }`

func TestParseNarrowTag(t *testing.T) {
	s := StyleSheet{}
	s.Add(testCSSNarrowTag, OriginAuthor, "")
	if len(s.Groups) != 1 {
		t.FailNow()
	}
	g := s.Groups[0]
	if len(g.Selectors) != 1 {
		t.FailNow()
	}
	sel := g.Selectors[0]
	if len(sel.Parts) != 3 {
		t.FailNow()
	}
	if sel.Parts[0].Name != "entry" {
		t.FailNow()
	}
	if sel.Parts[0].Kind != SelectorClass {
		t.FailNow()
	}
	if sel.Parts[1].Name != " " {
		t.FailNow()
	}
	if sel.Parts[1].Kind != CombinatorDescendant {
		t.FailNow()
	}
	if sel.Parts[2].Name != "span" {
		t.FailNow()
	}
	if sel.Parts[2].Kind != SelectorTag {
		t.FailNow()
	}
}

func TestParseNarrowClass(t *testing.T) {
	s := StyleSheet{}
	s.Add(testCSSNarrowClass, OriginAuthor, "")
	if len(s.Groups) != 1 {
		t.FailNow()
	}
	g := s.Groups[0]
	if len(g.Selectors) != 1 {
		t.FailNow()
	}
	sel := g.Selectors[0]
	if len(sel.Parts) != 3 {
		t.FailNow()
	}
	if sel.Parts[0].Name != "entry" {
		t.FailNow()
	}
	if sel.Parts[0].Kind != SelectorClass {
		t.FailNow()
	}
	if sel.Parts[1].Name != " " {
		t.FailNow()
	}
	if sel.Parts[1].Kind != CombinatorDescendant {
		t.FailNow()
	}
	if sel.Parts[2].Name != "wide" {
		t.FailNow()
	}
	if sel.Parts[2].Kind != SelectorClass {
		t.FailNow()
	}
}

func TestParseChildClass(t *testing.T) {
	s := StyleSheet{}
	s.Add(testCSSChildClass, OriginAuthor, "")
	if len(s.Groups) != 1 {
		t.FailNow()
	}
	g := s.Groups[0]
	if len(g.Selectors) != 1 {
		t.FailNow()
	}
	sel := g.Selectors[0]
	if len(sel.Parts) != 3 {
		t.Fatalf("expected 3 selector parts, got %d: %#v", len(sel.Parts), sel.Parts)
	}
	if sel.Parts[0].Name != "entry" || sel.Parts[0].Kind != SelectorClass {
		t.FailNow()
	}
	if sel.Parts[1].Name != ">" || sel.Parts[1].Kind != CombinatorChild {
		t.Fatalf("expected child combinator, got %#v", sel.Parts[1])
	}
	if sel.Parts[2].Name != "direct" || sel.Parts[2].Kind != SelectorClass {
		t.FailNow()
	}
}

func TestParseCommaIds(t *testing.T) {
	s := StyleSheet{}
	s.Add(testCSSCommaId, OriginAuthor, "")
	if len(s.Groups) != 3 {
		t.FailNow()
	}
	for i := range s.Groups {
		if len(s.Groups[i].Rules) != 1 {
			t.FailNow()
		}
		if s.Groups[i].Rules[0].Property != "display" {
			t.FailNow()
		}
		if len(s.Groups[i].Rules[0].Values) != 1 {
			t.FailNow()
		}
		if s.Groups[i].Rules[0].Values[0].Str != "none" {
			t.FailNow()
		}
	}
}

func TestParseTextSubType(t *testing.T) {
	s := StyleSheet{}
	s.Add(testCSSInputText, OriginAuthor, "")
	if len(s.Groups) != 1 {
		t.FailNow()
	}
	if len(s.Groups[0].Selectors) != 1 {
		t.FailNow()
	}
	if len(s.Groups[0].Selectors[0].Parts) != 2 {
		t.FailNow()
	}
	p := s.Groups[0].Selectors[0].Parts
	if p[0].Name != "input" {
		t.FailNow()
	}
	if p[1].Name != "type" {
		t.FailNow()
	}
	if p[1].Operator != "=" || p[1].Value != "text" {
		t.FailNow()
	}
}

func TestParseNotFunction(t *testing.T) {
	s := StyleSheet{}
	s.Add(testCSSNotClass, OriginAuthor, "")
	if len(s.Groups) != 1 {
		t.FailNow()
	}
	if len(s.Groups[0].Selectors) != 1 {
		t.FailNow()
	}
	p := s.Groups[0].Selectors[0].Parts
	if len(p) != 2 {
		t.Fatalf("expected selector to have 2 parts, got %d", len(p))
	}
	if p[0].Name != "button" || p[0].Kind != SelectorTag {
		t.FailNow()
	}
	if p[1].Name != "not" || p[1].Kind != SelectorPseudoFunction {
		t.FailNow()
	}
	expectedArgs := []string{".", "materialIcon"}
	if len(p[1].Args) != len(expectedArgs) {
		t.Fatalf("expected %d :not args, got %d: %#v", len(expectedArgs), len(p[1].Args), p[1].Args)
	}
	for i := range expectedArgs {
		if p[1].Args[i] != expectedArgs[i] {
			t.Fatalf("expected arg %d to be %q, got %q", i, expectedArgs[i], p[1].Args[i])
		}
	}
}

func TestParseNotFunctionId(t *testing.T) {
	s := StyleSheet{}
	s.Add(testCSSNotId, OriginAuthor, "")
	if len(s.Groups) != 1 {
		t.Fatalf("expected 1 group, got %d: %#v", len(s.Groups), s.Groups)
	}
	if len(s.Groups[0].Selectors) != 1 {
		t.Fatalf("expected 1 selector, got %d: %#v", len(s.Groups[0].Selectors), s.Groups[0].Selectors)
	}
	p := s.Groups[0].Selectors[0].Parts
	if len(p) != 2 {
		t.Fatalf("expected selector to have 2 parts, got %d", len(p))
	}
	expectedArgs := []string{"#idBlocked"}
	if len(p[1].Args) != len(expectedArgs) {
		t.Fatalf("expected %d :not args, got %d: %#v", len(expectedArgs), len(p[1].Args), p[1].Args)
	}
	for i := range expectedArgs {
		if p[1].Args[i] != expectedArgs[i] {
			t.Fatalf("expected arg %d to be %q, got %q in %#v", i, expectedArgs[i], p[1].Args[i], p[1].Args)
		}
	}
}

func TestVariablesResolveAfterCascade(t *testing.T) {
	for _, tc := range []struct {
		css, property, want string
		count               int
	}{
		{testCSSVarDeclare, "height", "24px", 1},
		{testCSSVarRuleBeforeRoot, "height", "24px", 1},
		{testCSSVarLaterRootWins, "color", "#111111", 1},
		{testCSSVarMultiToken, "padding", "1px 2px 3px 4px", 4},
		{testCSSVarInCalc, "height", "calc(100% - 24px)", 1},
		{testCSSVarInCalcLaterRoot, "height", "calc(100% - 24px)", 1},
	} {
		var s StyleSheet
		s.Add(tc.css, OriginAuthor, "")
		var root []Rule
		var use Rule
		for _, g := range s.Groups {
			for _, r := range g.Rules {
				if g.Selectors[0].Parts[0].Name == "root" {
					root = append(root, r)
				} else {
					use = r
				}
			}
		}
		r := use.Resolve(CascadeVariables(nil, root))
		if r.Property != tc.property || r.Values.CSS() != tc.want || len(r.Values) != tc.count {
			t.Errorf("%s: got %s %q (%d components)", tc.css, r.Property, r.Values.CSS(), len(r.Values))
		}
	}
}
