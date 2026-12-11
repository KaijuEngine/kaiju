package pseudos

import (
	"slices"

	"golang.org/x/net/html"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

// Match evaluates a compiled selector for an authored or generated target.
// State dependencies belong to the element that will consume the result.
func Match(elm, subject *document.Element, sel style.Selector, target string) (style.RuleInvoke, bool) {
	if sel.Invalid || sel.Target != target || elm == nil || elm.Type != html.ElementNode {
		return 0, false
	}
	if len(sel.Steps) == 0 {
		return 0, true
	}
	return matchStep(elm, subject, sel.Steps, len(sel.Steps)-1)
}

func matchStep(elm, subject *document.Element, steps []style.SelectorStep, i int) (style.RuleInvoke, bool) {
	if elm == nil {
		return 0, false
	}
	var mask style.RuleInvoke
	if !matchParts(elm, subject, steps[i].Parts, &mask) {
		return 0, false
	}
	if i < len(steps)-1 && !elm.ObserveSelectorState(subject, mask) {
		return 0, false
	}
	if i == 0 {
		return mask, true
	}
	parent := elm.Parent.Value()
	switch steps[i].Combinator {
	case style.CombinatorChild:
		_, matched := matchStep(parent, subject, steps, i-1)
		return mask, matched
	case style.CombinatorDescendant:
		for p := parent; p != nil; p = p.Parent.Value() {
			if _, matched := matchStep(p, subject, steps, i-1); matched {
				return mask, true
			}
		}
	case style.CombinatorAdjacent, style.CombinatorSibling:
		if parent == nil {
			break
		}
		for j := parent.IndexOfChild(elm) - 1; j >= 0; j-- {
			sibling := parent.Children[j]
			if sibling.Type != html.ElementNode {
				continue
			}
			if _, matched := matchStep(sibling, subject, steps, i-1); matched {
				return mask, true
			}
			if steps[i].Combinator == style.CombinatorAdjacent {
				break
			}
		}
	}
	return 0, false
}

func matchParts(elm, subject *document.Element, parts []style.SelectorPart, mask *style.RuleInvoke) bool {
	for _, part := range parts {
		switch part.Kind {
		case style.SelectorID:
			if elm.Attribute("id") != part.Name {
				return false
			}
		case style.SelectorClass:
			if !elm.HasClass(part.Name) {
				return false
			}
		case style.SelectorTag:
			if elm.Type != html.ElementNode || (part.Name != "*" && elm.Data != part.Name) {
				return false
			}
		case style.SelectorPseudoElement:
			return false // separate box; never redirect its declarations to self
		case style.SelectorAttribute:
			if !elm.HasAttribute(part.Name) || !part.MatchesAttribute(elm.Attribute(part.Name)) {
				return false
			}
		case style.SelectorPseudoClass, style.SelectorPseudoFunction:
			if part.Name == "not" || part.Name == "is" || part.Name == "where" {
				if len(part.Selectors) == 0 || (nestedMatches(elm, subject, part.Selectors) == (part.Name == "not")) {
					return false
				}
				continue
			}
			if part.Name == "checked" {
				elm.ObserveControlState(subject)
			}
			if part.Name == "focus-visible" {
				elm.ObserveSelectorState(subject, style.RuleInvokeFocus)
			}
			p, ok := PseudoMap[part.Name]
			if !ok {
				return false
			}
			selects, err := p.Process(elm, part)
			if err != nil || !slices.Contains(selects, elm) {
				return false
			}
			if stateful, ok := p.(interface{ State() style.RuleInvoke }); ok {
				*mask |= stateful.State()
			}
		}
	}
	return true
}

func nestedMatches(elm, subject *document.Element, selectors []style.Selector) bool {
	for _, sel := range selectors {
		if mask, matched := Match(elm, subject, sel, ""); matched && elm.ObserveSelectorState(subject, mask) {
			return true
		}
	}
	return false
}
