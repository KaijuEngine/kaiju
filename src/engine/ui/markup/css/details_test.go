package css

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	_ "kaijuengine.com/engine/ui/markup/css/properties"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestDetailsDisclosure(t *testing.T) {
	host := engine.NewHost("details", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	man := &ui.Manager{Host: host}
	man.Group.Attach(host)
	doc := document.DocumentFromHTMLStringWithMode(man, `<details id="menu">
		<div id="lead">Before summary</div><summary id="toggle">Menu</summary>
		<nav id="links"><a id="home" href="#home">Home</a></nav><summary id="second">Extra</summary>
		<div id="author-hidden"></div><details id="nested"><summary>More</summary><button id="nested-button">More</button></details>
		</details><div id="indicator"></div><button id="next">Next</button>`, "", nil, nil, true)
	styleSheet := style.StyleSheet{}
	styleSheet.Add(`nav{display:flex} #author-hidden,#indicator{display:none} details[open]+#indicator{display:block}
		summary:focus-visible{opacity:.75} summary:focus-visible ~ nav{opacity:.5}`, style.OriginAuthor, "")
	doc.SetupStyle(styleSheet, host, Stylizer{})
	element := func(id string) *document.Element {
		t.Helper()
		e, ok := doc.GetElementById(id)
		if !ok {
			t.Fatal("missing element", id)
		}
		return e
	}
	menu, toggle := element("menu"), element("toggle")
	assertOpen := func(want bool) {
		t.Helper()
		if got := menu.HasAttribute("open"); got != want {
			t.Fatalf("details open=%v, want %v", got, want)
		}
		for _, id := range []string{"toggle", "lead", "links", "home", "second", "author-hidden", "nested-button", "indicator"} {
			e := element(id)
			if errs := e.Stylizer.ProcessPendingStyle(e.UI.Layout()); len(errs) != 0 {
				t.Fatal(errs)
			}
			wantVisible := id == "toggle" || want && id != "author-hidden" && id != "nested-button"
			if e.UI.IsActive() != wantVisible {
				t.Errorf("%s active=%v at open=%v", id, e.UI.IsActive(), want)
			}
		}
	}
	press := func(key string) {
		t.Helper()
		if err := doc.HandleKey(key); err != nil {
			t.Fatal(err)
		}
	}
	assertOpen(false)
	press("Tab")
	if doc.FocusedUI() != toggle.UI {
		t.Fatal("Tab did not reach the disclosure")
	}
	assertKeyboardFocus := func(want bool) {
		t.Helper()
		if toggle.IsFocusVisible() != want || toggle.Stylizer.HasRule("opacity") != want || element("links").Stylizer.HasRule("opacity") != want {
			t.Fatalf("focus-visible and sibling selector did not reflect keyboard focus=%v", want)
		}
	}
	assertKeyboardFocus(true)
	press("Tab")
	if doc.FocusedUI() != element("next").UI {
		t.Fatal("Tab entered the closed disclosure")
	}
	toggle.UI.ExecuteEvent(ui.EventTypeDown)
	toggle.UI.ExecuteEvent(ui.EventTypeClick)
	assertOpen(true)
	assertKeyboardFocus(false)
	if doc.FocusedUI() != toggle.UI {
		t.Fatal("click did not focus the disclosure")
	}
	element("second").UI.ExecuteEvent(ui.EventTypeClick)
	assertOpen(true)
	press("Tab")
	if doc.FocusedUI() != element("home").UI {
		t.Fatal("Tab skipped the open navigation")
	}
	press("Shift+Tab")
	assertKeyboardFocus(true)
	press("Space")
	assertOpen(false)
	press("Enter")
	assertOpen(true)
	doc.FocusElement(element("home"))
	menu.RemoveAttribute("open")
	assertOpen(false)
	if doc.FocusedUI() != nil {
		t.Fatal("closing the menu kept focus in its hidden content")
	}
	menu.SetAttribute("open", "false")
	assertOpen(true) // open is a boolean HTML attribute; its presence counts.
}

func TestDefaultSummaryAfterReparent(t *testing.T) {
	host := engine.NewHost("default summary", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	man := &ui.Manager{Host: host}
	man.Group.Attach(host)
	doc := document.DocumentFromHTMLStringWithMode(man, `<details id="first"><div id="content"></div></details>
		<details id="second" open><summary id="summary">Menu</summary></details>`, "", nil, nil, true)
	sheet := style.StyleSheet{}
	sheet.Add("details > summary:first-of-type{display:list-item;list-style-type:disclosure-closed;list-style-position:inside}", style.OriginUserAgent, "")
	doc.SetupStyle(sheet, host, Stylizer{})
	first, _ := doc.GetElementById("first")
	second, _ := doc.GetElementById("second")
	content, _ := doc.GetElementById("content")
	summary, _ := doc.GetElementById("summary")
	fallback := first.UIPanel.Child(0)
	if count := len(doc.GetElementsByTagName("summary")); count != 1 || fallback.ToPanel().Child(0).ToLabel().Text() != "Details" {
		t.Fatalf("expected private default label and one DOM summary, got %d DOM summaries", count)
	}
	fallback.ExecuteEvent(ui.EventTypeClick)
	if !first.HasAttribute("open") || !content.UI.IsActive() || doc.FocusedUI() != first.UI {
		t.Fatal("default summary click did not open details")
	}
	if err := doc.HandleKey("Space"); err != nil || first.HasAttribute("open") {
		t.Fatal("default summary Space did not close details", err)
	}
	doc.ChangeElementParent(summary, first)
	if first.UIPanel.Child(0) != summary.UI || !fallback.Entity().IsDestroyed() {
		t.Fatal("authored summary did not replace the default in the first visual slot")
	}
	if summary.CSSDisplayName() != "list-item" {
		t.Fatalf("UA summary display = %q", summary.CSSDisplayName())
	}
	summary.UI.ExecuteEvent(ui.EventTypeClick)
	if !content.UI.IsActive() || doc.FocusedUI() != summary.UI {
		t.Fatal("moved summary did not control its new details")
	}
	second.UIPanel.Child(0).ExecuteEvent(ui.EventTypeClick)
	if second.HasAttribute("open") || !first.HasAttribute("open") {
		t.Fatal("former details did not acquire an independent default summary")
	}
}
