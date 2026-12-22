package scripting

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"

	"kaijuengine.com/lua"
)

const (
	maxDepth = 48
	maxItems = 250000
)

// Bound the expanded representation, including repeated references to shared
// tables and strings, independently from the VM's backing store.
type decoder struct {
	L     *lua.State
	path  []int
	items int
	bytes int
	slots int
}

func newDecoder(L *lua.State) *decoder {
	return &decoder{L: L, items: maxItems, bytes: 8 << 20}
}

func (d *decoder) text(idx int) (string, error) {
	d.bytes -= int(lua.RawLen(d.L, idx))
	if d.bytes < 0 {
		return "", errors.New("Lua data exceeds 8 MiB")
	}
	s := lua.ToGoString(d.L, idx)
	if !utf8.ValidString(s) {
		return "", errors.New("Lua data contains invalid UTF-8")
	}
	return s, nil
}

func (d *decoder) read(idx int) (any, error) {
	L := d.L
	d.items--
	if d.items < 0 {
		return nil, errors.New("Lua data exceeds item limit")
	}
	switch lua.Type(L, idx) {
	case lua.LUA_TNIL:
		return nil, nil
	case lua.LUA_TBOOLEAN:
		return lua.ToBoolean(L, idx) != 0, nil
	case lua.LUA_TSTRING:
		return d.text(idx)
	case lua.LUA_TNUMBER:
		if lua.IsInteger(L, idx) != 0 {
			return lua.ToIntegerX(L, idx, nil), nil
		}
		v := lua.ToNumberX(L, idx, nil)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, errors.New("Lua data contains a non-finite number")
		}
		return v, nil
	case lua.LUA_TTABLE:
		return d.table(lua.AbsIndex(L, idx))
	default:
		return nil, fmt.Errorf("cannot serialize Lua %s", lua.BytesToString(lua.TypeName(L, lua.Type(L, idx))))
	}
}

func (d *decoder) table(idx int) (any, error) {
	L := d.L
	if len(d.path) >= maxDepth || lua.CheckStack(L, 4) == 0 {
		return nil, errors.New("Lua table nesting limit exceeded")
	}
	// Hot path for vectors, path commands and other short scalar lists.
	// The same expansion, UTF-8 and finite-number checks apply.
	if values := lua.SmallTuple(L, idx); values != nil {
		d.items -= len(values)
		if d.items < 0 {
			return nil, errors.New("Lua data exceeds item limit")
		}
		for _, v := range values {
			switch x := v.(type) {
			case string:
				d.bytes -= len(x)
				if d.bytes < 0 {
					return nil, errors.New("Lua data exceeds 8 MiB")
				}
				if !utf8.ValidString(x) {
					return nil, errors.New("Lua data contains invalid UTF-8")
				}
			case float64:
				if math.IsNaN(x) || math.IsInf(x, 0) {
					return nil, errors.New("Lua data contains a non-finite number")
				}
			}
		}
		return values, nil
	}
	for _, parent := range d.path {
		if lua.RawEqual(L, parent, idx) != 0 {
			return nil, errors.New("cannot serialize a cyclic Lua table")
		}
	}
	d.path = append(d.path, idx)
	top := lua.GetTop(L)
	defer func() {
		d.path = d.path[:len(d.path)-1]
		lua.SetTop(L, top)
	}()
	// The trusted prelude may wrap entity data with property accessors.
	// Never invoke a user-defined iterator or metamethod during decoding.
	isArray := false
	if lua.GetMetatable(L, idx) != 0 {
		lua.PushGoString(L, "__data")
		if lua.RawGet(L, -2) == lua.LUA_TTABLE {
			return d.read(-1)
		}
		lua.Pop(L, 1)
		lua.PushGoString(L, "__array")
		lua.RawGet(L, -2)
		isArray = lua.ToBoolean(L, -1) != 0
		lua.Pop(L, 2)
	}
	var object map[string]any
	var array []any
	count := 0
	lua.PushNil(L)
	for lua.Next(L, idx) != 0 {
		v, err := d.read(-1)
		if err != nil {
			return nil, err
		}
		switch {
		case lua.Type(L, -2) == lua.LUA_TSTRING && array == nil:
			key, err := d.text(-2)
			if err != nil {
				return nil, err
			}
			if object == nil {
				object = make(map[string]any)
			}
			object[key] = v
		case lua.IsInteger(L, -2) != 0 && object == nil:
			// A contiguous table has exactly one Lua length. For sparse
			// tables the length can be any boundary, so verify that every
			// distinct key is in range and that all slots were populated.
			i := lua.ToIntegerX(L, -2, nil)
			if array == nil {
				n := lua.RawLen(L, idx)
				// Count reservations as well as decoded items. A malicious
				// nested sparse table can report a large length at every level.
				if n > uint64(maxItems-d.slots) {
					return nil, errors.New("Lua data exceeds item limit")
				}
				d.slots += int(n)
				if n == 0 {
					return nil, errors.New("array indices must be contiguous from 1")
				}
				array = make([]any, n)
			}
			if i < 1 || i > int64(len(array)) {
				return nil, errors.New("array indices must be contiguous from 1")
			}
			array[i-1] = v
			count++
		default:
			return nil, errors.New("Lua tables must be objects or arrays")
		}
		lua.Pop(L, 1)
	}
	if array != nil {
		if count != len(array) {
			return nil, errors.New("array indices must be contiguous from 1")
		}
		return array, nil
	}
	if object == nil && isArray {
		return []any{}, nil
	}
	if object == nil {
		object = map[string]any{}
	}
	return object, nil
}

// push accepts plain Go results and honors JSON tags on typed operation data.
func push(L *lua.State, v any, depth int) error {
	if depth > maxDepth || lua.CheckStack(L, 3) == 0 {
		return errors.New("operation result nesting limit exceeded")
	}
	switch x := v.(type) {
	case nil:
		lua.PushNil(L)
	case string:
		lua.PushGoString(L, x)
	case bool:
		lua.PushGoBoolean(L, x)
	case int:
		lua.PushInteger(L, int64(x))
	case int64:
		lua.PushInteger(L, x)
	case float64:
		lua.PushNumber(L, x)
	case json.Number:
		if n, err := x.Int64(); err == nil {
			lua.PushInteger(L, n)
		} else if _, err := strconv.ParseUint(x.String(), 10, 64); err == nil {
			// Lua integers are signed. Preserve large uint64 defaults and
			// enum values as decimal text instead of rounding through a double.
			lua.PushGoString(L, x.String())
		} else if f, err := x.Float64(); err == nil {
			lua.PushNumber(L, f)
		} else {
			return err
		}
	case []any:
		lua.NewTable(L, len(x), 0)
		// Lua has no distinct empty array type. Preserve empty operation
		// results across a Lua round trip without adding enumerable fields.
		if len(x) == 0 {
			lua.NewTable(L, 0, 1)
			lua.PushGoBoolean(L, true)
			lua.SetField(L, -2, lua.StringToBytes("__array"))
			lua.SetMetatable(L, -2)
		}
		for i, item := range x {
			if err := push(L, item, depth+1); err != nil {
				return err
			}
			lua.RawSetI(L, -2, int64(i+1))
		}
	case map[string]any:
		lua.NewTable(L, 0, len(x))
		for key, item := range x {
			lua.PushGoString(L, key)
			if err := push(L, item, depth+1); err != nil {
				return err
			}
			lua.RawSet(L, -3)
		}
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return err
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		var decoded any
		if err = dec.Decode(&decoded); err != nil {
			return err
		}
		return push(L, decoded, depth)
	}
	return nil
}
