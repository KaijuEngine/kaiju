package document

import (
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/platform/windowing"
)

// restyleRecorder is a Stylizer that only records what a document restyles.
type restyleRecorder struct {
	elements []*Element
	full     int
}

func (r *restyleRecorder) ApplyStyles(style.StyleSheet, *Document) { r.full++ }

func (r *restyleRecorder) ApplyElementStyles(_ style.StyleSheet, _ *Document, elm *Element) {
	r.elements = append(r.elements, elm)
}

func newRestyleLuaDocument(t *testing.T, html, css string) (*Document, *restyleRecorder) {
	t.Helper()
	doc := newLuaDOMDocument(t, html)
	rec := &restyleRecorder{}
	doc.style.Add(css, style.OriginAuthor, "")
	doc.stylizer = rec
	doc.ApplyStyles()
	return doc, rec
}

func TestLuaAttributeChangesRestyleWhatTheyAffect(t *testing.T) {
	doc, rec := newRestyleLuaDocument(t, `<div id="list"><div id="row"><span id="label"></span></div><div id="next"></div></div>`,
		`.open span { color: red } .picked + div { color: red } [title] { color: red }`)
	tree := func(ids ...string) []*Element {
		var out []*Element
		var walk func(*Element)
		walk = func(e *Element) {
			out = append(out, e)
			for _, c := range e.Children {
				walk(c)
			}
		}
		for _, id := range ids {
			e, _ := doc.GetElementById(id)
			walk(e)
		}
		return out
	}
	for _, c := range []struct {
		script string
		want   []*Element
	}{
		{`row:setAttribute("class", "open")`, tree("row")},
		{`row:setAttribute("class", "open")`, nil},
		{`row:setAttribute("class", "unused")`, tree("row")},
		{`row:setAttribute("class", "picked")`, tree("row", "next")},
		{`row:removeAttribute("class")`, tree("row", "next")},
		{`row:removeAttribute("class")`, nil},
		{`row:setAttribute("data-unused", "1")`, tree("row")},
		{`row:setAttribute("title", "x")`, tree("row")},
	} {
		rec.elements, rec.full = nil, 0
		runLuaScript(t, doc, `local row = document:getElementById("row")
`+c.script+`
result = true`)
		if rec.full != 0 || !slices.Equal(rec.elements, c.want) {
			t.Fatalf("%s: restyled %d elements and the document %d times, want %d elements", c.script, len(rec.elements), rec.full, len(c.want))
		}
	}
}

func TestRestyleOutsideTheDocumentCoversDocument(t *testing.T) {
	doc, rec := newRestyleLuaDocument(t, `<div id="row"></div>`, `.open { color: red }`)
	detached := &Element{Data: "div"}
	rec.elements, rec.full = nil, 0
	doc.SetElementClasses(detached, "open")
	if rec.full != 1 || len(rec.elements) != 0 {
		t.Fatalf("restyled %d elements and the document %d times, want the document once", len(rec.elements), rec.full)
	}
}

func TestQueuedReflowAfterHostChange(t *testing.T) {
	newHost := func() *engine.Host {
		h := engine.NewHost("reflow", nil, assets.NewMockDB(nil))
		h.Window = windowing.NewHeadless(800, 600)
		return h
	}
	a, b := newHost(), newHost()
	var d Document
	rec := &restyleRecorder{}
	d.SetupStyle(style.StyleSheet{}, a, rec)
	a.Window.OnResize.Execute()
	d.SetupStyle(style.StyleSheet{}, b, rec)
	a.Update(0)
	if rec.full != 2 {
		t.Errorf("old host applied styles again, got %d applications", rec.full)
	}
	b.Window.OnDisplayScaleChanged.Execute()
	b.Update(0)
	if rec.full != 3 {
		t.Errorf("new host should reflow once, got %d applications", rec.full)
	}
	b.Window.OnResize.Execute()
	d.Destroy()
	b.Update(0)
}
