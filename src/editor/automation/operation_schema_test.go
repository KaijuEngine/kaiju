package automation

import (
	"encoding/json"
	"reflect"
	"testing"

	"kaijuengine.com/automation/session"
)

func TestOperationDiscovery(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			a, _ := testSession()
			s := Session(mode, a, Permissions{})
			h := s.Handler()
			for _, op := range s.Help("") {
				if op.Schema != nil {
					t.Errorf("expanded broad search for %s", op.Name)
				}
				raw, _ := json.Marshal(Args{"query": "operations.describe", "params": Args{"name": "kaiju." + op.Name}})
				result, err := h(t.Context(), "inspect", raw)
				if err != nil {
					t.Errorf("describe %s: %v", op.Name, err)
					continue
				}
				d := result.Data.(Args)["result"].(session.Operation)
				if d.Name != op.Name || d.Schema == nil || d.Schema.Parameters == nil || d.Schema.Returns == "" || d.Effect != op.Effect {
					t.Errorf("missing schema for %s", op.Name)
				}
				// History returns the callback's result. Capture options depend on the target.
				if d.Schema.Returns == "any" && op.Name != "history" || d.Schema.OpenOptions && op.Name != "capture" && op.Name != "render.capture" {
					t.Errorf("incomplete %s (returns %s, open %t)", op.Name, d.Schema.Returns, d.Schema.OpenOptions)
				}
				if op.Effect == session.Edit && !d.Schema.Undoable {
					t.Errorf("missing undo for %s", op.Name)
				}
				if op.Effect == session.Save && (d.Schema.Undoable || !reflect.DeepEqual(d.Requires, []string{"save"})) {
					t.Errorf("wrong grants for %s", op.Name)
				}
			}
			before := a.Current
			run(t, h, `
    local op=kaiju.describe("stage.create")
    assert(op.schema.undoable and op.schema.returns=="KaijuEntity")
    assert(op.schema.parameters[1].name=="kind" and not op.schema.parameters[1].optional)
    assert(op.schema.classes.KaijuVec3[1].name=="x")
    assert(kaiju.operations.describe{name="stage.create.sound"}.topics[1].fields.Volume==1)
    assert(kaiju.describe("input.save").schema.classes.KaijuInputBinding[1].name=="key")
    assert(kaiju.describe("sdk.search").schema.defaults.limit==10)
    assert(kaiju.describe("sdk.describe").schema.parameters[1].name=="symbol")
    local review=kaiju.describe("assets.reimport").schema.parameters
    assert(review[5].name=="metadata" and review[5].optional)
    assert(review[6].name=="revision" and not review[6].optional)
    assert(kaiju.describe("stage.generate_collision").schema.parameters[1].name=="id")
    assert(kaiju.describe("ui.bindings").schema.returns=="table")
    assert(kaiju.describe("material.gpu_profile").schema.defaults.frames==30)
    assert(kaiju.help.describe("stage.save")[1].schema.returns=="boolean")
   `)
			if a.Current != before {
				t.Fatal("description changed Stage")
			}
			if mode == "editor" {
				run(t, h, `
     assert(kaiju.describe("actions.run").schema.async)
     local workspaces=kaiju.describe("viewport.camera").schema.workspaces
     assert(workspaces[1]=="stage" and workspaces[2]=="lighting")
     assert(kaiju.describe("viewport.diagnostics").schema.requiredWorkspace=="stage")
     assert(kaiju.describe("viewport.diagnostics_status").schema.resultFields[2].name=="batches")
     assert(kaiju.describe("playtest.results").schema.parameters[1].name=="jobId")
    `)
			}
			invalid := []string{"", "stage.cre", "game.step", "stage.create.gameplay", "stage.create.patrol"}
			if mode == "headless" {
				invalid = append(invalid, "actions.run", "playtest.results")
			}
			for _, name := range invalid {
				raw, _ := json.Marshal(Args{"query": "operations.describe", "params": Args{"name": name}})
				if _, err := h(t.Context(), "inspect", raw); err == nil {
					t.Errorf("described %q", name)
				}
			}
		})
	}
}
