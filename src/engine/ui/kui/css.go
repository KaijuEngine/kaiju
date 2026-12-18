package kui

import (
	"fmt"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/syntax"
)

// Validate the original CSS, retaining its text for the engine's real cascade.
// Resource checks cover nested declarations, variables and escaped CSS names.
func validateCSS(source string, inline bool, assets map[string]bool) error {
	if strings.Contains(source, "{{") || strings.Contains(strings.ToLower(source), "</style") || strings.ContainsRune(source, 0) {
		return fmt.Errorf("invalid static CSS")
	}
	parts, issues := syntax.ParseComponentValues(source)
	if len(issues) == 0 {
		if err := cssResources(parts, assets, 0); err != nil {
			return err
		}
		if inline {
			var declarations []syntax.Declaration
			declarations, issues = syntax.ParseDeclarations(source)
			for _, decl := range declarations {
				if len(syntax.Trim(decl.Value)) == 0 {
					return fmt.Errorf("missing CSS value for %q", decl.Name)
				}
			}
		} else {
			_, issues = syntax.ParseStylesheet(source)
		}
	}
	if len(issues) > 0 {
		return fmt.Errorf("CSS at byte %d: %s", issues[0].Span.Start, issues[0].Message)
	}
	return nil
}

func cssResources(parts []syntax.Component, assets map[string]bool, depth int) error {
	if depth > maxDepth {
		return fmt.Errorf("CSS nesting limit exceeded")
	}
	for _, part := range parts {
		name := syntax.ASCIILower(part.Text)
		switch {
		case part.Kind == syntax.AtKeyword && (name == "import" || name == "font-face"):
			return fmt.Errorf("external resource directive @%s is unavailable", name)
		case part.Kind == syntax.URL || part.Kind == syntax.Function && name == "url":
			id := part.Text
			if part.Kind == syntax.Function {
				args := syntax.Significant(part.Children)
				if len(args) != 1 || args[0].Kind != syntax.String {
					return fmt.Errorf("expected one static project ID in url()")
				}
				id = args[0].Text
			}
			asset, region, hasRegion := strings.Cut(id, "#")
			if !assetID.MatchString(asset) || hasRegion && !assetID.MatchString(region) {
				return fmt.Errorf("CSS url() requires a project texture ID or sprite ID and region")
			}
			assets[id] = true
		case len(part.Children) > 0:
			if err := cssResources(part.Children, assets, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}
