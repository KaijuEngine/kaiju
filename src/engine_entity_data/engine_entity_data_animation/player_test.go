package engine_entity_data_animation

import (
	"encoding/json"
	"slices"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/matrix"
)

type testComponent struct {
	level    float64
	events   []float64
	callback func()
}

func init() {
	engine.RegisterAnimationProperty("test", `{"name":"level","type":"float","animate":true,"min":0,"max":1}`,
		func(v *testComponent, i int) float64 { return v.level },
		func(v *testComponent, i int, x float64) { v.level = x })
	engine.RegisterAnimationCue("test", `{"name":"signal","args":[{"name":"factor","type":"float"}]}`,
		func(args []json.RawMessage) (func(*testComponent, engine.Context), error) {
			var factor float64
			if err := json.Unmarshal(args[0], &factor); err != nil {
				return nil, err
			}
			return func(v *testComponent, ctx engine.Context) {
				v.events = append(v.events, v.level*factor)
				if v.callback != nil {
					v.callback()
				}
			}, nil
		})
}

func decode(t *testing.T, source string) *animation.Plan {
	t.Helper()
	p, err := animation.Decode([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const openJSON = `{"name":"Open","duration":1,"tracks":[
    {"target":"lid","property":"rotation","axis":"x","keys":[{"time":0,"value":0},{"time":1,"value":90}]},
    {"target":"lid","property":"position","axis":"y","keys":[{"time":0,"value":0},{"time":1,"value":4}]},
    {"component":"test","property":"level","keys":[{"time":0,"value":0},{"time":1,"value":1}]}
],"cues":[{"time":0.5,"component":"test","event":"signal","args":[2],"reverse":true}]}`

func TestComponentLoadMultipleInstances(t *testing.T) {
	h := engine.NewHost("test", nil, assets.NewMockDB(map[string][]byte{"open": []byte(openJSON), "idle": []byte(`{"name":"Idle","duration":1,"tracks":[{"property":"scale","axis":"z","keys":[{"time":0,"value":2}]}]}`)}))
	var load engine.ComponentLoad
	bind := func(e *engine.Entity, c any) {
		t.Helper()
		if !load.Bind(h, e, c) {
			t.Fatalf("bind %T", c)
		}
	}
	var roots, lids []*engine.Entity
	for i, id := range []engine.EntityId{"first", "second"} {
		e := h.NewEntity()
		e.Transform.SetRotation(matrix.Vec3{0, 0, 90})
		e.Transform.SetScale(matrix.Vec3{2, 3, 4})
		lid := h.NewEntity()
		lid.SetParent(e)
		lid.Transform.SetLocalPosition(matrix.Vec3{5, 1, 0})
		lid.Transform.SetRotation(matrix.Vec3{10, 0, 0})
		h.SetEntityId(lid, id)
		roots = append(roots, e)
		lids = append(lids, lid)
		engine.AddComponent(e, testComponent{level: .2})
		bind(e, AnimationPlayer{Autoplay: i == 0, Speed: 1, Mode: "once", RestoreOnStop: true})
		bind(e, AnimationClip{Name: "Open", Clip: "open"})
		bind(lid, AnimationClip{Name: "Idle", Clip: "idle"})
		bind(lid, AnimationTarget{Slot: "lid", Target: id})
	}
	load.Finish(h)
	a, b := PlayerFor(roots[0]), PlayerFor(roots[1])
	if a == nil || b == nil || !a.Playing() || b.Playing() || !slices.Equal(a.Names(), []string{"Idle", "Open"}) {
		t.Fatal("missing named players")
	}
	v := engine.MustGetComponent[testComponent](roots[0])
	h.AdvanceSimulation(.75)
	if got := lids[0].Transform.LocalPosition(); got != (matrix.Vec3{5, 4, 0}) {
		t.Fatal(got)
	}
	if got := lids[1].Transform.LocalPosition(); got != (matrix.Vec3{5, 1, 0}) {
		t.Fatal("cross-instance write", got)
	}
	if v.level != .75 || !slices.Equal(v.events, []float64{1}) {
		t.Fatal(v)
	}
	if err := a.SetProgress(.5); err != nil || a.Playing() || a.Progress() != .5 || len(v.events) != 1 {
		t.Fatal(err, v)
	}
	if err := a.SetProgress(1.1); err == nil || a.Time() != .5 {
		t.Fatal("invalid seek changed time")
	}
	if err := a.Resume(); err != nil {
		t.Fatal(err)
	}
	h.AdvanceSimulation(.5)
	if a.Playing() || len(v.events) != 1 || lids[0].Transform.Rotation()[0] != 100 {
		t.Fatal("completion/seek fired cue")
	}
	if err := a.Play("Open"); err != nil {
		t.Fatal(err)
	}
	h.AdvanceSimulation(.25)
	if lids[0].Transform.Rotation()[0] != 32.5 {
		t.Fatal("relative replay accumulated")
	}
	if err := a.Play("Idle"); err != nil || roots[0].Transform.Scale()[2] != 8 || lids[0].Transform.Rotation()[0] != 100 {
		t.Fatal("switch did not restore", err)
	}
	if err := b.Play("Open"); err != nil {
		t.Fatal(err)
	}
	h.AdvanceSimulation(.5)
	if lids[1].Transform.Rotation()[0] != 55 || len(engine.MustGetComponent[testComponent](roots[1]).events) != 1 {
		t.Fatal("second instance")
	}
	engine.RemoveComponent[AnimationPlayer](roots[1])
	h.AdvanceSimulation(.1)
	if PlayerFor(roots[1]) != nil || lids[1].Transform.Rotation()[0] != 10 {
		t.Fatal("removal did not restore")
	}
}

func TestOwnershipAndRestoration(t *testing.T) {
	h := engine.NewHost("test", nil, nil)
	target := h.NewEntity()
	target.Transform.SetPosition(matrix.Vec3{3, 5, 7})
	x := decode(t, `{"name":"X","duration":1,"tracks":[{"target":"point","property":"position","axis":"x","mode":"absolute","keys":[{"time":0,"value":10}]}]}`)
	y := decode(t, `{"name":"Y","duration":1,"tracks":[{"target":"point","property":"position","axis":"y","keys":[{"time":0,"value":3}]}]}`)
	makePlayer := func() *Player {
		p, err := NewPlayer(h, h.NewEntity(), AnimationPlayer{Mode: "once", Speed: 1, RestoreOnStop: true, RestoreOnFinish: true}, map[string]*animation.Plan{"X": x, "Y": y}, map[string]*engine.Entity{"point": target})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b := makePlayer(), makePlayer()
	if a.Play("X") != nil || b.Play("Y") != nil {
		t.Fatal("disjoint axes rejected")
	}
	if err := b.Play("X"); err == nil || b.Name() != "Y" || !b.Playing() {
		t.Fatal("conflict did not preserve previous playback")
	}
	target.Transform.SetPosition(matrix.Vec3{9, 4, 12})
	h.AdvanceSimulation(.1)
	if got := target.Transform.Position(); got != (matrix.Vec3{10, 8, 12}) {
		t.Fatal(got)
	}
	a.Close()
	h.AdvanceSimulation(1)
	if got := target.Transform.Position(); got != (matrix.Vec3{3, 5, 12}) {
		t.Fatal(got)
	}
	if b.Play("X") != nil || a.Resume() == nil {
		t.Fatal("ownership not released")
	}
	h.DestroyEntity(target)
	h.AdvanceSimulation(.25)
	if b.Err() == nil || b.Playing() {
		t.Fatal("destroyed target retained")
	}
}

func TestAnchoredCuesDuringGamePlayback(t *testing.T) {
	h := engine.NewHost("test", nil, nil)
	e := h.NewEntity()
	v := engine.AddComponent[testComponent](e)
	plan := decode(t, `{"name":"Open","duration":1,
		"tracks":[{"component":"test","property":"level","keys":[{"time":0,"value":0},{"time":1,"value":1}]}],
		"markers":[{"name":"Released","time":0.625}],
		"cues":[
			{"component":"test","event":"signal","args":[2],"marker":"Released","offset":0.125},
			{"component":"test","event":"signal","args":[1],"crossing":{"component":"test","property":"level","value":0.25,"direction":"rising"}}
		]}`)
	p, err := NewPlayer(h, e, AnimationPlayer{Mode: "once", Speed: 1, Autoplay: true}, map[string]*animation.Plan{"open": plan}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range []float64{1, 0} {
		if err = p.Seek(at); err != nil {
			t.Fatal(err)
		}
	}
	if len(v.events) != 0 {
		t.Fatal("scrub dispatched events", v.events)
	}
	if err = p.Resume(); err != nil {
		t.Fatal(err)
	}
	h.AdvanceSimulation(1.25)
	h.AdvanceSimulation(.25)
	if !slices.Equal(v.events, []float64{.25, 1.5}) {
		t.Fatal("unexpected crossing order or sampled values", v.events)
	}
}

func TestCuesAndLifetime(t *testing.T) {
	h := engine.NewHost("test", nil, nil)
	e := h.NewEntity()
	v := engine.AddComponent[testComponent](e)
	p, err := NewPlayer(h, e, AnimationPlayer{Mode: "pingpong", Speed: 2, Autoplay: true}, map[string]*animation.Plan{"a": decode(t, openJSON)}, map[string]*engine.Entity{"lid": h.NewEntity()})
	if err != nil {
		t.Fatal(err)
	}
	h.AdvanceSimulation(1.875)
	if len(v.events) != 4 || p.Time() != .25 {
		t.Fatal(v.events, p.Time())
	}
	e.Deactivate()
	h.AdvanceSimulation(1)
	e.Activate()
	p.Pause()
	if err = p.Resume(); err != nil {
		t.Fatal(err)
	}
	h.AdvanceSimulation(.125)
	if p.Time() != 0 || len(v.events) != 4 {
		t.Fatal(p.Time(), v.events)
	}
	v.callback = p.Stop
	h.AdvanceSimulation(2)
	if len(v.events) != 5 || p.Playing() || p.Time() != 0 {
		t.Fatal("interruption failed", v.events)
	}
	if err = p.Play(""); err != nil {
		t.Fatal(err)
	}
	engine.RemoveComponent(e, v)
	replacement := engine.AddComponent(e, testComponent{level: .125})
	h.AdvanceSimulation(.5)
	if p.Playing() || p.Err() == nil || replacement.level != .125 || len(replacement.events) != 0 {
		t.Fatal("retargeted a removed component")
	}
}

func TestBindingValidation(t *testing.T) {
	h := engine.NewHost("test", nil, nil)
	e := h.NewEntity()
	v := engine.AddComponent(e, testComponent{level: .5})
	for _, src := range []string{
		openJSON,
		`{"name":"Bad","duration":1,"tracks":[{"component":"test","property":"level","keys":[{"time":0,"value":0,"interpolation":"cubic","out":20},{"time":1,"value":0}]}]}`,
		`{"name":"Bad","duration":1,"cues":[{"time":0,"component":"test","event":"signal","args":["bad"]}]}`,
		`{"name":"Bad","duration":1,"tracks":[{"property":"scale","axis":"x","keys":[{"time":0,"value":2}]},{"target":"alias","property":"scale","axis":"x","keys":[{"time":0,"value":3}]}]}`,
	} {
		_, err := NewPlayer(h, e, AnimationPlayer{Mode: "once", Speed: 1, Autoplay: true}, map[string]*animation.Plan{"a": decode(t, src)}, map[string]*engine.Entity{"alias": e})
		if err == nil || PlayerFor(e) != nil || v.level != .5 {
			t.Fatal("invalid binding changed state", src)
		}
	}
}

func TestCuePauseAndClipReplacement(t *testing.T) {
	h := engine.NewHost("test", nil, nil)
	e := h.NewEntity()
	v := engine.AddComponent[testComponent](e)
	p, err := NewPlayer(h, e, AnimationPlayer{Mode: "pingpong", Speed: 1, Autoplay: true},
		map[string]*animation.Plan{"open": decode(t, openJSON), "wait": decode(t, `{"name":"Wait","duration":1}`)},
		map[string]*engine.Entity{"lid": h.NewEntity()})
	if err != nil {
		t.Fatal(err)
	}
	h.AdvanceSimulation(1.25)
	v.callback = p.Pause
	h.AdvanceSimulation(.625)
	if p.Playing() || p.Time() != .5 || len(v.events) != 2 {
		t.Fatal("pause at return cue", p.Time(), v.events)
	}
	if err := p.Resume(); err != nil {
		t.Fatal(err)
	}
	h.AdvanceSimulation(.25)
	if p.Time() != .25 || len(v.events) != 2 {
		t.Fatal("resume lost direction or repeated cue", p.Time(), v.events)
	}
	v.callback = func() {
		if err := p.Play("wait"); err != nil {
			t.Fatal(err)
		}
	}
	h.AdvanceSimulation(3)
	if p.Name() != "wait" || p.Time() != 0 || !p.Playing() || len(v.events) != 3 {
		t.Fatal("old tick advanced replacement clip")
	}
}

func TestFixedFrameCue(t *testing.T) {
	h := engine.NewHost("test", nil, nil)
	e := h.NewEntity()
	v := engine.AddComponent[testComponent](e)
	p, err := NewPlayer(h, e, AnimationPlayer{Mode: "once", Speed: 1, Autoplay: true},
		map[string]*animation.Plan{"open": decode(t, openJSON)}, map[string]*engine.Entity{"lid": h.NewEntity()})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 60; i++ {
		h.AdvanceSimulation(1.0 / 60)
		if (i < 30 && len(v.events) != 0) || (i >= 30 && len(v.events) != 1) {
			t.Fatalf("frame %d time %.17g events %v", i, p.Time(), v.events)
		}
	}
	if p.Playing() || p.Progress() != 1 {
		t.Fatal("clip missed final frame", p.Time())
	}
}

func TestScopedStageBindings(t *testing.T) {
	h := engine.NewHost("test", nil, assets.NewMockDB(map[string][]byte{"motion": []byte(`{"name":"motion","duration":1,"tracks":[{"target":"arm","property":"position","axis":"x","keys":[{"time":0,"value":4}]}]}`)}))
	parent, child, target := h.NewEntity(), h.NewEntity(), h.NewEntity()
	child.SetParent(parent)
	target.Transform.SetLocalPosition(matrix.Vec3{1, 2, 3})
	h.SetEntityId(target, "point")
	var load engine.ComponentLoad
	for _, owner := range []*engine.Entity{parent, child} {
		load.Bind(h, owner, AnimationPlayer{Mode: "loop", Speed: 1, Autoplay: owner == parent})
		load.Bind(h, owner, AnimationClip{Name: "swing", Clip: "motion"})
		load.Bind(h, owner, AnimationTarget{Slot: "arm", Target: "point"})
	}
	load.Finish(h)
	if PlayerFor(parent) == nil || PlayerFor(child) == nil || target.Transform.LocalPosition()[0] != 5 {
		t.Fatal("nested players inherited each other's slots")
	}
	PlayerFor(parent).Stop()
	if err := PlayerFor(child).Play(""); err != nil || target.Transform.LocalPosition()[0] != 5 {
		t.Fatal("child treated the parent's initial sample as the authored pose", err)
	}
}
