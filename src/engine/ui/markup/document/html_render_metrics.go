package document

import (
	"fmt"
	"strconv"
	"strings"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/matrix"
)

func cssNumber(n float32) string { return strconv.FormatFloat(float64(n), 'g', 6, 32) }
func cssColor(c matrix.Color) string {
	b := c.AsColor8()
	if c.A() == 1 {
		return fmt.Sprintf("rgb(%d, %d, %d)", b.R(), b.G(), b.B())
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %s)", b.R(), b.G(), b.B(), cssNumber(c.A()))
}

func (e *Element) cssUsedDeclaration(key, fallback string, inherit bool) string {
	v := e.cssValues(key, inherit)
	if len(v) == 0 {
		return fallback
	}
	return v.CSS()
}

// CSSDisplayName returns the canonical computed box type for layout and diagnostics.
func (e *Element) CSSDisplayName() string {
	v := e.cssValues("display", false)
	if m := e.Stylizer.motion; m != nil {
		if p := m.override("display"); p != nil {
			v = p.shown
		}
	}
	display, ok := v.Display()
	if !ok {
		display = "inline"
	}
	if p := e.UIPanel; p != nil && p.UsesCSSPaint() && p.BlockifiesInlineDisplay() {
		switch display {
		case "inline", "inline-block":
			return "block"
		case "inline-flex", "inline-grid", "inline-table":
			return strings.TrimPrefix(display, "inline-")
		}
	}
	return display
}
func (e *Element) cssValues(key string, inherit bool) style.Values {
	for p := e; p != nil; p = p.Parent.Value() {
		for i := len(p.Stylizer.styleRules) - 1; i >= 0; i-- {
			r := p.Stylizer.styleRules[i]
			if !r.Invocation.Matches(p.Stylizer.currentState) {
				continue
			}
			if key == "font-family" && r.Property == "font" {
				if font, err := r.Values.Font(); err == nil {
					return font.Family
				}
				if k := r.Values.Keyword(); k == "inherit" || k == "unset" {
					inherit = true
					break
				}
			}
			if r.Property != key {
				continue
			}
			if r.Values.Keyword() == "inherit" || inherit && r.Values.Keyword() == "unset" {
				inherit = true
				break
			}
			return r.Values
		}
		if !inherit {
			break
		}
	}
	return nil
}

// RenderMetrics reports a submitted frame in CSS pixels. The viewport arguments
// and paint transforms are in physical pixels, including at DPR 2. Generated
// boxes stay under the authored owner in the diagnostic tree.
func (e *Element) RenderMetrics(w, h int) map[string]any {
	p := e.UIPanel
	scale := e.UIScale()
	m := e.UI.PaintModel()
	width, height := matrix.Abs(m[0])+matrix.Abs(m[4]), matrix.Abs(m[1])+matrix.Abs(m[5])
	rect := map[string]float32{"x": float32(matrix.Float(w)/2 + m[12] - width/2), "y": float32(matrix.Float(h)/2 - m[13] - height/2), "width": float32(width), "height": float32(height)}
	for k, v := range rect {
		rect[k] = v / scale
	}
	if !e.UI.IsActive() {
		for k := range rect {
			rect[k] = 0
		}
	}
	s := map[string]string{
		"display": e.CSSDisplayName(), "position": e.cssUsedDeclaration("position", "static", false),
		"color": cssColor(p.ForegroundColor()), "background-color": cssColor(p.CSSBackgroundColor()), "font-size": cssNumber(e.CSSFontSize()/scale) + "px",
		"line-height": cssNumber(e.CSSLineHeight()/scale) + "px", "font-family": e.cssValues("font-family", true).FontFamilyCSS(), "opacity": cssNumber(p.CSSOpacity()),
		"border-image-source": "none", "border-image-width": e.cssUsedDeclaration("border-image-width", "1", false), "transform": "none", "box-shadow": "none",
	}
	if doc := e.doc.Value(); doc != nil && doc.modal == e && e.UI.Layout().Positioning() == ui.PositioningFixed {
		s["position"] = "fixed"
	}
	if values := e.cssValues("border-image-source", false); p.BorderImage().Source != nil && len(values) == 1 {
		if url, err := values[0].URL(); err == nil {
			// The path part of a data URL encodes angle brackets. The query after
			// an unescaped question mark uses the URL query percent-encode set.
			lead, query, hasQuery := strings.Cut(url, "?")
			encode := strings.NewReplacer(" ", "%20", "\x22", "%22", "<", "%3C", ">", "%3E")
			url = strings.NewReplacer(" ", "%20", "\x22", "%22").Replace(lead)
			if hasQuery {
				url += "?" + encode.Replace(query)
			}
			s["border-image-source"] = "url(\x22" + url + "\x22)"
		}
	}
	if a := p.CSSAffine(); a != ([6]float32{1, 0, 0, 1, 0, 0}) || e.cssUsedDeclaration("transform", "none", false) != "none" {
		s["transform"] = fmt.Sprintf("matrix(%s, %s, %s, %s, %s, %s)", cssNumber(a[0]), cssNumber(a[1]), cssNumber(a[2]), cssNumber(a[3]), cssNumber(a[4]/scale), cssNumber(a[5]/scale))
	}
	if shadows := p.BoxShadows(); len(shadows) > 0 {
		parts := make([]string, 0, len(shadows))
		for _, a := range shadows {
			color := a.Color
			if a.CurrentColor {
				color = p.ForegroundColor()
			}
			v := fmt.Sprintf("%s %spx %spx 0px %spx", cssColor(color), cssNumber(a.X/scale), cssNumber(a.Y/scale), cssNumber(a.Spread/scale))
			if a.Inset {
				v += " inset"
			}
			parts = append(parts, v)
		}
		s["box-shadow"] = strings.Join(parts, ", ")
	}
	out := map[string]any{"rect": rect, "styles": s}
	if cursor := e.inheritedCursor(); cursor != nil {
		desc := map[string]any{"fallback": cursor.Fallback, "hotspot": [2]int{cursor.HotX, cursor.HotY}}
		if cursor.Pixels != nil {
			desc["width"] = cursor.Pixels.Bounds().Dx()
			desc["height"] = cursor.Pixels.Bounds().Dy()
			desc["source"] = cursor.CSS
		}
		out["cursor"] = desc
	}
	for i, name := range []string{"before", "after"} {
		part := map[string]any{"content": "none"}
		if g := e.Generated[i]; g != nil {
			part["content"] = g.cssUsedDeclaration("content", "none", false)
			part["rect"] = g.RenderMetrics(w, h)["rect"]
		}
		out[name] = part
	}
	if elementSupportsDisabled(e) {
		out["disabled"] = e.UI.IsDisabled()
	}
	if e.Data == "input" {
		out["checked"] = false
	}
	if e.IsButton() {
		out["value"] = e.Attribute("value")
	}
	if e.Data == "dialog" || e.Data == "details" {
		out["open"] = e.HasAttribute("open")
	}
	switch e.UI.Type() {
	case ui.ElementTypeCheckbox:
		out["checked"] = e.UI.ToCheckbox().IsChecked()
		out["value"] = "on"
		if e.HasAttribute("value") {
			out["value"] = e.Attribute("value")
		}
	case ui.ElementTypeSelect:
		out["value"] = e.UI.ToSelect().Value()
	case ui.ElementTypeInput:
		out["value"] = e.UI.ToInput().Text()
	case ui.ElementTypeTextArea:
		out["value"] = e.UI.ToTextArea().Text()
	case ui.ElementTypeProgressBar:
		for i, part := range e.progressParts {
			if part != nil {
				out[[]string{"track", "fill"}[i]] = part.RenderMetrics(w, h)
			}
		}
		maximum, _ := strconv.ParseFloat(e.Attribute("max"), 32)
		if maximum <= 0 {
			maximum = 1
		}
		out["value"] = float64(e.UI.ToProgressBar().Value()) * maximum
	}
	return out
}
