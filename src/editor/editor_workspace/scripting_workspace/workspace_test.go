package scripting_workspace

import (
	"fmt"
	"strings"
	"testing"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

func TestHistory(t *testing.T) {
	var w Workspace
	for i := 0; i < 40; i++ {
		w.remember(fmt.Sprint(i))
	}
	w.remember("39")
	if len(w.history) != 32 || w.cursor != 32 || w.history[0] != "8" || w.history[31] != "39" {
		t.Fatalf("unexpected history %#v at %d", w.history, w.cursor)
	}
}

func TestRecordSuccessfulSpawn(t *testing.T) {
	var manager editor_stage_manager.StageManager
	var history memento.History
	history.Initialize(10)
	manager.Initialize(engine.NewHost("test", nil, nil), &history, nil)
	e := manager.AddEntityWithId("test-object", "initial", matrix.Vec3Zero())
	service := editor_action.NewService()
	var rec recording
	id := service.OnExecuted.Add(rec.observe)
	for _, action := range []editor_action.ActionID{"stage.spawnPrimitive", "stage.spawnLight", "editor.build"} {
		err := service.Register(editor_action.Definition{ID: action, Label: string(action)}, func(_ editor_action.Context, req editor_action.Request) editor_action.Result {
			return editor_action.Result{OK: req.ID != "stage.spawnLight", AffectedEntityIDs: []string{"test-object"}}
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := editor_action.Request{ID: "stage.spawnPrimitive", Source: editor_action.SourceMenu, Params: map[string]string{"primitive": "cube"}}
	service.Run(req)
	service.Run(editor_action.Request{ID: "stage.spawnLight"})
	service.Run(editor_action.Request{ID: "editor.build"})
	service.Run(editor_action.Request{ID: "stage.spawnPrimitive", Source: editor_action.SourceMCP, Params: req.Params})
	service.OnExecuted.Remove(id)
	service.Run(req)
	e.SetName("My \"cube\"")
	e.Transform.SetPosition(matrix.Vec3{1, 2, 3})
	got := rec.script(&manager)
	if len(rec.spawns) != 1 || !strings.Contains(got, `stage:create("cube"`) || !strings.Contains(got, `name = "My \"cube\""`) || !strings.Contains(got, "vec3(1, 2, 3)") {
		t.Fatalf("unexpected recording %q", got)
	}
}
