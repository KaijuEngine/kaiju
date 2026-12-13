package plugins

import (
	"strings"
	"testing"

	"kaijuengine.com/lua"
)

func TestLifecycleProtectedCall(t *testing.T) {
	vm, err := NewScriptVM(testPluginDB(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	if err := vm.DoStringNamed(`
		local function bad() error("missing target") end
		function tick(id, dt) bad() end
		setmetatable(_G, {__index = function() error("unexpected lookup") end})
		return table.unpack({[40] = "sentinel"}, 1, 40)
	`, "@test.lua"); err != nil {
		t.Fatal(err)
	}
	top := lua.GetTop(vm.runtime)
	if !vm.HasGlobalFunction("tick") || vm.HasGlobalFunction("missing") {
		t.Fatal("invalid function lookup")
	}
	for range 3 {
		err := vm.CallLifecycle("tick", "player", .5)
		if err == nil || !strings.Contains(err.Error(), "missing target") ||
			!strings.Contains(err.Error(), "stack traceback:") || !strings.Contains(err.Error(), "test.lua") {
			t.Fatalf("expected traceback, got %v", err)
		}
	}
	if err := vm.DoStringNamed(`function tick(id, dt) assert(id=="player" and dt==.5) return 12 end`, "@new.lua"); err != nil {
		t.Fatal(err)
	}
	if err := vm.CallLifecycle("tick", "player", .5); err != nil {
		t.Fatal(err)
	}
	if lua.GetTop(vm.runtime) != top || lua.ToGoString(vm.runtime, -1) != "sentinel" {
		t.Fatal("callback changed Lua stack")
	}
	vm.Close()
	if vm.HasGlobalFunction("tick") || vm.CallLifecycle("tick", "player", .5) == nil {
		t.Fatal("closed VM accepted callback")
	}
}
