package session

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

func (s Session) catalogOperations() []Operation {
	ops := slices.Clone(s.Operations)
	ops = append(ops, Operation{Name: "operations.describe", Effect: Read, Bind: true, Usage: "kaiju.describe('stage.create') or kaiju.operations.describe{name='stage.create'} returns the exact operation schema. Supply a specific topic to include its defaults and grants."})
	if s.Mode == "editor" || s.Mode == "headless" {
		ops = append(ops,
			Operation{Name: "extensions.list", Effect: Read, Bind: true, Usage: "kaiju.extensions.list{query='steps',limit=10} lists installed commands by ID, name or label."},
			Operation{Name: "extensions.describe", Effect: Read, Bind: true, Usage: "kaiju.extensions.describe{id='org.example.stairs'} returns a command's input schema and example for use outside the tool."},
		)
	}
	return ops
}

// ExtensionOperations describes exactly the catalog calls available inside
// execute(p). The editor and headless catalogs have different capabilities.
func (s Session) ExtensionOperations() []Operation {
	ops := s.catalogOperations()
	c := compileCatalog(ops)
	return slices.DeleteFunc(ops, func(op Operation) bool { return !c.toolAllowed(op.Name) })
}

type ExtensionSummary struct {
	ID    string `json:"id"`
	Name  string `json:"name"` // qualified key for kaiju.editor.run_tool
	Label string `json:"label"`
}

// ExtensionCommand describes a single installed tool. No source or mutable
// parameter map escapes the registry. Every argument has a validated default.
type ExtensionCommand struct {
	ExtensionSummary
	Example     string      `json:"example"`
	InputSchema Args        `json:"inputSchema"`
	UI          ExtensionUI `json:"ui,omitzero"`
}

func (p *PreparedExtension) Command() ExtensionCommand {
	return *p.tool.command(p.id)
}

func (d *scriptTool) command(id string) *ExtensionCommand {
	properties := Args{}
	for name, param := range d.Parameters {
		var typ string
		switch param["type"] {
		case "int":
			typ = "integer"
		case "float":
			typ = "number"
		case "bool":
			typ = "boolean"
		case "string", "material":
			typ = "string"
		}
		prop := Args{"type": typ, "default": param["default"]}
		if param["type"] == "material" {
			prop["format"] = "kaiju-material"
		}
		if param["min"] != nil {
			prop["minimum"] = param["min"]
		}
		if param["max"] != nil {
			prop["maximum"] = param["max"]
		}
		properties[name] = prop
	}
	ui := d.UI
	ui.HTML, ui.CSS, ui.Events = "", "", slices.Clone(ui.Events)
	return &ExtensionCommand{
		UI:               ui,
		ExtensionSummary: ExtensionSummary{id, d.Name, d.Label},
		Example:          d.Example,
		InputSchema:      Args{"type": "object", "properties": properties, "additionalProperties": false},
	}
}

func (r *Toolbox) inspectExtension(name string, a Args) (any, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if name == "extensions.describe" {
		id, _ := a["id"].(string)
		if !ValidExtensionID(id) {
			return nil, errors.New("extensions.describe requires an id from extensions.list")
		}
		if tool := r.extensions[id]; tool != nil {
			return tool.command(id), nil
		}
		return nil, fmt.Errorf("unknown extension %q", id)
	}
	query, ok := a["query"].(string)
	if !ok && a["query"] != nil {
		return nil, errors.New("query must be a string")
	}
	query = strings.ToLower(query)
	limit := 0
	if n, exists := a["limit"]; exists {
		if v, ok := n.(int); ok {
			n = int64(v)
		}
		value, ok := numeric(n)
		if !ok || int(value) <= 0 || float64(int(value)) != value {
			return nil, errors.New("limit must be a positive integer")
		}
		limit = int(value)
	}
	out := []ExtensionSummary{}
	for _, id := range slices.Sorted(maps.Keys(r.extensions)) {
		d := r.extensions[id]
		if strings.Contains(strings.ToLower(d.Name), query) {
			out = append(out, ExtensionSummary{id, d.Name, d.Label})
			if len(out) == limit {
				break
			}
		}
	}
	return out, nil
}
