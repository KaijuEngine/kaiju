/******************************************************************************/
/* reader.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package css

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/pseudos"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

type Stylizer struct {
	Window *windowing.Window
	// Context optionally supplies CSS viewport/DPR and explicit feature support.
	Context *style.ConditionContext
}

// CollectElementRules applies selectors, conditions, cascade priority and custom
// properties to an element. An empty target selects the authored element.
func (z Stylizer) CollectElementRules(s style.StyleSheet, elm *document.Element, target string) []style.Rule {
	return z.resolveRules(s, elm, target, z.matchRules(s, elm, elm, target))
}

// StartingRules cascades starting declarations with the ordinary declarations
// for this subject. Inherited custom properties use the parent's after-style.
func (z Stylizer) StartingRules(s style.StyleSheet, elm *document.Element) []style.Rule {
	if len(s.StartingGroups) == 0 {
		return nil
	}
	target := ""
	if owner := elm.GeneratedOwner.Value(); owner != nil {
		target = strings.TrimPrefix(elm.Data, "::")
		elm = owner
	}
	groups := s
	groups.Groups = slices.Concat(s.Groups, s.StartingGroups)
	return z.resolveRules(s, elm, target, z.matchRules(groups, elm, elm, target))
}
func (z Stylizer) resolveRules(s style.StyleSheet, elm *document.Element, target string, raw []style.Rule) []style.Rule {
	if elm == nil {
		return nil
	}
	needs := false
	for _, r := range raw {
		if r.Variable && !strings.HasPrefix(r.Property, "--") {
			needs = true
			break
		}
	}
	var vars style.Variables
	if needs {
		vars = z.variables(s, elm, target, raw)
	}
	out := raw[:0]
	for _, r := range raw {
		if !strings.HasPrefix(r.Property, "--") {
			out = append(out, r.Resolve(vars))
		}
	}
	return out
}

// Animation selects the active timeline and computes any variable references in
// the scope of its target. Rebinding preserves the animation's elapsed time.
func (z Stylizer) Animation(s style.StyleSheet, elm *document.Element, name string) *style.Keyframes {
	k := s.Timeline(name, z.conditionContext())
	if k == nil || !k.Variable {
		return k
	}
	target := ""
	if owner := elm.GeneratedOwner.Value(); owner != nil {
		target = strings.TrimPrefix(elm.Data, "::")
		elm = owner
	}
	vars := z.variables(s, elm, target, z.matchRules(s, elm, elm, target))
	resolved := *k
	resolved.Frames = slices.Clone(k.Frames)
	for i, frame := range resolved.Frames {
		rules := slices.Clone(frame.Rules)
		for j := range rules {
			rules[j] = rules[j].Resolve(vars)
		}
		resolved.Frames[i].Rules = rules
	}
	resolved.Tracks = resolved.CompileTracks()
	return &resolved
}

func (z Stylizer) variables(s style.StyleSheet, elm *document.Element, target string, raw []style.Rule) style.Variables {
	// Inherited variables are computed in the scope of their defining element.
	// Observe conditional definitions on their owner so a state change rematches
	// the subject, including a generated box that inherits from it.
	var ancestors []*document.Element
	start := elm.Parent.Value()
	if target != "" {
		start = elm
	}
	for p := start; p != nil; p = p.Parent.Value() {
		if p.Type == html.ElementNode {
			ancestors = append(ancestors, p)
		}
	}
	var vars style.Variables
	for i := len(ancestors) - 1; i >= 0; i-- {
		p := ancestors[i]
		vars = elementVariables(vars, z.matchRules(s, p, elm, ""), p, elm)
	}
	return elementVariables(vars, raw, elm, elm)
}

func elementVariables(parent style.Variables, rules []style.Rule, owner, subject *document.Element) style.Variables {
	var local []style.Rule
	for _, r := range rules {
		if strings.HasPrefix(r.Property, "--") && owner.ObserveSelectorState(subject, r.Invocation) {
			local = append(local, r)
		}
	}
	return style.CascadeVariables(parent, local)
}

func (z Stylizer) matchRules(s style.StyleSheet, elm, subject *document.Element, target string) []style.Rule {
	if elm == nil || elm.Type != html.ElementNode {
		return nil
	}
	ctx := z.conditionContext()
	var out []style.Rule
	for _, group := range s.Groups {
		if !group.Conditions.Match(ctx) {
			continue
		}
		for _, sel := range group.Selectors {
			mask, ok := pseudos.Match(elm, subject, sel, target)
			if !ok {
				continue
			}
			specificity := sel.Specificity()
			for _, r := range group.Rules {
				r.Invocation |= mask
				r.Specificity = specificity
				out = append(out, r)
			}
		}
	}
	if target == "" {
		if inline := elm.Attribute("style"); inline != "" {
			out = append(out, elm.InlineDeclarations(inline)...)
		}
	}
	return style.Cascade(out)
}

func (z Stylizer) ApplyStyles(s style.StyleSheet, doc *document.Document) {
	// The html/head DOM ancestors have no pooled UI box, but their font metrics
	// still participate in inheritance and rem resolution.
	seen := map[*document.Element]bool{}
	for _, e := range doc.Elements {
		for p := e.Parent.Value(); p != nil; p = p.Parent.Value() {
			if p.UI == nil && !seen[p] {
				doc.SetAncestorRules(p, z.CollectElementRules(s, p, ""))
				seen[p] = true
			}
		}
	}
	for _, elm := range doc.Elements {
		z.ApplyElementStyles(s, doc, elm)
	}
	if doc.StandardsMode {
		doc.FormatTextNodes()
	}
}

func (z Stylizer) ApplyElementStyles(s style.StyleSheet, doc *document.Document, elm *document.Element) {
	if elm.UI == nil {
		return
	}
	if doc.StandardsMode {
		elm.SyncDisclosureVisibility()
	}
	elm.Stylizer.ReplaceRules(z.CollectElementRules(s, elm, ""))
	elm.UI.Layout().Stylizer = &elm.Stylizer
	if elm.IsText() {
		return
	}
	if doc.StandardsMode {
		elm.UIPanel.EnableCSSPaint()
		elm.BindCursor()
	} else {
		elm.UIPanel.EnableMarkupOrder()
	}
	if elm.UIPanel.CSSDisplay() == ui.CSSDisplayLegacy {
		elm.UIPanel.SetCSSDisplay(ui.CSSDisplayInline)
	}
	for _, target := range []string{"before", "after"} {
		doc.SetGeneratedRules(elm, target, z.CollectElementRules(s, elm, target))
	}
	if elm.IsProgress() {
		doc.SetProgressRules(elm, z.CollectElementRules(s, elm, "progress-track"), z.CollectElementRules(s, elm, "progress-value"))
	}
	if elm.Data == "dialog" {
		doc.SetBackdropRules(elm, z.CollectElementRules(s, elm, "backdrop"))
	}
}

func (z Stylizer) conditionContext() style.ConditionContext {
	ctx := DefaultCapabilities()
	if z.Window != nil {
		ctx.Width = float64(z.Window.Width()) / float64(rendering.UIScale)
		ctx.Height = float64(z.Window.Height()) / float64(rendering.UIScale)
		ctx.DPR = float64(rendering.UIScale)
	}
	if z.Context != nil {
		ctx = *z.Context
	}
	return ctx
}
