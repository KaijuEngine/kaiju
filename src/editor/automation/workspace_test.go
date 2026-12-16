package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"os"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/engine/stages"
)

func testSession() (*Offline, mcp.Handler) {
	o := &Offline{Current: &Document{Stage: stages.Stage{Id: "stage"}, Name: "Main"}}
	return o, Session("headless", o, Permissions{}).Handler()
}
func run(t *testing.T, h mcp.Handler, script string) mcp.Result {
	t.Helper()
	raw, _ := json.Marshal(Args{"script": script})
	r, e := h(t.Context(), "execute", raw)
	if e != nil {
		t.Fatalf("%s: %v", script, e)
	}
	return r
}
func TestStageLayoutBounds(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			o, _ := testSession()
			h := Session(mode, o, Permissions{}).Handler()
			run(t, h, `
local s=kaiju.stage.current()
local root=s:create("entity",{name="Group",position=vec3(4,5,6),rotation=vec3(0,0,90)})
local e=s:create("cube",{name="Panel",parent=root,position=vec3(2,0,0),scale=vec3(4,2,1)})
local b=kaiju.stage.bounds{id=root.id}
assert(math.abs(b.center[1]-6)<.001 and math.abs(b.size[1]-2)<.001)
assert(math.abs(b.min[2]-3)<.001 and math.abs(b.max[2]-7)<.001)
e.position=vec3(4,0,0)
local moved=kaiju.stage.bounds{id=e.id}
assert(math.abs(moved.center[1]-8)<.001 and math.abs(moved.center[2]-5)<.001)
assert(math.abs(kaiju.stage.bounds{id=root.id}.center[1]-moved.center[1])<.001)
s:create("plane",{name="Floor"})`)
			for _, params := range []string{`{"id":"Floor"}`, `{"id":"Panel","descendants":false}`} {
				if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"stage.bounds","params":`+params+`}`)); err != nil {
					t.Fatal(err)
				}
			}
			for _, params := range []string{`{"id":"Group","descendants":false}`, `{"id":"Panel","descendants":0}`, `{"id":"missing"}`, `{"id":"Panel","bogus":1}`} {
				if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"stage.bounds","params":`+params+`}`)); err == nil {
					t.Fatal(params)
				}
			}
		})
	}
}

func TestStageBuiltins(t *testing.T) {
	for _, name := range []string{"patrol", "waypoint", "cover", "pickup"} {
		if len(stageHelp("stage.create."+name)) != 0 {
			t.Errorf("unexpected built-in %q", name)
		}
	}
	if len(stageHelp("stage.create.reference")) != 1 {
		t.Fatal("missing stage reference help")
	}
	o, h := testSession()
	run(t, h, `local s=kaiju.stage.current()
	local rig=s:create("camera")
	s:create("light",{parent=rig,position=vec3(4,0,0)})
	s:create("light",{parent=rig,position=vec3(-4,0,0)})
	s:create("reference",{fields={Role="Rig",Target=rig.id}})`)
	entities := o.Current.Stage.Entities
	if len(entities) != 2 || len(entities[0].Children) != 2 || entities[0].Children[1].Position[0] != -4 {
		t.Fatal("missing rig or lights")
	}
	run(t, h, "kaiju.history.undo()")
	if len(o.Current.Stage.Entities) != 0 {
		t.Fatal("rig creation should be a single undoable edit")
	}
}
func TestAtomicScript(t *testing.T) {
	o, h := testSession()
	run(t, h, `local s=kaiju.stage.current()
 local root=s:create("entity",{name="Root"})
 local c=s:create("cube",{name="Column",parent=root,position=vec3(1,2,3)})
 c:set{position=vec3(3,4,5)}
 assert(c.position.y==4)
 local d=c:duplicate()
 d.name="Other"
 assert(#s:find("Col*")==1)
 return {c,d}`)
	if len(o.Current.Stage.Entities) != 1 || len(o.Current.Stage.Entities[0].Children) != 2 {
		t.Fatal("missing entities")
	}
	for _, s := range []string{`error('abort')`, `s:save()`, `actions.run("lua.runScript")`, `while true do end`, `pcall(function() kaiju.history.transaction("bad",function() error("abort") end) end)`} {
		before := o.Current
		raw, _ := json.Marshal(Args{"script": `local s=kaiju.stage.current(); s:create("cube"); ` + s})
		if _, err := h(t.Context(), "execute", raw); err == nil || o.Current != before {
			t.Fatalf("expected rollback after %s: %v", s, err)
		}
	}
	run(t, h, "kaiju.history.undo()")
	if len(o.Current.Stage.Entities) != 0 {
		t.Fatal("undo")
	}
	run(t, h, "kaiju.history.redo()")
	if len(o.Current.Stage.Entities) != 1 {
		t.Fatal("redo")
	}
	if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"stage.create"}`)); err == nil {
		t.Fatal("unsafe inspection")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := h(ctx, "execute", json.RawMessage(`{"script":"return 42"}`)); err == nil {
		t.Fatal("cancelled")
	}
}
func TestVariation(t *testing.T) {
	o, h := testSession()
	run(t, h, `kaiju.history.preview("A");kaiju.stage.current():create("cube")`)
	if len(o.Current.Stage.Entities) != 0 {
		t.Fatal("preview applied")
	}
	for _, script := range []string{`kaiju.history.preview("A")`, `kaiju.history.accept("A",nil,"expired")`, `kaiju.history.discard("A","expired")`} {
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Fatal("review guard:", script)
		}
	}
	run(t, h, `local draft=kaiju.history.list()[1]; kaiju.history.accept("A",nil,draft.version)`)
	if len(o.Current.Stage.Entities) != 1 {
		t.Fatal("preview not applied")
	}
	run(t, h, `kaiju.history.preview("B");kaiju.stage.current():create("sphere")`)
	run(t, h, `kaiju.stage.current():create("cone")`)
	run(t, h, "kaiju.history.accept('B')")
	if len(o.Current.Stage.Entities) != 3 {
		t.Fatal("unrelated edit lost")
	}
}
func TestPreview(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	_, h := testSession()
	run(t, h, `local s=kaiju.stage.current()
 s:create("cube",{name="Red",shader={Color={1,0,0,1}}})`)
	for _, pass := range []string{"geometry", "object_ids", "depth", "wireframe", "lighting", "normals"} {
		raw, _ := json.Marshal(Args{"width": 321, "height": 211, "target": pass})
		r, err := h(t.Context(), "capture", raw)
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil {
			t.Fatal(err)
		}
		if im.Bounds().Dx() != 321 || im.Bounds().Dy() != 211 {
			t.Fatal(im.Bounds())
		}
		red, g, b, _ := im.At(160, 105).RGBA()
		if pass == "geometry" && (red == 0 || g != 0 || b != 0) {
			t.Fatal("center pixel", red, g, b)
		}
		if pass == "object_ids" && (red != 257 || g != 0 || b != 0) {
			t.Fatal("ID", red, g, b)
		}
		if len(r.Data.(Args)["objects"].([]Args)) != 1 {
			t.Fatal("missing object metadata")
		}
	}
}

func TestHierarchyLimit(t *testing.T) {
	o, h := testSession()
	raw, _ := json.Marshal(Args{"script": `local s=kaiju.stage.current()
 local p
 for i=1,129 do p=s:create("entity",{parent=p}) end`})
	if _, err := h(t.Context(), "execute", raw); err == nil || len(o.Current.Stage.Entities) > 0 {
		t.Fatal("expected depth limit and rollback")
	}
}
