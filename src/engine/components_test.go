package engine

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func lifecycleHost() *Host {
	h := &Host{Updater: NewUpdater(), LateUpdater: NewUpdater()}
	h.workGroup.Init()
	h.FixedClock().SetFixedTimeStep(.125)
	return h
}

type disposableProbe struct{ calls *int }

func (p disposableProbe) Init(*Entity, *Host) { (*p.calls)++ }

func TestLifecycleInitOnlyHasNoScheduler(t *testing.T) {
	h := lifecycleHost()
	e := h.NewEntity()
	var load ComponentLoad
	count := 0
	for range 100_000 {
		if !load.Bind(h, e, disposableProbe{&count}) {
			t.Fatal("Init-only binding rejected")
		}
	}
	load.Finish(h)
	if count != 100_000 || h.components != nil || e.components != nil {
		t.Fatalf("Init ran %d times, manager retained: %t", count, h.components != nil)
	}
}

type lifecycleSpawn struct{ nested *Entity }

func (s *lifecycleSpawn) Init(e *Entity, h *Host) {
	AddComponent[batchProbe](s.nested)
}

func TestLifecycleNextAdmissionAndStaleRemoval(t *testing.T) {
	h := lifecycleHost()
	e := h.NewEntity()
	AddComponent(e, lifecycleSpawn{nested: e})
	h.AdvanceSimulation(.125)
	ref := RefComponent[batchProbe](e)
	b, ok := ref.Get()
	if !ok || b.sum != 0 {
		t.Fatal("attachment from Init should be visible but wait to tick")
	}
	h.AdvanceSimulation(.125)
	if b.sum != .75 || !ref.Remove() || ref.Remove() {
		t.Fatal("incorrect admission or duplicate removal")
	}
	h.AdvanceSimulation(.125)
	other := AddComponent[batchProbe](e)
	if other != b || ref.Remove() {
		t.Fatal("stale removal reached recycled slot")
	}
	h.AdvanceSimulation(.125)
	if other.sum != .75 {
		t.Fatal("replacement failed to update")
	}
}

type lifeProbe struct {
	log    *[]string
	side   UpdateId
	onTick func(Context)
}

func (p *lifeProbe) record(name string) { *p.log = append(*p.log, name) }
func (p *lifeProbe) Init(e *Entity, h *Host) {
	if MustGetComponent[lifeProbe](e) != p {
		panic("Init received a copy")
	}
	p.record("init")
}
func (p *lifeProbe) Start(c Context) { p.record("start") }
func (p *lifeProbe) Update(c Context, dt matrix.Float) {
	p.record("update")
	if p.onTick != nil {
		p.onTick(c)
	}
}
func (p *lifeProbe) FixedUpdate(c Context, dt matrix.Float) { p.record("fixed") }
func (p *lifeProbe) LateUpdate(c Context, dt matrix.Float)  { p.record("late") }
func (p *lifeProbe) Destroy(c Context) {
	p.record("destroy")
	c.Host.Updater.RemoveUpdate(&p.side)
}

func TestLifecycleAdmissionAndInactiveHierarchy(t *testing.T) {
	h := lifecycleHost()
	parent, e := h.NewEntity(), h.NewEntity()
	e.SetParent(parent)
	var log []string
	check := func(want ...string) {
		t.Helper()
		if !slices.Equal(log, want) {
			t.Fatalf("got %v, expected %v", log, want)
		}
		log = nil
	}
	parent.Deactivate()
	p := AddComponent[lifeProbe](e, lifeProbe{log: &log})
	h.updateSimulation(.125)
	check("init")
	parent.Activate()
	h.updateSimulation(.25)
	check("start", "update", "fixed", "fixed", "late")
	p.onTick = func(c Context) { c.Entity.Deactivate() }
	h.updateSimulation(.125)
	check("update")
	for _, list := range h.components.phases {
		if len(list) != 0 {
			t.Fatal("disabled type still scheduled")
		}
	}
	h.updateSimulation(.125)
	check()
	e.Activate()
	p.onTick = nil
	h.updateSimulation(.125)
	check("update", "fixed", "late")
	e.Deactivate()
	h.DestroyEntity(parent)
	h.updateSimulation(.125)
	h.processDestroyedEntities()
	check("destroy")
}

func TestLifecycleMutationAndManualCallback(t *testing.T) {
	h := lifecycleHost()
	e, child := h.NewEntity(), h.NewEntity()
	var log []string
	p := AddComponent[lifeProbe](e, lifeProbe{log: &log})
	p.side = h.Updater.AddUpdate(func(float64) { p.record("manual") })
	p.onTick = func(c Context) {
		AddComponent[lifeProbe](child, lifeProbe{log: &log})
		c.Host.DestroyEntity(c.Entity)
		p.record("requested")
	}
	h.updateSimulation(.125)
	if !slices.Equal(log, []string{"init", "start", "update", "requested", "manual", "destroy"}) {
		t.Fatalf("callback disrupted by mutation: %v", log)
	}
	h.processDestroyedEntities()
	log = nil
	h.updateSimulation(.125)
	if !slices.Equal(log, []string{"init", "start", "update", "fixed", "late"}) {
		t.Fatalf("incorrect second frame: %v", log)
	}
	h.closeComponents()
	if log[len(log)-1] != "destroy" {
		t.Fatal("missing teardown cleanup")
	}
}

type componentData struct {
	N        int
	retained *int
}

func TestTypedComponentsAndSlotReuse(t *testing.T) {
	h := NewHost("typed", nil, nil)
	e := NewEntity(h.WorkGroup())
	a := AddComponent[componentData](e, componentData{N: 1, retained: new(int)})
	ref := RefComponent[componentData](e)
	b := AddComponent[componentData](e, componentData{N: 2})
	for range 1200 {
		AddComponent[componentData](h.NewEntity())
	}
	h.beginComponents()
	h.endComponents()
	if v, ok := ref.Get(); !ok || v != a || v.N != 1 {
		t.Fatal("pool growth invalidated handle")
	}
	if !HasComponent[componentData](e) || MustGetComponent[componentData](e) != b {
		t.Fatal("singular access did not return newest")
	}
	buf := GetComponents[componentData](e)
	if !slices.Equal(buf, []*componentData{b, a}) {
		t.Fatal("incorrect duplicate lookup")
	}
	if n := testing.AllocsPerRun(100, func() { buf = GetComponents(e, buf) }); n != 0 {
		t.Fatalf("snapshot allocs: %g", n)
	}
	if !RemoveComponent(e, a) || RemoveComponent(e, a) {
		t.Fatal("removal misreported")
	}
	if _, ok := ref.Get(); ok {
		t.Fatal("removed component still resolves")
	}
	h.updateSimulation(.125)
	c := AddComponent[componentData](e)
	if a != c || c.N != 0 || c.retained != nil {
		t.Fatal("slot not cleared and reused")
	}
	if _, ok := ref.Get(); ok {
		t.Fatal("stale generation resolved")
	}
	if !RemoveComponent[componentData](e) || MustGetComponent[componentData](e) != b {
		t.Fatal("wrong duplicate removed")
	}
	h.updateSimulation(.125)
	for _, phase := range h.components.phases {
		if len(phase) > 0 {
			t.Fatal("pure data scheduled")
		}
	}
}

func TestLifecycleRemoveBeforeAdmissionAndCleanup(t *testing.T) {
	h := lifecycleHost()
	e := h.NewEntity()
	var log []string
	AddComponent[lifeProbe](e, lifeProbe{log: &log})
	e.ForceCleanup()
	// The recycled slot must not honor the previous occupant's pending Init.
	other := h.NewEntity()
	AddComponent[lifeProbe](other, lifeProbe{log: &log})
	h.updateSimulation(.125)
	if !slices.Equal(log, []string{"init", "start", "update", "fixed", "late"}) {
		t.Fatal(log)
	}
	h.DestroyEntity(other)
	h.processDestroyedEntities()
	h.updateSimulation(.125)
	if !slices.Equal(log, []string{"init", "start", "update", "fixed", "late", "destroy"}) {
		t.Fatal(log)
	}
}

type batchProbe struct{ sum matrix.Float }

func (p *batchProbe) Update(c Context, dt matrix.Float)      { p.sum += dt }
func (p *batchProbe) FixedUpdate(c Context, dt matrix.Float) { p.sum += 2 * dt }
func (p *batchProbe) LateUpdate(c Context, dt matrix.Float)  { p.sum += 3 * dt }

// Mirror the generated direct calls in the allocation test and benchmarks.
func runBatchProbes(bs []*ComponentBatch[batchProbe], dt matrix.Float) {
	for _, b := range bs {
		for _, i := range b.Active {
			b.Values[i].Update(Context{Host: b.Host, Entity: b.Entities[i]}, dt)
		}
	}
}
func init() {
	if err := RegisterComponent(ComponentHooks[batchProbe]{
		Update: runBatchProbes,
		FixedUpdate: func(bs []*ComponentBatch[batchProbe], dt matrix.Float) {
			for _, b := range bs {
				for _, i := range b.Active {
					b.Values[i].FixedUpdate(Context{b.Host, b.Entities[i]}, dt)
				}
			}
		},
		LateUpdate: func(bs []*ComponentBatch[batchProbe], dt matrix.Float) {
			for _, b := range bs {
				for _, i := range b.Active {
					b.Values[i].LateUpdate(Context{b.Host, b.Entities[i]}, dt)
				}
			}
		},
	}); err != nil {
		panic(err)
	}
}

func TestLifecycleActiveSetsAndAllocations(t *testing.T) {
	h := lifecycleHost()
	entities := make([]*Entity, 1000)
	for i := range entities {
		entities[i] = h.NewEntity()
		AddComponent[batchProbe](entities[i])
	}
	h.updateSimulation(.125)
	for i, e := range entities {
		if i%3 != 0 {
			e.Deactivate()
		}
	}
	h.updateSimulation(.125)
	for i, e := range entities {
		want := matrix.Float(.75)
		if i%3 == 0 {
			want = 1.5
		}
		if got := MustGetComponent[batchProbe](e).sum; got != want {
			t.Fatalf("slot %d got %g want %g", i, got, want)
		}
	}
	run := func() { h.updateSimulation(.125) }
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("mixed frame: %v allocs", n)
	}
	for _, e := range entities {
		e.Deactivate()
	}
	run()
	for _, list := range h.components.phases {
		if len(list) > 0 {
			t.Fatal("empty batches still scheduled")
		}
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatalf("disabled frame: %v allocs", n)
	}
	toggle := func() {
		for _, e := range entities {
			e.Activate()
		}
		run()
		for _, e := range entities {
			e.Deactivate()
		}
		run()
	}
	if n := testing.AllocsPerRun(20, toggle); n != 0 {
		t.Fatalf("reactivation: %v allocs", n)
	}
}
