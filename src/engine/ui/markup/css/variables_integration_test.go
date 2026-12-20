package css

import (
	"kaijuengine.com/matrix"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestScopedVariablesThroughDocument(t *testing.T) {
	manager := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	manager.Host.WorkGroup().Init()
	doc := document.DocumentFromHTMLString(manager, `<section id="parent"><span id="child"></span></section><span id="outside"></span>`, nil, nil)
	var sheet style.StyleSheet
	sheet.Add(`
		:root{--gap:2px;--Gap:1in}
		section{--gap:4px}
		section:hover{--gap:8px}
		span{padding:var(--gap) var(--Gap)}
		#child::after{content:"";padding-left:var(--gap)}
	`, style.OriginAuthor, "test.css")
	doc.SetupStyle(sheet, manager.Host, Stylizer{})
	child, _ := doc.GetElementById("child")
	outside, _ := doc.GetElementById("outside")
	parent, _ := doc.GetElementById("parent")
	check := func(want matrix.Float) {
		t.Helper()
		for _, e := range []*document.Element{child, outside, child.Generated[1]} {
			if e == nil {
				t.Fatal("missing generated element")
			}
			if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) > 0 {
				t.Fatal(errs)
			}
		}
		if p := child.UI.Layout().Padding(); p.Y() != want || p.X() != 96 {
			t.Fatalf("child padding %v, want top %g and left 96", p, want)
		}
		if p := outside.UI.Layout().Padding().Y(); p != 2 {
			t.Fatalf("sibling inherited %g, want 2", p)
		}
		if p := child.Generated[1].UI.Layout().Padding().X(); p != want {
			t.Fatalf("generated padding %g, want %g", p, want)
		}
	}
	check(4)
	parent.UI.ExecuteEvent(ui.EventTypeEnter)
	check(8)
	parent.UI.ExecuteEvent(ui.EventTypeExit)
	check(4)
	doc.SetElementStyleProperty(parent, "--gap", "13px")
	check(13)
}

func TestVariablePriorityConditionsAndInvalidWinner(t *testing.T) {
	var s style.StyleSheet
	s.Add(`:root{--s:10px}#x{width:9px;width:var(--s);--s:bad!important}
		@media(min-width:800px){#x{--s:12px!important}}
		.a{--i:1px!important}.a{--i:2px}b{height:var(--i)}
	`, style.OriginAuthor, "")
	doc := document.NewHTML(`<b id="x" class="a" style="--s:8px"></b>`)
	e := doc.FindElementByTag("b")
	ctx := style.ConditionContext{Width: 700, MediaType: "screen"}
	z := Stylizer{Context: &ctx}
	for _, tc := range []struct {
		viewport float64
		width    string
	}{{700, "unset"}, {800, "12px"}, {799, "unset"}} {
		ctx.Width = tc.viewport
		rules := z.CollectElementRules(s, e, "")
		actual := map[string]string{}
		for _, r := range rules {
			actual[r.Property] = r.Values.CSS()
		}
		if actual["width"] != tc.width || actual["height"] != "1px" {
			t.Fatalf("width %g: %v", tc.viewport, actual)
		}
	}
}

func TestKeyframeVariablesAndConditions(t *testing.T) {
	var s style.StyleSheet
	s.Add(`:root{--n:1}.x{--n:.5}@keyframes fade{to{opacity:var(--n)}}
		@media(min-width:800px){@keyframes fade{to{opacity:1}}}`, style.OriginAuthor, "")
	doc := document.NewHTML(`<i class="x"></i>`)
	e := doc.FindElementByTag("i")
	ctx := style.ConditionContext{Width: 700}
	z := Stylizer{Context: &ctx}
	for _, tc := range []struct {
		w    float64
		want string
	}{{700, ".5"}, {800, "1"}} {
		ctx.Width = tc.w
		k := z.Animation(s, e, "fade")
		if k == nil || k.Frames[0].Rules[0].Values.CSS() != tc.want {
			t.Fatal(k)
		}
	}
}

func TestComputedBoxProperties(t *testing.T) {
	manager := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	manager.Host.WorkGroup().Init()
	doc := document.DocumentFromHTMLString(manager, "<section id=parent><div id=child></div></section>", nil, nil)
	var sheet style.StyleSheet
	sheet.Add("section{display:INLINE flex}div{display:inherit;border:8px hidden red;border-right:none}", style.OriginAuthor, "")
	doc.SetupStyle(sheet, manager.Host, Stylizer{})
	parent, _ := doc.GetElementById("parent")
	child, _ := doc.GetElementById("child")
	apply := func() {
		t.Helper()
		for _, e := range []*document.Element{parent, child} {
			if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) > 0 {
				t.Fatal(errs)
			}
		}
	}
	apply()
	if !child.UIPanel.IsFlex() || child.CSSDisplayName() != "inline-flex" || child.UIPanel.CSSDisplay() != ui.CSSDisplayInlineBlock {
		t.Fatalf("inherited display = %s", child.CSSDisplayName())
	}
	if widths := child.UIPanel.BorderSize(); widths.Horizontal() != 0 || widths.Vertical() != 0 || child.UIPanel.BorderStyle()[0] != ui.BorderStyleHidden || child.UIPanel.BorderColor()[0].R() != 1 {
		t.Fatalf("hidden border = %v, %v, %v", widths, child.UIPanel.BorderStyle(), child.UIPanel.BorderColor())
	}
	doc.SetElementStyleProperty(parent, "display", "grid block")
	apply()
	if !child.UIPanel.IsGrid() || child.CSSDisplayName() != "grid" || child.UIPanel.CSSDisplay() != ui.CSSDisplayBlock {
		t.Fatalf("updated display = %s", child.CSSDisplayName())
	}
}

func TestPositionedInlineDisplay(t *testing.T) {
	manager := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	manager.Host.WorkGroup().Init()
	doc := document.DocumentFromHTMLString(manager, "<section><span id=target></span></section>", nil, nil)
	doc.StandardsMode = true
	target, _ := doc.GetElementById("target")
	var sheet style.StyleSheet
	sheet.Add("span{display:inline-block;position:absolute}", style.OriginAuthor, "")
	doc.SetupStyle(sheet, manager.Host, Stylizer{})
	check := func(want string) {
		t.Helper()
		if errors := target.Stylizer.ProcessStyle(target.UI.Layout()); len(errors) > 0 {
			t.Fatal(errors)
		}
		if got := target.CSSDisplayName(); got != want {
			t.Fatalf("computed display %q, want %q", got, want)
		}
	}
	check("block")
	doc.SetElementStyleProperty(target, "display", "inline-flex")
	doc.SetElementStyleProperty(target, "position", "fixed")
	check("flex")
	if !target.UIPanel.IsFlex() {
		t.Fatal("fixed positioning discarded the inner flex layout")
	}
	doc.SetElementStyleProperty(target, "position", "relative")
	check("inline-flex")
}

func TestStructuralSelectorArguments(t *testing.T) {
	sel := "li:nth-child(2n + 1):not([title^=skip i], .muted), li:nth-last-child(1)"
	for i, yes := range matchNES(t, sel, "<ul><li></li> text <li></li><li title='SKIP-me'></li><li></li></ul>", "li") {
		// matchNES checks the first selector branch.
		if yes != (i == 0) {
			t.Fatalf("first branch matched child %d: %v", i+1, yes)
		}
	}
	got := matchNES(t, "li:nth-last-child(-n+2)", "<ul><li></li> text <li></li><li></li></ul>", "li")
	if len(got) != 3 || got[0] || !got[1] || !got[2] {
		t.Fatal(got)
	}
}

func BenchmarkRepeatedStyleApplication(b *testing.B) {
	manager := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	manager.Host.WorkGroup().Init()
	doc := document.DocumentFromHTMLString(manager, "<div class='card'><i id='art'></i></div>", nil, nil)
	var sheet style.StyleSheet
	sheet.Add(":root{--unit:4px}.card i{padding:var(--unit) 1rem;box-shadow:1px 2px currentColor,2px 1px red}.card:hover i{padding-left:1em}", style.OriginAuthor, "")
	doc.SetupStyle(sheet, manager.Host, Stylizer{})
	elm, _ := doc.GetElementById("art")
	b.ReportAllocs()
	for b.Loop() {
		doc.ApplyStyles()
		elm.Stylizer.ProcessPendingStyle(elm.UI.Layout())
	}
}
