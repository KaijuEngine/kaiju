package project

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/component_schema"
	"kaijuengine.com/engine/encoding/pod"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine/systems/animation"
	"kaijuengine.com/engine_entity_data/content_id"
	anim "kaijuengine.com/engine_entity_data/engine_entity_data_animation"
	tween "kaijuengine.com/engine_entity_data/engine_entity_data_tween_transform"
)

const hingeAnimation = `{"version":1,"name":"Hinge","duration":1,"tracks":[{"target":"panel","property":"rotation","axis":"x","keys":[{"time":0,"value":0},{"time":1,"value":90}]}]}`

func hingeFixture(id string) stages.EntityDescription {
	return stages.EntityDescription{Id: id, DataBinding: []stages.EntityDataBinding{
		{RegistraionKey: anim.ClipBindingKey(), Fields: map[string]any{"Name": "Open", "Clip": content_id.Animation("hinge")}},
		{RegistraionKey: anim.PlayerBindingKey(), Fields: map[string]any{}},
	}, Children: []stages.EntityDescription{
		{Id: id + "-link", DataBinding: []stages.EntityDataBinding{
			{RegistraionKey: anim.TargetBindingKey(), Fields: map[string]any{"Slot": "panel", "Target": engine.EntityId(id + "-panel")}},
		}},
		{Id: id + "-panel"},
	}}
}

func TestAnimationStageScopeAndClaims(t *testing.T) {
	p := guidProject(t)
	guidAsset(t, p, "Animation", "hinge", hingeAnimation, "")
	p.LoadBuiltInBindings()
	loader := LoadAnimations(p.FileSystem(), p.CacheDatabase())
	check := func(want string, roots ...stages.EntityDescription) {
		t.Helper()
		s := stages.Stage{Entities: roots}
		err := CheckStageAnimations(s.ToMinimized(), p.EntityData(), loader)
		if (want == "" && err != nil) || (want != "" && (err == nil || !strings.Contains(err.Error(), want))) {
			t.Fatalf("wanted %q, got %v", want, err)
		}
	}
	a, b := hingeFixture("a"), hingeFixture("b")
	ids := stages.RegenerateEntityIdsAndRewriteReferences(&b)
	if got := b.Children[0].DataBinding[0].Fields["Target"]; got != ids["b-panel"] {
		t.Fatalf("duplicated player still points outside its own hierarchy: %q", got)
	}
	check("", a, b)
	a.Children = append(a.Children, b)
	check("", a)
	link := b.Children[0].DataBinding[0].Fields
	link["Target"] = "a-panel"
	check("autoplay conflicts", a)
	b.DataBinding[1].Fields["Autoplay"] = false
	check("", a)
	link["Target"] = "gone"
	check("missing or ambiguous", a)
	link["Target"] = "a-panel"
	link["Component"] = "driver"
	check("needs one", a)
	delete(link, "Component")
	link["Slot"] = "sElf"
	check("reserved", a)
	link["Slot"] = "other"
	check("unbound", a)
	a = hingeFixture("a")
	a.Children[1].DataBinding = []stages.EntityDataBinding{{RegistraionKey: tween.TimelineBindingKey()}}
	check("legacy transform timeline", a)
	a = hingeFixture("a")
	clip, player := a.DataBinding[0].Fields, a.DataBinding[1].Fields
	player["Default"] = "missing"
	check("unknown default", a)
	player["Default"] = "Open"
	player["Speed"] = 0
	check("speed", a)
	player["Speed"] = 2
	player["StartTime"] = 2
	check("exceeds duration", a)
	player["StartTime"] = 1
	check("", a)
	clip["Clip"] = "missing"
	check("missing or incompatible", a)
	clip["Clip"] = "hinge"
	a.Children[1].DataBinding = append(a.Children[1].DataBinding, a.DataBinding[0])
	check("duplicate clip", a)
	a.DataBinding = a.DataBinding[:1]
	check("no parent", a)
	alias := strings.Replace(hingeAnimation, `"tracks":[`, `"tracks":[{"target":"grip","property":"rotation","axis":"x","keys":[{"time":0,"value":0}]},`, 1)
	guidAsset(t, p, "Animation", "alias", alias, "")
	a = hingeFixture("a")
	a.DataBinding[0].Fields["Clip"] = "alias"
	a.DataBinding = append(a.DataBinding, stages.EntityDataBinding{RegistraionKey: anim.TargetBindingKey(), Fields: map[string]any{"Slot": "grip", "Target": "a-panel"}})
	check("multiple tracks", a)
	a.DataBinding = append(a.DataBinding, a.DataBinding[1])
	check("only one", a)
}

func TestAnimationPropertyAndCueSchema(t *testing.T) {
	type Driver struct {
		Amount  float32 `field:"amount" animate:"true" clamp:"0,1"`
		Active  bool    `field:"active" animate:"true"`
		Private float32
	}
	driver := codegen.GeneratedTypeFromValue("driver", Driver{})
	driver.Metadata = `{"version":1,"cues":[{"name":"impact","args":[{"name":"force","type":"float"}]}]}`
	bindings := ComponentBindings{driver}
	c := animation.Clip{Name: "Check", Duration: 1,
		Tracks: []animation.Track{{Target: "panel", Component: "driver", Property: "amount", Keys: []animation.Key{
			{Time: 0, Value: 0, Interpolation: "cubic"}, {Time: 1, Value: 1},
		}}},
		Cues: []animation.Cue{{Target: "panel", Time: 0.5, Component: "driver", Event: "impact", Args: []json.RawMessage{[]byte("0.8")}}},
	}
	s := stages.Stage{Entities: []stages.EntityDescription{hingeFixture("a")}}
	check := func(want string) {
		t.Helper()
		plan, err := animation.Compile(c)
		if err != nil {
			t.Fatal(err)
		}
		err = CheckStageAnimations(s.ToMinimized(), bindings, func(string) (*animation.Plan, error) { return plan, nil })
		if (want == "" && err != nil) || (want != "" && (err == nil || !strings.Contains(err.Error(), want))) {
			t.Fatalf("wanted %q, got %v", want, err)
		}
	}
	check("needs one")
	panel := &s.Entities[0].Children[1]
	panel.DataBinding = []stages.EntityDataBinding{{RegistraionKey: "driver"}}
	check("")
	c.Tracks[0].Keys[0].Out = 10
	check("invalid animation value")
	c.Tracks[0].Keys[0].Out = 0
	c.Tracks[0].Property = "Private"
	check("not animatable")
	c.Tracks[0].Property = "active"
	check("step")
	c.Tracks[0].Keys[0].Interpolation = "step"
	check("")
	c.Cues[0].Args[0] = []byte("false")
	check("force")
	c.Cues[0].Event = "bogus"
	check("bogus")
}

func TestAnimationStageInspectorAndArchive(t *testing.T) {
	p := guidProject(t)
	p.LoadBuiltInBindings()
	for _, tc := range []struct {
		binding, key string
		kind         component_schema.Kind
	}{
		{anim.ClipBindingKey(), "Clip", component_schema.Content},
		{anim.TargetBindingKey(), "Target", component_schema.Entity},
		{anim.PlayerBindingKey(), "Mode", component_schema.String},
	} {
		c, err := p.ComponentSchema(tc.binding)
		if err != nil {
			t.Fatal(err)
		}
		f, ok := c.Field(tc.key)
		if !ok || f.Hidden || f.Kind != tc.kind || (f.Kind == component_schema.Content && f.ContentType != "Animation") {
			t.Fatalf("invalid inspector control: %+v", f)
		}
	}
	for _, dir := range []string{"build", "database/stock", "src"} {
		if err := p.FileSystem().MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	s := stages.Stage{Id: "main", Entities: []stages.EntityDescription{hingeFixture("a")}}
	raw, err := json.Marshal(s.ToMinimized())
	if err != nil {
		t.Fatal(err)
	}
	p.Settings.EntryPointStage = s.Id
	guidAsset(t, p, "Stage", s.Id, string(raw), "")
	template, err := json.Marshal(s.Entities[0])
	if err != nil {
		t.Fatal(err)
	}
	guidAsset(t, p, "Template", "prop", string(template), "")
	if err := p.cacheDatabase.Expose(p.FileSystem(), "prop", "Prop"); err != nil {
		t.Fatal(err)
	}
	clipPath := guidAsset(t, p, "Animation", "hinge", hingeAnimation, "")
	guidAsset(t, p, "Animation", "unused", "{}", "")
	if err := p.ValidateStageReferences(s.Id); err != nil {
		t.Fatal(err)
	}
	if err := p.Package(nil); err != nil {
		t.Fatal(err)
	}
	archive, err := assets.NewArchiveDatabase(p.packagePath(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	rawTemplate, err := archive.Read("prop")
	if err != nil {
		t.Fatal(err)
	}
	if json.Valid(rawTemplate) {
		t.Fatal("release template is still JSON, SpawnTemplate expects POD")
	}
	spawned, err := stages.EntityDescriptionArchiveDeserializer(rawTemplate)
	if err != nil {
		t.Fatal(err)
	}
	stageIDs := stages.RegenerateEntityIdsAndRewriteReferences(&spawned)
	if got := spawned.Children[0].RawDataBinding[0].(anim.AnimationTarget).Target; got != stageIDs["a-panel"] {
		t.Fatalf("archive template points at %q, expected %q", got, stageIDs["a-panel"])
	}
	if archive.Exists("unused") {
		t.Fatal("packaged an unreferenced clip")
	}
	clip, err := archive.ReadText("hinge")
	if err != nil || clip != hingeAnimation {
		t.Fatalf("packaged clip %q: %v", clip, err)
	}
	packed, err := archive.Read(s.Id)
	if err != nil {
		t.Fatal(err)
	}
	var restored stages.Stage
	if err := pod.NewDecoder(bytes.NewReader(packed)).Decode(&restored); err != nil {
		t.Fatal(err)
	}
	root := restored.Entities[0]
	if root.RawDataBinding[0].(anim.AnimationClip).Clip != "hinge" || root.RawDataBinding[1].(anim.AnimationPlayer).Speed != 1 || root.Children[0].RawDataBinding[0].(anim.AnimationTarget).Target != "a-panel" {
		t.Fatal("archive did not preserve animation bindings or inspector defaults")
	}
	guidWrite(t, p, clipPath, strings.Replace(hingeAnimation, "panel", "other", 1))
	for _, err := range []error{p.ValidateStageReferences(s.Id), p.Package(nil)} {
		if err == nil || !strings.Contains(err.Error(), "unbound target") {
			t.Fatalf("missing launch/packaging check: %v", err)
		}
	}
}
