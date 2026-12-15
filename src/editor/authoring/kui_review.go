package authoring

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"maps"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/engine/ui/kui"
	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// CollapseReview gives the accepted private proposal exactly one undo step
// back to its source. The live workspace has independent artist history.
func (s *StudioDocument) CollapseReview(source, revision string) error {
	base, err := s.snapshot(source)
	if err != nil {
		return err
	}
	if base.revision != revision {
		return errors.New("UI variation base changed, refresh the proposal")
	}
	s.undo, s.redo = nil, nil
	if base.revision != s.Revision() {
		s.undo = []studioSnapshot{base}
	}
	return nil
}

// StudioProtection guards authored source. Rendered results, including inherited
// values and the effects of other rules, belong in scenario requirements.
type StudioProtection struct {
	Key      string `json:"key,omitempty"`
	Selector string `json:"selector,omitempty"`
	Property string `json:"property,omitempty"`
}

type StudioChange struct {
	Kind     string `json:"kind"`
	Key      string `json:"key,omitempty"`
	Selector string `json:"selector,omitempty"`
	Property string `json:"property,omitempty"`
	Before   string `json:"before"`
	After    string `json:"after"`
	Added    bool   `json:"added,omitempty"`
	Removed  bool   `json:"removed,omitempty"`
}

func ValidateStudioProtections(locks []StudioProtection) error {
	if len(locks) > 128 {
		return errors.New("expected at most 128 UI protections")
	}
	seen := map[StudioProtection]bool{}
	for _, l := range locks {
		if l.Property != "" {
			tokens, issues := syntax.ParseComponentValues(l.Property)
			if len(issues) > 0 || len(tokens) != 1 || tokens[0].Kind != syntax.Ident || tokens[0].Text != l.Property {
				return fmt.Errorf("invalid protected CSS property %q", l.Property)
			}
		}
		l.Property = studioProperty(l.Property)
		if (l.Key == "") == (l.Selector == "") || strings.TrimSpace(l.Selector) != l.Selector ||
			strings.TrimSpace(l.Key) != l.Key || strings.TrimSpace(l.Property) != l.Property ||
			len(l.Key) > 256 || len(l.Selector) > 1024 || len(l.Property) > 128 || seen[l] {
			return fmt.Errorf("invalid or duplicate UI protection %+v; choose a key or a selector", l)
		}
		seen[l] = true
	}
	return nil
}

func studioProperty(name string) string {
	if strings.HasPrefix(name, "--") {
		return name
	}
	return strings.ToLower(name)
}

type studioDeclaration struct{ selector, scope, name, value string }
type studioReview struct {
	source       string
	nodes        map[string]*kui.Element
	order        map[string][]string
	styles       []studioDeclaration
	inline       map[string][]studioDeclaration
	doc          *kui.Document
	addressBytes int
}

func reviewedDeclaration(d syntax.Declaration, selector, scope string) studioDeclaration {
	value := syntax.Text(d.Value)
	if d.Important {
		value += " !important"
	}
	return studioDeclaration{selector, scope, studioProperty(d.Name), value}
}

// Keep all authored declarations, including repeated selectors, fallbacks,
// inactive media queries and nested keyframes omitted by the visual inspector.
func (r *studioReview) rule(rule syntax.Rule, scope string, depth int) error {
	if rule.Block == nil {
		return nil
	}
	if depth > 64 {
		return errors.New("UI style nesting exceeds review limit")
	}
	selector := syntax.Text(rule.Prelude)
	if rule.Name != "" {
		selector = "@" + rule.Name + " " + selector
	}
	items, issues := syntax.ParseBlock(rule.Block.Children)
	if len(issues) > 0 {
		return fmt.Errorf("invalid CSS block %q: %s", selector, issues[0].Message)
	}
	var childScope string
	for _, item := range items {
		if d := item.Declaration; d != nil {
			// A long selector repeated across many declarations can otherwise
			// expand a small input to an unbounded comparison or review panel.
			r.addressBytes += len(scope) + len(selector)
			if r.addressBytes > 2<<20 {
				return errors.New("UI style addresses exceed 2 MiB review limit")
			}
			r.styles = append(r.styles, reviewedDeclaration(*d, selector, scope))
		} else if item.Rule != nil {
			if childScope == "" {
				childScope = scope + selector + " / "
			}
			if err := r.rule(*item.Rule, childScope, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func studioReviewSource(source string) (*studioReview, error) {
	doc, err := kui.Parse(source)
	if err != nil {
		return nil, err
	}
	r := &studioReview{source: source, nodes: map[string]*kui.Element{}, order: map[string][]string{}, inline: map[string][]studioDeclaration{}, doc: doc}
	for _, n := range doc.Nodes {
		r.nodes[n.Key] = n
		r.order[n.Parent] = append(r.order[n.Parent], n.Key)
		ds, _ := syntax.ParseDeclarations(n.Attrs["style"])
		for _, d := range ds {
			r.inline[n.Key] = append(r.inline[n.Key], reviewedDeclaration(d, "", ""))
		}
	}
	for _, s := range doc.Styles {
		if id := s.Attrs["src"]; id != "" {
			r.styles = append(r.styles, studioDeclaration{"@stylesheet", "", "src", id})
			continue
		}
		sheet, _ := syntax.ParseStylesheet(source[s.Inner:s.Close])
		for _, rule := range sheet.Rules {
			if err := r.rule(rule, "", 0); err != nil {
				return nil, err
			}
		}
	}
	return r, nil
}

func ValidateStudioProtectionTargets(source string, locks []StudioProtection) error {
	return CheckStudioProtections(source, source, locks)
}

func (r *studioReview) protected(l StudioProtection) (string, []studioDeclaration, error) {
	var mark string
	var selected []studioDeclaration
	prop := studioProperty(l.Property)
	match := func(d studioDeclaration) bool { return prop == "" || prop == d.name }
	classes := map[string]bool{}
	if l.Key != "" {
		node := r.nodes[l.Key]
		if node == nil {
			return "", nil, fmt.Errorf("missing protected UI key %q", l.Key)
		}
		if l.Property == "" {
			// The lexical subtree includes bindings, component inputs, inline styles,
			// child ordering and exact text, including inactive conditional branches.
			mark = node.Parent + "\x00" + r.source[node.Start:node.End]
			for _, n := range r.doc.Nodes {
				if n.Start >= node.Start && n.End <= node.End {
					for _, c := range strings.Fields(n.Attrs["class"]) {
						classes["."+c] = true
					}
				}
			}
		} else {
			for _, d := range r.inline[l.Key] {
				if match(d) {
					selected = append(selected, d)
				}
			}
			for _, c := range strings.Fields(node.Attrs["class"]) {
				classes["."+c] = true
			}
		}
	}
	for _, d := range r.styles {
		if !match(d) {
			continue
		}
		if l.Selector != "" {
			if d.selector == l.Selector {
				selected = append(selected, d)
			}
			continue
		}
		// Key locks include class rules and state rules attached to that key.
		for _, sel := range strings.Split(d.selector, ",") {
			base, _, _ := strings.Cut(strings.TrimSpace(sel), ":")
			if classes[base] {
				selected = append(selected, d)
				break
			}
		}
	}
	if l.Selector != "" && len(selected) == 0 {
		return "", nil, fmt.Errorf("missing protected UI rule %q property %q", l.Selector, prop)
	}
	return mark, selected, nil
}

// CheckStudioProtections compares final documents, so replacing the entire
// source, undoing or moving a parent cannot bypass the corresponding locks.
func CheckStudioProtections(before, after string, locks []StudioProtection) error {
	if len(locks) == 0 {
		return nil
	}
	if err := ValidateStudioProtections(locks); err != nil {
		return err
	}
	a, err := studioReviewSource(before)
	if err != nil {
		return err
	}
	b := a
	if after != before {
		b, err = studioReviewSource(after)
		if err != nil {
			return err
		}
	}
	for _, l := range locks {
		value, styles, err := a.protected(l)
		if err != nil {
			return err
		}
		if a == b {
			continue
		}
		next, decls, err := b.protected(l)
		if err != nil {
			return err
		}
		if value != next || !slices.Equal(styles, decls) {
			return fmt.Errorf("protected UI target %+v changed", l)
		}
	}
	return nil
}

type studioAddress struct{ kind, key, selector, property string }

func (r *studioReview) values() map[studioAddress]string {
	out := map[studioAddress]string{}
	for key, n := range r.nodes {
		out[studioAddress{"element", key, "", ""}] = n.Tag
		if children := r.order[key]; len(children) > 0 {
			out[studioAddress{"children", key, "", ""}] = strings.Join(children, " ")
		} else {
			out[studioAddress{"text", key, "", ""}] = r.source[n.Inner:n.Close]
		}
		for name, v := range n.Attrs {
			if name != "key" && name != "style" {
				out[studioAddress{"attribute", key, "", name}] = v
			}
		}
	}
	for _, p := range r.doc.Props {
		data, _ := json.Marshal(p)
		out[studioAddress{"prop", p.Name, "", ""}] = string(data)
	}
	for _, a := range r.doc.Actions {
		out[studioAddress{"action", a, "", ""}] = a
	}
	add := func(key string, ds []studioDeclaration) {
		values := map[studioAddress][]string{}
		for _, d := range ds {
			k := studioAddress{"style", key, d.scope + d.selector, d.name}
			values[k] = append(values[k], d.value)
		}
		for k, items := range values {
			out[k] = strings.Join(items, "; ")
		}
	}
	add("", r.styles)
	for key, ds := range r.inline {
		add(key, ds)
	}
	return out
}

// StudioChanges addresses edits by authored identity, independent of runtime
// instances and sample data. The exact source stays available for full review.
func StudioChanges(before, after string) ([]StudioChange, error) {
	a, err := studioReviewSource(before)
	if err != nil {
		return nil, err
	}
	b, err := studioReviewSource(after)
	if err != nil {
		return nil, err
	}
	left, right := a.values(), b.values()
	var changes []StudioChange
	keys := maps.Clone(left)
	maps.Copy(keys, right)
	for k := range keys {
		x, ok := left[k]
		y, exists := right[k]
		if ok == exists && x == y {
			continue
		}
		changes = append(changes, StudioChange{k.kind, k.key, k.selector, k.property, x, y, !ok, !exists})
	}
	slices.SortFunc(changes, func(a, b StudioChange) int {
		for _, v := range [][2]string{{a.Key, b.Key}, {a.Kind, b.Kind}, {a.Selector, b.Selector}, {a.Property, b.Property}} {
			if c := strings.Compare(v[0], v[1]); c != 0 {
				return c
			}
		}
		return 0
	})
	if len(changes) == 0 && before != after {
		changes = append(changes, StudioChange{Kind: "source", Before: before, After: after})
	}
	return changes, nil
}

// SelectStudioChanges applies only explicitly reviewed edits. Re-diff the
// candidate to catch side effects such as an implicit class, a shorthand
// fallback, a different priority or a changed source target.
func SelectStudioChanges(base *StudioDocument, changes []StudioChange, indices []int) (*StudioDocument, error) {
	if len(indices) == 0 || len(indices) > 128 {
		return nil, errors.New("select 1 to 128 UI changes")
	}
	numbers := slices.Sorted(slices.Values(indices))
	edits := make([]StudioEdit, 0, len(numbers))
	expected := make([]StudioChange, 0, len(numbers))
	for i, n := range numbers {
		if n < 1 || n > len(changes) || (i > 0 && numbers[i-1] == n) {
			return nil, fmt.Errorf("invalid or repeated UI change number %d", n)
		}
		c := changes[n-1]
		e := StudioEdit{Key: c.Key, Name: c.Property, Selector: c.Selector, Value: c.After}
		switch c.Kind {
		case "attribute":
			e.Op = "attr"
			if c.Removed {
				e.Op = "unset"
			}
		case "text":
			if c.Added || c.Removed {
				return nil, fmt.Errorf("change %d requires the complete structural edit", n)
			}
			e.Op = "text"
			e.Value = html.UnescapeString(c.After)
		case "style":
			e.Op = "rule"
			if c.Removed {
				e.Op = "erase"
			} else if c.Key != "" {
				e.Op = "style"
			}
			if strings.HasPrefix(c.Selector, "@media ") {
				condition, selector, ok := strings.Cut(strings.TrimPrefix(c.Selector, "@media "), " / ")
				match := maxWidthQuery.FindStringSubmatch(condition)
				if !ok || match == nil {
					return nil, fmt.Errorf("change %d needs full source acceptance", n)
				}
				e.MaxWidth, _ = strconv.Atoi(match[1])
				e.Selector = selector
			} else if strings.HasPrefix(c.Selector, "@keyframes ") {
				e.Timeline, e.Selector, _ = strings.Cut(strings.TrimPrefix(c.Selector, "@keyframes "), " / ")
			}
		default:
			return nil, fmt.Errorf("change %d (%s) needs full source acceptance", n, c.Kind)
		}
		edits = append(edits, e)
		expected = append(expected, c)
	}
	next := base.Clone()
	if err := next.Patch(base.Revision(), edits); err != nil {
		return nil, err
	}
	got, err := StudioChanges(base.Source(), next.Source())
	if err != nil {
		return nil, err
	}
	if !slices.Equal(got, expected) {
		return nil, errors.New("selection conflicts with the draft or requires related changes")
	}
	return next, nil
}
