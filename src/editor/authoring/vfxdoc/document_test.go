package vfxdoc

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

const example = `{
  "$schema": "effects.schema.json",
  "version": 1,
  "name": "Two waves",
  "seed": 18446744073709551615,
  "markers": {"hit": 0.75},
  "recipes": {
    "wave": {
      "rate": 4, "capacity": 8, "lifetime": [1, 1],
      "motion": [{"type":"drag","strength":2}],
      "emission": {"loop":true,"duration":1,"at":"hit","bursts":[{"count":4}]},
      "appearance": {"shape":"glow","size":[2,1],"color":["#ffeeff"],"opacity":[1,0]}
    }
  },
  "layers": [
    {"name":"Front","recipe":"wave","emission":{"delay":0.2},"appearance":{"emission":2}},
    {"name":"Echo","recipe":"wave","rate":0,"emission":{"loop":false}},
    {"name":"Smoke","recipe":"builtin/smoke"}
  ]
}`

func TestCinematicRecipeOverrides(t *testing.T) {
	src := strings.Replace(example, `"shape":"glow"`, `"shape":"glow","cinematic":{"lighting":"lit","shadow":0.4}`, 1)
	d, err := New([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(func(e *vfx.Effect) { e.Layers[0].Appearance.Cinematic.Shadow = 0 }); err != nil {
		t.Fatal(err)
	}
	if d.Plan().Cinematic(0).Shadow != 0 || d.Plan().Cinematic(1).Shadow != .4 ||
		bytes.Count(d.Data(), []byte(`"lighting"`)) != 1 || d.Recipe(0) != "wave" {
		t.Fatalf("explicit zero must clear just the overridden field: %s", d.Data())
	}
	if !d.Undo() || d.Plan().Cinematic(0).Shadow != .4 || !d.Redo() || d.Plan().Cinematic(0).Shadow != 0 {
		t.Fatal("cinematic override was not restored")
	}
}

func openExample(t *testing.T) *Document {
	t.Helper()
	data := []byte(example)
	d, err := New(data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	if string(d.Data()) != example || d.Dirty() || d.CanUndo() || d.CanRedo() {
		t.Fatal("expected an independent clean copy of the original source")
	}
	return d
}

func TestParameterRecipeEdits(t *testing.T) {
	raw := strings.Replace(example, `"version": 1,`, `"version":1,
		"parameters":[{"name":"power","type":"float","default":1,"max":2}],`, 1)
	raw = strings.Replace(raw, `"rate": 4,`, `"rate":4, "bindings":[{"target":"size","parameter":"power"}],`, 1)
	raw = strings.Replace(raw, `"name":"Smoke",`, `"name":"Smoke","bindings":[{"target":"opacity","parameter":"power"}],`, 1)
	d, err := New([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(func(e *vfx.Effect) {
		e.Parameters[0].Default = 4
		e.Layers[0].Bindings[0].Target = "bad"
	}); err == nil || d.Effect().Parameters[0].Default != 1 || d.Effect().Layers[0].Bindings[0].Target != "size" {
		t.Fatal("invalid edit mutated borrowed parameter storage")
	}
	if err := d.RenameParameter("power", "charge"); err != nil {
		t.Fatal(err)
	}
	if _, flattened := d.source.Layers[0].Overrides["bindings"]; flattened {
		t.Fatal("rename flattened an inherited recipe binding")
	}
	for _, l := range d.Effect().Layers {
		if len(l.Bindings) != 1 || l.Bindings[0].Parameter != "charge" {
			t.Fatal("reference was not renamed", l.Bindings)
		}
	}
	if !d.Undo() || string(d.Data()) != raw || !d.Redo() {
		t.Fatal("rename did not round-trip in one undo step")
	}
	if err := d.Edit(func(e *vfx.Effect) {
		e.Parameters[0].Default = .5
		e.Layers[1].Bindings = nil
	}); err != nil {
		t.Fatal(err)
	}
	if d.Effect().Parameters[0].Default != .5 || len(d.Effect().Layers[1].Bindings) != 0 ||
		string(d.source.Layers[1].Overrides["bindings"]) != "[]" || d.Recipe(1) != "wave" {
		t.Fatalf("explicit empty override or parameter edit missing\n%s", d.Data())
	}
}

func TestRecipeOverrides(t *testing.T) {
	d := openExample(t)
	if !slices.Contains(d.Recipes(), "wave") || !slices.Contains(d.Recipes(), "builtin/spiral") {
		t.Fatal(d.Recipes())
	}
	if err := d.Edit(func(e *vfx.Effect) {
		e.Markers["hit"] = 0.9
		l := &e.Layers[0]
		l.Rate = 0
		l.Emission.Loop = false
		l.Motion = nil
		l.Appearance.Size[0] = 3
		l.Appearance.Opacity = nil
	}); err != nil {
		t.Fatal(err)
	}
	var got, want source
	if err := json.Unmarshal(d.Data(), &got); err != nil {
		t.Fatal(err)
	}
	wantJSON := `{"name":"Front","recipe":"wave","rate":0,"motion":[],
		"emission":{"delay":0.2,"loop":false},
		"appearance":{"emission":2,"opacity":[],"size":[3,1]}}`
	var wantLayer layer
	if err := json.Unmarshal([]byte(wantJSON), &wantLayer); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(example), &want); err != nil {
		t.Fatal(err)
	}
	want.Layers[0] = wantLayer
	want.Markers["hit"] = .9
	left, err := json.Marshal(got, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	right, err := json.Marshal(want, json.Deterministic(true))
	if err != nil || !bytes.Equal(left, right) {
		t.Fatalf("wrong overrides:\n%s\nwant:\n%s (%v)", left, right, err)
	}
	e, err := vfx.Decode(d.Data())
	if err != nil || e.Seed != ^uint64(0) || !reflect.DeepEqual(e, *d.Effect()) {
		t.Fatalf("reload changed effect: %v", err)
	}
	if e.Layers[0].Emission.Loop || e.Layers[0].Rate != 0 || len(e.Layers[0].Motion) != 0 ||
		len(e.Layers[0].Appearance.Opacity) != 0 || e.Layers[1].Appearance.Size[0] != 2 {
		t.Fatal("overrides did not survive reload")
	}
}

func TestHistory(t *testing.T) {
	d := openExample(t)
	rename := func(e *vfx.Effect) { e.Name = "Edited" }
	if err := d.Edit(rename); err != nil || !d.Dirty() || !d.CanUndo() || d.CanRedo() {
		t.Fatal("expected one undo step", err)
	}
	d.MarkSaved()
	saved := d.Data()
	if d.Dirty() || !d.Undo() || d.Undo() || !d.Dirty() || d.Plan().Name() != "Two waves" || string(d.Data()) != example {
		t.Fatal("undo did not restore source and plan")
	}
	plan := d.Plan()
	if err := d.Edit(func(e *vfx.Effect) {}); err != nil || d.Plan() != plan {
		t.Fatal("no-op changed the plan", err)
	}
	if err := d.Edit(func(e *vfx.Effect) {
		e.Markers["hit"] = 2
		e.Layers[0].Appearance.Size[0] = -1
		e.Layers[0].Emission.Bursts[0].Count = 3
		e.Layers[1].Motion[0].Strength = 42
	}); err == nil {
		t.Fatal("invalid edit succeeded")
	}
	if d.Plan() != plan || d.Effect().Layers[0].Emission.Bursts[0].Count != 4 ||
		d.Effect().Layers[1].Motion[0].Strength != 2 || d.Effect().Markers["hit"] != .75 ||
		d.Effect().Layers[0].Appearance.Size[0] != 2 || d.CanUndo() || !d.CanRedo() {
		t.Fatal("failed edit changed the document")
	}
	if !d.Redo() || d.Redo() || d.Dirty() || !bytes.Equal(d.Data(), saved) {
		t.Fatal("redo did not reach the saved revision")
	}
	if !d.Undo() {
		t.Fatal("missing undo")
	}
	if err := d.Edit(func(e *vfx.Effect) { e.Name = "Branch" }); err != nil || d.CanRedo() || !d.Dirty() {
		t.Fatal("new history should replace redo without aliasing old save point", err)
	}
}

func TestCollisionAndEventOverrides(t *testing.T) {
	d, err := New([]byte(`{
		"version":1,"name":"Drops",
		"recipes":{"fall":{"rate":1,"capacity":8,"lifetime":[1,1],
			"collision":{"shape":"sphere","center":[1,2,3],"radius":2},
			"events":[{"on":"trigger","name":"release","count":3}],
			"appearance":{"shape":"glow","size":[1],"color":["#ffffff"]}}},
		"layers":[{"name":"A","recipe":"fall"},{"name":"B","recipe":"fall"}]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(func(e *vfx.Effect) {
		e.Layers[0].Collision.Radius = 3
		e.Layers[0].Events[0].Count = 0
	}); err == nil || d.Dirty() || d.Effect().Layers[0].Events[0].Count != 3 {
		t.Fatal("failed edit mutated the recipe instance")
	}
	if err := d.Edit(func(e *vfx.Effect) {
		e.Layers[0].Collision.Radius = 3
		e.Layers[0].Events[0].Count = 5
		e.Layers[0].EventBudget = 4
	}); err != nil {
		t.Fatal(err)
	}
	var override map[string]matrix.Float
	if err := json.Unmarshal(d.source.Layers[0].Overrides["collision"], &override); err != nil || len(override) != 1 || override["radius"] != 3 {
		t.Fatalf("unexpected collision override %v (%v)", override, err)
	}
	if err := d.Edit(func(e *vfx.Effect) {
		l := &e.Layers[0]
		l.Events, l.EventBudget, l.Collision = nil, 0, vfx.Collision{}
	}); err != nil {
		t.Fatal(err)
	}
	saved := bytes.Clone(d.Data())
	if !d.Undo() || d.Effect().Layers[0].Events[0].Count != 5 || !d.Redo() || !bytes.Equal(d.Data(), saved) {
		t.Fatal("failed to restore event history")
	}
	reopened, err := New(saved)
	if err != nil {
		t.Fatal(err)
	}
	a, b := reopened.Effect().Layers[0], reopened.Effect().Layers[1]
	if reopened.Recipe(0) != "fall" || a.Collision != (vfx.Collision{}) || len(a.Events) != 0 || a.EventBudget != 0 ||
		b.Collision.Radius != 2 || b.Events[0].Count != 3 {
		t.Fatal(string(saved))
	}
}

func TestCheckBeforePublish(t *testing.T) {
	d := openExample(t)
	plan := d.Plan()
	unavailable := errors.New("missing texture")
	var checked *vfx.Plan
	available := false
	d.SetCheck(func(p *vfx.Plan) error {
		checked = p
		if !available {
			return unavailable
		}
		return nil
	})
	if err := d.Edit(func(e *vfx.Effect) {}); err != nil || checked != nil {
		t.Fatal("unchanged edit attempted to replace playback")
	}
	change := func(e *vfx.Effect) { e.Layers[0].Appearance.Texture = "cloud.png" }
	if err := d.Edit(change); err != unavailable || d.Plan() != plan || d.Dirty() || d.CanUndo() {
		t.Fatal("binding failure must not commit", err)
	}
	available = true
	if err := d.Edit(change); err != nil || checked != d.Plan() || checked.Texture(0) != "cloud.png" {
		t.Fatal("did not commit the bound plan", err)
	}
	available = false
	if d.Undo() || d.Err() != unavailable || !d.CanUndo() || d.CanRedo() || d.Plan().Texture(0) != "cloud.png" {
		t.Fatal("rejected undo changed revision")
	}
	available = true
	if !d.Undo() || d.Err() != nil || d.Dirty() || checked != d.Plan() {
		t.Fatal("undo did not commit the bound plan")
	}
	available = false
	if d.Redo() || d.Err() != unavailable || !d.CanRedo() || d.Dirty() {
		t.Fatal("rejected redo changed revision")
	}
	if d.Undo() || d.Err() != nil {
		t.Fatal("stale error at beginning of history")
	}
}

func TestMarkerDeletion(t *testing.T) {
	d := openExample(t)
	if err := d.Edit(func(e *vfx.Effect) {
		e.Layers = e.Layers[2:] // leave an unused recipe referencing the marker
		e.Markers["extra"] = 1
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(func(e *vfx.Effect) { delete(e.Markers, "hit") }); err == nil {
		t.Fatal("deleted a marker used in a recipe")
	}
	if err := d.Edit(func(e *vfx.Effect) { delete(e.Markers, "extra") }); err != nil || len(d.Effect().Markers) != 1 {
		t.Fatal("failed to delete unused marker", err)
	}
}

func TestClearFlipbook(t *testing.T) {
	withSheet := strings.Replace(example, `"shape":"glow"`, `"shape":"glow","texture":"atlas","flipbook":{"columns":4,"rows":4}`, 1)
	d, err := New([]byte(withSheet))
	if err != nil {
		t.Fatal(err)
	}
	clearSheet := func(e *vfx.Effect) { e.Layers[0].Appearance.Flipbook = vfx.Flipbook{} }
	if err := d.Edit(clearSheet); err == nil || !strings.Contains(err.Error(), "inherited") || d.Dirty() {
		t.Fatal("cleared an inherited sheet", err)
	}
	if err := d.Edit(func(e *vfx.Effect) {
		e.Layers[0].Appearance.Flipbook = vfx.Flipbook{Columns: 3, Rows: 2}
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(clearSheet); err == nil || !strings.Contains(err.Error(), "inherited") || d.Effect().Layers[0].Appearance.Flipbook.Rows != 2 {
		t.Fatal("clearing an override silently re-inherited the original sheet", err)
	}

	d = openExample(t)
	if err := d.Edit(func(e *vfx.Effect) {
		e.Layers[0].Appearance.Texture = "atlas"
		e.Layers[0].Appearance.Flipbook = vfx.Flipbook{Columns: 2, Rows: 2}
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(clearSheet); err != nil || bytes.Contains(d.Data(), []byte("flipbook")) {
		t.Fatal("failed to remove a local sheet", err)
	}
}

func TestLayers(t *testing.T) {
	d := openExample(t)
	if d.Duplicate(-1, "X") == nil || d.Duplicate(0, "Echo") == nil || d.AddRecipe("missing", "X") == nil || d.Dirty() {
		t.Fatal("invalid recipe or duplicate accepted")
	}
	if err := d.Duplicate(0, "Copy"); err != nil {
		t.Fatal(err)
	}
	if err := d.AddRecipe("builtin/spiral", "Charge"); err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(func(e *vfx.Effect) {
		e.Layers[1].Name = "Second"
		e.Layers[1].Appearance.Color[0] = "#123456"
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Edit(func(e *vfx.Effect) {
		e.Layers = slices.Delete(e.Layers, 2, 3)
		slices.Reverse(e.Layers)
		e.Add(vfx.Shockwave("New"))
	}); err != nil {
		t.Fatal(err)
	}
	if d.Plan().Layers() != 5 || d.Recipe(0) != "builtin/spiral" || d.Recipe(1) != "builtin/smoke" ||
		d.Recipe(2) != "wave" || d.Recipe(3) != "wave" || d.Recipe(4) != "" {
		t.Fatal(string(d.Data()))
	}
	second := d.Effect().Layers[2]
	if second.Name != "Second" || second.Appearance.Color[0] != "#123456" || second.Appearance.Emission != 2 ||
		d.Effect().Layers[3].Appearance.Color[0] != "#ffeeff" {
		t.Fatal("recipe links or independent overrides lost on move")
	}
}

func TestShippedSources(t *testing.T) {
	for _, preset := range vfx.Library() {
		data, err := vfx.PresetSource(preset.ID)
		if err != nil {
			t.Fatal(err)
		}
		d, err := New(data)
		if err != nil {
			t.Fatal(err)
		}
		before := d.Effect().Layers
		if err := d.Edit(func(e *vfx.Effect) {
			e.Seed = ^uint64(0)
			e.Wind = matrix.Vec3{1, 2, 3}
			e.Markers["extra"] = .5
		}); err != nil {
			t.Fatal(err)
		}
		e, err := vfx.Decode(d.Data())
		if err != nil || !reflect.DeepEqual(before, e.Layers) || e.Seed != ^uint64(0) || e.Wind != (matrix.Vec3{1, 2, 3}) || e.Markers["extra"] != .5 {
			t.Fatal(preset.ID, err)
		}
	}
}
