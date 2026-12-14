/******************************************************************************/
/* html_rule_sets_test.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document_test

import (
	"testing"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

const ruleSetTestCSS = `.a { width: 10px; border: 1px solid red; }
.a:hover { background-color: blue; }
.b { width: 20px; }`

// ruleSetTestDocument returns a document with two elements of class a and
// one of class b.
func ruleSetTestDocument(t *testing.T) (d *document.Document, a1, a2, b *document.Element) {
	t.Helper()
	d = eventDocument(t, `<div id="a1" class="a"></div><div id="a2" class="a"></div><div id="b" class="b"></div>`, ruleSetTestCSS)
	a1, _ = d.GetElementById("a1")
	a2, _ = d.GetElementById("a2")
	b, _ = d.GetElementById("b")
	return d, a1, a2, b
}

func sameRuleList(a, b []style.Rule) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func hasRule(rules []style.Rule, property string) bool {
	for i := range rules {
		if rules[i].Property == property {
			return true
		}
	}
	return false
}

func TestElementsWithIdenticalRulesShareComputedStyles(t *testing.T) {
	_, a1, a2, b := ruleSetTestDocument(t)
	if a1.RuleSetForTest() != a2.RuleSetForTest() {
		t.Fatal("elements with identical rules do not share a rule set")
	}
	if a1.RuleSetForTest() == b.RuleSetForTest() {
		t.Fatal("elements with different rules share a rule set")
	}
	idle := a2.ComputedRulesForTest()
	if !sameRuleList(a1.ComputedRulesForTest(), idle) {
		t.Fatal("elements with identical rules do not share computed rules")
	}
	if !hasRule(idle, "border-top-color") || hasRule(idle, "background-color") {
		t.Fatalf("unexpected computed rules for .a: %v", idle)
	}

	// A pseudo-class state belongs to the element, not to the shared rules.
	a1.UI.ExecuteEvent(ui.EventTypeEnter)
	hovered := a1.ComputedRulesForTest()
	if !hasRule(hovered, "background-color") {
		t.Fatal("hovering did not apply the :hover rule")
	}
	if got := a2.ComputedRulesForTest(); !sameRuleList(got, idle) || hasRule(got, "background-color") {
		t.Fatal("hovering one element changed the computed rules of another sharing its rules")
	}

	// Every state is computed once, then reused.
	a1.UI.ExecuteEvent(ui.EventTypeExit)
	if !sameRuleList(a1.ComputedRulesForTest(), idle) {
		t.Fatal("leaving hover did not return to the shared idle computed rules")
	}
	a2.UI.ExecuteEvent(ui.EventTypeEnter)
	if !sameRuleList(a2.ComputedRulesForTest(), hovered) {
		t.Fatal("a second element's hover state was computed again instead of shared")
	}
}

func TestRuleChangesMoveElementsToOtherRuleSets(t *testing.T) {
	d, a1, a2, b := ruleSetTestDocument(t)
	idle := a1.ComputedRulesForTest()

	d.SetElementClasses(a2, "b")
	if a2.RuleSetForTest() != b.RuleSetForTest() || !sameRuleList(a2.ComputedRulesForTest(), b.ComputedRulesForTest()) {
		t.Fatal("an element given class b does not share the rules of the other .b element")
	}
	if !sameRuleList(a1.ComputedRulesForTest(), idle) {
		t.Fatal("another element's class change replaced unchanged computed rules")
	}

	d.SetElementStyleProperty(a1, "width", "30px")
	if a1.RuleSetForTest() == b.RuleSetForTest() {
		t.Fatal("an element with an inline style shares the rules of an element without one")
	}
	if values := ruleValues(a1.ComputedRulesForTest(), "width"); values.CSS() != "30px" {
		t.Fatalf("width with an inline style is %q, want 30px", values.CSS())
	}
	if values := ruleValues(b.ComputedRulesForTest(), "width"); values.CSS() != "20px" {
		t.Fatalf("an inline style on another element changed width to %q", values.CSS())
	}
}

func TestAddRuleLeavesSharedRulesUnchanged(t *testing.T) {
	_, a1, a2, _ := ruleSetTestDocument(t)
	shared := len(a2.ComputedRulesForTest())
	a1.Stylizer.AddRule(style.Rule{Property: "color", Values: style.ParseValues("red")})
	if !hasRule(a1.ComputedRulesForTest(), "color") {
		t.Fatal("the added rule does not apply")
	}
	if a1.RuleSetForTest() == a2.RuleSetForTest() {
		t.Fatal("an element with an added rule still shares its old rule set")
	}
	if got := a2.ComputedRulesForTest(); len(got) != shared || hasRule(got, "color") || a2.Stylizer.HasRule("color") {
		t.Fatal("adding a rule to one element changed another that shared its rules")
	}
}

func ruleValues(rules []style.Rule, property string) style.Values {
	for i := range rules {
		if rules[i].Property == property {
			return rules[i].Values
		}
	}
	return nil
}
