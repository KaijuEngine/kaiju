package session

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"kaijuengine.com/automation/scripting"
)

// Toolbox stores session-local script sources, never closures or VM pointers.
// Invocations always use the caller's current permissions and transaction.
type Toolbox struct {
	mu         sync.RWMutex
	items      map[string]*scriptTool
	OnRegister func(name, example string)
}

type scriptTool struct {
	name, source, example string
	params                map[string]Args
}

type toolRun struct {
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
	for _, name := range slices.Sorted(maps.Keys(r.items)) {
		out = append(out, Operation{Name: "tools." + name, Usage: r.items[name].example})
	}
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
			t.pending, err = parseTool(source, a)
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
		t.registry.mu.RLock()
		def := t.registry.items[name]
		t.registry.mu.RUnlock()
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
		started := false
		v, _, err := scripting.Run(ctx, def.source, prelude, func(name string, p Args) (any, error) {
			if !started && name == "tools.define" && p["name"] == def.name {
				started = true
				return args, nil
			}
			// A reusable tool may be authored by another client. Restrict
			// it to queries and reversible changes even in a trusted session.
			if started {
				switch name {
				case "stage.summary", "stage.components", "stage.list", "stage.get", "stage.create", "stage.set", "stage.duplicate", "stage.delete", "selection", "assets.list", "assets.get", "history.label", "history.abort", "supports", "session", "help":
					return call(name, p)
				}
			}
			return nil, fmt.Errorf("%s is unavailable in registered tools", name)
		})
		t.failure = err
		return v, err
	}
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
	name := t.pending.name
	if len(r.items) >= 64 && r.items[name] == nil {
		r.mu.Unlock()
		return errors.New("session tool limit reached")
	}
	r.items[name] = t.pending
	r.mu.Unlock()
	if r.OnRegister != nil {
		r.OnRegister(name, t.pending.example)
	}
	return nil
}

var toolName = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _-]{0,55}$`) })

func parseTool(source string, a Args) (*scriptTool, error) {
	name, _ := a["name"].(string)
	items, ok := a["parameters"].(Args)
	if !toolName().MatchString(name) || !ok || len(items) > 32 || len(source) > 65536 {
		return nil, errors.New("expected a named tool (max 56 characters), up to 32 parameters and 64 KiB source")
	}
	d := &scriptTool{name: name, source: source, params: map[string]Args{}}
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
		d.params[key] = param
	}
	if err := d.validate(Args{}); err != nil {
		return nil, err
	}
	var params []string
	for _, key := range keys {
		v := d.params[key]["default"]
		if text, ok := v.(string); ok && len(text) > 1024 {
			return nil, fmt.Errorf("default for %q exceeds 1 KiB", key)
		}
		params = append(params, fmt.Sprintf("[%q]=%#v", key, v))
	}
	d.example = fmt.Sprintf("return kaiju.editor.run_tool(%q, {%s})", name, strings.Join(params, ", "))
	if len(d.example) > 4096 {
		return nil, errors.New("tool parameters exceed 4 KiB")
	}
	return d, nil
}

func numeric(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	default:
		return 0, false
	}
}

func (d *scriptTool) validate(args Args) error {
	for key := range args {
		if d.params[key] == nil {
			return fmt.Errorf("unknown parameter %q", key)
		}
	}
	for key, p := range d.params {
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
