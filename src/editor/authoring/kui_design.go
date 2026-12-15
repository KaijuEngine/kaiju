package authoring

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// LocalClass only reports a scope attached to this layer. A deleted layer's
// stylesheet may still exist even after a new layer reuses the same key.
func LocalClass(node *kui.Element) string {
	prefix := "ui-" + node.Key + "-"
	for _, class := range strings.Fields(node.Attrs["class"]) {
		if id, ok := strings.CutPrefix(class, prefix); ok && localSuffix.MatchString(id) {
			return class
		}
	}
	return ""
}

// Keep new local rules deterministic for undo, replay and private previews.
// Never reclaim a class still present in the source, including state and
// media selectors or other layers that explicitly linked the old class.
func freshLocalClass(source, key, seed string) string {
	for i := 0; ; i++ {
		digest := sha256.Sum256([]byte(seed + "\x00" + strconv.Itoa(i)))
		class := fmt.Sprintf("ui-%s-%x", key, digest[:5])
		if !strings.Contains(source, class) {
			return class
		}
	}
}

var (
	localSuffix   = regexp.MustCompile(`^[0-9a-f]{10}$`)
	maxWidthQuery = regexp.MustCompile(`(?i)^\(\s*max-width\s*:\s*(\d+)px\s*\)$`)
)

// DesignRule is a single editable scope. Other nested CSS stays intact and
// remains available through source editing.
type DesignRule struct {
	Selector, Timeline string
	MaxWidth           int
	Declarations       []syntax.Declaration
	start, end         int
}

type designBlock struct {
	timeline   string
	width      int
	start, end int
}

// DesignRules lists the screen's local rules, including inactive states,
// breakpoints and motion keys. Declaration spans refer to their source CSS.
func DesignRules(source string, doc *kui.Document) []DesignRule {
	rules, _ := readDesignRules(source, doc)
	return rules
}

func readDesignRules(source string, doc *kui.Document) ([]DesignRule, []designBlock) {
	var rules []DesignRule
	var blocks []designBlock
	for _, sheet := range doc.Styles {
		if sheet.Attrs["src"] != "" {
			continue
		}
		tree, _ := syntax.ParseStylesheet(source[sheet.Inner:sheet.Close])
		add := func(r syntax.Rule, scope designBlock) {
			if r.Block == nil || r.Name != "" {
				return
			}
			rule := DesignRule{Selector: syntax.Text(r.Prelude), MaxWidth: scope.width, Timeline: scope.timeline,
				start: sheet.Inner + r.Block.Span.Start + 1, end: sheet.Inner + r.Block.Span.End - 1}
			items, _ := syntax.ParseBlock(r.Block.Children)
			for _, item := range items {
				if d := item.Declaration; d != nil {
					rule.Declarations = append(rule.Declarations, *d)
				}
			}
			rules = append(rules, rule)
		}
		for _, r := range tree.Rules {
			if r.Block == nil {
				continue
			}
			b := designBlock{start: sheet.Inner + r.Span.Start, end: sheet.Inner + r.Block.Span.End - 1}
			switch strings.ToLower(r.Name) {
			case "media":
				match := maxWidthQuery.FindStringSubmatch(syntax.Text(r.Prelude))
				if match == nil {
					continue
				}
				b.width, _ = strconv.Atoi(match[1])
				if b.width <= 0 {
					continue
				}
			case "keyframes":
				b.timeline = syntax.Text(r.Prelude)
				if b.timeline == "" {
					continue
				}
			default:
				add(r, designBlock{})
				continue
			}
			blocks = append(blocks, b)
			items, _ := syntax.ParseBlock(r.Block.Children)
			for _, item := range items {
				if item.Rule != nil {
					add(*item.Rule, b)
				}
			}
		}
	}
	return rules, blocks
}

func removeProperty(block, name string) (string, error) {
	ds, issues := syntax.ParseDeclarations(block)
	if len(issues) > 0 {
		return "", errors.New(issues[0].Message)
	}
	var found *syntax.Declaration
	for _, d := range ds {
		if d.Name == name || !strings.HasPrefix(name, "--") && strings.EqualFold(d.Name, name) {
			if found != nil {
				return "", fmt.Errorf("multiple declarations of %q, edit in source", name)
			}
			found = &d
		}
	}
	if found == nil {
		return "", fmt.Errorf("no local %q to reset", name)
	}
	end := found.Span.End
	if end < len(block) && block[end] == ';' {
		end++
	}
	return block[:found.Span.Start] + block[end:], nil
}

// designRule supports an explicit selector or an authored key. A keyed rule
// grows the class list once and affects every occurrence of that authored node.
func (e StudioEdit) designRule(source, path string, doc *kui.Document) (string, error) {
	if (e.Key == "") == (e.Selector == "") || e.MaxWidth < 0 || e.MaxWidth > 4096 {
		return "", errors.New("supply a key or a selector and optional maxWidth in 1..4096")
	}
	switch e.State {
	case "", "hover", "active", "focus", "focus-visible", "disabled", "checked":
	default:
		return "", errors.New("unknown UI state")
	}
	if e.Key != "" && e.Timeline != "" {
		return "", errors.New("use a frame offset selector when editing keyframes")
	}
	if e.Key != "" {
		var node *kui.Element
		for _, n := range doc.Nodes {
			if n.Key == e.Key {
				node = n
				break
			}
		}
		if node == nil {
			return "", fmt.Errorf("unknown UI key %q", e.Key)
		}
		// A conditional rule cannot override an inline declaration. Lift only
		// the affected property into the local base rule, preserving the
		// old value outside the condition. The entire gesture is atomic.
		inline := node.Attrs["style"]
		decls, _ := syntax.ParseDeclarations(inline)
		for _, d := range decls {
			if d.Name != e.Name && (strings.HasPrefix(e.Name, "--") || !strings.EqualFold(d.Name, e.Name)) {
				continue
			}
			if e.State != "" || e.MaxWidth != 0 {
				if e.Op == "erase" {
					return "", fmt.Errorf("no conditional %s to reset", e.Name)
				}
				if d.Important {
					return "", fmt.Errorf("inline %s is protected by !important, edit in source", e.Name)
				}
				erase := StudioEdit{Op: "erase", Key: e.Key, Name: e.Name}
				next, err := erase.apply(source, path)
				if err != nil {
					return "", err
				}
				base := StudioEdit{Op: "rule", Key: e.Key, Name: e.Name, Value: syntax.Text(d.Value)}
				next, err = base.apply(next, path)
				if err != nil {
					return "", err
				}
				return e.apply(next, path)
			}
			if e.Op == "rule" {
				e.Op = "style"
				return e.attribute(source, node)
			}
			newValue, err := removeProperty(inline, e.Name)
			if err != nil {
				return "", err
			}
			return (StudioEdit{Op: "attr", Name: "style", Value: newValue}).attribute(source, node)
		}
		class := LocalClass(node)
		if class == "" {
			if e.Op == "erase" {
				return "", fmt.Errorf("no local %s override", e.Name)
			}
			class = freshLocalClass(source, node.Key, path)
			next, err := (StudioEdit{Op: "attr", Name: "class", Value: strings.TrimSpace(node.Attrs["class"] + " " + class)}).attribute(source, node)
			if err != nil {
				return "", err
			}
			doc, err = kui.Parse(next)
			if err != nil {
				return "", err
			}
			source = next
		}
		e.Selector = "." + class
	}
	if e.State != "" {
		e.Selector += ":" + e.State
	}
	sel, diag := syntax.ParseComponentValues(e.Selector)
	if len(diag) != 0 || len(syntax.Trim(sel)) == 0 || strings.Contains(strings.ToLower(e.Selector), "</style") {
		return "", errors.New("invalid UI selector")
	}
	if e.Timeline != "" {
		if e.Key != "" || e.State != "" || e.MaxWidth != 0 || !validTimeline(e.Timeline, sel) {
			return "", errors.New("keyframe requires a timeline name and a selector of from, to or 0%..100%")
		}
	} else {
		selectors := style.SelectorList(sel)
		if len(selectors) != 1 || selectors[0].Invalid {
			return "", errors.New("expected one CSS selector")
		}
	}
	rules, blocks := readDesignRules(source, doc)
	var target *DesignRule
	for _, r := range rules {
		if r.Selector == e.Selector && r.Timeline == e.Timeline && r.MaxWidth == e.MaxWidth {
			if target != nil {
				return "", fmt.Errorf("ambiguous UI selector %q", e.Selector)
			}
			target = &r
		}
	}
	if target != nil {
		old := source[target.start:target.end]
		var next string
		var err error
		if e.Op == "erase" {
			next, err = removeProperty(old, e.Name)
		} else {
			next, err = e.declaration(old)
		}
		if err != nil {
			return "", err
		}
		return source[:target.start] + next + source[target.end:], nil
	}
	if e.Op == "erase" {
		return "", fmt.Errorf("no local rule matching %q", e.Selector)
	}
	decl, err := e.declaration("")
	if err != nil {
		return "", err
	}
	rule := e.Selector + " { " + decl + " }"
	var container *designBlock
	for _, b := range blocks {
		if b.width == e.MaxWidth && b.timeline == e.Timeline {
			if container != nil && e.Timeline != "" {
				return "", fmt.Errorf("ambiguous timeline %q", e.Timeline)
			}
			container = &b
		}
	}
	if container != nil {
		return source[:container.end] + "\n      " + rule + "\n    " + source[container.end:], nil
	}
	if e.Timeline != "" {
		rule = "@keyframes " + e.Timeline + " {\n      " + rule + "\n    }"
	} else {
		if e.MaxWidth > 0 {
			rule = fmt.Sprintf("@media (max-width: %dpx) {\n      %s\n    }", e.MaxWidth, rule)
		}
		// Base, then progressively narrower overrides irrespective of gesture order.
		for _, b := range blocks {
			if b.width > 0 && (e.MaxWidth == 0 || b.width < e.MaxWidth) {
				return source[:b.start] + rule + "\n    " + source[b.start:], nil
			}
		}
	}
	at := doc.Nodes[0].Start
	if len(doc.Styles) > 0 {
		tail := doc.Styles[len(doc.Styles)-1]
		if tail.Attrs["src"] == "" {
			at = tail.Close
			return source[:at] + "\n    " + rule + "\n  " + source[at:], nil
		}
	}
	return source[:at] + "<style>\n    " + rule + "\n  </style>\n  " + source[at:], nil
}

func validTimeline(name string, sel []syntax.Component) bool {
	id, issues := syntax.ParseComponentValues(name)
	if len(issues) > 0 || len(id) != 1 || id[0].Kind != syntax.Ident || len(sel) != 1 {
		return false
	}
	v := sel[0]
	return v.Kind == syntax.Percentage && v.Number >= 0 && v.Number <= 100 || v.Kind == syntax.Ident && (v.Text == "from" || v.Text == "to")
}
