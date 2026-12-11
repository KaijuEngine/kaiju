/******************************************************************************/
/* html_element_layout_stylizer_test.go                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
)

type styleDiffTestProperty struct {
	key    string
	impact StyleImpact
}

func (p styleDiffTestProperty) Key() string { return p.key }
func (p styleDiffTestProperty) Process(*ui.Panel, *Element, style.Values, *engine.Host) error {
	return nil
}
func (p styleDiffTestProperty) Sort() int                { return 0 }
func (p styleDiffTestProperty) StyleImpact() StyleImpact { return p.impact }

func withStyleDiffProperties(t *testing.T) {
	t.Helper()
	previous := LinkedPropertyMap
	LinkedPropertyMap = map[string]CSSProperty{
		"width":        styleDiffTestProperty{key: "width", impact: StyleImpactLayout},
		"border":       styleDiffTestProperty{key: "border", impact: StyleImpactLayout},
		"border-color": styleDiffTestProperty{key: "border-color", impact: StyleImpactPaint},
		"color":        styleDiffTestProperty{key: "color", impact: StyleImpactPaint},
	}
	t.Cleanup(func() { LinkedPropertyMap = previous })
}

func testComputedRule(property string, values ...string) style.Rule {
	r := style.Rule{Property: property, Values: make(style.Values, len(values))}
	for i := range values {
		r.Values[i].Str = values[i]
	}
	return r
}

func TestNESSourceEqualityPreservesCascadeMetadata(t *testing.T) {
	base := testComputedRule("color", "red")
	for _, mutate := range []func(*style.Rule){func(r *style.Rule) { r.Important = true }, func(r *style.Rule) { r.Origin = style.OriginUserAgent }, func(r *style.Rule) { r.Inline = true }, func(r *style.Rule) { r.Specificity.IDs = 1 }, func(r *style.Rule) { r.SourceOrder = 2 }} {
		next := base.Clone()
		mutate(&next)
		if sourceRuleListsEqual([]style.Rule{base}, []style.Rule{next}) {
			t.Fatalf("cascade metadata change ignored: %+v", next)
		}
	}
}

func TestComputedRuleDiffIgnoresIdenticalLayoutRules(t *testing.T) {
	withStyleDiffProperties(t)
	previous := []style.Rule{
		testComputedRule("width", "100px"),
		testComputedRule("border-color", "red"),
	}
	next := []style.Rule{
		testComputedRule("width", "100px"),
		testComputedRule("border-color", "blue"),
	}

	layoutChanged, paintChanged := computedRuleDiff(previous, next)
	if layoutChanged {
		t.Fatal("color-only computed change should not affect layout")
	}
	if !paintChanged {
		t.Fatal("color-only computed change should affect paint")
	}
}

func TestComputedRuleDiffDetectsLayoutValueChange(t *testing.T) {
	withStyleDiffProperties(t)
	previous := []style.Rule{testComputedRule("width", "100px")}
	next := []style.Rule{testComputedRule("width", "120px")}

	layoutChanged, _ := computedRuleDiff(previous, next)
	if !layoutChanged {
		t.Fatal("changed computed width should affect layout")
	}
}

func TestComputedRuleDiffTreatsBorderShorthandColorAsPaint(t *testing.T) {
	withStyleDiffProperties(t)
	for _, side := range []string{"top", "right", "bottom", "left"} {
		key := "border-" + side + "-color"
		LinkedPropertyMap[key] = styleDiffTestProperty{key: key, impact: StyleImpactPaint}
	}
	previous := style.Inline("border:1px solid red")[0].AppendLonghands(nil)
	next := style.Inline("border:1px solid blue")[0].AppendLonghands(nil)

	layoutChanged, paintChanged := computedRuleDiff(previous, next)
	if layoutChanged {
		t.Fatal("border shorthand color-only change should not affect layout")
	}
	if !paintChanged {
		t.Fatal("border shorthand color-only change should affect paint")
	}
}

func TestComputedRuleDiffIdenticalRulesDoNothing(t *testing.T) {
	withStyleDiffProperties(t)
	computed := []style.Rule{
		testComputedRule("width", "100px"),
		testComputedRule("color", "red"),
	}

	layoutChanged, paintChanged := computedRuleDiff(computed, style.CloneRules(computed))
	if layoutChanged || paintChanged {
		t.Fatalf("identical computed rules changed layout=%t paint=%t", layoutChanged, paintChanged)
	}
}
