package codegen

import (
	"errors"
	"fmt"

	"kaijuengine.com/lua"
)

// The Lua compiler validates syntax and decodes literals. Inspect only a
// literal return table. Never evaluate a project's scripts during discovery.
type luaDeclaration struct {
	tokens []lua.SourceToken
	hooks  ComponentLifecycle
}

func readDeclaration(L *lua.State, path string, source []byte) (map[string]any, ComponentLifecycle, error) {
	top := lua.GetTop(L)
	defer lua.SetTop(L, top)
	tokens, status := lua.LoadBufferTokens(L, source, "@"+path)
	if status != lua.LUA_OK {
		return nil, ComponentLifecycle{}, errors.New(lua.ToGoString(L, -1))
	}
	d := luaDeclaration{tokens: tokens, hooks: ComponentLifecycle{Persistent: true, Start: true, Destroy: true}}
	if !d.take(lua.TK_RETURN) || d.peek().Kind != '{' {
		return nil, d.hooks, errors.New("expected return { ... } with literal component metadata")
	}
	value, err := d.value(0)
	if err != nil {
		return nil, d.hooks, fmt.Errorf("line %d: %w", d.peek().Line, err)
	}
	d.take(';')
	obj, ok := value.(map[string]any)
	if !ok || d.peek().Kind != lua.TK_EOS {
		return nil, d.hooks, errors.New("expected a single component table")
	}
	return obj, d.hooks, nil
}

func (d *luaDeclaration) peek() lua.SourceToken {
	if len(d.tokens) == 0 {
		return lua.SourceToken{Kind: lua.TK_EOS}
	}
	return d.tokens[0]
}
func (d *luaDeclaration) take(kind int) bool {
	if len(d.tokens) == 0 || d.tokens[0].Kind != kind {
		return false
	}
	d.tokens = d.tokens[1:]
	return true
}

func (d *luaDeclaration) value(depth int) (any, error) {
	if depth > 12 {
		return nil, errors.New("component metadata nested too deeply")
	}
	negative := d.take('-')
	t := d.peek()
	if negative && t.Kind != lua.TK_INT && t.Kind != lua.TK_FLT {
		return nil, errors.New("expected number")
	}
	switch {
	case d.take(lua.TK_INT):
		if negative {
			return -t.Integer, nil
		}
		return t.Integer, nil
	case d.take(lua.TK_FLT):
		if negative {
			return -t.Number, nil
		}
		return t.Number, nil
	case d.take(lua.TK_STRING):
		return t.Text, nil
	case d.take(lua.TK_TRUE):
		return true, nil
	case d.take(lua.TK_FALSE):
		return false, nil
	case d.take('{'):
		obj := map[string]any{}
		var list []any
		for !d.take('}') {
			key := d.peek().Text
			keyed := d.take(lua.TK_NAME)
			if !keyed && d.take('[') {
				key = d.peek().Text
				if !d.take(lua.TK_STRING) || !d.take(']') {
					return nil, errors.New("expected quoted key")
				}
				keyed = true
			}
			if keyed {
				if !d.take('=') {
					return nil, errors.New("expected literal key = value")
				}
				if _, ok := obj[key]; ok {
					return nil, fmt.Errorf("duplicate key %q", key)
				}
			}
			var v any
			var err error
			if depth == 0 && keyed && d.take(lua.TK_FUNCTION) {
				err = d.function(key)
				// Keep the key until duplicate detection is complete.
				v = luaCallbackLiteral{}
			} else {
				v, err = d.value(depth + 1)
			}
			if err != nil {
				return nil, err
			}
			if keyed {
				obj[key] = v
			} else {
				list = append(list, v)
			}
			if !d.take(',') && !d.take(';') && d.peek().Kind != '}' {
				return nil, errors.New("expected literal metadata or inline lifecycle function")
			}
		}
		if list != nil {
			if len(obj) != 0 {
				return nil, errors.New("cannot mix named and positional values")
			}
			return list, nil
		}
		if depth == 0 {
			for k, v := range obj {
				if _, ok := v.(luaCallbackLiteral); ok {
					delete(obj, k)
				}
			}
		}
		return obj, nil
	}
	return nil, errors.New("only literals are allowed in component metadata")
}

type luaCallbackLiteral struct{}

// The chunk is already syntax checked. Count blocks ending in 'end' (the
// 'do' opens the block for both for and while). Strings and comments cannot
// be mistaken for block delimiters.
func (d *luaDeclaration) function(name string) error {
	switch name {
	case "start", "destroy":
	case "update":
		d.hooks.Update = true
	case "fixedUpdate":
		d.hooks.FixedUpdate = true
	case "lateUpdate":
		d.hooks.LateUpdate = true
	default:
		return fmt.Errorf("unknown lifecycle function %q", name)
	}
	for blocks := 1; blocks > 0; {
		switch d.peek().Kind {
		case lua.TK_EOS:
			return errors.New("unterminated function")
		case lua.TK_FUNCTION, lua.TK_IF, lua.TK_DO:
			blocks++
		case lua.TK_END:
			blocks--
		}
		d.tokens = d.tokens[1:]
	}
	return nil
}
