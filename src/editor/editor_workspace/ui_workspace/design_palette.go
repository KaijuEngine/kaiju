package ui_workspace

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

type designPalette struct {
	themes, names []string
	tokens        map[string]string
	offset        int
}

func (w *UIWorkspace) initDesignPalette() {
	w.designClick("Swatch", func() { w.linkClass(true) })
	w.designClick("Cycle", func() {
		p := &w.design.palette
		if len(p.themes) == 0 {
			return
		}
		index := (slices.Index(p.themes, w.input("dsTheme")) + 1) % len(p.themes)
		w.setInput("dsTheme", p.themes[index])
		p.offset = 0
		w.refreshPalette()
		w.reportStyle()
	})
	w.designClick("Page", func() { w.design.palette.offset += 3; w.refreshPalette() })
	w.element("dsTheme").UI.AddEvent(ui.EventTypeChange, func() { w.design.palette.offset = 0; w.refreshPalette() })
	for i := range 3 {
		w.designClick(fmt.Sprintf("Chip%d", i), func() {
			p := &w.design.palette
			if i+p.offset >= len(p.names) {
				return
			}
			name := p.names[i+p.offset]
			w.setInput("dsToken", name)
			w.setInput("dsTokenValue", p.tokens[name])
			w.designSwatch("dsTokenColor", "+", p.tokens[name], "")
			w.setInput("dsValue", "var("+name+")")
		})
	}
}

func designTokens(rules []authoring.DesignRule, theme string) ([]string, map[string]string) {
	themes := []string{""}
	tokens := map[string]string{}
	for _, r := range rules {
		if r.MaxWidth != 0 || r.Timeline != "" {
			continue
		}
		if r.Selector == ":root" {
			readProperties(r.Declarations, tokens)
		}
		if s, ok := strings.CutPrefix(r.Selector, `[data-ui-theme="`); ok {
			if name, ok := strings.CutSuffix(s, `"]`); ok && plainIdent(name) && !slices.Contains(themes, name) {
				themes = append(themes, name)
			}
		}
	}
	if theme != "" {
		for _, r := range rules {
			if r.Selector == `[data-ui-theme="`+theme+`"]` && r.MaxWidth == 0 && r.Timeline == "" {
				readProperties(r.Declarations, tokens)
			}
		}
	}
	maps.DeleteFunc(tokens, func(name, _ string) bool { return !strings.HasPrefix(name, "--") })
	return themes, tokens
}

func (w *UIWorkspace) refreshPalette() {
	if w.tree == nil {
		return
	}
	active := w.tree.Nodes[0].Attrs["data-ui-theme"]
	p := &w.design.palette
	if p.themes == nil {
		w.setInput("dsTheme", active)
	}
	p.themes, p.tokens = designTokens(w.design.rules, w.input("dsTheme"))
	w.designSwatch("dsTokenColor", "+", w.input("dsTokenValue"), "")
	p.names = slices.Sorted(maps.Keys(p.tokens))
	if p.offset >= len(p.names) {
		p.offset = 0
	}
	if active == "" {
		active = w.Host.Messages.Label("editor.studio.default", "Default")
	}
	w.label("dsThemeStatus", w.Host.Messages.Format("editor.studio.infoActiveThemeThemesTotal", localization.Args{"theme": active, "total": len(p.themes)}))
	for i := range 3 {
		label, value := "-", ""
		if index := p.offset + i; index < len(p.names) {
			name := p.names[index]
			label, value = strings.TrimPrefix(name, "--"), p.tokens[name]
		}
		w.designSwatch(fmt.Sprintf("dsChip%d", i), label, value, "")
	}
}

// Keep token references and percentages intact when changing only the angle.
// Complex, layered images remain editable through the Image field.
func gradientFields(value string) (angle, first, last string, ok bool) {
	parts := style.ParseValues(value)
	if len(parts) != 1 || !parts[0].IsFunction() || parts[0].Str != "linear-gradient" {
		return
	}
	stops := parts[0].Children.Groups()
	angle = "180"
	if len(stops) > 0 && len(stops[0]) == 1 && stops[0][0].Unit == "deg" {
		angle = strings.TrimSuffix(stops[0][0].CSS(), "deg")
		stops = stops[1:]
	}
	if len(stops) != 2 {
		return "", "", "", false
	}
	return angle, stops[0].CSS(), stops[1].CSS(), true
}

// Only resolved color literals are applied to editor chrome. Arbitrary CSS,
// image references and scripts never enter the inspector document.
func designColor(raw string, tokens map[string]string, fallback matrix.Color) matrix.Color {
	for range 16 {
		if name, ok := strings.CutPrefix(raw, "var("); ok && strings.HasSuffix(name, ")") {
			raw = tokens[strings.TrimSpace(name[:len(name)-1])]
			continue
		}
		values := style.ParseValues(raw)
		if len(values) == 1 {
			if color, err := values[0].Color(); err == nil && !color.Current {
				return matrix.Color(color.RGBA)
			}
		}
		break
	}
	return fallback
}

func (w *UIWorkspace) designSwatch(id, label, fill, ink string) {
	bg := designColor(fill, w.design.palette.tokens, editor_theme.Header)
	fg := matrix.ColorWhite()
	if bg[0]*.3+bg[1]*.59+bg[2]*.11 > .6 {
		fg = matrix.ColorBlack()
	}
	fg = designColor(ink, w.design.palette.tokens, fg)
	w.label(id, label)
	el := w.element(id)
	w.Doc.SetElementStyleProperty(el, "background-color", bg.Hex())
	w.Doc.SetElementStyleProperty(el, "color", fg.Hex())
}
