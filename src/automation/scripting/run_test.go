package scripting

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRun(t *testing.T) {
	const api = `
	local meta=setmetatable
	function create(arg)
		local data=__call("stage.create",arg)
		return meta({},{__data=data,__index=data})
	end
	`
	const script = `
	local cube=create({name="Cube",position={1,2.5,-3},visible=true})
	print("Created",cube.name)
	return cube, {2,1}, false
	`
	got, out, err := Run(t.Context(), script, api, func(name string, args map[string]any) (any, error) {
		expect := map[string]any{"name": "Cube", "position": []any{int64(1), 2.5, int64(-3)}, "visible": true}
		if name != "stage.create" || !reflect.DeepEqual(args, expect) {
			t.Fatalf("%s(%#v)", name, args)
		}
		return struct {
			Name string `json:"name"`
			ID   int64  `json:"id"`
		}{"Cube", 9007199254740993}, nil
	})
	want := []any{map[string]any{"name": "Cube", "id": int64(9007199254740993)}, []any{int64(2), int64(1)}, false}
	if err != nil || out != "Created\tCube\n" || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %q, %v", got, out, err)
	}
}

func TestIsolated(t *testing.T) {
	for range 2 {
		_, _, err := Run(t.Context(), `
			assert(not os and not io and not debug and not require and not package)
			assert(not load and not loadfile and not dofile and not string.dump)
			assert(not coroutine and not setmetatable and not getmetatable)
			assert(math.abs(-1)==1 and ("hello"):find("ll")==3)
			assert(not previous)
			previous=true
		`, "", nil)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestEmptyArrays(t *testing.T) {
	got, _, err := Run(t.Context(), "return __call('stage.list')", "", func(string, map[string]any) (any, error) {
		return []map[string]any{}, nil
	})
	if err != nil || !reflect.DeepEqual(got, []any{}) {
		t.Fatalf("got %#v, %v", got, err)
	}
}

func TestTupleDecode(t *testing.T) {
	got, _, err := Run(t.Context(), "return {{'M',1,2.5},{[3]=1,[2]=2,[1]=3},{4,true}}", "", nil)
	want := []any{[]any{"M", int64(1), 2.5}, []any{int64(3), int64(2), int64(1)}, []any{int64(4), true}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, %v", got, err)
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct{ script, part string }{
		{"error('failed')", "failed"},
		{"return __call('save')", "permission denied"},
		{"return __call('create',1)", "arguments"},
		{"return function() end", "function"},
		{"local x={}; x.x=x; return x", "cyclic"},
		{"return {[1]=2,k=3}", "objects or arrays"},
		{"return {[3]=1}", "contiguous"},
		{"return {1,nil,3}", "contiguous"},
		{"return {1,2,[1000000]=3}", "contiguous"},
		{"return {1,2,name='mixed'}", "objects or arrays"},
		{"return {'M',1,0/0}", "non-finite"},
		{"return {string.char(255),1,2}", "UTF-8"},
		{"return 0/0", "non-finite"},
		{"return string.char(255)", "UTF-8"},
		{"print(string.rep('x',65536))", "output limit"},
		{"pcall(function() return string.rep('x', 100000000) end)", "memory limit"},
		{"return table.create(100000000)", "memory limit"},
		{"local t={}; for i=1,50 do t={t,t} end; return t", "nesting limit"},
		{"local t={}; for i=1,25 do t={t,t} end; return t", "item limit"},
		{"return \x1bLua", "failed to load"},
	} {
		t.Run(tc.part, func(t *testing.T) {
			_, _, err := Run(t.Context(), tc.script, "", func(string, map[string]any) (any, error) {
				return nil, errors.New("permission denied")
			})
			if err == nil || !strings.Contains(err.Error(), tc.part) {
				t.Fatalf("%q: %v", tc.script, err)
			}
		})
	}
}

func TestInterrupt(t *testing.T) {
	for _, script := range []string{
		"pcall(function() while true do end end); return 'bypassed'",
		"table.move({}, 1, 1e13, 1)",
		"string.match(string.rep('x',1000),'x*x*x*x*x*y')",
	} {
		ctx, cancel := context.WithTimeout(t.Context(), 25*time.Millisecond)
		_, _, err := Run(ctx, script, "", nil)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, errInstructions) {
			t.Fatalf("%q: %v", script, err)
		}
	}
}

func TestInstructionLimit(t *testing.T) {
	_, _, err := Run(t.Context(), "pcall(function() while true do end end)", "", nil)
	if !errors.Is(err, errInstructions) {
		t.Fatalf("expected instruction limit, got %v", err)
	}
}
