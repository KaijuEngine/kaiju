package engine

import (
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/plugins"
)

func TestLuaComponentIsolation(t *testing.T) {
	db := assets.NewMockDB(map[string][]byte{
		filepath.Join("plugins", "debugger.lua"): nil,
		filepath.Join("plugins", "globals.lua"):  nil,
	})
	vm, err := plugins.NewScriptVM(db, "")
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Close()
	run := func(script string) {
		t.Helper()
		if err := vm.DoStringNamed(script, "@actor.lua"); err != nil {
			t.Fatal(err)
		}
	}
	run(`
		started, ticks, fixed, late, stopped, healthy = 0, 0, 0, 0, 0, 0
		function begin(id) assert(id == "player") started = started + 1 end
		function tick(id, dt)
			ticks = ticks + 1
			error("missing target")
		end
		function simulate(id, dt) assert(dt == .125) fixed = fixed + 1 end
		function after(id) late = late + 1 end
		function finish(id) assert(id == "player") stopped = stopped + 1 end
		function good(id) healthy = healthy + 1 end
	`)
	h := &Host{entitiesById: make(map[EntityId]*Entity)}
	h.WorkGroup().Init()
	h.FixedClock().SetFixedTimeStep(.125)
	e := h.NewEntity()
	h.SetEntityId(e, "player")
	if _, err := AttachLuaComponent(e, vm, LuaCallbacks{Update: "tick", LateUpdate: "missing"}); err == nil || e.components != nil {
		t.Fatal("invalid hook should fail atomically")
	}
	handle, err := AttachLuaComponent(e, vm, LuaCallbacks{
		Start: "begin", Update: "tick", FixedUpdate: "simulate", LateUpdate: "after", Destroy: "finish", SuspendAfter: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AttachLuaComponent(e, vm, LuaCallbacks{Update: "good"}); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		h.updateSimulation(.125)
	}
	if f, ok := handle.Failure("Update"); !ok || f.Count != 2 || !f.Suspended || !strings.Contains(f.Message, "missing target") {
		t.Fatalf("expected suspended update, got %+v", f)
	}
	run(`assert(started==1 and ticks==2 and fixed==4 and late==4 and healthy==4)
		function tick(id, dt) assert(dt == .125) ticks = ticks + 1 end`)
	e.Deactivate()
	handle.Reset()
	h.updateSimulation(.125)
	run(`assert(ticks==2 and healthy==4)`)
	e.Activate()
	h.updateSimulation(.125)
	run(`assert(started==1 and ticks==3 and healthy==5)`)
	if _, ok := handle.Failure("Update"); ok {
		t.Fatal("reset did not resume callback")
	}
	handle.Detach()
	h.updateSimulation(.125)
	handle.Detach()
	run(`assert(stopped==1 and ticks==3 and healthy==6)`)
	if h.hasFixedComponents() || len(h.components.phases[latePhase]) != 0 {
		t.Fatal("unrequested callbacks kept scheduled")
	}
}
