package session

import (
	"fmt"
	"strings"
)

// Effect is used for inspection and registered-tool isolation. An operation
// without an effect is documentation only and gains no privileges.
type Effect string

const (
	Read    Effect = "read"    // also callable from inspect
	Edit    Effect = "edit"    // reversible document edit
	Draft   Effect = "draft"   // script-local scratch state
	Save    Effect = "save"    // requires save capability and an adapter recheck
	Command Effect = "command" // explicit host or session behavior
)

type Operation struct {
	Name   string `json:"name"`
	Usage  string `json:"usage"`
	Effect Effect `json:"effect,omitempty"`
	// These fields are populated only by Help. Topics describe accepted
	// values of an operation, never additional dispatchable names.
	Mode         string   `json:"mode,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	Requires     []string `json:"requires,omitempty"`
	Topics       []Args   `json:"topics,omitempty"`
	Schema       *Schema  `json:"schema,omitempty"`
	// Extension describes the command behind a tools.<qualified name>
	// help entry. This metadata never participates in operation dispatch.
	Extension *ExtensionCommand `json:"extension,omitempty"`
	// Bind exposes kaiju.<namespace>.<method>(options). Methods with
	// positional arguments and entity handles use the wrappers in api.lua.
	Bind bool `json:"-"`
}

type catalog struct {
	prelude string
	effects map[string]Effect
}

// Only compiled-in descriptors are passed here. The parts of a name are
// encoded as quoted keys, never interpolated as Lua expressions.
func compileCatalog(operations []Operation) catalog {
	var code strings.Builder
	code.WriteString(prelude)
	code.WriteString("\n")
	effects := make(map[string]Effect, len(operations))
	for _, op := range operations {
		if _, exists := effects[op.Name]; exists {
			panic("duplicate automation operation " + op.Name)
		}
		effects[op.Name] = op.Effect
		if !op.Bind {
			continue
		}
		ns, key, ok := strings.Cut(op.Name, ".")
		if !ok || ns == "" || key == "" || strings.Contains(key, ".") || op.Effect == "" {
			panic("invalid automation binding " + op.Name)
		}
		fmt.Fprintf(&code, "kaiju[%q] = kaiju[%q] or {}\nkaiju[%q][%q] = op(%q)\n", ns, ns, ns, key, op.Name)
	}
	// Keep the raw dispatch closure private to trusted wrappers.
	code.WriteString("__call = nil\n")
	return catalog{code.String(), effects}
}

func (c catalog) toolAllowed(name string) bool {
	switch name {
	case "session", "help", "supports", "history.label", "history.abort":
		return true
	}
	switch c.effects[name] {
	case Read, Edit, Draft:
		return true
	}
	return false
}
