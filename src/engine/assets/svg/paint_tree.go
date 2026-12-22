package svg

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// Resolve presentation attributes once, before expanding local <use> elements.
// Inheritance happens at paint time, in the context of each instance.
type paintNode struct {
	tag      string
	attrs    map[string]string
	children []*paintNode
	parent   *paintNode
}
type paintRule struct {
	selector style.Selector
	decls    []syntax.Declaration
}

func (p *painter) parse(source []byte) (*paintNode, error) {
	r := xml.NewDecoder(bytes.NewReader(source))
	var root, current *paintNode
	var styles strings.Builder
	var nodes []*paintNode
	for {
		t, err := r.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch v := t.(type) {
		case xml.StartElement:
			// Inkscape and other exporters embed editor-specific XML (for
			// example a named view). It's preserved in Source, never drawn.
			if v.Name.Space != "" && v.Name.Space != "http://www.w3.org/2000/svg" {
				if err := r.Skip(); err != nil {
					return nil, err
				}
				continue
			}
			n := &paintNode{tag: v.Name.Local, parent: current, attrs: make(map[string]string, len(v.Attr))}
			if current == nil {
				root = n
			} else {
				current.children = append(current.children, n)
			}
			current = n
			nodes = append(nodes, n)
			if len(nodes) > 100000 {
				return nil, errRasterBudget
			}
			for _, a := range v.Attr {
				if a.Name.Space != "" && a.Name.Local != "href" {
					continue
				}
				n.attrs[a.Name.Local] = strings.TrimSpace(a.Value)
			}
			if id := n.attrs["id"]; id != "" {
				if p.ids[id] != nil {
					return nil, fmt.Errorf("duplicate SVG id %q", id)
				}
				p.ids[id] = n
			}
		case xml.CharData:
			if current != nil && current.tag == "style" {
				styles.Write(v)
				if styles.Len() > 256<<10 {
					return nil, errRasterBudget
				}
			}
		case xml.EndElement:
			if current.tag == "style" {
				styles.WriteByte('\n')
			}
			current = current.parent
		}
	}
	if root == nil {
		return nil, errors.New("empty SVG document")
	}
	rules, err := paintRules(styles.String())
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if err := p.cascade(n, rules); err != nil {
			return nil, err
		}
	}
	return root, nil
}

func paintRules(sheet string) ([]paintRule, error) {
	var rules []paintRule
	css, issues := syntax.ParseStylesheet(sheet)
	if len(issues) != 0 {
		return nil, errors.New(issues[0].Message)
	}
	for _, r := range css.Rules {
		if r.Block == nil {
			return nil, errors.New("invalid SVG stylesheet")
		}
		items, issues := syntax.ParseBlock(r.Block.Children)
		if len(issues) != 0 {
			return nil, errors.New(issues[0].Message)
		}
		var decls []syntax.Declaration
		for _, item := range items {
			if item.Declaration == nil {
				return nil, errors.New("unsupported nested SVG stylesheet rule")
			}
			decls = append(decls, *item.Declaration)
		}
		for _, s := range style.SelectorList(r.Prelude) {
			if s.Invalid || len(s.Parts) == 0 {
				return nil, errors.New("invalid SVG CSS selector")
			}
			for _, part := range s.Parts {
				switch part.Kind {
				case style.SelectorTag, style.SelectorClass, style.SelectorID, style.SelectorAttribute, style.CombinatorDescendant, style.CombinatorChild:
				default:
					return nil, fmt.Errorf("unsupported SVG CSS selector %q", part.Name)
				}
			}
			rules = append(rules, paintRule{s, decls})
		}
	}
	slices.SortStableFunc(rules, func(a, b paintRule) int { return a.selector.Specificity().Compare(b.selector.Specificity()) })
	return rules, nil
}

func matchesStep(n *paintNode, step style.SelectorStep) bool {
	for _, part := range step.Parts {
		switch part.Kind {
		case style.SelectorTag:
			if part.Name != "*" && !strings.EqualFold(n.tag, part.Name) {
				return false
			}
		case style.SelectorClass:
			if !slices.Contains(strings.Fields(n.attrs["class"]), part.Name) {
				return false
			}
		case style.SelectorID:
			if n.attrs["id"] != part.Name {
				return false
			}
		case style.SelectorAttribute:
			v, ok := n.attrs[part.Name]
			if !ok || !part.MatchesAttribute(v) {
				return false
			}
		}
	}
	return true
}

func (p *painter) matches(n *paintNode, steps []style.SelectorStep) bool {
	descendant := false
	for _, step := range slices.Backward(steps) {
		for {
			if n == nil {
				return false
			}
			p.styleWork += 1 + len(step.Parts)
			for _, part := range step.Parts {
				switch part.Kind {
				case style.SelectorClass:
					p.styleWork += len(n.attrs["class"])
				case style.SelectorAttribute:
					p.styleWork += len(n.attrs[part.Name])
				}
				if p.styleWork > 8<<20 {
					return false
				}
			}
			if p.styleWork > 8<<20 {
				return false
			}
			if matchesStep(n, step) {
				break
			}
			if !descendant {
				return false
			}
			n = n.parent
		}
		descendant = step.Combinator == style.CombinatorDescendant
		n = n.parent
	}
	return true
}

func (p *painter) cascade(n *paintNode, rules []paintRule) error {
	var important map[string]bool
	apply := func(decls []syntax.Declaration) {
		for _, d := range decls {
			p.styleWork += len(d.Name) + d.ValueSpan.End - d.ValueSpan.Start
			if p.styleWork > 8<<20 {
				return
			}
			key := strings.ToLower(d.Name)
			if important[key] && !d.Important {
				continue
			}
			if d.Important {
				if important == nil {
					important = map[string]bool{}
				}
				important[key] = true
			}
			n.attrs[key] = syntax.Text(d.Value)
		}
	}
	for _, rule := range rules {
		if p.matches(n, rule.selector.Steps) {
			p.styleWork += len(rule.decls)
			apply(rule.decls)
		}
		if p.styleWork > 8<<20 {
			return errRasterBudget
		}
	}
	if inline := n.attrs["style"]; inline != "" {
		if len(inline) > 64<<10 {
			return errRasterBudget
		}
		decls, issues := syntax.ParseDeclarations(inline)
		if len(issues) > 0 {
			return errors.New(issues[0].Message)
		}
		apply(decls)
		if p.styleWork > 8<<20 {
			return errRasterBudget
		}
	}
	return nil
}

var inherited = []string{"color", "fill", "fill-rule", "fill-opacity", "stroke", "stroke-width", "stroke-opacity", "stroke-linecap", "stroke-linejoin", "stroke-miterlimit", "stroke-dasharray", "stroke-dashoffset", "visibility", "clip-rule", "paint-order"}

func paintAttrs(n *paintNode, parent map[string]string) map[string]string {
	a := make(map[string]string, len(n.attrs)+min(len(parent), len(inherited)))
	for _, k := range inherited {
		if v := parent[k]; v != "" {
			a[k] = v
		}
	}
	for k, v := range n.attrs {
		switch v {
		case "inherit":
			a[k] = parent[k]
		case "initial":
			delete(a, k)
		default:
			a[k] = v
		}
	}
	return a
}
