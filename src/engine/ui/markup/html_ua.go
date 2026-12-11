package markup

import (
	"slices"
	"strings"

	"kaijuengine.com/engine/ui/markup/css"
	"kaijuengine.com/engine/ui/markup/css/style"
)

func documentDefaultStyle(standard bool) style.StyleSheet {
	s := style.StyleSheet{}
	base := css.DefaultCSS
	if standard {
		base, _, _ = strings.Cut(base, "/* Kaiju game and editor theme */")
	}
	s.Add(base, style.OriginUserAgent, "")
	if standard {
		s.Add("details > summary:first-of-type{display:list-item;list-style-type:disclosure-closed;list-style-position:inside}details[open] > summary:first-of-type{list-style-type:disclosure-open}", style.OriginUserAgent, "")
		s.Add("button,input,textarea,select,progress{display:inline-block}button,input,textarea,select{background-color:white;color:black}button{border:2px solid #767676;text-align:center;background-color:#f0f0f0;padding:1px 6px}input{border:2px solid #767676;padding:1px 2px}input[type=checkbox],input[type=radio]{background-color:transparent;padding:0;border:0}textarea{border:1px solid #767676;padding:2px;overflow:auto}br{width:0;height:0;margin:0}hr{width:auto;margin:.5em auto;border:1px inset currentColor;background-color:transparent;height:0}", style.OriginUserAgent, "")
	}
	s.Add("dialog{color:black;position:absolute;display:block;width:fit-content;height:fit-content;background-color:white;border:3px solid black} dialog:not([open]){display:none}", style.OriginUserAgent, "")
	for gi := range s.Groups {
		g := &s.Groups[gi]
		policyWidth := false
		if len(g.Selectors) == 1 && len(g.Selectors[0].Parts) == 1 {
			part := g.Selectors[0].Parts[0]
			if part.Kind == style.SelectorTag {
				switch part.Name {
				case "p", "h1", "h2", "h3", "h4", "h5", "h6":
					policyWidth = true
				}
			}
		}
		if standard && policyWidth {
			g.Rules = slices.DeleteFunc(slices.Clone(g.Rules), func(r style.Rule) bool { return r.Property == "width" })
		}
	}
	return s
}
