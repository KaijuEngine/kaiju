package engine_entity_data_sequence

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/systems/sequence"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	physics "kaijuengine.com/engine_entity_data/engine_entity_data_physics"
	sprite "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/materialbuild"
)

func controller(t *testing.T, h *engine.Host, e *engine.Entity, tracks ...sequence.Track) *Player {
	t.Helper()
	if BindingKey() != sequence.BindingKey {
		t.Fatal("registration key mismatch")
	}
	d := sequence.Document{Root: "main", Clips: []sequence.Clip{{ID: "main", Name: "Intro", Duration: 1, Mode: "once", Speed: 2, Tracks: tracks}}}
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	SequenceEntityData{Sequence: string(raw)}.Init(e, h)
	p := SequenceFor(e)
	if p == nil {
		t.Fatal("no sequence")
	}
	return p
}
func testHost() *engine.Host {
	h := engine.NewHost("sequence", nil, nil)
	h.Updater, h.LateUpdater = engine.NewUpdater(), engine.NewUpdater()
	h.FixedClock().SetFixedTimeStep(.125)
	return h
}
func travel(target string) sequence.Track {
	return sequence.Track{Target: target, Property: "transform.position", Keys: []sequence.Key{{Value: matrix.Vec3{}}, {Time: 1, Value: matrix.Vec3{10, 0, 0}}}}
}

func TestSequencePlayback(t *testing.T) {
	h := testHost()
	owner, actor := h.NewEntity(), h.NewEntity()
	h.SetEntityId(actor, "actor")
	p := controller(t, h, owner, travel("actor"), sequence.Track{Property: "event", Keys: []sequence.Key{{Value: "start"}, {Time: .5, Value: "half"}, {Time: 1, Value: "end"}}})
	events := ""
	p.OnEvent.Add(func(c sequence.Cue) { events += c.Value.(string) })
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	h.SetSimulationPaused(true)
	h.AdvanceSimulation(.5)
	if p.Time() != 0 || events != "start" {
		t.Fatal("advanced while paused")
	}
	h.StepSimulation()
	h.AdvanceSimulation(1)
	if p.Time() != .25 || actor.Transform.Position()[0] != 2.5 {
		t.Fatal(p.Time(), actor.Transform.Position())
	}
	owner.Deactivate()
	h.StepSimulation()
	h.AdvanceSimulation(1)
	owner.Activate()
	if p.Time() != .25 {
		t.Fatal("advanced while inactive")
	}
	if err := p.Seek(.5); err != nil || events != "start" || p.Playing() || actor.Transform.Position()[0] != 5 {
		t.Fatal(events, err)
	}
	if err := p.Seek(2); err == nil || p.Time() != .5 {
		t.Fatal("invalid seek changed state")
	}
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	h.SetSimulationPaused(false)
	h.AdvanceSimulation(.25)
	if events != "startend" || p.Playing() || p.Time() != 1 {
		t.Fatal(events, p.Time(), p.Err())
	}
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	h.AdvanceSimulation(.5)
	if events != "startendstarthalfend" || p.EventCount() != 5 || p.LastEvent().Value != "end" {
		t.Fatal(events, p.EventCount())
	}
	owner.OnDestroy.Execute()
	if err := p.Play(); err == nil || p.Playing() {
		t.Fatal("played destroyed sequence")
	}
}

func TestSequenceRejectsPhysics(t *testing.T) {
	h := testHost()
	h.Physics().Start()
	t.Cleanup(h.Physics().Destroy)
	e := h.NewEntity()
	physics.Box3DBodyEntityData{Shape: physics.ShapeSphere, Radius: 1, Density: 1, BodyType: physics.BodyDynamic}.Init(e, h)
	p := controller(t, h, e, travel(""))
	if err := p.Play(); err == nil || !strings.Contains(err.Error(), "physics") {
		t.Fatal("claimed a simulated transform", err)
	}
}

func TestSequenceSpriteFrameOwnership(t *testing.T) {
	h := testHost()
	e := h.NewEntity()
	e.AddNamedData(sprite.BindingKey(), &sprite.Playback{})
	settings := sprite.RuntimeFor(e)
	for _, property := range []string{"sprite.region", "sprite.variation", "sprite.layer"} {
		settings.Clip = ""
		track := sequence.Track{Property: property}
		b, err := bind(h, e, track)
		if err != nil || !b.check() {
			t.Fatalf("missing %s before frame playback: %v", property, err)
		}
		settings.Clip = "walk"
		if b.check() {
			t.Fatalf("%s retained after gameplay started a frame clip", property)
		}
		if _, err := bind(h, e, track); err == nil {
			t.Fatalf("%s claimed during frame playback", property)
		}
	}
	for _, property := range []string{"sprite.tint", "sprite.opacity", "sprite.material"} {
		b, err := bind(h, e, sequence.Track{Property: property})
		if err != nil || !b.check() {
			t.Fatalf("frame playback blocked %s: %v", property, err)
		}
	}
}

func TestSequenceOwnership(t *testing.T) {
	h := testHost()
	actor := h.NewEntity()
	h.SetEntityId(actor, "actor")
	p := controller(t, h, h.NewEntity(), travel("actor"))
	q := controller(t, h, h.NewEntity(), travel("actor"))
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	if err := q.Play(); err == nil {
		t.Fatal("two players claimed one channel")
	}
	actor.Transform.SetPosition(matrix.Vec3{7, 8, 9})
	p.update(.25)
	if p.Playing() || p.Err() == nil || actor.Transform.Position()[0] != 7 {
		t.Fatal("overwrote gameplay")
	}
	if err := q.Play(); err != nil {
		t.Fatal(err)
	}
	h.SetEntityId(actor, "other")
	q.update(.2)
	if q.Playing() || q.Err() == nil {
		t.Fatal("continued after target removal")
	}
	if err := p.Play(); err == nil {
		t.Fatal("accepted missing target")
	}
}

type gauge struct {
	Power   float32 `field:"energy" animatable:"true" clamp:"0,0,1"`
	Private float32
}

func TestSequenceComponent(t *testing.T) {
	h := testHost()
	e := h.NewEntity()
	g := engine.AddComponent(e, gauge{})
	id := "component." + pod.QualifiedNameForLayout(gauge{}) + "."
	track := sequence.Track{Target: "subject", Property: id + "energy", Keys: []sequence.Key{{Value: 0}, {Time: 1, Value: 1}}}
	h.SetEntityId(e, "subject")
	p := controller(t, h, h.NewEntity(), track)
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	p.update(.25)
	if g.Power != .5 {
		t.Fatal(g.Power, p.Err())
	}
	engine.RemoveComponent[gauge](e)
	p.update(.1)
	if p.Playing() || p.Err() == nil {
		t.Fatal("continued writing a removed component")
	}
	engine.AddComponent(e, gauge{})
	track.Property = id + "Private"
	q := controller(t, h, h.NewEntity(), track)
	if err := q.Play(); err == nil || !strings.Contains(err.Error(), "not animatable") {
		t.Fatalf("implicit field: %v", err)
	}
}

type view struct{ value matrix.Float }

func (v *view) ApplyPresentation(key, prop string, p matrix.Float) error { v.value = p; return nil }
func (v *view) Restore()                                                 { v.value = 1 }
func TestSequenceCameraPresentation(t *testing.T) {
	h := testHost()
	owner := h.NewEntity()
	c := camera.NewCameraDataBinding()
	c.IsMainCamera = true
	c.Init(owner, h)
	v := &view{}
	unbind := BindPresentation(owner, v)
	p := controller(t, h, owner, sequence.Track{Property: "ui.caption.reveal", Keys: []sequence.Key{{Value: 0}, {Time: 1, Value: 1}}},
		sequence.Track{Property: "camera.fov", Keys: []sequence.Key{{Value: 60}, {Time: 1, Value: 100}}})
	if err := p.Seek(.5); err != nil {
		t.Fatal(err)
	}
	if v.value != .5 || unique[camera.CameraModule](owner, "CameraModule").Projection().FOV != 80 {
		t.Fatal("did not sample camera and UI")
	}
	unbind()
	if err := p.Play(); err == nil || v.value != 1 {
		t.Fatal("missing UI presentation kept playing")
	}
}

func TestSequenceMaterialStudio(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("Vulkan SDK required")
	}
	d := materials.New("Track", materials.DomainUnlit)
	d.Parameters = []materials.Parameter{{ID: "tint", Type: materials.Color, Default: []matrix.Float{1, 0, 0}}}
	d.Nodes = []materials.Node{{ID: "tint", Op: "param", Ref: "tint"}}
	d.Outputs["color"] = "tint"
	data, err := materialbuild.Build(t.Context(), d, materialbuild.Options{ID: "track", IncludeDir: "../../editor/editor_embedded_content/editor_content/renderer/src"})
	if err != nil {
		t.Fatal(err)
	}
	draw := rendering.NewShader(data.Program.Surface.Shader.Compile()).NewPropertyDrawInstance()
	h := testHost()
	owner := h.NewEntity()
	owner.StoreShaderData(draw)
	p := controller(t, h, owner, sequence.Track{Property: "material.tint", Keys: []sequence.Key{{Value: matrix.ColorBlue()}, {Time: 1, Value: matrix.ColorRed()}}})
	if err := p.Seek(.5); err != nil {
		t.Fatal(err)
	}
	if got, ok := draw.Property("tint"); !ok || got != (matrix.Color{.5, 0, .5, 1}) {
		t.Fatal(got)
	}
}
