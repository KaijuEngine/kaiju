package css

import (
	"reflect"
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

// scopeRecorder is a Stylizer that records the elements a document restyles
// one at a time and how often it restyles the whole document.
type scopeRecorder struct {
	Stylizer
	restyled []*document.Element
	full     int
}

func (r *scopeRecorder) ApplyStyles(s style.StyleSheet, doc *document.Document) {
	r.full++
	r.Stylizer.ApplyStyles(s, doc)
}

func (r *scopeRecorder) ApplyElementStyles(s style.StyleSheet, doc *document.Document, elm *document.Element) {
	r.restyled = append(r.restyled, elm)
	r.Stylizer.ApplyElementStyles(s, doc, elm)
}

type restyleScene struct {
	t     *testing.T
	doc   *document.Document
	sheet style.StyleSheet
	rec   *scopeRecorder
}

func newRestyleScene(t *testing.T, html, css string) *restyleScene {
	t.Helper()
	man := &ui.Manager{Host: &engine.Host{Window: &windowing.Window{}}}
	man.Host.WorkGroup().Init()
	s := &restyleScene{t: t, doc: document.DocumentFromHTMLString(man, html, nil, nil), rec: &scopeRecorder{}}
	s.sheet.Add(css, style.OriginAuthor, "restyle-test")
	s.doc.SetupStyle(s.sheet, man.Host, s.rec)
	s.process()
	return s
}

func (s *restyleScene) elm(id string) *document.Element {
	s.t.Helper()
	e, ok := s.doc.GetElementById(id)
	if !ok {
		s.t.Fatalf("no element %q", id)
	}
	return e
}

// process lays out pending style changes as a frame would.
func (s *restyleScene) process() {
	s.t.Helper()
	for _, e := range s.doc.Elements {
		if errs := e.Stylizer.ProcessPendingStyle(e.UI.Layout()); len(errs) != 0 {
			s.t.Fatal(errs)
		}
		if errs := e.Stylizer.ProcessStyle(e.UI.Layout()); len(errs) != 0 {
			s.t.Fatal(errs)
		}
	}
}

// matched returns the rules every element and its generated boxes match.
func (s *restyleScene) matched() map[*document.Element][3][]style.Rule {
	out := map[*document.Element][3][]style.Rule{}
	for _, e := range s.doc.Elements {
		out[e] = [3][]style.Rule{
			s.rec.CollectElementRules(s.sheet, e, ""),
			s.rec.CollectElementRules(s.sheet, e, "before"),
			s.rec.CollectElementRules(s.sheet, e, "after"),
		}
	}
	return out
}

// expect runs change and checks the document restyled exactly the trees
// of roots one element at a time, or the whole document when roots is nil,
// and that no element left alone matches different rules than before.
func (s *restyleScene) expect(change func(), roots ...*document.Element) {
	s.t.Helper()
	before := s.matched()
	s.rec.restyled, s.rec.full = nil, 0
	change()
	if roots == nil {
		if s.rec.full != 1 || len(s.rec.restyled) != 0 {
			s.t.Fatalf("restyled %d elements and the document %d times, want the document once", len(s.rec.restyled), s.rec.full)
		}
		s.process()
		return
	}
	var want []*document.Element
	for _, root := range roots {
		want = appendTree(want, root)
	}
	if s.rec.full != 0 || !slices.Equal(s.rec.restyled, want) {
		s.t.Fatalf("restyled %s and the document %d times, want %s", describe(s.rec.restyled), s.rec.full, describe(want))
	}
	for e, rules := range s.matched() {
		if !slices.Contains(want, e) && !reflect.DeepEqual(rules, before[e]) {
			s.t.Fatalf("%s matches different rules but was not restyled", describe([]*document.Element{e}))
		}
	}
	s.process()
}

func appendTree(dst []*document.Element, root *document.Element) []*document.Element {
	dst = append(dst, root)
	for _, child := range root.Children {
		dst = appendTree(dst, child)
	}
	return dst
}

func describe(elms []*document.Element) string {
	out := "["
	for i, e := range elms {
		if i > 0 {
			out += " "
		}
		switch {
		case e.IsText():
			out += "#text"
		case e.Attribute("id") != "":
			out += "#" + e.Attribute("id")
		default:
			out += e.Data
		}
	}
	return out + "]"
}

func TestRestyleDescendantSelector(t *testing.T) {
	s := newRestyleScene(t, `<div id="before"></div><div id="row"><div id="child"><div id="leaf"></div></div></div><div id="after"></div>`, `
		.selected #leaf { padding-left: 7px }`)
	row, leaf := s.elm("row"), s.elm("leaf")
	s.expect(func() { s.doc.SetElementClasses(row, "selected") }, row)
	closeMotion(t, leaf.UI.Layout().Padding().Left(), 7)
	s.expect(func() { s.doc.SetElementClasses(row) }, row)
	closeMotion(t, leaf.UI.Layout().Padding().Left(), 0)
}

func TestRestyleChildCombinator(t *testing.T) {
	s := newRestyleScene(t, `<div id="list"><div id="item" class="item"><div id="nested" class="item"></div></div></div><div id="other" class="item"></div>`, `
		.open > .item { padding-left: 3px }`)
	list := s.elm("list")
	s.expect(func() { s.doc.SetElementClasses(list, "open") }, list)
	closeMotion(t, s.elm("item").UI.Layout().Padding().Left(), 3)
	closeMotion(t, s.elm("nested").UI.Layout().Padding().Left(), 0)
	closeMotion(t, s.elm("other").UI.Layout().Padding().Left(), 0)
}

func TestRestyleSiblingCombinators(t *testing.T) {
	html := `<div id="parent"><div id="first"></div><div id="row"><span id="inner"></span></div><div id="next"></div><div id="later"><span id="deep"></span></div></div><div id="outside"></div>`
	t.Run("adjacent", func(t *testing.T) {
		s := newRestyleScene(t, html, `.selected + div { padding-left: 4px }`)
		row := s.elm("row")
		s.expect(func() { s.doc.SetElementClasses(row, "selected") }, row, s.elm("next"), s.elm("later"))
		closeMotion(t, s.elm("next").UI.Layout().Padding().Left(), 4)
		closeMotion(t, s.elm("later").UI.Layout().Padding().Left(), 0)
	})
	t.Run("general", func(t *testing.T) {
		s := newRestyleScene(t, html, `.selected ~ div span { padding-left: 5px }`)
		row := s.elm("row")
		s.expect(func() { s.doc.SetElementClasses(row, "selected") }, row, s.elm("next"), s.elm("later"))
		closeMotion(t, s.elm("deep").UI.Layout().Padding().Left(), 5)
		closeMotion(t, s.elm("inner").UI.Layout().Padding().Left(), 0)
	})
	t.Run("ancestor of an earlier sibling", func(t *testing.T) {
		s := newRestyleScene(t, html, `.theme #first + div { padding-left: 6px }`)
		parent := s.elm("parent")
		s.expect(func() { s.doc.SetElementClasses(parent, "theme") }, parent)
		closeMotion(t, s.elm("row").UI.Layout().Padding().Left(), 6)
	})
}

func TestRestyleHasFallsBackToDocument(t *testing.T) {
	s := newRestyleScene(t, `<div id="list"><div id="row"></div></div>`, `
		.list:has(.picked) { padding-left: 2px }
		.picked { padding-right: 2px }`)
	row := s.elm("row")
	s.expect(func() { s.doc.SetElementClasses(row, "picked") })
	closeMotion(t, row.UI.Layout().Padding().Right(), 2)
}

func TestRestyleInheritedPropertiesAndVariables(t *testing.T) {
	s := newRestyleScene(t, `<div id="row"><div id="child"><div id="leaf">Text</div></div></div><div id="other"></div>`, `
		#row { font-size: 12px }
		#row.big { font-size: 20px; --gap: 9px }
		#leaf { padding-left: var(--gap, 1px) }`)
	row, leaf := s.elm("row"), s.elm("leaf")
	closeMotion(t, leaf.CSSFontSize(), 12)
	closeMotion(t, leaf.UI.Layout().Padding().Left(), 1)
	s.expect(func() { s.doc.SetElementClasses(row, "big") }, row)
	closeMotion(t, leaf.CSSFontSize(), 20)
	closeMotion(t, leaf.UI.Layout().Padding().Left(), 9)
	s.expect(func() { s.doc.SetElementClasses(row) }, row)
	closeMotion(t, leaf.CSSFontSize(), 12)
	closeMotion(t, leaf.UI.Layout().Padding().Left(), 1)
}

func TestRestyleSkipsUnreferencedClasses(t *testing.T) {
	s := newRestyleScene(t, `<div id="row" class="item"></div>`, `.item { padding-left: 1px }`)
	row := s.elm("row")
	s.expect(func() { s.doc.SetElementClasses(row, "item", "unused") }, []*document.Element{}...)
	s.expect(func() { s.doc.SetElementClasses(row, "item", "unused") }, []*document.Element{}...)
	s.expect(func() { s.doc.SetElementClasses(row, "unused") }, row)
	closeMotion(t, row.UI.Layout().Padding().Left(), 0)
}

func TestRestyleAfterUnappliedChangeCoversDocument(t *testing.T) {
	s := newRestyleScene(t, `<div id="row"></div><div id="other"></div>`, `
		.selected { padding-left: 1px }
		.marked { padding-right: 2px }`)
	row, other := s.elm("row"), s.elm("other")
	s.doc.SetElementClassesWithoutApply(other, "marked")
	s.expect(func() { s.doc.SetElementClasses(row, "selected") })
	closeMotion(t, other.UI.Layout().Padding().Right(), 2)
	other.SetAttribute("class", "")
	s.expect(func() { s.doc.SetElementClasses(row) })
	closeMotion(t, other.UI.Layout().Padding().Right(), 0)
	s.expect(func() { s.doc.SetElementClasses(row, "selected") }, row)
}

func TestRestyleIdAndInlineStyle(t *testing.T) {
	s := newRestyleScene(t, `<div id="row"><div id="child"></div></div><div id="other"></div>`, `
		#active #child { padding-left: 3px }`)
	row, child := s.elm("row"), s.elm("child")
	s.expect(func() { s.doc.SetElementId(row, "active") }, row)
	closeMotion(t, child.UI.Layout().Padding().Left(), 3)
	s.expect(func() { s.doc.SetElementStyleProperty(row, "font-size", "30px") }, row)
	closeMotion(t, child.CSSFontSize(), 30)
}

func TestRestyleReformatsTextAroundTheElement(t *testing.T) {
	s := newRestyleScene(t, `<!DOCTYPE html><p>Hello <span id="word">there</span> world</p><p>Other <b>text</b> here</p>`, `
		.block { display: block }`)
	word := s.elm("word")
	text := func() []string {
		var out []string
		for _, e := range s.doc.Elements {
			if e.IsText() {
				out = append(out, e.UI.ToLabel().Text())
			}
		}
		return out
	}
	for _, classes := range [][]string{{"block"}, nil} {
		s.doc.SetElementClasses(word, classes...)
		scoped := text()
		s.doc.ApplyStyles()
		if full := text(); !slices.Equal(scoped, full) {
			t.Fatalf("classes %v: text after a scoped restyle %q, after a full one %q", classes, scoped, full)
		}
	}
}
