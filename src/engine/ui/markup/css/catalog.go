package css

import (
	"slices"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/properties"
)

// Capability records concrete examples exercised against the native stylizer.
// Registration alone promises neither processing nor a visible paint result.
type Capability struct {
	Property string   `json:"property"`
	Status   string   `json:"status"`
	Examples []string `json:"examples,omitempty"`
	Limit    string   `json:"limit,omitempty"`
}

const CatalogVersion = 1

var processorExamples = map[string][]string{
	"display":  {"flex", "grid", "block", "none"},
	"position": {"relative", "absolute", "fixed"},
	"width":    {"48px", "80%", "calc(100% - 16px)"},
	"height":   {"32px", "50%"}, "min-width": {"24px"}, "max-width": {"320px"},
	"padding": {"8px 16px"}, "margin": {"4px 8px"}, "gap": {"12px"},
	"flex-direction": {"row", "column"}, "flex-wrap": {"wrap"},
	"align-items": {"center"}, "justify-content": {"space-between"},
	"grid-template-columns": {"1fr 2fr"},
	"background-color":      {"#102337"}, "color": {"#ffffff"},
	"border-radius": {"8px"}, "border": {"1px solid #ffffff"},
	"box-shadow": {"2px 4px 0 1px #000000"},
	"opacity":    {"0.5"}, "transform": {"translateX(12px)", "rotate(45deg)"},
	"font-size": {"18px"}, "line-height": {"24px"},
}

var limitations = map[string]string{
	"box-shadow":      "Nonzero blur is unsupported. Use offset, spread and inset.",
	"backdrop-filter": "No native processor implementation.",
	"border-image":    "Use longhands for frames. Shorthand accepts only none or initial.",
}

// Catalog returns stable, independent records for the source editor and automation.
func Catalog(query string) []Capability {
	query = strings.ToLower(strings.TrimSpace(query))
	names := make([]string, 0, len(properties.PropertyMap))
	for name := range properties.PropertyMap {
		if strings.Contains(name, query) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	out := make([]Capability, 0, len(names))
	for _, name := range names {
		status := "unverified"
		if len(processorExamples[name]) != 0 {
			status = "processor-tested"
		}
		if name == "backdrop-filter" {
			status = "unsupported"
		}
		out = append(out, Capability{name, status, slices.Clone(processorExamples[name]), limitations[name]})
	}
	return out
}
