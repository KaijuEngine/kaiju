package session

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const eventTool = `return kaiju.editor.tool{
	name="Mark", parameters={event={type="string"}},
	ui={menu="Geometry", inspector=true, contextMenu=true, workspace="Marks",
	    html='<button onclick="mark">Mark</button>', viewport=true,
	    events={"selectionChanged", "contentSaved", "actionExecuted"}},
	execute=function(p) return p.event end,
	onEvent=function(e)
		assert(kaiju.describe("stage.create").schema.undoable)
		if e.kind == "contentSaved" then return {message=e.id} end
		if e.kind == "actionExecuted" then return {preferences={name="auto"}} end
		if e.kind == "draw" then return {overlay={{from=vec3(),to=vec3(1,1,1)}}} end
		if e.action == "save" then kaiju.stage.current():save() end
		kaiju.stage.current():create("cube", {name="Mark"})
		if e.action == "bad" then return {preferences={x={}}} end
		if e.action == "line" then return {overlay={{from=vec3()}}} end
		return {message=e.action,preferences={count=e.preferences.count+1}}
	end
}`

func TestExtensionEventIsolation(t *testing.T) {
	ctx := t.Context()
	p, err := PrepareExtension(ctx, "test.events", eventTool)
	if err != nil {
		t.Fatal(err)
	}
	r := &Toolbox{}
	r.InstallExtension(p)
	var b fakeToolBatch
	s := Session{Mode: "editor", Tools: r, Operations: []Operation{{Name: "stage.create", Effect: Edit}, {Name: "stage.save", Effect: Save}},
		Begin: func(context.Context) Batch { return &b }}
	info := p.Info()
	info.UI.Events[0] = "unknown"
	cmd := p.Command()
	if cmd.UI.Events[0] != "selectionChanged" || cmd.UI.HTML != "" || cmd.UI.Workspace != "Marks" || !cmd.UI.Viewport {
		t.Fatalf("invalid discovery metadata %+v", cmd.UI)
	}
	run := func(kind, action string) (Args, error) {
		return s.RunExtensionEvent(ctx, p, Args{"kind": kind, "action": action, "id": "asset", "preferences": Args{"count": int64(1)}})
	}
	for _, test := range [][2]string{{"unknown", ""}, {"selectionChanged", ""}, {"actionExecuted", ""}, {"panel", "bad"}, {"panel", "save"}, {"viewport", "line"}} {
		if _, err := run(test[0], test[1]); err == nil {
			t.Errorf("allowed %v", test)
		}
	}
	if v, err := run("contentSaved", ""); err != nil || v["message"] != "asset" {
		t.Fatal(v, err)
	}
	if v, err := run("draw", ""); err != nil || v["overlay"] == nil {
		t.Fatal(v, err)
	}
	if b.commits != 0 || b.created != 2 {
		t.Fatalf("unexpected calls before commit: %+v", b)
	}
	if v, err := run("panel", "mark"); err != nil || v["preferences"].(Args)["count"] != int64(2) || b.commits != 1 {
		t.Fatal(v, b, err)
	}
	raw, _ := json.Marshal(Args{"script": `return kaiju.editor.run_tool("test.events.Mark",{event="panel"})`})
	if v, err := s.Handler()(ctx, "execute", raw); err != nil || v.Data.(Args)["value"] != "panel" {
		t.Fatal(v, err)
	}
	r.RemoveExtension("test.events")
	if _, err := run("panel", "mark"); err == nil {
		t.Fatal("removed tool still running")
	}
}

func TestExtensionUIValidation(t *testing.T) {
	for _, bad := range []string{
		"menu=123", "menu='<b>'", "workspace='Missing'", "css='div { width: 1px; }'",
		"inspector=1", "contextMenu='yes'", "unknown=true", "events={'save'}", "events={'contentSaved','contentSaved'}",
	} {
		source := `return kaiju.editor.tool{name="Bad",ui={` + bad + `},execute=function() end,onEvent=function() end}`
		if _, err := PrepareExtension(t.Context(), "test.ui", source); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if _, err := PrepareExtension(t.Context(), "test.ui", strings.Replace(eventTool, "onEvent=", "other=", 1)); err == nil {
		t.Error("missing onEvent accepted")
	}
}
