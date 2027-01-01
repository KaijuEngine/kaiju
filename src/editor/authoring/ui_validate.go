package authoring

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"kaijuengine.com/localization"
	"path"
	"strings"
	"text/template/parse"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// The UI preview runs outside the Lua VM. Only allow data substitutions and
// bounded control flow. In particular, the normal renderer also supports
// script elements, include directives and templates that allocate slices.
func validateUISource(d *Document, file, source string) (*uiMarkup, error) {
	if err := checkUISize(source); err != nil {
		return nil, err
	}
	if path.Ext(file) == ".css" {
		_, err := validateUICSS(source, false)
		return nil, err
	}
	lower := strings.ToLower(source)
	if strings.Contains(lower, "<kaiju-include") || strings.Contains(lower, "<script") {
		return nil, errors.New("UI scripts and includes are unavailable in automated layouts")
	}
	if strings.Contains(source, "{{") {
		if _, err := layoutTemplate(source); err != nil {
			return nil, err
		}
	}
	p, err := parseUILayout(source)
	if err != nil {
		return nil, err
	}
	links := 0
	for _, n := range p.nodes {
		switch n.tag {
		case "html", "head", "body", "title", "div", "span", "section", "main", "article", "nav", "header", "footer", "aside",
			"h1", "h2", "h3", "h4", "h5", "h6", "p", "b", "i", "strong", "em", "small", "br", "hr", "a",
			"label", "input", "textarea", "button", "select", "option", "optgroup", "progress", "form", "fieldset", "legend",
			"details", "summary", "dialog", "ul", "ol", "li", "dl", "dt", "dd", "pre", "code", "table", "tr", "th", "td", "thead", "tbody", "tfoot", "caption":
		case "link":
			links++
			if links > 8 || n.attrs["href"] == "" {
				return nil, errors.New("expected up to eight stylesheet links with href")
			}
		case "img":
			if n.attrs["src"] == "" {
				return nil, errors.New("expected an image src")
			}
		case "style":
			if _, err := validateUICSS(source[n.inner:n.close], false); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unsupported automated UI tag <%s>", n.tag)
		}
		if err := n.validateAttributes(d); err != nil {
			return nil, fmt.Errorf("<%s> at byte %d: %w", n.tag, n.start, err)
		}
	}
	return p, nil
}

func validateUICSS(source string, inline bool) (int, error) {
	if source == "" {
		return 0, nil
	}
	if strings.Contains(source, "{{") {
		return 0, errors.New("use static CSS in automated UI layouts")
	}
	tokens, issues := syntax.Tokenize(source)
	if len(issues) > 0 {
		return 0, fmt.Errorf("CSS at byte %d: %s", issues[0].Span.Start, issues[0].Message)
	}
	for _, t := range tokens {
		if t.Kind == syntax.URL || t.Kind == syntax.BadURL || t.Kind == syntax.Function && strings.EqualFold(t.Text, "url") ||
			t.Kind == syntax.AtKeyword && (strings.EqualFold(t.Text, "import") || strings.EqualFold(t.Text, "font-face")) {
			return 0, errors.New("external CSS resources are unavailable in automated layouts")
		}
	}
	var count int
	if inline {
		decls, problems := syntax.ParseDeclarations(source)
		for _, decl := range decls {
			if len(syntax.Significant(decl.Value)) == 0 {
				return 0, fmt.Errorf("missing value for CSS property %s", decl.Name)
			}
		}
		count, issues = len(decls), problems
	} else {
		var sheet style.StyleSheet
		sheet.Add(source, style.OriginAuthor, "")
		count, issues = len(sheet.Groups)+len(sheet.Keyframes), sheet.Diagnostics
	}
	if len(issues) > 0 {
		return 0, fmt.Errorf("CSS at byte %d: %s", issues[0].Span.Start, issues[0].Message)
	}
	return count, nil
}

func layoutTemplate(source string) (*template.Template, error) {
	t, err := template.New("layout").Funcs((*localization.Messages)(nil).TemplateFuncs()).Option("missingkey=error").Parse(source)
	if err != nil {
		return nil, err
	}
	if len(t.Templates()) != 1 {
		return nil, errors.New("named templates unavailable in UI automation")
	}
	if err = validateTemplateNodes(t.Tree.Root, false, 0); err != nil {
		return nil, err
	}
	return t, nil
}

func validateTemplateNodes(list *parse.ListNode, inRange bool, depth int) error {
	if depth > 16 {
		return errors.New("UI template nesting exceeds 16 levels")
	}
	if list == nil {
		return nil
	}
	for _, node := range list.Nodes {
		var branch *parse.BranchNode
		var pipe *parse.PipeNode
		loop := false
		switch n := node.(type) {
		case *parse.TextNode, *parse.BreakNode, *parse.ContinueNode:
			continue
		case *parse.IfNode:
			branch = &n.BranchNode
		case *parse.WithNode:
			branch = &n.BranchNode
		case *parse.RangeNode:
			if inRange {
				return errors.New("nested ranges unavailable in UI automation")
			}
			branch, loop = &n.BranchNode, true
		case *parse.ActionNode:
			pipe = n.Pipe
		default:
			return errors.New("unsupported template action")
		}
		if branch != nil {
			pipe = branch.Pipe
			if err := validateTemplateNodes(branch.List, inRange || loop, depth+1); err != nil {
				return err
			}
			if err := validateTemplateNodes(branch.ElseList, inRange || loop, depth+1); err != nil {
				return err
			}
		}
		if len(pipe.Cmds) != 1 || pipe.IsAssign || len(pipe.Decl) > 0 && !loop {
			return errors.New("use direct data bindings in UI automation")
		}
		values := pipe.Cmds[0].Args
		// A literal integer under "with" could otherwise become the
		// implicit iteration count of a nested "range .".
		_, with := node.(*parse.WithNode)
		if loop || with {
			switch values[0].(type) {
			case *parse.FieldNode, *parse.DotNode:
			default:
				return errors.New("range and with require a data field")
			}
		}
		for _, arg := range values {
			switch v := arg.(type) {
			case *parse.FieldNode, *parse.DotNode, *parse.VariableNode, *parse.StringNode, *parse.NumberNode, *parse.BoolNode:
			case *parse.IdentifierNode:
				switch v.Ident {
				case "t", "tf", "tp", "eq", "ne", "lt", "le", "gt", "ge", "not", "and", "or", "len":
				default:
					return fmt.Errorf("template function %s unavailable", v.Ident)
				}
			default:
				return errors.New("unsupported UI template expression")
			}
		}
	}
	return nil
}

type layoutOutput struct{ text strings.Builder }

func (w *layoutOutput) Write(p []byte) (int, error) {
	if len(p) > maxUISource-w.text.Len() {
		return 0, errors.New("expanded UI exceeds 256 KiB")
	}
	return w.text.Write(p)
}

func expandUILayout(source string, data any) (string, error) {
	if !strings.Contains(source, "{{") {
		return source, nil
	}
	t, err := layoutTemplate(source)
	if err != nil {
		return "", err
	}
	// JSON eliminates host methods and integer ranges. A Lua array remains a
	// collection of values. Arbitrary integers cannot become iteration counts.
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	if len(raw) > 65536 {
		return "", errors.New("UI preview data exceeds 64 KiB")
	}
	var values any
	if err = json.Unmarshal(raw, &values); err != nil {
		return "", err
	}
	var out layoutOutput
	if err = t.Execute(&out, values); err != nil {
		return "", err
	}
	// The renderer performs its own template pass on the resulting source.
	if strings.Contains(out.text.String(), "{{") {
		return "", errors.New("template actions in preview data are forbidden")
	}
	return out.text.String(), nil
}
