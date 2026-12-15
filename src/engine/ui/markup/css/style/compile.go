package style

import (
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

type SelectorGroup struct {
	Prelude    string `json:"-"`
	Conditions Conditions
	Selectors  []Selector
	Rules      []Rule
}
type Keyframes struct {
	Variable   bool
	Name       string
	Conditions Conditions
	Frames     []Keyframe
	Tracks     []KeyTrack
}
type Keyframe struct {
	Offsets []float64
	Rules   []Rule
}
type SkippedDeclaration struct {
	Rule   Rule
	AtRule string
}

// StyleSheet retains source-ordered declarations, selector branches and named timelines.
// Call Add for each source in cascade order. Compiled values can be shared by elements.
type StyleSheet struct {
	Groups         []SelectorGroup
	StartingGroups []SelectorGroup
	Keyframes      []Keyframes
	Skipped        []SkippedDeclaration
	Diagnostics    []syntax.Diagnostic
	sourceOrder    uint64
	// index describes Groups and StartingGroups; each Append rebuilds it.
	index *selectorIndex
}

func Compile(tree syntax.Stylesheet) StyleSheet {
	var s StyleSheet
	s.Append(tree, OriginAuthor, "")
	return s
}

// Add parses another source in cascade order. Ordinals restart for each asset.
func (s *StyleSheet) Add(source string, origin Origin, asset string) {
	tree, problems := syntax.ParseStylesheet(source)
	s.Diagnostics = append(s.Diagnostics, problems...)
	s.Append(tree, origin, asset)
}
func (s *StyleSheet) Append(tree syntax.Stylesheet, origin Origin, asset string) {
	start := len(s.Keyframes)
	c := sheetCompiler{sheet: s, origin: origin, asset: asset, source: tree.Source}
	for _, rule := range tree.Rules {
		c.walk(rule, nil, "", -1, 0, false)
	}
	for i := start; i < len(s.Keyframes); i++ {
		k := &s.Keyframes[i]
		if !k.Variable {
			k.Tracks = k.CompileTracks()
		}
	}
	s.index = newSelectorIndex(s.Groups, s.StartingGroups)
}

type sheetCompiler struct {
	sheet   *StyleSheet
	asset   string
	source  string
	ordinal uint64
	origin  Origin
}

func (c *sheetCompiler) declaration(d syntax.Declaration) Rule {
	c.ordinal++
	c.sheet.sourceOrder++
	name := d.Name
	custom := strings.HasPrefix(name, "--")
	if !custom {
		name = syntax.ASCIILower(name)
	}
	v := compileValues(d.Value, 0).forProperty(name)
	var raw string
	if c.source != "" && d.ValueSpan.Start >= 0 && d.ValueSpan.End >= d.ValueSpan.Start && d.ValueSpan.End <= len(c.source) {
		raw = c.source[d.ValueSpan.Start:d.ValueSpan.End]
	} else {
		raw = syntax.Text(d.Value)
	}
	r := Rule{Property: name, RawValue: raw, Values: v, Span: d.Span, Origin: c.origin, Important: d.Important, SourceAsset: c.asset, SourceOrder: c.sheet.sourceOrder, Declaration: c.ordinal, Variable: v.HasVariables()}
	if custom || r.Variable {
		r.Invalid = !v.Valid()
	} else {
		r.Invalid = !validProperty(name, v)
	}
	return r
}

// CompileDeclarations compiles a parsed inline declaration list.
func CompileDeclarations(ds []syntax.Declaration) []Rule {
	var s StyleSheet
	c := sheetCompiler{sheet: &s}
	out := make([]Rule, 0, len(ds))
	for _, d := range ds {
		r := c.declaration(d)
		r.Inline = true
		out = append(out, r)
	}
	return out
}
func Inline(source string) []Rule {
	ds, _ := syntax.ParseDeclarations(source)
	return CompileDeclarations(ds)
}

func (c *sheetCompiler) walk(r syntax.Rule, conditions []Condition, inactive string, timeline, depth int, starting bool) {
	if r.Block == nil {
		return
	}
	if depth > 128 {
		c.sheet.Diagnostics = append(c.sheet.Diagnostics, syntax.Diagnostic{Span: r.Span, Message: "rule nesting limit exceeded"})
		return
	}
	items, problems := syntax.ParseBlock(r.Block.Children)
	c.sheet.Diagnostics = append(c.sheet.Diagnostics, problems...)
	name := syntax.ASCIILower(r.Name)
	if name != "" && inactive == "" {
		switch name {
		case "starting-style":
			if timeline >= 0 || starting || len(syntax.Trim(r.Prelude)) != 0 {
				inactive = name
			} else {
				starting = true
			}
		case "media", "supports":
			conditions = append(conditions[:len(conditions):len(conditions)], newCondition(name, r.Prelude))
		case "keyframes", "-webkit-keyframes":
			pre := syntax.Trim(r.Prelude)
			if len(pre) != 1 || (pre[0].Kind != syntax.String && pre[0].Kind != syntax.Ident) {
				inactive = name
				break
			}
			timeline = len(c.sheet.Keyframes)
			c.sheet.Keyframes = append(c.sheet.Keyframes, Keyframes{Name: pre[0].Text, Conditions: conditions})
		default:
			inactive = name
		}
	}
	var decls []Rule
	for _, item := range items {
		if item.Declaration != nil {
			d := c.declaration(*item.Declaration)
			if inactive != "" {
				c.sheet.Skipped = append(c.sheet.Skipped, SkippedDeclaration{d, inactive})
			} else {
				decls = append(decls, d)
			}
		} else if item.Rule != nil {
			skip := inactive
			if name == "" && skip == "" {
				if nested := item.Rule; timeline < 0 && !starting && strings.EqualFold(nested.Name, "starting-style") && len(syntax.Trim(nested.Prelude)) == 0 {
					block := *nested
					block.Name = ""
					block.Prelude = r.Prelude
					c.walk(block, conditions, "", -1, depth+1, true)
					continue
				}
				skip = "nesting"
			}
			c.walk(*item.Rule, conditions, skip, timeline, depth+1, starting)
		}
	}
	if name != "" || inactive != "" {
		return
	}
	if timeline >= 0 {
		var offsets []float64
		for _, part := range syntax.Split(r.Prelude, syntax.Comma) {
			if len(part) != 1 {
				continue
			}
			v := part[0]
			switch {
			case v.Kind == syntax.Ident && strings.EqualFold(v.Text, "from"):
				offsets = append(offsets, 0)
			case v.Kind == syntax.Ident && strings.EqualFold(v.Text, "to"):
				offsets = append(offsets, 1)
			case v.Kind == syntax.Percentage && v.Number >= 0 && v.Number <= 100:
				offsets = append(offsets, v.Number/100)
			}
		}
		k := &c.sheet.Keyframes[timeline]
		for _, r := range decls {
			if r.Variable {
				k.Variable = true
				break
			}
		}
		k.Frames = append(k.Frames, Keyframe{offsets, decls})
		return
	}
	prelude := syntax.Text(r.Prelude)
	for _, sel := range SelectorList(r.Prelude) {
		group := SelectorGroup{Prelude: prelude, Conditions: conditions, Selectors: []Selector{sel}, Rules: decls}
		if starting {
			c.sheet.StartingGroups = append(c.sheet.StartingGroups, group)
		} else {
			c.sheet.Groups = append(c.sheet.Groups, group)
		}
	}
}

// Timeline returns the last applicable definition of a named animation.
func (s StyleSheet) Timeline(name string, ctx ConditionContext) *Keyframes {
	for i := len(s.Keyframes) - 1; i >= 0; i-- {
		k := &s.Keyframes[i]
		if k.Name == name && k.Conditions.Match(ctx) {
			return k
		}
	}
	return nil
}
