package stages

import (
	"bytes"
	"encoding/json"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/build"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/matrix"
)

type stageComponentTrace struct {
	t      *testing.T
	events []string
}

type stageComponentData struct{ Value int }
type stageComponentLegacy struct{}

func (stageComponentLegacy) Init(e *engine.Entity, h *engine.Host) {
	trace := h.Game().(*stageComponentTrace)
	trace.events = append(trace.events, "legacy")
	other := h.EntityById("other")
	// Even later entities and later initialization phases must be queryable.
	a, okA := engine.GetComponent[stageComponentBehavior](e)
	b, okB := engine.GetComponent[stageComponentBehavior](other)
	data, okData := engine.GetComponent[stageComponentData](other)
	if !okA || !okB || !okData || a.Speed != 7 || b.Speed != 0 || data.Value != 12 {
		trace.t.Fatal("missing authored or default values during legacy Init")
	}
	if a.state != 0 || b.state != 0 {
		trace.t.Fatal("private runtime state survived serialization or Init ran early")
	}
	other.Deactivate()
}

type stageComponentBehavior struct {
	Speed matrix.Float `default:"7" field:"speed"`
	state int
}

func (*stageComponentBehavior) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhasePhysicsConstraint
}

func (c *stageComponentBehavior) Init(e *engine.Entity, h *engine.Host) {
	trace := h.Game().(*stageComponentTrace)
	trace.events = append(trace.events, "init:"+string(e.Id()))
	c.state = 1
}

func (c *stageComponentBehavior) Start(ctx engine.Context) {
	trace := ctx.Host.Game().(*stageComponentTrace)
	trace.events = append(trace.events, "start:"+string(ctx.Entity.Id()))
	if c.state != 1 || engine.MustGetComponent[stageComponentBehavior](ctx.Host.EntityById("other")).state != 1 {
		trace.t.Fatal("Start ran before all persistent instance initializers")
	}
	c.state++
}

func (c *stageComponentBehavior) Destroy(ctx engine.Context) {
	trace := ctx.Host.Game().(*stageComponentTrace)
	trace.events = append(trace.events, "destroy:"+string(ctx.Entity.Id()))
	if c.state == 0 {
		trace.t.Error("component cleared before Destroy")
	}
}

// Generated game packages also register exactly once for the process lifetime.
var registerStageComponents = sync.OnceValue(func() error {
	if err := engine.RegisterEntityData(stageComponentLegacy{}); err != nil {
		return err
	}
	if err := engine.RegisterComponent(engine.ComponentHooks[stageComponentData]{}); err != nil {
		return err
	}
	return engine.RegisterComponent(engine.ComponentHooks[stageComponentBehavior]{
		ID:      "test.behavior",
		Start:   (*stageComponentBehavior).Start,
		Destroy: (*stageComponentBehavior).Destroy,
	})
})

func TestStageComponentLifecycle(t *testing.T) {
	if err := registerStageComponents(); err != nil {
		t.Fatal(err)
	}
	s := Stage{Entities: []EntityDescription{
		{Id: "first", Scale: matrix.Vec3One()},
		{Id: "other", Scale: matrix.Vec3One()},
	}}
	var raw []byte
	if build.Debug {
		key := "test.behavior"
		s.Entities[0].DataBinding = []EntityDataBinding{
			{RegistraionKey: key},
			{RegistraionKey: pod.QualifiedNameForLayout(stageComponentLegacy{})},
		}
		s.Entities[1].DataBinding = []EntityDataBinding{
			{RegistraionKey: key, Fields: map[string]any{"speed": 0}},
			{RegistraionKey: pod.QualifiedNameForLayout(stageComponentData{}), Fields: map[string]any{"Value": 12}},
		}
		var err error
		raw, err = json.Marshal(s.ToMinimized())
		if err != nil {
			t.Fatal(err)
		}
	} else {
		// Packaged stages contain resolved defaults. Seed private state to
		// verify that only authored fields survive the actual POD round trip.
		s.Entities[0].RawDataBinding = []any{stageComponentBehavior{Speed: 7, state: 99}, stageComponentLegacy{}}
		s.Entities[1].RawDataBinding = []any{stageComponentBehavior{state: 99}, stageComponentData{Value: 12}}
		var buf bytes.Buffer
		if err := pod.NewEncoder(&buf).Encode(s); err != nil {
			t.Fatal(err)
		}
		raw = buf.Bytes()
	}
	loaded, err := Deserialize(raw)
	if err != nil {
		t.Fatal(err)
	}
	h := engine.NewHost("stage components", nil, nil)
	trace := &stageComponentTrace{t: t}
	h.SetGame(trace)
	entities := loaded.Load(h).EntitiesById
	first, other := entities["first"], entities["other"]
	want := []string{"legacy", "init:first", "init:other", "start:first"}
	if !slices.Equal(trace.events, want) || other.IsActive() {
		t.Fatalf("stage startup events %v, want %v with other disabled", trace.events, want)
	}
	if engine.HasComponent[stageComponentLegacy](first) {
		t.Fatal("Init-only binding retained as a persistent component")
	}
	ref := engine.RefComponent[stageComponentBehavior](first)
	if c, ok := ref.Get(); !ok || c.state != 2 {
		t.Fatal("runtime state was not retained across Init and Start")
	}
	first.ForceCleanup()
	other.ForceCleanup()
	want = append(want, "destroy:first", "destroy:other")
	if _, ok := ref.Get(); ok || !slices.Equal(trace.events, want) {
		t.Fatalf("cleanup left a live reference or missed a callback: %v", trace.events)
	}
}
