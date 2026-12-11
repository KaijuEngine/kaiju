/******************************************************************************/
/* parser.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rules

import (
	"strings"

	"kaijuengine.com/engine/ui/markup/css/helpers"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// StyleSheet exposes the original rule representation for custom stylizers.
// Parse uses the same compiler as markup documents.
type StyleSheet struct {
	Groups     []SelectorGroup
	CustomVars map[string][]string
}

func NewStyleSheet() StyleSheet { return StyleSheet{CustomVars: make(map[string][]string)} }

func (s *StyleSheet) Parse(source string, window helpers.WindowDimensions) {
	var sheet style.StyleSheet
	sheet.Add(source, style.OriginAuthor, "")
	if s.CustomVars == nil {
		s.CustomVars = make(map[string][]string)
	}
	for _, group := range sheet.Groups {
		for _, rule := range group.Rules {
			if strings.HasPrefix(rule.Property, "--") {
				s.CustomVars[rule.Property] = []string{rule.RawValue}
			}
		}
	}
	vars := s.variables()
	for _, group := range sheet.Groups {
		var converted SelectorGroup
		for _, sel := range group.Selectors {
			if sel.Invalid {
				continue
			}
			var old Selector
			for _, p := range sel.Parts {
				old.Parts = append(old.Parts, SelectorPart{Name: p.Name, SelectType: int(p.Kind), Args: p.Args})
				if p.Kind == style.SelectorAttribute && p.Operator != "" {
					old.Parts = append(old.Parts, SelectorPart{Name: p.Value, SelectType: ReadingConditionAssignment})
				}
			}
			converted.Selectors = append(converted.Selectors, old)
		}
		if len(group.Conditions) > 0 {
			expr := strings.Trim(group.Conditions[0].Expression, " ()")
			key, value, _ := strings.Cut(expr, ":")
			converted.MediaQuery = MediaQuery{Key: strings.TrimSpace(key), Value: strings.TrimSpace(value)}
		}
		converted.Rules = convertRules(group.Rules, vars, window)
		s.Groups = append(s.Groups, converted)
	}
}

func (s *StyleSheet) variables() style.Variables {
	vars := make(style.Variables, len(s.CustomVars))
	for name, tokens := range s.CustomVars {
		vars[name] = style.ParseValues(strings.Join(tokens, " "))
	}
	return vars
}

func convertRules(in []style.Rule, vars style.Variables, window helpers.WindowDimensions) []Rule {
	var out []Rule
	for _, r := range in {
		if strings.HasPrefix(r.Property, "--") {
			continue
		}
		resolved := r.Resolve(vars)
		if resolved.Invalid {
			continue
		}
		rule := Rule{Property: r.Property}
		if len(r.Values) == 1 && r.Values[0].IsFunction() && r.Values[0].Str == "var" && len(resolved.Values) > 1 {
			raw := resolved.Values.CSS()
			rule.Values = []PropertyValue{{Str: raw, Num: helpers.NumFromLength(raw, window)}}
		} else {
			for _, v := range resolved.Values {
				if v.Kind == syntax.Comma {
					continue
				}
				pv := PropertyValue{Str: v.CSS()}
				if v.IsFunction() {
					pv.Str = v.Str
					for _, arg := range v.Children {
						if arg.Kind == syntax.Comma {
							continue
						}
						pv.Args = append(pv.Args, arg.CSS())
						pv.ArgNums = append(pv.ArgNums, helpers.NumFromLength(arg.CSS(), window))
					}
				} else {
					pv.Num = helpers.NumFromLength(pv.Str, window)
				}
				rule.Values = append(rule.Values, pv)
			}
		}
		out = append(out, rule)
	}
	return out
}

func (s *StyleSheet) ParseInline(source string, window helpers.WindowDimensions) *SelectorGroup {
	return &SelectorGroup{Rules: convertRules(style.Inline(source), s.variables(), window)}
}
