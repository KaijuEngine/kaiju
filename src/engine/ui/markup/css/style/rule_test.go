/******************************************************************************/
/* rule_test.go                                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package style

import (
	"reflect"
	"testing"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

func TestRuleInvokeMatchesComposedState(t *testing.T) {
	state := RuleInvokeHover.With(RuleInvokeActive)
	if !RuleInvokeHover.Matches(state) {
		t.Fatal("hover should match hover+active state")
	}
	if !RuleInvokeActive.Matches(state) {
		t.Fatal("active should match hover+active state")
	}
	if !state.Matches(state) {
		t.Fatal("combined rule should match the exact combined state")
	}
	if RuleInvokeFocus.Matches(state) {
		t.Fatal("focus should not match hover+active state")
	}
}

func TestCloneRulesDoesNotShareValues(t *testing.T) {
	original := []Rule{{
		Property:   "color",
		Invocation: RuleInvokeHover,
		Values: Values{{
			Str:      "rgb",
			Children: ParseValues("1,2,3"),
		}},
	}}
	cloned := CloneRules(original)
	cloned[0].Invocation = cloned[0].Invocation.With(RuleInvokeActive)
	cloned[0].Values[0].Children[0].Str = "9"

	if original[0].Invocation != RuleInvokeHover {
		t.Fatal("clone changed original invocation")
	}
	if original[0].Values[0].Children[0].Str != "1" {
		t.Fatal("clone shared property value args with original")
	}
}

// TestRuleIdenticalComparesEveryField guards that Identical keeps up with new
// Rule and Value fields: rules that differ in any field must not be shared.
func TestRuleIdenticalComparesEveryField(t *testing.T) {
	base := func() Rule {
		return Rule{Property: "width", RawValue: "calc(1px + 2px)", Values: ParseValues("calc(1px + 2px) solid")}
	}
	ruleChanges := map[string]func(*Rule){
		"Origin":       func(r *Rule) { r.Origin = OriginUser },
		"Inline":       func(r *Rule) { r.Inline = true },
		"Specificity":  func(r *Rule) { r.Specificity.Classes = 1 },
		"SourceOrder":  func(r *Rule) { r.SourceOrder = 1 },
		"SourceAsset":  func(r *Rule) { r.SourceAsset = "a.css" },
		"Declaration":  func(r *Rule) { r.Declaration = 1 },
		"Span":         func(r *Rule) { r.Span.End = 1 },
		"Variable":     func(r *Rule) { r.Variable = true },
		"Invalid":      func(r *Rule) { r.Invalid = true },
		"RawValue":     func(r *Rule) { r.RawValue = "3px" },
		"Important":    func(r *Rule) { r.Important = true },
		"Property":     func(r *Rule) { r.Property = "height" },
		"Values":       func(r *Rule) { r.Values = ParseValues("calc(1px + 2px)") },
		"Invocation":   func(r *Rule) { r.Invocation = RuleInvokeHover },
		"Sort":         func(r *Rule) { r.Sort = 1 },
		"SelfDestruct": func(r *Rule) { r.SelfDestruct = true },
	}
	valueChanges := map[string]func(*Value){
		"Kind":     func(v *Value) { v.Kind = syntax.Ident },
		"Str":      func(v *Value) { v.Str = "min" },
		"Raw":      func(v *Value) { v.Raw = "CALC(1px + 2px)" },
		"Unit":     func(v *Value) { v.Unit = "em" },
		"Num":      func(v *Value) { v.Num = 1 },
		"Children": func(v *Value) { v.Children = ParseValues("1px + 3px") },
		"gap":      func(v *Value) { v.gap = "  " },
		// A prepared calc() result is derived from Children (see the
		// standalone computed length case below).
		"calc": func(v *Value) { v.calc = nil },
	}
	for field, change := range ruleChanges {
		a, b := base(), base()
		if !a.Identical(&b) {
			t.Fatal("separately built identical rules are not Identical")
		}
		change(&b)
		if a.Identical(&b) {
			t.Errorf("rules differing in %s are Identical", field)
		}
	}
	for field, change := range valueChanges {
		a, b := base(), base()
		change(&b.Values[0])
		if identical := a.Identical(&b); identical != (field == "calc") {
			t.Errorf("rules whose first value differs in %s: Identical = %t", field, identical)
		}
	}
	for _, typ := range []reflect.Type{reflect.TypeFor[Rule](), reflect.TypeFor[Value]()} {
		for field := range typ.Fields() {
			_, isRule := ruleChanges[field.Name]
			_, isValue := valueChanges[field.Name]
			if typ == reflect.TypeFor[Rule]() && !isRule || typ == reflect.TypeFor[Value]() && !isValue {
				t.Errorf("%s.%s is not covered: compare it in Identical and add it here", typ.Name(), field.Name)
			}
		}
	}
	var a, b Value
	a.SetComputedLength(PixelLength(1))
	b.SetComputedLength(PixelLength(2))
	if (Values{a}).Identical(Values{b}) {
		t.Error("standalone computed lengths with different results are Identical")
	}
}
