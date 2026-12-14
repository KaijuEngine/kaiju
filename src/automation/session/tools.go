package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"sync"

	"kaijuengine.com/automation/scripting"
)

// Toolbox stores immutable script definitions, never closures or VM pointers.
// Invocations always use the caller's current permissions and transaction.
type Toolbox struct {
	mu         sync.RWMutex
	items      map[string]*scriptTool // session-local tools keyed by bare name
	extensions map[string]*scriptTool // installed tools keyed by extension ID
	OnRegister func(name, example string)
}

type scriptTool struct {
	ToolInfo
	source string
}

type toolRun struct {
	catalog  catalog
	registry *Toolbox
	pending  *scriptTool
	used     bool
	invoked  bool
	failure  error
}

func (r *Toolbox) operations() []Operation {
	if r == nil {
		return nil
	}
	out := []Operation{{Name: "editor.tool", Usage: `return kaiju.editor.tool{name="Blocks",parameters={count={type="int",default=3}},execute=function(p) return p.count end}`}}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, tool := range r.items {
		out = append(out, Operation{Name: "tools." + tool.Name, Usage: tool.Example})
	}
	for id, tool := range r.extensions {
		out = append(out, Operation{Name: "tools." + tool.Name, Usage: tool.Example, Extension: tool.command(id)})
	}
	slices.SortFunc(out[1:], func(a, b Operation) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

func (t *toolRun) wrap(ctx context.Context, source string, call scripting.Call) scripting.Call {
	if t.registry == nil {
		return call
	}
	return func(op string, a Args) (any, error) {
		if t.pending != nil {
			return nil, errors.New("define one tool per script")
		}
		if op == "tools.define" {
			if t.used {
				return nil, errors.New("tool definitions require a separate script")
			}
			var err error
			t.pending, err = parseTool("", source, a)
			return nil, err
		}
		t.used = true
		if op != "tools.run" {
			return call(op, a)
		}
		if t.invoked {
			return nil, errors.New("invoke one tool per script")
		}
		t.invoked = true
		name, _ := a["name"].(string)
		def := t.registry.tool(name)
		if def == nil {
			return nil, fmt.Errorf("unknown tool %q", name)
		}
		args, ok := a["args"].(Args)
		if !ok {
			return nil, errors.New("expected tool arguments")
		}
		if err := def.validate(args); err != nil {
			return nil, err
		}
		v, err := def.invoke(ctx, t.catalog, Args{"params": args}, call)
		t.failure = err
		return v, err
	}
}

// Both user commands and editor callbacks start in fresh, restricted VMs.
// The Go caller determines the invocation type. User parameters cannot
// impersonate an editor event, even if a tool declares an "event" field.
func (d *scriptTool) invoke(ctx context.Context, c catalog, request Args, call scripting.Call) (any, error) {
	started := false
	v, _, err := scripting.Run(ctx, d.source, c.prelude, func(name string, p Args) (any, error) {
		if !started && name == "tools.define" && p["name"] == d.Label {
			started = true
			return request, nil
		}
		if started && c.toolAllowed(name) {
			return call(name, p)
		}
		return nil, fmt.Errorf("%s is unavailable in registered tools", name)
	})
	if err == nil && !started {
		err = errors.New("script did not define the registered tool")
	}
	return v, err
}

func (t *toolRun) commit() error {
	if t.pending == nil {
		return nil
	}
	r := t.registry
	r.mu.Lock()
	if r.items == nil {
		r.items = make(map[string]*scriptTool)
	}
	name := t.pending.Name
	if len(r.items) >= 64 && r.items[name] == nil {
		r.mu.Unlock()
		return errors.New("session tool limit reached")
	}
	r.items[name] = t.pending
	r.mu.Unlock()
	if r.OnRegister != nil {
		r.OnRegister(name, t.pending.Example)
	}
	return nil
}

var toolName = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _-]{0,55}$`) })

func parseTool(id, source string, a Args) (*scriptTool, error) {
	name, _ := a["name"].(string)
	items, ok := a["parameters"].(Args)
	if !toolName().MatchString(name) || !ok || len(items) > 32 || len(source) > 65536 {
		return nil, errors.New("expected a named tool (max 56 characters), up to 32 parameters and 64 KiB source")
	}
	d := &scriptTool{ToolInfo: ToolInfo{Name: name, Label: name, Parameters: map[string]Args{}}, source: source}
	if id != "" {
		d.ID = id
		d.Name = id + "." + name
	}
	if raw, exists := a["ui"]; exists {
		if id == "" {
			return nil, errors.New("editor UI requires an installed extension")
		}
		ui, err := parseExtensionUI(raw, a["hasHandler"] == true)
		if err != nil {
			return nil, err
		}
		d.UI = ui
	}
	keys := slices.Sorted(maps.Keys(items))
	for _, key := range keys {
		p, ok := items[key].(Args)
		if !toolName().MatchString(key) || !ok {
			return nil, fmt.Errorf("invalid parameter %q", key)
		}
		v := p["default"]
		if v == nil {
			switch p["type"] {
			case "int", "float":
				v = int64(0)
				if p["min"] != nil {
					v = p["min"]
				}
			case "bool":
				v = false
			case "string", "material":
				v = ""
			}
			p["default"] = v
		}
		// Do not retain arbitrary data computed by the definition in the
		// registry. Only numeric bounds and validated scalar defaults survive.
		param := Args{"type": p["type"], "default": v}
		if p["type"] == "int" || p["type"] == "float" {
			param["min"], param["max"] = p["min"], p["max"]
		}
		d.Parameters[key] = param
		if text, ok := v.(string); ok && len(text) > 1024 {
			return nil, fmt.Errorf("default for %q exceeds 1 KiB", key)
		}
	}
	example, err := d.Invocation(nil)
	if err != nil {
		return nil, err
	}
	if len(example) > 4096 {
		return nil, errors.New("tool parameters exceed 4 KiB")
	}
	d.Example = example
	return d, nil
}

func numeric(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	default:
		return 0, false
	}
}

func (d ToolInfo) validate(args Args) error {
	for key := range args {
		if d.Parameters[key] == nil {
			return fmt.Errorf("unknown parameter %q", key)
		}
	}
	for key, p := range d.Parameters {
		if _, ok := args[key]; !ok {
			args[key] = p["default"]
		}
		value := args[key]
		ok := false
		switch p["type"] {
		case "int", "float":
			n, valid := numeric(value)
			ok = valid && (p["type"] == "float" || n == float64(int64(n)))
			if p["min"] != nil {
				m, valid := numeric(p["min"])
				ok = ok && valid && n >= m
			}
			if p["max"] != nil {
				m, valid := numeric(p["max"])
				ok = ok && valid && n <= m
			}
		case "bool":
			_, ok = value.(bool)
		case "string", "material":
			_, ok = value.(string)
		}
		if !ok {
			return fmt.Errorf("invalid value or range for parameter %q", key)
		}
	}
	return nil
}
