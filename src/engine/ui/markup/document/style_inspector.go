package document

import (
	"strings"

	"kaijuengine.com/engine/ui/markup/css/style"
)

// StyleInspector is a short-lived index for a single presented document.
// Never rebuild a selector engine in the editor: the active declarations come
// from the matched, variable-resolved rules used by the runtime itself.
type StyleInspector struct {
	selectors map[uint64]string
}

func (d *Document) NewStyleInspector() StyleInspector {
	i := StyleInspector{selectors: map[uint64]string{}}
	for _, g := range d.style.Groups {
		for _, r := range g.Rules {
			i.selectors[r.SourceOrder] = g.Prelude
		}
	}
	return i
}
func inspectorInherits(name string) bool {
	switch name {
	case "color", "cursor", "font", "font-family", "font-size", "font-style", "font-weight", "line-height", "text-align", "letter-spacing", "white-space", "visibility":
		return true
	}
	return false
}
func (i StyleInspector) Measure(e *Element, w, h int) map[string]any {
	m := e.RenderMetrics(w, h)
	content := e.UI.Layout().ContentSize()
	if l := e.UI.Layout(); !l.FlexBasisAuto() && l.FlexBasis() == 0 {
		m["flexGrow"] = l.FlexGrow()
	}
	m["contentSize"] = []float32{float32(content[0]) / e.UIScale(), float32(content[1]) / e.UIScale()}
	if img := e.UIPanel.BorderImage().Source; img != nil {
		m["borderImageSize"] = []int{img.Bounds().Dx(), img.Bounds().Dy()}
	}
	styles := m["styles"].(map[string]string)
	records := map[string]any{}
	m["declarations"] = records
	for p := e; p != nil; p = p.Parent.Value() {
		rules := p.Stylizer.styleRules
		for j := len(rules) - 1; j >= 0; j-- {
			r := rules[j]
			if !r.Invocation.Matches(p.Stylizer.currentState) || r.Invalid || (p != e && !inspectorInherits(r.Property)) {
				continue
			}
			if _, ok := records[r.Property]; ok {
				continue
			}
			resolved := r.Values.CSS()
			raw := r.RawValue
			if raw == "" {
				raw = resolved
			}
			origin, selector := "author", i.selectors[r.SourceOrder]
			if r.Inline {
				origin, selector = "inline", "style"
			} else if r.Origin == style.OriginUserAgent {
				origin = "default"
			}
			if _, ok := styles[r.Property]; !ok {
				styles[r.Property] = resolved
			}
			records[r.Property] = map[string]any{
				"value": raw, "resolved": resolved, "source": r.SourceAsset, "origin": origin, "selector": strings.TrimSpace(selector),
				"path": p.Attribute("data-kui-path"), "important": r.Important, "offset": r.Span.Start,
			}
		}
	}
	return m
}
