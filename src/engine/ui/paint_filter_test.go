package ui

import (
	"testing"
	"weak"
)

func TestCSSFilterIsolatesDescendantsAndMultipliesGroupOpacity(t *testing.T) {
	var man Manager
	root, group, child := testLayoutUI(100, 80), testLayoutUI(60, 40), testLayoutUI(10, 10)
	for _, u := range []*UI{root, group, child} {
		u.man = weak.Make(&man)
		u.ToPanel().EnableCSSPaint()
	}
	root.ToPanel().AddChild(group)
	group.ToPanel().AddChild(child)
	p := group.ToPanel()
	p.SetCSSFilterOpacity(1, true)
	entries := root.collectCSSPaint(nil, 0)
	if len(entries) != 1 || entries[0].ui != group || !entries[0].context {
		t.Fatalf("identity filter failed to isolate its painted subtree: %v", entries)
	}
	child.Layout().SetPositioning(PositioningAbsolute)
	if got := child.ToPanel().CSSAbsoluteContainingBlock(); got != p {
		t.Fatal("a static filtered ancestor did not establish an absolute containing block")
	}
	p.SetCSSFilterOpacity(.25, true)
	p.SetCSSOpacity(.5)
	s := p.paintState(false)
	if opacity, filtered := s.compositingOpacity(); !filtered || opacity != .125 || p.CSSOpacity() != .5 {
		t.Fatalf("group opacity = %g, filter present = %t, opacity property = %g", opacity, filtered, p.CSSOpacity())
	}
	child.ToPanel().InheritCSSFilter(p)
	if opacity, _ := child.ToPanel().paintState(false).compositingOpacity(); opacity != .25 {
		t.Fatalf("descendant inherited group opacity instead of the filter: %g", opacity)
	}
	p.SetCSSFilterOpacity(0, true)
	if entries := root.collectCSSPaint(nil, 0); len(entries) != 0 {
		t.Fatalf("zero opacity filter drew %d entries", len(entries))
	}
	p.SetCSSFilterOpacity(1, false)
	p.SetCSSOpacity(1)
	entries = root.collectCSSPaint(nil, 0)
	if len(entries) != 2 || entries[0].context || entries[1].context {
		t.Fatalf("removed filter still isolates a group or its inheriting child: %v", entries)
	}
}
